# Dart and Flutter pub repositories

Status: specified on 2026-12-19, the owner's order of the same day (after every other task, at low priority, the second of three new
formats); of it, the Bastion's error shape (R-PUB-023, PUB-1), the leaves of names and versions (R-PUB-003, PUB-2), the readers of
an archive (R-PUB-004, PUB-3), the class `local` with its listing, archives, errors and credentials and the three requests of a publish
(PUB-4), its deploy, retraction, discontinuation and deletion (PUB-5), the class `remote` with its preset, connection test, catalogue
and mirror (PUB-6, PUB-7), the advisories, the view data and the exposure (PUB-8), the class `virtual` (PUB-9), the setup and the screens
(PUB-10) and the e2e set `pub` with the real client (PUB-11) are built. Every requirement names the package of
[pub-plan.md](../../projektplan/plans/pub-plan.md) that
builds it (`PUB-<n>`); one package changes the platform (PUB-1, a sixth error shape of the Bastion's own answers), and the plan's table
says why. Facts marked [V] were read in the code at `f5ad9cc8e` (2026-12-19).

This page specifies how Quader serves Dart and Flutter packages: the format `pub` with the classes `local`, `remote` and `virtual`; the
hosted pub repository specification version 2 that `dart pub` and `flutter pub` speak (the package listing `api/packages/<name>`, the
archive at its `archive_url`, the publishing flow `api/packages/versions/new`, upload and finalize, the advisories of a package); how a
remote reads pub.dev; how a virtual repository merges its members per version; the screens, the setup and the tests. Mechanisms shared by
all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-019 to R-REPO-023) |
| Remote request path, periods, the negative cache, integrity against announced digests, presets, the upstream test, the shadowing check, mirrors, what a remote keeps of what its upstream deleted, a version the upstream no longer offers | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024, R-REPO-029, R-REPO-048, R-REPO-050 to R-REPO-052, R-REPO-062, R-REPO-065, R-REPO-066, R-REPO-079) |
| Ingestion, raw deploy, copy and move, the trash can, quotas, ranges and digests of stored content, signed download links | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-012, R-STOR-022, R-STOR-071) |
| Credentials, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions, name and path patterns, the cache fill, virtual repositories, hidden existence, visibility | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016, R-AUTHZ-033) |
| Yanked and deprecated versions and packages, the fetch of a version, the dependencies of a version, client setup, guides, the connection test, hashes as details | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-079, R-API-085, R-API-086, R-UI-049, R-UI-283, R-UI-288) |
| Format contract, kit, untrusted input, the route table, read-your-writes metadata | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-012, R-ARCH-028) |
| Endpoint exposure | [endpoints.md](../endpoints.md) (R-EP-012, R-EP-018) |
| Advisories, internal names, the runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-009, R-VULN-010, R-VULN-017, R-VULN-056) |
| The malware gate, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-044), [bastion.md](../bastion.md) (R-BAS-019, R-BAS-058, R-BAS-095) |

Covers: [features/formats/pub.md](../../features/formats/pub.md) (`PKG-PUB-*`); `PKG-PUB-007` is deferred (the Deferred table).

External references, normative wherever this page does not say otherwise: the
[Hosted Pub Repository Specification Version 2](https://github.com/dart-lang/pub/blob/master/doc/repository-spec-v2.md) (cited below as
"the repository specification"), read in the source of [dart-lang/pub](https://github.com/dart-lang/pub) at the revision the Dart SDK
3.14.4 pins (`eca8f8ada939be70f0be3189db31e421dd0be7fd`); [pub_semver](https://pub.dev/packages/pub_semver) 2.2.1, read
in [dart-lang/tools](https://github.com/dart-lang/tools) at the revision the same SDK's `DEPS` pins
(`d87eaf7946e7939592c876ea6fb2fa1d72929efe`); Dart's YAML reader, the package [yaml](https://pub.dev/packages/yaml), 3.2.0-wip at that
revision, which the SDK builds its `pub` with (Q-PUB-2420); `flutter_tools` of Flutter 3.50.3
(`packages/flutter_tools/lib/src/dart/pub.dart`); [pub.dev's policy](https://pub.dev/policy).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository's hosted URL, `https://quader.example.com/api/pub/<p>/<r>/` *(example)*: what `PUB_HOSTED_URL`, a `hosted:` dependency's `url`, `publish_to` and `dart pub token add` take; the client normalizes it with a last slash [V-doc] |
| `<p>/<r>` | The project key and the repository key; `pub-local`, `pub-remote`, `pub-all` are example keys of the three classes |
| `<name>` | A package's name: `http`, `acme_core`, `flutter_lints` |
| `<version>` | A version as the repository records it: `1.7.0`, `2.0.0-dev.3`, `1.0.0+2`; in a local the canonical form of its pubspec's (R-PUB-003) |

Tags: [V] read in this repository's code at `f5ad9cc8e`; [V-doc] read on 2026-12-19 in the source of pub at the revision the Dart SDK
3.14.4 pins (`doc/repository-spec-v2.md`, `lib/src/source/hosted.dart`, `lib/src/http.dart`, `lib/src/authentication/{client,credential,
token_store}.dart`, `lib/src/command/{lish,token_add}.dart`, `lib/src/validator/{name,size}.dart`, `lib/src/io.dart`, `lib/src/utils.dart`),
of pub_semver 2.2.1 (on 2026-12-24) and of Dart's YAML reader (on 2026-12-26), or of `flutter_tools` 3.50.3; [V-live] one request to the
upstream named, on 2026-12-19; [V-run] `dart pub` 3.14.4 in the official image `dart:3.14.4` (`linux/arm64`), run on 2026-12-19 against a stand-in repository that logged every
request and answered as this page specifies; [I] inferred, proven by the test the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| The hosted URL is `PUB_HOSTED_URL` or `https://pub.dev`; a dependency names another with `hosted: <url>` or `hosted: {url: …, name: …}`; `publish_to` names the host `dart pub publish` publishes to. The URL must be `http` or `https`, without user information, query or fragment; it is normalized with a last slash, `pub.dartlang.org` read as `pub.dev` | [V-doc] `hosted.dart` `validateAndNormalizeHostedUrl` | R-PUB-002, R-PUB-025 |
| Every API request carries `Accept: application/vnd.pub.v2+json` and `User-Agent: Dart pub <sdk version>`; a `406` is reported as an incompatible client | [V-doc] `http.dart`; [V-run] `Dart pub 3.14.4` | R-PUB-005 |
| `5xx`, `408`, `429`, an I/O error and a failed integrity check are retried, at most 7 attempts in all (`PUB_MAX_HTTP_RETRIES`), 16 requests at once | [V-doc] `http.dart` `retryForHttp`; [V-run] an archive of wrong bytes asked 7 times in 29 s | R-PUB-005, R-PUB-027 |
| A token is stored per hosted URL by `dart pub token add <url>` (read from standard input, not echoed) or as the name of an environment variable (`--env-var`), in `pub-tokens.json` of Dart's configuration directory; it matches `^[a-zA-Z0-9._~+/=-]+$`; `https` is required except for `localhost`, `127.0.0.1` and `::1` | [V-doc] `token_add.dart`, `token_store.dart`, `credential.dart`; [V-run] | R-PUB-006, R-PUB-025, H-4322 |
| The token is sent as `Authorization: Bearer <token>` to every URL whose lower case starts with the hosted URL's (both with a last slash); a redirect to another origin is followed without it | [V-doc] `credential.dart` `canAuthenticate`; [V-run] a `302` from the archive's address to another origin: the second request carried no `Authorization` | R-PUB-006, R-PUB-008 |
| The client trusts the certificate authorities of the machine's certificate store alone: `SSL_CERT_FILE`, `SSL_CERT_DIR` and the VM's `--root-certs-file` change nothing; an unknown authority ends in "Got TLS error trying to find package …", exit 69 | [V-run 3.14.4 on Debian, 2026-12-20] | R-PUB-025, R-PUB-027 |
| Without `--force` a publish asks "Do you want to publish …"; with no one to answer it ends with "Package upload canceled.", exit 65 | [V-run, 2026-12-20] | R-PUB-025 |
| A `401` deletes the stored token ("Invalid token for <url> deleted."), a `403` keeps it; for either the client prints its own lines ("… package repository requested authentication!" or "Insufficient permissions to the resource at the … package repository", each with `dart pub token add <url>`) and then the `message` of a `WWW-Authenticate: Bearer realm="pub", message="…"`, nothing of the body; exit 69 | [V-doc] `authentication/client.dart`; [V-run] against Quader on 2026-12-20: `401` of a revoked token, `403` of a reader's publish | R-PUB-005, R-PUB-006 |
| The listing `GET <hosted>api/packages/<name>`: `name`, `isDiscontinued`, `replacedBy`, `advisoriesUpdated`, `latest`, `versions[]` with `version`, `retracted`, `archive_url`, `archive_sha256`, `pubspec`; wrong types end the run; `archive_url` is used as given and must be absolute; a cached listing's `ETag` is sent as `If-None-Match` and a `304` keeps it; a `404` is "could not find package"; any other status prints the status line, not the body | [V-doc] `hosted.dart`; [V-run] `If-None-Match: "v1"`, the `304` taken | R-PUB-007, R-PUB-015 |
| The archive is a gzipped tar; the client compares its SHA-256 with `archive_sha256` and an `x-goog-hash: crc32c=` where the answer has one; a mismatch is "Downloaded archive for <name>-<version> had wrong content-hash." and is retried; `pubspec.lock` records the hosted URL and the `sha256` of each hosted package, and `--enforce-lockfile` refuses a mismatch | [V-doc] `hosted.dart`; [V-run] exit 75 after 7 attempts | R-PUB-008, R-PUB-016, R-PUB-027 |
| The client's extraction refuses a duplicate path and a path outside the package, and skips a link whose target leaves it | [V-doc] `io.dart` `extractTarGz` | R-PUB-004 |
| Publishing: `GET <host>api/packages/versions/new` → `{url, fields}`; a `multipart/form-data` `POST` of `fields` and `file` (`package.tar.gz`) to `url`, redirects not followed, retried as any request; the answer must carry `Location`; then `GET <Location>` with the API headers, whose `{"success": {"message"}}` is printed as "Message from server: …" | [V-doc] `lish.dart`; [V-run] | R-PUB-009 |
| An error of the upload's `POST` prints only the `<Code>`, `<Message>` and `<Details>` of a body that contains `<?xml`, then "Failed to upload the package."; an error of `versions/new` or of the finalize, the hosted URL's origin, prints `{"error": {"message"}}` as "Message from server: …" | [V-doc] `http.dart` `handleGCSError`, `handleJsonError`; [V-run] a JSON error at the upload printed nothing but "Failed to upload the package." | R-PUB-005, R-PUB-009 |
| Before a publish the client asks the publish host for the package's listing (`404` is fine); its validators hint at an archive above 100 MiB and refuse a name outside `^[a-zA-Z_][a-zA-Z0-9_]*$` or a Dart reserved word (in lower case; `async`, `base`, `dynamic`, `extension`, `factory`, `get` allowed), and warn on upper case | [V-doc] `lish.dart`, `validator/{name,size}.dart`, `utils.dart` `reservedWords`; [V-run] | R-PUB-003, R-PUB-009 |
| Advisories are asked (`GET <hosted>api/packages/<name>/advisories`) only when the listing carries `advisoriesUpdated`; the answer needs `advisories` and `advisoriesUpdated`, each advisory `id`, `summary`, `aliases` and `affected[]` with `package.name`, `package.ecosystem` (`pub`, any case) and `versions`; `database_specific.pub_display_url` is the link printed. A cached answer is used until the listing's `advisoriesUpdated` is later than the cached one's; an answer whose time is earlier than the listing's is taken, and asked for again with the next listing. The advisories are reported by `get`, `upgrade` and `outdated` and block nothing; a failed request on a host other than pub.dev is a warning | [V-doc] `hosted.dart`; [V-run] "+ foo 1.0.0 (affected by advisory: [^0])"; [V-run, 2027-01-01] the two times, `pub upgrade` of Dart 3.14.4 | R-PUB-020 |
| A version marked `retracted` is not picked by a new resolution; a discontinued package is warned about with its replacement | [V-doc] `hosted.dart` `PackageStatus`; [V-run, 2026-12-20] "one_a 1.0.0 (discontinued replaced by one_c)" of `add`, `get` and `upgrade` | R-PUB-012 |
| `flutter pub <command>` runs the Flutter SDK's `dart pub --suppress-analytics <command>` with `FLUTTER_ROOT`, `PUB_ENVIRONMENT` and `PUB_CACHE` set; pub adds no header for them, so both clients send the same requests | [V-doc] `flutter_tools` 3.50.3 `dart/pub.dart` | R-PUB-024 |
| pub_semver: `<major>.<minor>.<patch>[-<pre>][+<build>]`; a pre-release sorts below its release, a version with build metadata above the same version without it; `^1.2.3` is `>=1.2.3 <2.0.0`, `^0.2.3` `>=0.2.3 <0.3.0`; an exclusive upper bound that is a release excludes its pre-releases; `Version.primary` is the highest release, else the highest version | [V-doc] pub_semver 2.2.1 | R-PUB-003 |
| pub.dev: `api/packages/http` answers `200 application/json; charset="utf-8"`, `cache-control: public, max-age=120`, an `ETag`, 75,446 bytes (10,235 gzipped), 131 versions, `advisoriesUpdated`, each version with an absolute `archive_url` on `https://pub.dev/api/archives/` and `archive_sha256`, `published` beside them; `api/packages/meta` `200`, 119 versions, 9,210 bytes gzipped | [V-live] | R-PUB-014, R-PUB-017 |
| pub.dev: `api/archives/http-1.7.0.tar.gz` `200` without a redirect, 50,607 bytes, `x-goog-hash: crc32c=…, md5=…`, `max-age=7200`; `packages/http/versions/1.7.0.tar.gz` `303` to it; `api/packages/http/versions/1.7.0` `200` with one version; an unknown package `404 application/xml`, `private, max-age=0`; `api/packages/versions/new` without a token `401` with `WWW-Authenticate: Bearer realm="pub", message="Authentication is required, please add `authorization` header."`; `api/packages/pedantic` `isDiscontinued: true`, `replacedBy: lints`; `api/search?q=http` 10 names and `next` | [V-live] | R-PUB-014, R-PUB-015, R-PUB-017 |
| OSV's ecosystem `Pub`: `Pub/all.zip` of 25,896 bytes, 14 records, all GitHub advisories, 20 affected packages, each with `versions` filled, 20 `ECOSYSTEM` and 7 `SEMVER` ranges; pub.dev's `api/packages/http/advisories` answers the same record (`GHSA-4rgh-jx4f-qfcq`) with 113 versions and `database_specific.pub_display_url` | [V-live] | R-PUB-020, R-PUB-021 |

## The format

### R-PUB-001 · The pub format and its descriptor
Priority: **P2** · Covers: PKG-PUB-001

Status: **Built** (PUB-4: the format registered with the class `local`, `name`, display name, `protocolBasePath`,
`patternSubject`, `packageNames`, `priorityMembers`, `pinsAndClaims`, `ownershipDefault`, `PropertyPrefix`, `VersionFetch`, the Bastion
facts and the data port, [format.go](../../../internal/formats/pub/format.go), the kit `TestR_PUB_001_Conformance`; PUB-6: the class `remote` with the periods, `MaxDocumentBytes`, `VersionCanon`, `DownloadUnit`, `ChecksumAlwaysVerified` and `Probes`
of [remote.go](../../../internal/formats/pub/remote.go), the kit with the class `remote`; PUB-5: `ItemsRestorer`, `RemovalLocker`,
`Yanker`, `Deprecator`, `DeprecationFinder`, `RawDeployer`, `ScreenPublisher` and `ItemsCopier` (R-PUB-011 to R-PUB-013), `NoCopy`
gone; PUB-7: the preset of [presets.go](../../../internal/formats/pub/presets.go) and the probe path of
[probe_hint.go](../../../internal/formats/pub/probe_hint.go); PUB-8: `wiki`, `VersionLiner`, `DependencyRanges`, `VulnerabilityAdapter`
and `Exposure`, the kit's view, wiki and exposure checks; PUB-9: the class `virtual` with its adapter, `virtualFacts` of
[virtual.go](../../../internal/formats/pub/virtual.go), `pub` among `VirtualFormatName` of the API, the kit's check 5 over a local and a
remote member and over two remotes; PUB-10: the clients `dart` and `flutter` with their snippets and the guide, the kit's
setup check; PUB-11: the major version 3 of the client `dart`, which the e2e set runs).

The format `pub` is registered in `internal/formats/all` ([all.go](../../../internal/formats/all/all.go) [V]). Its package is
`internal/formats/pub`, its data port `internal/formatdata/pub` (Q-PUB-1). Its descriptor:

| Field | Value | Why |
|---|---|---|
| `name`, display name | `pub`, `Dart and Flutter (pub)` | the client's and the catalogue's name, and the two SDKs its users know |
| `classes` | `["local","remote","virtual"]` | PKG-PUB-001 |
| `protocolBasePath` | `/api/pub/{project}/{key}/` | the hosted URL (R-PUB-002) |
| `upstreamPresets` | `pub-dev`, the default | R-PUB-017, Q-PUB-21 |
| `probePath` | `api/packages/meta` | R-PUB-017, Q-PUB-22 |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `120`, `600` | Q-PUB-18 |
| `patternSubject`, `packageNames` | `name`, `true` | patterns, claims and rules act on the package's name (R-PUB-003) |
| `priorityMembers`, `pinsAndClaims`, `ownershipDefault` | `true`, `true`, `enforce` | a local package keeps remotes away from its name (R-PUB-018) |
| `wiki` | `true` | the README read from a version's archive is wiki content (Q-PUB-48) |
| `unlistable`, `namespaces`, `checksumSidecars` | `false`, none, `false` | clients read listings; pub has no namespace; the checksum is in the listing |
| `clients` | `dart`, `flutter` | R-PUB-024, Q-PUB-54 |
| `PropertyPrefix` | `pub.` | `pub.name`, `pub.version`, `pub.sdk` (the Dart SDK constraint), `pub.flutter` (the Flutter constraint, where the pubspec names one) on every archive |
| `Ecosystem` | `Pub` | OSV's name (R-PUB-021) |
| `MaxDocumentBytes` | 16 MiB | an upstream's listing, 75 KB for `http`'s 131 versions [V-live]; a package of a few thousand versions stays below it [I] |
| `VersionCanon` | the canonical form (R-PUB-003, Q-PUB-2380) | delivery rules, requests, the catalogue and the version lists of an exposure rule |
| `VersionFetch` | `FetchLeadFile`, the archive | a resolution reads listings and no archive: such a read is no fetch |
| `DownloadUnit` | `DownloadUnitVersion` | one archive per version |
| `ChecksumAlwaysVerified` | `true` | every client checks the archive against `archive_sha256`, so the remote checks it whatever the policy (Q-PUB-19) |
| `Probes` | `pub.archive.get`, `HEAD` | R-PUB-017 |
| Bastion facts | error shape `pub`; the upload read with a body is refused | R-PUB-005, R-PUB-023 |

- The format implements, of R-ARCH-008's tables, `ItemsRestorer`, `RemovalLocker`, `ItemsCopier`, `Yanker`, `Deprecator` (subject
  `package`) with `DeprecationFinder`, `RawDeployer`, `ScreenPublisher`, `VersionLiner`, `DependencyRanges`, `VulnerabilityAdapter` and `Exposure`; on its remote adapter
  `DocumentNamedArtifacts` (the archive's address comes from the listing), `FillInspector`, `VersionLister` (R-REPO-079), `Catalogue`,
  `VersionProber`, `MirrorLister`, `ProbeHinter` and `ProbeNamer`.
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/pub`, `internal/formatdata/pub` and
  the composition root names it ([imports.go](../../../internal/archtest/imports.go) [V]). The format's changes of the platform are the
  Bastion's sixth error shape (R-PUB-023, PUB-1) and its two codes in the API's list of a copy's refusals, `pub_name_taken` and
  `pub_version_exists` (`CopyCode`, R-PUB-013); the format contract's version does not change.

Acceptance criteria:

- Unit (`formats/all`): the descriptor registers; `TestR_API_079_…` holds `FetchLeadFile`; the kit runs over the format
  (`TestR_PUB_001_Conformance`).

### R-PUB-002 · The hosted URL and the routes below it
Priority: **P2** · Covers: PKG-PUB-002

Status: **Built** (PUB-4: every route of the table, [routes.go](../../../internal/formats/pub/routes.go), each with its own matcher,
the read routes on every class the descriptor lists and the three of a publish on the class `local`; `pub.archive.get` declares
`ClientDigest.Checks` (R-STOR-071); integration `publocal`; PUB-8: the advisories; PUB-9: the class `virtual` on the three of a publish,
integration `pubvirtual`). *Changed on 2026-12-19 by PUB-4: the listing is one route of the kind `Metadata` for every class (Q-PUB-39).
Changed on 2026-12-20 by PUB-9: the two `GET`s of a publish are of the kind `Upload` (Q-PUB-52).*

A repository's hosted URL is `<repo>` = `<base>/api/pub/<p>/<r>/`, one URL for reads and publishing in every class (Q-PUB-2). The
routes below it, mounted by the dispatcher as every format's (R-ARCH-005):

| Method and path below `<repo>` | Route | Classes | Kind | Answer |
|---|---|---|---|---|
| `GET`, `HEAD` `api/packages/<name>` | `pub.listing.get` | all | `Metadata` (Q-PUB-39) | R-PUB-007, R-PUB-015, R-PUB-018 |
| `GET`, `HEAD` `api/packages/<name>/advisories` | `pub.advisories.get` | all | `Computed` | R-PUB-020 |
| `GET`, `HEAD` `api/packages/<name>/versions/<version>` | `pub.version.get` | all | `Computed` from the listing | R-PUB-008 |
| `GET`, `HEAD` `packages/<name>/versions/<version>.tar.gz` | `pub.archive.get` | all | `Download` | R-PUB-008 |
| `GET` `api/packages/versions/new` | `pub.publish.new` | local, virtual | `Upload` (Q-PUB-52) | R-PUB-009 |
| `POST` `api/packages/versions/upload` | `pub.publish.upload` | local, virtual | `Upload` | R-PUB-009 |
| `GET` `api/packages/versions/finalize/<name>/<version>` | `pub.publish.finalize` | local, virtual | `Upload` (Q-PUB-52) | R-PUB-009 |

- **No path collides.** `api/packages/versions/new` and `…/upload` have four segments like a package's advisories, and differ from them in
  the last one; a package named `versions` has its advisories at `api/packages/versions/advisories`. `new` is a reserved word and no
  package name (R-PUB-003). A `<name>` and a `<version>` must be valid by R-PUB-003; any other path answers `404`; a method a route does
  not take answers `405` with `Allow`.
- **The archive's address is the format's own** for every class (Q-PUB-4): `packages/<name>/versions/<version>.tar.gz` below `<repo>`, the
  path the repository specification names for its deprecated download and the path `/files/` shows. Below the hosted URL the client
  sends its token there [V-doc], and a remote's archive comes through Quader whatever host its upstream names. A signed download link of the
  object store may serve it (R-STOR-071): every client checks the SHA-256 itself and sends no token to the link's origin [V-run], so the
  route declares `ClientDigest.Checks`.
- **Absolute URLs.** `archive_url` and the finalize's `Location` are absolute, built from the request's endpoint and `<repo>` as every
  format builds its URLs (R-EP-018): the client uses them as given [V-doc].
- **No API of pub.dev's own** beyond the repository specification: `api/search`, `api/package-names`, `api/packages/<name>/score`, the
  publishers and the OAuth flows answer `404` (Q-PUB-23 for a remote's catalogue, the Deferred table).

Acceptance criteria:

- Integration (`publocal`): each route answers its class; `api/packages/Bad-Name`, `packages/http/versions/1.x.tar.gz` answer `404`;
  `PUT api/packages/http` `405` with `Allow: GET, HEAD`; the package `versions`' advisories and the route `versions/new` are told apart.

### R-PUB-003 · Names and versions
Priority: **P2** · Covers: PKG-PUB-015

Status: **Built** (PUB-2: the grammar, [names.go](../../../internal/formats/pub/names/names.go),
[version.go](../../../internal/formats/pub/pubver/version.go), [constraint.go](../../../internal/formats/pub/pubver/constraint.go), unit
`TestR_PUB_003_*`; PUB-4: the `409` of a second spelling and of an equal version, `admissible` of
[publish.go](../../../internal/formats/pub/publish.go) and the package's row locked by its folded name in
[hooks.go](../../../internal/formats/pub/hooks.go), `latest` by [listing.go](../../../internal/formats/pub/listing.go), unit
`TestR_PUB_003_ASecondSpellingOfANameIs409`, `TestR_PUB_010_AVersionIsPublishedOnce`, `TestR_PUB_007_LatestIsThePrimaryVersionNotRetracted`;
PUB-5: the same checks at the deploy by path, R-PUB-011; the canonical form a local records and pub_semver 2.2.1's numbers, Q-PUB-61, unit
`TestR_PUB_003_*` of `pubver`, `TestR_PUB_009_AVersionIsRecordedInItsCanonicalForm`; the canon of
[remote.go](../../../internal/formats/pub/remote.go), Q-PUB-2380, unit `TestR_CUR_006_PubsCanonIsItsCanonicalForm`,
`TestR_CUR_006_ARuleOfPubMeetsTheVersionInEverySpelling`).

Two leaves hold pub's grammar: `internal/formats/pub/names` (Q-PUB-5) and `internal/formats/pub/pubver` (Q-PUB-6). Each refusal is
`400` with its code: `pub_invalid_name`, `pub_invalid_version`, `pub_invalid_constraint`.

- **Names** follow the client's rules [V-doc]: `^[a-zA-Z_][a-zA-Z0-9_]*$`, not a Dart reserved word of pub's list compared in lower case
  (`reservedWords` of `utils.dart`, which leaves `async`, `base`, `dynamic`, `extension`, `factory`, `get` and a few more allowed), at most
  64 characters (Quader's bound; pub has none [V-doc]). A name is its identity as written: the client asks `api/packages/<name>` and matches
  advisories with the exact spelling [V-doc]. **A local holds one spelling per name ignoring case**: a publish of `Acme_core` to a
  repository holding `acme_core` answers `409` `pub_name_taken`, and a reservation or an owner of `acme_core` decides who starts
  `Acme_core` too ([authorization.md](../authorization.md) R-AUTHZ-018 rule 1). Upper case is accepted, as the client only warns about it.
- **Versions** follow pub_semver 2.2.1 [V-doc]: `<major>.<minor>.<patch>`, then `-<pre-release>` and `+<build>`, each a dot-separated list
  of identifiers; an identifier of digits alone within 63 bits (`7`, `01`) is a number, every other (`rc`, `0x10`, `-1`) a text (Q-PUB-61).
  Ordering: the three numbers; a pre-release below its release; pre-release lists compared item by item, numbers below texts; a version
  with build metadata **above** the same version without it, build lists compared alike (pub's order, not SemVer 2.0's, which ignores build
  metadata). At most 128 bytes (Quader's bound, Q-PUB-37).
- **One spelling per version.** Two texts equal under pub_semver's equality (`1.0.0-01` and `1.0.0-1`) are one version. Its canonical form
  is its numbers without leading zeros and its texts as written. A version is identified by its text in the repository: a local records
  the canonical form of its pubspec's, `2026.1.5` for `2026.01.05` (Q-PUB-61), a remote its listing's text (Q-PUB-60). A delivery rule and
  a request keep the canonical form and every question is folded to it (R-CUR-006), so a rule typed `0.0.01` decides the listed `0.0.1`
  (Q-PUB-2380).
- **Constraints** follow pub_semver: `any`, an exact version, `^<v>`, and `<`, `<=`, `>`, `>=` combined by a space; `^1.2.3` is
  `>=1.2.3 <2.0.0`, `^0.2.3` `>=0.2.3 <0.3.0`; an exclusive upper bound that is a release excludes its pre-releases unless the lower bound is
  a pre-release of the same version. At most 1,024 bytes (Q-PUB-37). They are read for exposure ranges (R-PUB-022) and dependencies
  (R-PUB-021).
- **The latest version** (`latest` of a listing) is `Version.primary` over the versions not retracted: the highest release, else the
  highest pre-release; where every version is retracted, over all of them, so that a listing always names a `latest`.

Acceptance criteria:

- Unit (`pub/names`, `pub/pubver`, milliseconds): each rule against tables taken from pub's and pub_semver's own tests
  (`test/version_test.dart`, `test/version_range_test.dart`, `test/version_constraint_test.dart`), including `1.0.0+1 > 1.0.0`,
  `2.0.0-dev < 2.0.0`, `<2.0.0` excluding `2.0.0-dev`, `^0.0.3`, every reserved word, `async` allowed, a name of 65 characters refused.

### R-PUB-004 · An archive and what is read of it
Priority: **P2** · Covers: PKG-PUB-006

Status: **Built** (PUB-3: the readers, their bounds and the pubspec's JSON, [archive.go](../../../internal/formats/pub/archive/archive.go),
[pubspec.go](../../../internal/formats/pub/pubspec/pubspec.go), [yaml.go](../../../internal/formats/pub/pubspec/yaml.go),
[tags.go](../../../internal/formats/pub/pubspec/tags.go), [dart.go](../../../internal/formats/pub/pubspec/dart.go), the scan of
[yamlscan.go](../../../internal/formats/yamlscan/yamlscan.go), `422
pub_invalid_archive`, unit `TestR_PUB_004_*`; the publish, the deploy, the upload and the remote's fill call `archive.Read` and check the
identity by R-PUB-003 from PUB-4, PUB-5 and PUB-6; PUB-4: the upload, `read` of
[publish.go](../../../internal/formats/pub/publish.go), `Inspect` of [format.go](../../../internal/formats/pub/format.go), the README, the
CHANGELOG and the license file kept in the version's row).

An archive is read once, at its commit (a publish, a deploy, an upload, a remote's fill), with R-ARCH-028's bounds:

```mermaid
flowchart LR
  A["package.tar.gz<br/>at most 100 MiB"] --> D["SHA-256 and size"] --> T["tar.gz through untrusted<br/>files at most 256 MiB, 100:1 as a whole"]
  T --> P["pubspec.yaml at the root<br/>256 KiB"] --> J["node tree, bounded<br/>→ JSON as Dart reads it"]
  T --> K["README.md, CHANGELOG.md, the license file<br/>kept, cut at 512 KiB"]
  T --> S["every other entry: path and link checked, streamed"]
```

- **The tar.gz** through `untrusted`'s reader ([tar.go](../../../internal/formats/untrusted/tar.go) `NewTarGz` [V]), at most 100 MiB
  compressed (Q-PUB-8; above, `413 payload_too_large` and nothing more is read), its files at most 256 MiB, pub.dev's bound of what a
  package inflates to (Q-PUB-50; a header past it is refused before its content is inflated), and within the other bounds of R-ARCH-028,
  but at most 65,536 entries, pub.dev's number ([Q-PUB-18940](#q-pub-18940--a-package-archive-holds-at-most-65536-entries)).
  The ratio of 100:1 holds for the archive as it is read, beyond the first 64 MiB, so one file that compresses far better behind other
  content is read; `pubspec.yaml` and what is kept of the README, the CHANGELOG and the license each hold it by themselves
  ([Q-PUB-64](#q-pub-64--the-compression-ratio-of-a-package-archive-is-the-archives-not-a-files)).
  Zeros after the gzip stream, which older versions of the client wrote, are padding
  ([Q-ARCH-1601](../architecture.md#q-arch-1601--only-zero-padding-may-follow-the-gzip-stream-of-an-archive)); any other byte there is refused.
  Refused, as the client's extraction refuses them (`io.dart` `extractTarGz` [V-doc]): a path used twice after normalizing, a path outside
  the package (`..`, absolute), a file named `.`; and a link whose target leaves the package or is its own folder, which the client skips.
  Refused beyond the client (Q-PUB-36): a name with `\` or `:` (on Windows the client reads it as another path), a second spelling of
  `pubspec.yaml` such as `Pubspec.yaml`, a link included (Q-ARCH-1586), an entry a client would write through a link of the archive
  ([Q-ARCH-1597](../architecture.md#q-arch-1597--an-archive-holds-no-entry-a-client-would-write-through-one-of-its-links)), and
  a hard link, a device and an entry with two extension headers of a kind (Q-ARCH-1600), which `untrusted` refuses. A
  symbolic link inside the package is kept. Every entry streams through; only four files at the root are kept. The read ends at the first
  rule or bound an entry breaks.
- **`pubspec.yaml`** at the root is a file, required, at most 256 KiB (a larger one is passed over and the archive refused at its end, so
  that a rule broken after it is the refusal; Q-PUB-62), and parsed as a YAML node tree with `go.yaml.in/yaml/v3`'s node API
  ([go.mod](../../../go.mod) [V]), never decoded into Go values by tag (Q-PUB-7): at most 100,000 nodes (an alias counted as the nodes it
  stands for), a nesting of 32, an anchor used 64 times, a scalar of 64 KiB and 1 MiB of JSON, as RubyGems' reader bounds a specification
  ([yaml.go](../../../internal/formats/rubygems/gemfile/yaml.go) [V]), the tree bounded and charged before it is built by the scan RubyGems
  shares ([formats/rubygems.md](rubygems.md) Q-GEMS-34). It must be one mapping with `name` and `version` as strings. Every
  scalar is read as Dart's YAML reader reads it, at the revision the head of this page names (Q-PUB-2420), and written as Dart's
  `jsonEncode` writes it, both checked in `dart:3.14.4` [V-run]:

  | Scalar | JSON |
  |---|---|
  | plain: empty, `~`, `null`, `Null`, `NULL` | `null` |
  | plain: `true`, `True`, `TRUE`, `false`, `False`, `FALSE` (not `yes`, `on`) | a boolean |
  | plain: decimal of 64 bits, `0x` of up to 64 bits (wrapped as the Dart VM does: `0xFFFFFFFFFFFFFFFF` is `-1`), `0o` of 64 bits | an integer |
  | plain: a decimal beyond 64 bits, a fraction or an exponent (`1.`, `.5`, `1e3`) | Dart's `double.toString`: `1000.0`, `1e+21`, `1e-7` |
  | plain: `.inf`, `.nan` and their spellings, a number beyond the largest double | refused: no JSON form |
  | quoted, block, tagged `!` or `!name` (the name is dropped), anything else plain | a string, `"`, `\` and control characters escaped, the rest as it is |
  | block, its last line ended by the file instead of a line break | the string with its last line break, unless the header strips it (`-`) |
  | tagged `!!str`, `!!null`, `!!bool`, `!!int`, `!!float` | read by that tag; a value it does not read is refused |
  | tagged otherwise: `!!binary`, `!!timestamp`, a verbatim `!<…>`, a `%TAG` handle | refused |

  A key that is not a string, a key given twice, a tag other than `!!seq` or `!!map` on a collection, an alias within the collection its
  anchor stands on and a second document refuse the archive. In a flow collection a `:` right before `,`, `]` or `}` ends a key whose value
  is null: `{a:, b:}`. A line ends at a line feed, a carriage return or both; U+0085, U+2028 and U+2029 are characters of the text. Where the
  YAML module's tree is not that of the reference, the pubspec is put right from the source or refused (Q-PUB-35, Q-PUB-2421). Refused are a
  `%YAML 1.2` directive, a tag that ends at a `_`, `,` or `!`, the name of an anchor or an alias with another character than a letter, a
  digit, `-` and `_`, a U+FEFF in a plain scalar, the escape `\'` in double quotes, and in a flow collection a `-` alone, a `?` without a
  space after it, a `:` without one after an alias, after a tag alone or after a quoted key that a `?` opens, and a plain key that a `?`
  opens over several lines or with its `:` on a later one (Q-PUB-29530). The JSON is compact with the keys in
  the document's order, the `pubspec` of the listing (Q-PUB-7).
- **The identity** is the pubspec's `name` and `version`, which must be valid by R-PUB-003; a publish takes them from the pubspec whatever
  the client named the file.
- **What is shown** besides the pubspec: `README.md`, `CHANGELOG.md` and the license file at the root, each cut at 512 KiB (Q-PUB-34),
  for the version's page (R-PUB-026). The license file is `LICENSE` where the root holds it, else the first name the client's validator takes
  (`^(([a-zA-Z0-9]+[-_])?(LICENSE|COPYING)|UNLICENSE)(\..*)?$` of `validator/license.dart` [V-doc]).
- **Build hooks:** the version's attributes name `hook/build.dart` and `hook/link.dart` where the archive holds them as files. An archive
  stored without its pubspec read (Q-PUB-44) names none.

Acceptance criteria:

- Unit (`pub/pubspec`, `pub/archive`, milliseconds; archives made by `dart pub publish --to-archive` 3.14.4 and committed as `testdata` of
  1.2 KB with their pubspecs as Dart writes them, the documents of `pubspec/testdata` as Dart reads them, and archives built in the test): a package
  and a Flutter plugin read with their pubspecs as JSON byte for byte; every one of those documents written as Dart writes it or
  refused; an alias bomb, a depth of 40, a duplicate key, `.nan`, a pubspec of 256 KiB and a byte, a missing pubspec, a duplicate entry,
  a `Pubspec.yaml` beside `pubspec.yaml`, a `../x` path and a link to `/etc` are refused with their reasons; every bound at its edge, the
  100 MiB streamed; a file of 1 MiB of zeros behind 64 KiB of other content is read, forty small files of zeros and a README of zeros are
  refused.

### R-PUB-005 · Errors: JSON, the Bearer challenge and the upload's XML
Priority: **P2** · Covers: PKG-PUB-003

Status: **Built** (PUB-4: `WriteError` of [errors.go](../../../internal/formats/pub/errors.go), the `406` of `negotiated`, the Bastion's
facts in [bastion.go](../../../internal/formats/pub/bastion.go), the upload's XML read by `errs.ReadShape` beside the JSON
([shape.go](../../../internal/errs/shape.go)), so that kit check 27 reads a refused upload; unit
`TestR_PUB_005_ErrorsAreThePubJSONWithTheChallenge`, `TestR_PUB_005_AnotherVersionOfTheAPIIs406`; integration `publocal`). PUB-1 built
what the format's `WriteError` shares with the Bastion's shape `pub` (R-PUB-023): the challenge `errs.PubChallenge` and the reader of the
body, `errs.ReadShape`, which kit check 19 holds `WriteError` to.

The format's `WriteError` renders every refusal in the form the client prints (Q-PUB-10):

- **The body** is the repository specification's `{"error": {"code": "<code>", "message": "<sentence>"}}`,
  `application/vnd.pub.v2+json`; the client prints `message` where it reads a body: at `versions/new` and the finalize, as "Message from
  server: …" [V-doc, V-run].
- **`401` and `403`** carry `WWW-Authenticate: Bearer realm="pub", message="<sentence>"` with the same sentence, the only text the client
  prints of either [V-run]; the sentence is one line of ASCII, `"` and `\` escaped. `401` is answered only to a request without a
  credential or with one Quader refuses, since the client deletes the token on a `401` [V-doc]; a valid token without the permission is
  `403` where the repository shows its existence, and `404` where it hides it, as every format answers (R-AUTHZ-016, the default of
  `authz.hide_existence`). A `403` of the dispatcher's check of a route's action names `deploy` at the three requests of a publish.
  Before the sentence of a `403` the client prints its own advice to change the credentials [V-run], also where the refusal is not about the
  token, as the malware gate's and a Bastion's `read_only`; no status but these two lets it print a reason on a read. The sentence of a
  `401` names `dart pub token add <repo>` and the token page of the person's settings (`ui/user-settings/tokens`); of a `403` the missing
  permission and the repository.
- **The upload's `POST`** answers a refusal with `<?xml version="1.0" encoding="UTF-8"?><Error><Code><code></Code><Message><sentence></Message></Error>`,
  `application/xml`, the only body the client prints there [V-doc, V-run]; `&`, `<` and `>` are escaped in a sentence, a quote stands as it is, and a character XML does not know is U+FFFD. A `401` or `403` of the
  upload takes the challenge as above, which the client reads before the body [V-doc].
- **Other statuses** on reads (`404`, `409`, `5xx`) carry the JSON body; the client prints the status line [V-doc]. The malware gate's and
  the vulnerability block's refusals are `403` with their sentence in the challenge (R-MAL-016's row).
- **The API version.** A request whose `Accept` names `application/vnd.pub.v<n>+json` with `n` other than 2, and no other type the
  route serves, answers `406` with the code `not_acceptable` and `Vary: Accept` (Q-PUB-3); no `Accept`, `*/*` and `application/json` take
  version 2. The archive's route serves bytes and negotiates nothing.
- **The statuses of an upload's content** (Q-PUB-38): a name, a version or a constraint R-PUB-003 refuses is `400` with its code
  (`pub_invalid_name`, `pub_invalid_version`, `pub_invalid_constraint`) wherever it is met, in a path or in the pubspec of an upload; an
  archive R-PUB-004 cannot read is `422` `pub_invalid_archive`; a form Quader does not read `400` `pub_invalid_upload`.

Acceptance criteria:

- Unit (`pub`): the body, the challenge with a quote in the repository's name escaped, the XML of the upload, the `406`.
- Integration (`publocal`): an anonymous read of a private repository `401` with the challenge; a token without `read` `403`; a publish
  without `deploy` `403` at `versions/new` and at the upload.

### R-PUB-006 · Credentials: the Bearer token and anonymous reads
Priority: **P2** · Covers: PKG-PUB-011

Status: **Built** (PUB-4: no route declares a scheme of its own, so the authentication stage reads `Bearer` on every one; the three
requests of a publish decide `deploy`, [publish.go](../../../internal/formats/pub/publish.go); integration `publocal`).

- The client sends a Quader token as `Authorization: Bearer <token>`, which every route reads (R-AUTH-001) [V]; a Quader token
  (`qdr_pat_`, `qdr_sat_`, `qdr_cit_` and Base62) is within the client's alphabet [V]. No route declares another scheme.
- A repository readable without a credential (R-AUTHZ-033) is read by a client that holds no token; the client sends one only when it
  stores one for the hosted URL [V-doc].
- Publishing needs `deploy` on the repository (local) or on the deploy target (virtual) for every one of the three requests; a token of a
  CI federation (`qdr_cit_`) publishes as any token does.
- The client sends no token over `http` to a host other than `localhost` [V-doc]; a repository is reached over `https` as every endpoint
  is.

Acceptance criteria:

- Integration (`publocal`): a personal, a service-account and a CI token each read and publish; a public repository read without one.

## The local class

### R-PUB-007 · The listing of a local repository
Priority: **P2** · Covers: PKG-PUB-004, PKG-PUB-013, PKG-PUB-016

Status: **Built** (PUB-4: [listing.go](../../../internal/formats/pub/listing.go), [handlers_local.go](../../../internal/formats/pub/handlers_local.go),
every list through [filter.go](../../../internal/formats/pub/filter.go), the rows of
[00319_pub.sql](../../../internal/meta/postgres/migrations/00319_pub.sql) through the data port
[store.go](../../../internal/formatdata/pub/store.go); unit `TestR_PUB_007_*`; integration `publocal`, with the retraction and the
discontinuation written to the rows until PUB-5 writes them; a version the caller may not read is left out in the unit test over the
test host, as no rule hides one version of a local pub repository before the format's exposure (PUB-8)). *Changed on 2026-12-19 by
PUB-4: the `ETag` is the SHA-256 of the bytes served (Q-PUB-40).*

`api/packages/<name>` of a local repository is rendered per request from the format's rows (Q-PUB-14), read-your-writes (R-ARCH-012):

```json
{
  "name": "acme_core",
  "isDiscontinued": true,
  "replacedBy": "acme_base",
  "advisoriesUpdated": "2026-11-03T09:00:00Z",
  "latest": {"version": "1.2.0", "retracted": false, "archive_url": "<repo>packages/acme_core/versions/1.2.0.tar.gz",
             "archive_sha256": "<hex>", "pubspec": {"name": "acme_core", "version": "1.2.0", "environment": {"sdk": "^3.5.0"}},
             "published": "2026-12-19T10:00:00Z"},
  "versions": [ … the same object for every version, oldest first … ]
}
```

- `isDiscontinued` and `replacedBy` only when the package is discontinued (R-PUB-012); `advisoriesUpdated` only when R-PUB-020 names one;
  `retracted` on every version; `published` is the commit's time, which pub.dev also writes and the client ignores [V-live, V-doc].
- `version` is the recorded form and `pubspec` the pubspec as published: `"version": "0.0.1"` beside `"pubspec": {"version": "0.0.01"}`
  (Q-PUB-61). The client reads each version from the pubspec [V-doc], so it shows and locks the publisher's spelling.
- `versions` lists every version the caller may read (R-AUTHZ-008), ordered by pub's order (R-PUB-003); `latest` is R-PUB-003's latest.
  A package without a version the caller may read answers `404`.
- `Content-Type: application/vnd.pub.v2+json`; a strong `ETag`, the SHA-256 of the bytes served, which changes with the package's
  revision, the advisory state, the caller's view and the address the listing names (Q-PUB-40), `If-None-Match` answered `304` [V-run:
  the client sends it]; `Vary: Accept`.
- A listing, a version's document and the advisories say `public, max-age=60` when the repository is readable without a credential, the
  caller sent none, no member is missing from the listing and no member's part is cut to what it stores; every other answer says
  `no-cache` ([Q-PUB-59100](#q-pub-59100--a-shared-cache-keeps-the-list-every-caller-without-a-credential-gets)).
- **Nothing to recalculate** (PKG-PUB-016): the listing is the rows, so R-REPO-016's operation answers `405` for the format.
- **The storage layout** (PKG-PUB-013): each archive is stored at its route path `packages/<name>/versions/<version>.tar.gz`; the format's
  rows keep the pubspec as JSON, the SHA-256, the retraction and the package's discontinuation.

Acceptance criteria:

- Integration (`publocal`): the listing byte for byte after two publishes, a retraction and a discontinuation; `304` on the second read;
  a version the caller may not read is left out; an unknown package `404` with the JSON body.
- Unit (`pub`, `TestR_PUB_007_ASharedCacheKeepsTheListingOfEveryCallerWithoutACredential`): the `Cache-Control` of the three documents to
  a caller without and with a credential, with a member's part cut to what it stores, and with a member missing.

### R-PUB-008 · The archive and the deprecated per-version endpoints
Priority: **P2** · Covers: PKG-PUB-005, PKG-PUB-009

Status: **Built** (PUB-4: [archive_route.go](../../../internal/formats/pub/archive_route.go) through `Items().Serve`, immutable;
[version.go](../../../internal/formats/pub/version.go), the version's object cut from the listing the caller reads, with its `ETag`; unit
`TestR_PUB_008_AVersionsDocumentIsItsObjectOfTheListing`; integration `publocal`).

- `packages/<name>/versions/<version>.tar.gz` serves the stored archive with `Range`, an `ETag`, `Repr-Digest` (R-STOR-012) and
  `Content-Type: application/octet-stream`; a signed link may serve it (R-PUB-002). A retracted version's archive is served: a lockfile
  names it [V-doc].
- `api/packages/<name>/versions/<version>` answers that version's object of the listing, as the repository specification keeps it for
  older clients (Q-PUB-16).
- Both take the version as the listing names it; another spelling of it is `404` (Q-PUB-61).

Acceptance criteria:

- Integration (`publocal`): the archive with a range and its digest; the version document equals the listing's entry; a link's redirect.

### R-PUB-009 · Publishing: new, upload, finalize
Priority: **P2** · Covers: PKG-PUB-006

Status: **Built** (PUB-4: the three requests, [publish.go](../../../internal/formats/pub/publish.go), the commit's rows in
[hooks.go](../../../internal/formats/pub/hooks.go), as the acceptance of R-PUB-005 to R-PUB-008 publishes through them; integration
`publocal`: a publish, its finalize and the `403` of each request without `deploy`; PUB-5: the repeat and every refusal as
`dart pub publish` sends them, `TestR_PUB_009_To_R_PUB_012_PublishDeployRetractAndDiscontinue` of integration `publocal`; the version's
recorded form, unit `TestR_PUB_009_AVersionIsRecordedInItsCanonicalForm`; a form past the limit, unit
`TestR_PUB_009_AFormPastTheUploadLimitIs413`).

`dart pub publish` and `flutter pub publish` send three requests [V-doc, V-run]; the upload does the work and the finalize confirms it
(Q-PUB-8):

1. **`GET api/packages/versions/new`** checks the credential and `deploy` on the repository (or the deploy target) and answers
   `{"url": "<repo>api/packages/versions/upload", "fields": {}}`.
2. **`POST api/packages/versions/upload`**, `multipart/form-data` with the part `file`: the archive is spooled while the request streams
   (`Ingestor.Spool`), above 100 MiB the answer is `413` before more is read, and a form longer
   than the upload limit is answered `413`, wherever in it the limit falls; then R-PUB-004's read, the name rules, `deploy` on the name
   (patterns, claims, R-REPO-048's shadowing check on a name's first publish), R-PUB-010's once-rule and the quota; then the commit. A
   success answers `204` with `Location: <repo>api/packages/versions/finalize/<name>/<version>`, the version in the form the repository
   records (R-PUB-003), as in the finalize's sentence; a refusal the XML of R-PUB-005, which the client prints as "Server error code: …",
   "Server message: …" and "Failed to upload the package." [V-run]. Parts other than `file` are ignored; a body without `file` is `400`.
3. **`GET api/packages/versions/finalize/<name>/<version>`** answers `200 {"success": {"message": "<name> <version> is published in
   <p>/<r>."}}` when the version is there and the caller may read it, else `404` with the JSON body, which the client prints [V-run].

- The version is published at the upload: a client stopped before the finalize leaves it published, though it printed no success, which the
  repository specification allows [V-doc]. Publishing the same archive again succeeds and says so. The upload's retry by the client sends
  the same bytes again, which R-PUB-010 answers as a success.
- The malware gate and the signatures' receipt run on the committed archive as on every format's (R-MAL-013, R-SIG-044).

Acceptance criteria:

- Integration (`publocal`, the three requests as `dart pub publish` 3.14.4 sends them [V-run], archives of 1 KB): a publish; a repeat;
  every refusal as XML (a bad name `400`, a missing pubspec `422`, a version that exists with other bytes `409`, `413` by a declared size,
  a package another owner holds `403 package_owned_by_other_owner`); the finalize of an unknown version `404`. A claim of another
  repository refuses no publish: the publish proceeds without its auto claim (R-REPO-023).

### R-PUB-010 · A version is published once
Priority: **P2** · Covers: PKG-PUB-006

Status: **Built** (PUB-4: the rule at the upload, `admissible` of [publish.go](../../../internal/formats/pub/publish.go), checked
again in `OnCommit` of [hooks.go](../../../internal/formats/pub/hooks.go): a repeat, other bytes, an equal version, a version in the trash,
a tombstone younger and older than 90 days, unit `TestR_PUB_010_AVersionIsPublishedOnce` over the test host; PUB-5: the delete that writes
the tombstone, [delete.go](../../../internal/formats/pub/delete.go), and the same rule for a copy,
[copy.go](../../../internal/formats/pub/copy.go); integration `publocal`: the repeat and the `409` in
`TestR_PUB_009_To_R_PUB_012_PublishDeployRetractAndDiscontinue`, a delete with the same bytes again and other bytes refused in
`TestR_PUB_010_And_R_PUB_013_DeleteRestoreCopyAndMove`).

- A version, once published, keeps its bytes: the same archive again (the same SHA-256) answers as a first publish; other bytes `409`
  `pub_version_exists` ("<name> <version> is already published in <p>/<r> with other content; publish a new version."), a version in the
  trash `409` with the same code, which names its restore. Other bytes whose pubspec spells the version otherwise than the repository
  holds it are `409` too ("<name> 0.0.01 equals the version 0.0.1 published in <p>/<r> in pub's order; publish a new version."), and the
  same bytes a repeat, also over a copy from a remote that lists the canonical form (Q-PUB-61).
- After a delete (R-PUB-013) the same version may return with the same bytes; a tombstone keeps the deleted archive's SHA-256 for 90 days,
  and other bytes are `409` until it expires (Q-PUB-9): every `pubspec.lock` names the SHA-256 [V-doc].

Acceptance criteria:

- Integration (`publocal`): the repeat, the `409`, a delete and the same bytes again, other bytes after a delete refused.

### R-PUB-011 · Deploy by path and the screen's upload
Priority: **P2** · Covers: PKG-PUB-014

Status: **Built** (PUB-5: [deploy.go](../../../internal/formats/pub/deploy.go); unit `TestR_PUB_011_ADeployIsTakenAtTheArchivesOwnPathOnly`
and `TestR_PUB_011_ADeployIsDecidedBeforeItsBodyIsKept` over the test host; integration `publocal`,
`TestR_PUB_009_To_R_PUB_012_PublishDeployRetractAndDiscontinue`; PUB-10: the screen's upload,
[pub-api.ts](../../../web/src/app/api/pub-api.ts) and
[pub-upload-dialog.ts](../../../web/src/app/features/repositories/content/pub-upload-dialog.ts), web unit of both).

- A deploy by path (`RawDeployer`, `PUT /files/<p>/<r>/<path>`) is taken at `packages/<name>/versions/<version>.tar.gz` only, the path
  of the pubspec's name and of its version's canonical form (Q-PUB-61); any other path, a folder's included, is `422 content_refused`
  naming the archive's path in the detail and in the problem's `canonicalPath` (Q-PUB-15). It runs R-PUB-009's checks and R-PUB-010's
  once-rule; a repeat of the same bytes is no change. A path that names a package and a version is decided on them, the version in its
  canonical form, before the body is taken; any other after the archive is read
  ([Q-PUB-100](#q-pub-100--a-deploy-through-files-is-decided-on-its-path-before-its-body-is-taken)).
- The screen's upload (`ScreenPublisher`) sends the archive to the repository's `/files/` address, at the path the name and the version of
  its `pubspec.yaml` give, which the browser reads from the archive; it follows a refusal's `canonicalPath` once, which is also the way of
  an archive the browser could not read and of a version written with a leading zero. The deploy runs the same checks.

Acceptance criteria:

- Integration (`publocal`): a deploy at the right path listed at once; a wrong path and a path naming another version refused.

### R-PUB-012 · Retracted versions and discontinued packages
Priority: **P2** · Covers: PKG-PUB-010

Status: **Built** (PUB-5: [yank.go](../../../internal/formats/pub/yank.go),
[discontinue.go](../../../internal/formats/pub/discontinue.go); units `TestR_PUB_012_ADiscontinuationIsThePackagesDeprecation`,
`TestR_PUB_012_ADiscontinuationCarriesWhatPubCarries` and the kit's yank sequence (check 9); integration `publocal`,
`TestR_PUB_009_To_R_PUB_012_PublishDeployRetractAndDiscontinue`; the screens read both through the view's data of PUB-8).

pub has no command for either; pub.dev offers both on its web pages [V-doc]. Quader offers them through the platform's operations
(R-API-085), decided as a publish into the package is: `deploy` on the package and its ownership, the package's lock, the row, the
package's revision and `package.metadata_changed`, in one transaction. The columns of the format's rows are the one truth the listing,
the view and the package list's filter `deprecated` read: a local's are written by the operations, a remote's by each fill of its
upstream's listing (Q-PUB-43), and the operations refuse a remote and a virtual repository with `422 not_applicable`.

- **Retraction** is the `Yanker` (Q-PUB-12): a retracted version stays in the listing with `retracted: true`, so a lockfile that names it
  still resolves and a new resolution avoids it [V-doc]; `latest` skips it; it can be undone. Quader keeps a reason of at most 512
  characters for its screens; the listing carries none, as pub has no field for it. There is no window: pub.dev's seven days are its
  policy, not the protocol's [V-doc]. A version that is a copy of an upstream's takes `manage` too
  ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)).
- **Discontinuation** is the `Deprecator` of the package (Q-PUB-13): the listing carries `isDiscontinued: true` and, with an alternate
  package, `replacedBy`; the client warns [V-doc]. A version, a message, reasons and an alternate's range are `422`: the listing has no
  field for them; the alternate is a pub name other than the package's own.

Acceptance criteria:

- Integration (`publocal`): retract and undo, the listing's `retracted` and `latest`; discontinue with and without a replacement.

### R-PUB-013 · Deleting, restoring and copying a version
Priority: **P2** · Covers: PKG-PUB-013

Status: **Built** (PUB-5: [delete.go](../../../internal/formats/pub/delete.go), [copy.go](../../../internal/formats/pub/copy.go), the
expiry of a discontinuation in [discontinue.go](../../../internal/formats/pub/discontinue.go); the kit's storage hooks (check 9) and copy
(check 31); unit `TestR_PUB_013_ADiscontinuationOutlivesTheLastVersionFor90Days`; integration `publocal`,
`TestR_PUB_010_And_R_PUB_013_DeleteRestoreCopyAndMove`).

- A version's delete removes its archive and its row; the listing leaves it out; the tombstone of R-PUB-010 is written. Its 90 days
  start when the version goes for good: at the delete, or at the purge of the trash that held it. A package without versions leaves its
  discontinuation behind for 90 days, so that a new version keeps the mark until someone clears it; the first version after them starts
  without it. A remote's archive takes its version and its row the same way, and its next fill makes them live again.
- The trash can restores the archive and its row (R-STOR-022, `ItemsRestorer`); a copy or a move to another local pub repository
  (`ItemsCopier`) carries the row with the source's spelling of the version (H-5018), its pubspec, texts, retraction and publish time, the
  search's attributes and the dependencies (R-PUB-021), not the package's discontinuation, and runs the publish's checks in the target:
  another spelling of the name is `pub_name_taken`, the version with other bytes, in the trash or in a tombstone younger than 90 days
  `pub_version_exists`, also for a caller with `overwrite`. Out of a remote, an archive marked `pub.unread` is refused with
  `upload_would_be_refused` and the reason a publish gives ([Q-STOR-2210](../storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it));
  one marked `pub.unchecked` alone was read and is copied. `RemovalLocker` keeps a delete and a commit of one version apart.

Acceptance criteria:

- Integration (`publocal`): delete, restore, a copy, a copy refused by other bytes in the target (without and with `overwrite`), a
  copy found in the target by its description and by what it depends on, a move that leaves the source the tombstone.

## The remote class

### R-PUB-014 · A remote reads its upstream's listings and archives
Priority: **P2** · Covers: PKG-PUB-017

Status: **Built** (PUB-6: the adapter of [remote.go](../../../internal/formats/pub/remote.go), the answers of
[held.go](../../../internal/formats/pub/held.go), the reading of a listing in [rewrite.go](../../../internal/formats/pub/rewrite.go);
unit `TestR_PUB_014_*`, the kit with the class `remote`, integration `pubremote` against [test/pubstub](../../../test/pubstub/stub.go)).

A remote repository's upstream URL is a hosted URL, `https://pub.dev/` by default (R-PUB-017). It reads:

| Remote route | Upstream request | Stored as |
|---|---|---|
| `api/packages/<name>` | `GET <upstream>api/packages/<name>`, `Accept: application/vnd.pub.v2+json` | a document |
| `packages/<name>/versions/<version>.tar.gz` | `GET` of the `archive_url` the stored listing names for the version | the version's archive, checked (R-PUB-016) |

- **The archive's upstream address** comes from the listing (Q-PUB-17): the remote adapter's `DocumentNamedArtifacts` names the listing as
  the archive's naming document, and the engine records each version's `archive_url` in its URL map
  ([remote.go](../../../internal/formats/remote.go) `DocumentNamedArtifacts` [V]). With no listing stored, the engine fills it first; a
  version the listing does not name is `404` without an upstream request. The URL must be on the upstream's origin or an `extraHosts`
  entry (checked when the archive is fetched,
  [Q-REPO-99](../repositories-and-proxy.md#q-repo-99--the-gone-package-gate-and-the-url-map)): pub.dev's archives are on its own origin [V-live]; an upstream that keeps them
  elsewhere needs the host in **Extra hosts** (H-4326).
- **The listing is read before it is stored** (`PrepareFill`): JSON of the package asked with a list `versions`, at most 16 MiB
  (`MaxDocumentBytes`), else `502 upstream_error` and the listing stored before stays. A version's object Quader cannot read is left out,
  and its archive with it: a version pub does not read, an `archive_url` that is not an absolute `http` or `https` address, an
  `archive_sha256` that is not 64 hexadecimal digits, a pubspec that is not an object or is larger than 1 MiB, a version named twice.
  So is one whose pubspec does not state the listing's package and, by pub's equality, the object's version
  ([Q-PUB-310](#q-pub-310--a-listed-version-whose-pubspec-names-another-is-left-out)).
- **A listing has at most 50,000 versions** ([Q-ARCH-1588](../architecture.md#q-arch-1588--a-remote-reads-100000-lines-of-a-gems-or-a-crates-index-file-and-50000-versions-of-a-pub-listing));
  `syncfusion_flutter_charts`', the longest found on pub.dev, has 402 [V-live]. They are read one at a time, and the reading ends at the
  bound: `502 upstream_error` with the bound `upstream_list_entries` (R-CUR-034), and the listing stored before stays. A listing nested
  deeper than 64 levels is `502` too.
- **The deprecated per-version document** is answered from the stored listing, never asked of the upstream.
- **Absence.** An unknown package's listing is `404` (pub.dev's is `application/xml` from its store [V-live]); the negative period
  applies.
- A credential configured for the remote is sent as `Bearer` (R-REPO-024), the form a pub server reads [V-doc]; pub.dev needs none.

Acceptance criteria:

- Integration (`pubremote`, against `test/pubstub`): the listing's upstream request with the `Accept`; two reads one request; an archive
  fetched from the address its listing names, on the stub's second host listed in `extraHosts`; a version the listing does not name `404`
  without a request; an absence remembered.

### R-PUB-015 · Remote: the served listing, periods, absences and held versions
Priority: **P2** · Covers: PKG-PUB-017

Status: **Built** (PUB-6: `rewriteListing` of [rewrite.go](../../../internal/formats/pub/rewrite.go), the held versions of
[held.go](../../../internal/formats/pub/held.go), the mirrored rows of [fill.go](../../../internal/formats/pub/fill.go) and
[formatdata/pub/remote.go](../../../internal/formatdata/pub/remote.go), the periods of [remote.go](../../../internal/formats/pub/remote.go);
unit `TestR_PUB_015_*`, integration `pubremote`; PUB-8: Quader's own `advisoriesUpdated` set after the rewrite by `renderServed` of
[advisories.go](../../../internal/formats/pub/advisories.go), integration `pubremote` `TestR_PUB_020_*`).

The stored listing is served rewritten (Q-PUB-20). It is read as R-PUB-014 reads a fetched one, a version is found by an index, and what is
kept of it until the answer is rendered is charged to the replica's memory (R-ARCH-005):

- **Kept** per version: `version`, `retracted`, `archive_sha256`, `pubspec`, `published`; per package `name`, `isDiscontinued`,
  `replacedBy`. The upstream's retraction and discontinuation are its publisher's statements about the package and pass through.
- **Rewritten**: `archive_url` to the remote's own address (R-PUB-002); `latest` computed by R-PUB-003 over what is served;
  `advisoriesUpdated` replaced by Quader's own (R-PUB-020), the upstream's dropped. Every other member is left out.
- **Held versions** (Q-REPO-494): a version the remote holds that the stored listing no longer names is appended from the remote's own
  row, its `archive_sha256` the stored archive's; R-REPO-079's mark says the upstream no longer offers it. A remote's archive fill writes
  the version's row as a publish does, with the `published` its listing names; each fill of a listing mirrors the upstream's retraction
  of every version the remote holds and the package's discontinuation into the rows (Q-PUB-43), so a held version keeps what its
  upstream last said of it, and a package the upstream deleted keeps its discontinuation.
- **What the caller reads**: every version, the upstream's and the held, passes the repository's delivery rules and the caller's read
  (`readable`, as a local's listing); a package of which the caller reads no version is `404`.
- **A version without `archive_sha256`** in the upstream's listing (the field is optional in the repository specification [V-doc]) is served
  without it until its archive is stored, then with the stored archive's SHA-256.
- **Periods** (Q-PUB-18): a listing 120 s, pub.dev's own `max-age` [V-live], refreshed with `If-None-Match` against the upstream's `ETag`
  [V-live]; absences 600 s; an archive is immutable.
- The served listing has its own `ETag`, the SHA-256 of the bytes served as a local's (Q-PUB-40), so the client's revalidation is a
  `304`.

Acceptance criteria:

- Unit (`pub`): the rewrite of a stored listing with held rows and without `archive_sha256`; a listing at the bound of versions is read by
  the fill, the served listing and the archive's check, one above it is `502` to each; what is kept is charged and given back.
- Integration (`pubremote`): the stub drops a version the remote holds: it stays listed and marked; a refresh after 120 s is one
  conditional request answered `304`; the upstream's `advisoriesUpdated` does not reach the client.

### R-PUB-016 · Remote: every archive is checked against its `archive_sha256`
Priority: **P2** · Covers: PKG-PUB-017

Status: **Built** (PUB-6: `BeforeArtifact` of [remote.go](../../../internal/formats/pub/remote.go), `InspectFill` and `commitFill` of
[fill.go](../../../internal/formats/pub/fill.go); unit `TestR_PUB_016_*`, integration `pubremote`; PUB-7: the row of an archive whose
pubspec Quader does not read, `pub.unread` (Q-PUB-44), unit `TestR_PUB_016_AnArchiveQuaderDoesNotReadGetsTheRowOfItsListing`; the refusal
of an archive not read to its end (Q-PUB-62, Q-PUB-63), unit `TestR_PUB_016_AnArchiveIsStoredOnlyWhenItWasReadToItsEnd`; the version by
pub's equality, recorded as its listing spells it (Q-PUB-60), unit `TestR_PUB_016_AnArchiveIsItsPathsVersionByPubsEquality`,
`TestR_PUB_016_AVersionIsRecordedAsItsListingSpellsIt`; the version without a row (Q-PUB-29510), unit
`TestR_PUB_016_AnUnreadArchiveNoListingNamesIsTheVersionOfItsPath`; another spelling of the name, unit
`TestR_PUB_016_AnArchiveOfAnotherSpellingIsRefused`).

The remote announces the listing's `archive_sha256` in `BeforeArtifact` and the engine checks every archive it fills against it,
`ChecksumAlwaysVerified` (Q-PUB-19): a mismatch answers `502 upstream_integrity_mismatch` and stores nothing, as the client itself would
refuse it [V-run]; the policies `ignore` and `pass-through` are refused. An archive whose listing names no SHA-256 is filled unchecked and
carries the property `pub.unchecked`; one the engine held to the listing carries none. Quader's own listing always names the SHA-256 of
what it stored.

- **An archive Quader reads is its path's** when its pubspec names the path's package as written and a version equal to the path's under
  pub's equality (R-PUB-003, Q-PUB-60); one of another package or version is `502 upstream_package_mismatch` and is not stored. The
  version is recorded as the path spells it, which is the listing's spelling, in the row, its sort key and `pub.version`; the row's
  pubspec stays as written.

  | The path's version | The pubspec's | |
  |---|---|---|
  | `0.0.1`, `0.0.1-beta.1`, `3.3.1+2` | `0.0.01`, `0.0.1-beta.01`, `3.3.1+02` | the same version: a leading zero in a number |
  | `0.0.1` | `0.0.10`, `0.0.1-0`, `0.0.1+1` | another version: `502` |
  | `1.0.0-a`, `1.0.0-1` | `1.0.0-A`, `1.0.0-1.0` | another version: `502` |

- **An archive is stored only when Quader read it to its end** (R-PUB-004, Q-PUB-62), after the check of its digest:

  | What Quader finds in the upstream's archive | Answer |
  |---|---|
  | It reads, and its pubspec names the path | stored with its facts |
  | It reads, and its pubspec names another package or version | `502 upstream_package_mismatch` |
  | The remote holds the name in another spelling of case, whatever the pubspec | `502 upstream_package_mismatch` |
  | Every entry is within the rules; the pubspec alone is not one Quader takes: past 256 KiB, YAML the reader refuses, a name or a version pub's grammar refuses (`v0.0.1`) | stored, `pub.unread` |
  | A rule of R-PUB-004 is broken, an entry a client would write through a link of the archive included, or the archive is cut off | `502 content_refused` |
  | A bound is crossed: 100 MiB as sent, 256 MiB unpacked, 65,536 entries, 100:1 over the whole archive (Q-PUB-64), the bytes of the names and of the link targets | `502 upstream_item_too_large` |
  | The reader's deadline, the memory guard, a failure of the spool | the fetch fails |

  A `502` stores nothing. The last two begin with Quader's refusal, name the path and say which entry and rule, and the failed download is
  Quader's and not retried (Q-PUB-63, R-UI-299).
- **A stored archive whose pubspec Quader does not read** has the minimal row of its listing's entry (Q-PUB-44): the name and version of
  its path, the listing's pubspec, which nothing checked against the archive's, its retraction and publish time, the stored SHA-256, no
  README, CHANGELOG, license or SDK constraint, and the property `pub.unread` with the code of the pubspec's refusal (`pub_invalid_archive`,
  `pub_invalid_name`, `pub_invalid_version`). The search's attributes, the dependencies and the screens read the listing's pubspec as they
  read an archive's (R-PUB-021). The row holds it when the upstream drops the version (R-PUB-015). Where the stored listing does not name
  the version, the archive is the version its path names, with the mark and without a row: its page has no facts, no listing names it, and
  what blocks that version blocks the stored file ([Q-PUB-29510](#q-pub-29510--an-unread-archive-no-listing-names-is-the-version-of-its-path)).
  While the upstream lists the version it is served as every other, and it is not copied into a local repository (R-PUB-013). A later
  release reads the stored archive again and replaces the row by the archive's own when it takes the pubspec
  ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)).
- A remote with `cache.storeArtifacts: false` checks a file the same way and passes it to its client without storing it
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044); kit check 32.

Acceptance criteria:

- Unit (`pub`): each row of the table above; an archive whose pubspec writes the listing's version with a leading zero is recorded as the
  listing spells it, with its publish time and retraction, and listed once, also after the upstream dropped it; each refusal above, also
  behind a pubspec Quader does not read.
- Integration (`pubremote`): the stub serves an archive that differs from its listing: `502`, nothing stored; a matching one stored once;
  an archive whose pubspec Quader does not read is served, carries `pub.unread` and its row, and stays listed when the upstream drops its
  version; one whose listing drops the version during the fetch is a version without a row, which goes with its archive.

### R-PUB-017 · Remote: the preset, the connection test, the probe, the catalogue, the shadowing check, the mirror
Priority: **P2** · Covers: PKG-PUB-017

Status: **Built** (PUB-6: the probe, a `HEAD` of a remote's archive, unit `TestR_REPO_065_WhatAProbeOfPubIs`; the lookup and
`VersionProbe`; PUB-7: the preset of [presets.go](../../../internal/formats/pub/presets.go), the hint and the facts of
[probe_hint.go](../../../internal/formats/pub/probe_hint.go), the search of [catalogue.go](../../../internal/formats/pub/catalogue.go),
the mirror of [mirror.go](../../../internal/formats/pub/mirror.go); unit `TestR_PUB_017_*`, the kit's catalogue cases of
`TestR_PUB_001_Conformance`, integration `pubremote` ([catalogue_test.go](../../../test/integration/pubremote/catalogue_test.go)),
the render `new-pub-remote`; the render `repository-pub-upstream`, the tab Upstream with a search, a version's lookup and a name the
upstream does not hold; PUB-10: a pasted command or page,
[catalogue_read.go](../../../internal/formats/pub/catalogue_read.go), unit `TestR_CUR_029_APubLookupReadsACopiedCommandOrPage`; the versions
in canonical form, Q-PUB-2380).

- **The preset** `pub-dev`: "pub.dev", `https://pub.dev/`, no `extraHosts`, no terms (Q-PUB-21; R-REPO-062's row). The repository
  of the project `upstream` keyed `pub-dev` (R-REPO-066).
- **The connection test** shows R-UI-288's stages: the address and the policy, DNS, TCP or the proxy, TLS with the certificate, HTTP,
  Credential, then Format: `GET <upstream>api/packages/meta` (Q-PUB-22), asked without an `Accept`, which pub.dev answers with the
  listing as `application/json` [V-live 2026-12-20] and Quader's own pub repository with its listing (Q-PUB-3). The stage reads the probe's
  64 KiB from the start of the listing as far as they reach (Q-PUB-45): the listing of `meta` with at least one version and an absolute
  `archive_url`. Its facts: `latest`, the version of the listing's `latest`, else the highest it read; `versions`, their number, where the
  answer came whole; `archiveHost`, the host of the first archive it read. A listing longer than 64 KiB, pub.dev's among them (76,034 bytes
  [V-live 2026-12-20]), gives no count, and an archive's host it names only further on is not checked: a version there is refused at its
  first fill (`502 foreign_host_denied`, R-PUB-014). The newest version stands at the start, so its archive's host is checked.

  | Answer | Hint (the stage fails) |
  |---|---|
  | a web page with `2xx`, `404` or `410` | `pub_hosted_url_expected`: a hosted pub repository's URL is the one `PUB_HOSTED_URL` takes, such as `https://pub.dev/` |
  | `404` or `410` that is no web page | `pub_probe_package_absent`: the upstream holds no package `meta`; one that holds only its own packages (another Quader's local repository, a private pub server) fails the stage, and the remote still serves what it holds |
  | `2xx` that is no listing of `meta` with a version and an absolute `archive_url` | `pub_listing_unreadable` |
  | a listing whose archives are on a host the repository may not reach | `pub_archive_host_not_allowed`, naming the host to add to the extra hosts; or plain http from an https upstream, which no fetch follows (H-4326, [Q-ARCH-1384](../architecture.md#q-arch-1384--the-contract-gains-the-repositorys-host-rule-in-a-probes-answer-and-the-search-hint-pubsearch-as-additions)) |
  | a listing of `meta` on a host the repository reaches, a refusal, a `5xx` | none: the stages' own verdicts |

- **The probe** of a version (R-REPO-065) is a `HEAD` of its archive, which downloads it.
- **The catalogue** (`Lookup`, `VersionProbe`) reads the listing. The lookup names each version once, in its canonical form, the first
  listed of two texts of one version, and a version typed in another spelling finds it; `VersionProbe` finds a version by its text, else
  the first listed one equal to it, and names the listing's text, which the archive's path carries (Q-PUB-2380). `Search` asks
  `api/search?q=<text>` and lists the first page's names, ten on pub.dev [V-live 2026-12-20] (Q-PUB-23); a text that is a package's exact
  name answers that package first, from the page or from its listing. The search's hint is `pubSearch`. An upstream that answers
  `api/search` with `404`, `405`, `406`, `410` or `501`, or with JSON that is no page of names, has no search for the engine's cache
  period, with the hint `noSearch`; another status is `502 upstream_error`. A page names more than ten names only through its `next`,
  which the search marks as cut and the tab says
  ([Q-UI-2429](../api-and-ui.md#q-ui-2429--a-search-cut-by-an-upstream-that-counts-no-hits-says-how-far-it-reaches)): a common word matches
  far more packages, and the lookup by exact name finds any of them. No levels: pub names have none.
- **The shadowing check** (R-REPO-048) asks the remote members' listings of the name: the format's `PackageDocumentPath`, no code of
  its own. It is dormant until pub's virtual class (PUB-9): the integration test writes the virtual repository as data.
- **The mirror** (`MirrorLister`) offers `names` alone: the include patterns without a wildcard are the names (Q-PUB-24); each pass fills
  the listing and plans every version's archive, newest first, which the engine bounds by the mirror's versions per package and
  prereleases (R-REPO-051, R-REPO-052; Q-PUB-46). A retracted version is planned like any other.

Acceptance criteria:

- Unit (`pub`): the hint for a web page, a `404`, a listing that is no listing of `meta`, an archive on a host the repository may not
  reach and one over plain http; the stage's facts for a whole and a cut listing (`TestR_PUB_017_*`).
- Kit (`TestR_PUB_001_Conformance`): the catalogue's search against an upstream that searches and one that answers no search.
- Integration (`pubremote`): a search with the exact name first, a mirror pass of the name the include names, the shadowing check, the
  connection test with and without the archive host and against an upstream without `meta`, all against the stub.

## The virtual class

### R-PUB-018 · Virtual: the union of versions, the first member wins a version
Priority: **P2** · Covers: PKG-PUB-018

Status: **Built** (PUB-9: the adapter, the merge and `virtualListingOf` of [virtual.go](../../../internal/formats/pub/virtual.go); unit
`TestR_PUB_018_*`, the kit's check 5 and its exposure check over the listing, a version's document and the advisories; integration
`pubvirtual`).

A virtual repository's listing of a name is the union of its members' versions by version (pub's equality), after claims and pins; the
first member in resolution order that serves a version wins it, its entry (`retracted`, `archive_sha256`, `pubspec`, `published`) and its
archive (R-REPO-019 to R-REPO-023; Q-PUB-25):

```mermaid
flowchart LR
  ask["api/packages/&lt;name&gt;"] --> plan["claims and pins:<br/>which members are asked"]
  plan --> l["1 local members<br/>their rows"]
  plan --> c["2 versions a remote<br/>member stores"]
  plan --> u["3 a remote member's<br/>other versions"]
  l --> m["each version from the<br/>first tier, then position"]
  c --> m
  u --> m
  m --> f["less what the caller may<br/>not read in the member"] --> out["listing on the virtual's addresses,<br/>latest over the union"]
```

- `archive_url` is the virtual's own address of the archive, which the virtual serves from the member that won the version, so the
  SHA-256 in `pubspec.lock` is that member's (H-4382).
- `isDiscontinued` and `replacedBy` come from the first member that holds the name and of which the caller reads a version; a local member
  that holds the name only as copies of an upstream's versions is passed over while a later member holds it
  ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)). `latest` is
  computed over the union as R-PUB-003 orders it, a retracted version skipped; `advisoriesUpdated` is the virtual's own (R-PUB-020).
- A caller reads the versions each member lets them read (R-AUTHZ-009); a caller who may not fill a remote member reads of it what it
  stored (R-AUTHZ-008). A remote member's delivery rules hold for its part of the union (R-CUR-003).
- A remote member whose upstream fails answers from what it stored; with nothing stored the listing is a partial merge (R-REPO-020):
  `Cache-Status: quader; detail=partial` and `Cache-Control: no-cache`. A partial merge that lists no version is `502`, not `404`.
- The `ETag` is the SHA-256 of the bytes served (Q-PUB-40), so it covers every member's part, the advisory state and the caller's view;
  `If-None-Match` answers `304`.

Acceptance criteria:

- Unit (`pub`): the merge's order with equal versions written differently, a stored version, a member the caller may not fill and one whose
  listing does not read; the served listing's addresses, `latest`, discontinuation, `304`, the partial merge and the `502`.
- Integration (`pubvirtual`): a name in two locals and a remote: the union, the first local's version wins a version all hold; an archive
  comes from the member whose entry is served; a claim keeps the remote from being asked; what each of three callers reads; a remote
  member that fails.

### R-PUB-019 · Virtual: a publish goes to the deploy target
Priority: **P2** · Covers: PKG-PUB-018, PKG-PUB-006

Status: **Built** (PUB-9: `writeTarget` of [virtual.go](../../../internal/formats/pub/virtual.go) in the three requests of
[publish.go](../../../internal/formats/pub/publish.go); unit `TestR_PUB_019_*`, integration `pubvirtual`). *Changed on 2026-12-20 by
PUB-9: a virtual without a deploy target answers `405`, not `403` (Q-PUB-51); a version is retracted and a package discontinued in the
local that holds it, not through the virtual (Q-PUB-53).*

The three publish requests through a virtual act on its deploy target (R-PUB-009) and need `deploy` there (R-AUTHZ-009, Q-PUB-52); the
`url` and the `Location` the virtual answers are its own addresses, below the hosted URL the client publishes to, so the token goes with
them [V-doc], and the finalize's sentence names the virtual. A virtual without a deploy target answers all three with `405`
`no_deploy_target`, `Allow: GET, HEAD` and the sentence "<p>/<r> has no deployment target; publish to a local repository.", which the client
prints as the server's message (R-PUB-005).

Acceptance criteria:

- Integration (`pubvirtual`): a publish through the virtual by a caller who may deploy to the target alone lands in the target and is
  listed by the virtual at once; a caller without `deploy` there is refused; a virtual without a target refuses.

## Advisories

### R-PUB-020 · The advisories of a package, from Quader's data
Priority: **P2** · Covers: PKG-PUB-008

Status: **Built** (PUB-8: `renderServed`, `advisoriesOf` and `handleAdvisories` of
[advisories.go](../../../internal/formats/pub/advisories.go) for the listing and the route of a local and a remote; unit
`TestR_PUB_020_*` and the kit's advisories cases, integration `publocal` and `pubremote` `TestR_PUB_020_*`; PUB-9: a virtual's answer over
its merged listing, integration `pubvirtual`).

Every class answers the advisories the client asks from Quader's own advisory data and sends nothing out (Q-PUB-26), as Composer's
advisories are answered ([formats/composer.md](composer.md) Q-COMPOSER-25):

- **When.** While the installation answers from its own data (`LocalByDefault` of the scanning, R-VULN-017's rule:
  `vulnerabilities.enabled` and the OSV source not `off`) and the ecosystem `Pub` is complete
  ([vulnerability.go](../../../internal/formats/vulnerability.go) `VulnerabilityData` [V]), a listing whose name has at least one
  advisory carries `advisoriesUpdated`: the start of the current hour, UTC ([Q-PUB-43620](#q-pub-43620--the-time-of-the-advisories-is-the-start-of-the-current-hour)). It means "as of this hour", so a
  client asks again at most once an hour, whatever changed the answer: a record, a version, a copy, a claim or a right. A cache in front
  adds its own period: 60 seconds for a listing anybody may read, a Bastion's `bastion.cache.metadata_revalidate_after`. The listing of such
  a name has a new `ETag` with each hour; each advisory of the answer keeps its own `modified`. A name internal for the repository (R-VULN-010: a
  claim of a local the repository reaches) has none, its public advisories are withheld, unless the caller reads a version of it copied
  from an upstream that an advisory affects: then the listing carries the time and the answer holds those advisories, with these versions
  alone and no range ([Q-VULN-41130](../vulnerability-scanning.md#q-vuln-41130--an-audit-names-the-upstreams-copies-under-a-claimed-name)).
  A local claims every name published to it
  (R-REPO-023), so its own packages get advisories only where it sets `matchPublicAdvisories: always` and so declares them public packages,
  vendored copies for example (R-VULN-010); through a remote every name has its public advisories. Otherwise the listing carries no
  `advisoriesUpdated` and the client asks nothing [V-doc].
- **The answer** of `api/packages/<name>/advisories`: `{"advisories": [...], "advisoriesUpdated": "<the same time>"}`, each advisory the
  OSV record as Quader stores it: `id`, `summary`, `details`, `aliases`, `modified`, `published`, `affected` (the entries of the name, the
  ecosystem `Pub`) and `database_specific.pub_display_url` (`https://github.com/advisories/<GHSA>` for a GitHub record, else
  `https://osv.dev/vulnerability/<id>`). `affected[].versions` is the record's list joined with the versions the repository serves that
  its ranges affect, matched in pub's order (Q-PUB-27), since the client reads `versions` alone [V-doc], each in its canonical form,
  with which the client compares them [V-doc] (Q-PUB-61). Without data the route answers `404` with the JSON body; the client does not
  ask then.
- The client reports the advisories in `get`, `upgrade` and `outdated` and blocks nothing [V-doc]; the download policy and the
  vulnerability block decide what Quader serves (R-VULN-015), and their `403` reaches the client with its sentence (R-PUB-005).
- A virtual answers itself and consults no member; a remote does not forward the upstream's advisories.

Acceptance criteria:

- Unit (`pub`): the rendering of a record with ranges only, with versions only, a withdrawn record left out, the display URL; the time
  the same within an hour and later in the next, over a version that comes under a range, a name no longer internal, a copy that went and a
  withdrawal, and none where the withdrawn record was the only one; of a claimed name with an upstream's copy, one
  time in the listing and the answer and that version alone, and `404` without a copy.
- Integration (`publocal`, the scanning's test source with two `Pub` records): `advisoriesUpdated` on the listing of an affected name in a
  local with `matchPublicAdvisories: always`, the answer's versions joined and the time the hour of the answer; a second record of the name, withdrawn, left out; a name the private local claims by its publish without; the
  data off (a replica whose OSV source is off): no `advisoriesUpdated` and `404`.
- Integration (`pubremote`): a remote's listing names Quader's `advisoriesUpdated`, not the upstream's; the answer joins the versions of
  the upstream's listing.
- Integration (`pubvirtual`): the answer joins the versions of the union; a name a member claims has none.

### R-PUB-021 · Advisories matched, the runtime, dependencies, cleanup, quotas and malware
Priority: **P2** · Covers: PKG-PUB-001

Status: **Built** (PUB-8: the adapter of [vulnerability.go](../../../internal/formats/pub/vulnerability.go), `Pub` and `pub` in
[vulnerabilities.go](../../../internal/config/vulnerabilities.go), `RangeHolds` of [dependencies.go](../../../internal/formats/pub/dependencies.go),
the extractor `Dependencies` of [formatdata/pub/facts.go](../../../internal/formatdata/pub/facts.go) over the facts of
[pubspec/facts.go](../../../internal/formats/pub/pubspec/facts.go), `VersionLine` of [cleanup.go](../../../internal/formats/pub/cleanup.go),
the view data of [view.go](../../../internal/formats/pub/view.go), the quota's `403` of [errors.go](../../../internal/formats/pub/errors.go)
(Q-PUB-47); unit `TestR_PUB_021_*` and the kit's lines and ranges, integration `publocal` `TestR_PUB_020_To_R_PUB_022_*`; PUB-FOLD:
the dependencies and the search of a copy and of a remote's archive Quader does not read, the render `cleanup-editor-pub`).

- **Advisories** from OSV's ecosystem `Pub` [V-live]: `Pub` joins `vulnerabilityEcosystems()` and `pub` the default of `public_upstreams`
  with `pub.dev` and `pub.dartlang.org` ([vulnerabilities.go](../../../internal/config/vulnerabilities.go) [V]); records are matched by
  the package's name and their list of versions, each in its canonical form as a local records it (Q-PUB-61), and their `ECOSYSTEM` and
  `SEMVER` ranges in pub's order (R-PUB-003). The records are GitHub's advisories, attributed "GitHub Advisory Database, CC-BY 4.0"
  (R-VULN-003).
- **No runtime** is declared (Q-PUB-28): `environment.sdk` and `environment.flutter` are constraints the package places on the SDK, not a
  runtime it ships.
- **Dependencies** (`DependencyRanges`): a version's `dependencies` with their constraints, from the pubspec (every class); a dependency on
  another hosted URL, a Git or path dependency and an SDK dependency (`sdk: flutter`) are shown as such and matched to no package of the
  repository; `dev_dependencies` are shown apart and not counted as a dependency of the version (R-API-086).
- **Cleanup** (`VersionLiner`): one line per package name; a pre-release counts in its release's line. The rule editor offers the two
  release-line conditions and Pre-releases only.
- **The view data** a version's page shows (R-PUB-026): the description and the topics, the retraction and the discontinuation of pub's
  rows (R-PUB-012, Q-PUB-43); in the details the homepage, repository, issue tracker and documentation links, the Dart SDK and Flutter
  constraints, every dependency with its kind (`dependencies`, `dev_dependencies`) and source (hosted, Git, path, SDK, other) in the
  pubspec's order, the SHA-256 as a detail (R-UI-283); the CHANGELOG and the license file as kept of the archive, each with its file's name
  and whether it was cut at 512 KiB (Q-PUB-34); the README, which is wiki content (Q-PUB-48). The search finds a version by its
  description and a keyword by its topics (R-API-062), never by the README.
- **Quotas and malware**: every archive counts and passes the malware gate as a whole (R-MAL-013); its refusal is `403` with the sentence
  in the challenge (R-PUB-005), which the client prints after its own lines [V-run].

Acceptance criteria:

- Unit (`pub`): a record's range against versions with pre-releases and build metadata; the kit's ranges and lines; the extractor of the
  four kinds of dependency.
- Integration (`publocal`): an endpoint with a range (R-EP-018), the case of R-PUB-022; a version's page with the four kinds of
  dependency and its README, the search by description and by topic, and a dependent, read from the rows.

### R-PUB-022 · Endpoint exposure
Priority: **P2** · Covers: PKG-PUB-018

Status: **Built** (PUB-8: `Exposure()` of [exposure.go](../../../internal/formats/pub/exposure.go); every listing, archive and document of
every class already passes `readable` of [filter.go](../../../internal/formats/pub/filter.go), which applies the endpoint's view, so the
filter needs no change; the kit's exposure checks, integration `publocal` `TestR_PUB_020_To_R_PUB_022_*`; PUB-9: the kit's check over
a merged listing, integration `pubvirtual`).

`Exposure()` names packages by name, versions by version and a range in pub's constraint grammar (`^1.2.0`, `>=1.0.0 <2.0.0`; Q-PUB-29).
An endpoint that exposes a part filters the listing while it is sent, and `latest` is computed over what is left (R-EP-018). A version a
rule lists is written in its canonical form: `0.0.01` is refused with `422`, and the detail names `0.0.1` (Q-EP-69).

Acceptance criteria:

- Integration (`publocal`): an endpoint exposing `acme_core` `^1.0.0` lists only those versions, with `latest` among them, and refuses an
  archive and a package outside the rule. The filter is the same for every class (`readable`), so the case runs on the local the
  advisories' case already starts.
- Integration (`pubvirtual`): an endpoint with a range over a virtual lists the versions of the union inside it, names no member, and
  refuses an archive outside it without asking the upstream.

### R-PUB-023 · Signatures and the Bastion
Priority: **P2** · Covers: PKG-PUB-006

Status: **Built** (PUB-1: the Bastion's shape `pub` in [shape.go](../../../internal/bastion/engine/shape.go) (`writeShaped`),
its reader and challenge in [shape.go](../../../internal/errs/shape.go) (`errs.ReadShape`, `errs.PubChallenge`), `iface.ErrorShapePub`,
`catalog.ShapePub` and the interface version 31 ([ADR-792](../../decisions.md#adr-792--the-bastion-gains-a-sixth-error-shape-pub)); PUB-4:
the format's declaration of the shape and kit check 19; PUB-5: the signatures' adapter of
[signatures.go](../../../internal/formats/pub/signatures.go), kit check 18 with an archive attested and judged by no gate).

- **No signature** (R-SIG-002's row; Q-PUB-31): neither pub.dev nor the client knows a signature of a package; the client checks the
  archive against `archive_sha256`, which is no signature. The repository specification's optional attestation (`attestationUrl`) is
  not used by the client of the SDK 3.14.4 [V-doc] (the Deferred table). Quader's receipt attestation is made of every archive a
  repository receives, a remote's fill included, under its package's name and its version as published; never of a listing or a
  version's document (R-SIG-044's row).
- **The Bastion** serves the format with a sixth error shape, `pub` (Q-PUB-11; PUB-1, the ADR ADR-792): its own answers carry the JSON
  body of R-PUB-005 and, on a `401` and a `403`, `WWW-Authenticate: Bearer realm="pub", message="<detail>"`, so the client prints the
  Bastion's reason (a `403 read_only` of a publish names the main installation) after its own lines; with the shape `npm` a refusal of
  `versions/new` would print "Invalid server response" and a `403` nothing of the reason [V-doc]. The challenge replaces the one the
  error names (a Bastion's `401` otherwise takes `Basic realm="quader"`); a `429` and a `503` carry none. The detail is one line of ASCII
  in a quoted-string: `"` and `\` escaped, a control character a space, a character outside ASCII `?` (`errs.PubChallenge`, which the
  format's `WriteError` uses too); the client parses the challenge with http_parser, whose quoted-string takes no control character
  (its `_quotedString`, read on 2026-12-19), and then prints no reason. The shape raises the Bastion's interface version (`iface.InterfaceVersion`, 30 to 31). The upload is a body route the Bastion
  refuses (R-BAS-095); the Bastion reads the Bearer token on `/api/pub/…` as on every format's paths (R-BAS-019).

Acceptance criteria:

- Unit (`bastion/engine`, PUB-1): the shape's body and challenge for `401`, `403 read_only`, `429` and `503`. *As built:*
  `TestR_PUB_023_TheBastionAnswersInThePubShape` (the four answers, `GET` and `HEAD`, the body byte for byte, read back with
  `errs.ReadShape` and as none of the other five shapes), `TestR_PUB_023_ThePubChallengeKeepsADetailToOneQuotedString` (a quote, a
  backslash, control characters, characters outside ASCII, an invalid byte), `TestR_PUB_023_EveryShapeOfTheCatalogIsOneOfTheInterface`;
  `TestR_PUB_023_TheFormatTableTakesTheShapePub` (`bastion/iface`) and `TestR_PUB_023_RegisterTakesTheShapePub` (`formats/catalog`);
  together under 0.01 s of test time, no data.
- Kit (check 19, PUB-4): the format declares the shape `pub`.
- Kit (check 18, PUB-5): an archive is attested and judged by no gate; nothing is detected as a signature.

## Clients and screens

### R-PUB-024 · `dart pub` and `flutter pub`
Priority: **P2** · Covers: PKG-PUB-012, PKG-PUB-019

Status: **Built** (PUB-11: the client image [test/e2e/pubclients](../../../test/e2e/pubclients), pinned as `E2E_PUBCLIENTS_IMAGE` in
[tools/versions.env](../../../tools/versions.env), and the tests of [pub_test.go](../../../test/e2e/pub_test.go); Dart 3.14.4 asserted on
`linux/arm64` [V-run]). `flutter pub` was not run; what is said of it stands on the source of `flutter_tools` [V-doc].

The client is `dart pub` of the Dart SDK 3.14.4 as the official image `dart:3.14.4` ships it, the pin of the e2e set (R-PUB-027).
`flutter pub` runs the Flutter SDK's own `dart pub` and sends the same requests [V-doc], so it is not run separately (Q-PUB-32). Token
authentication of a third-party repository needs Dart 2.15 or later (PKG-PUB-019); earlier SDKs are not offered and not tested. No other
client is offered: Quader sends no person to a client outside Quader.

Acceptance criteria:

- e2e (`pub`): `TestR_PUB_024_PubClients` asserts the pinned version; `TestR_PUB_024_PubCases` runs R-PUB-027's cases.

### R-PUB-025 · Setup snippets and guide
Priority: **P2** · Covers: PKG-PUB-011, PKG-PUB-012

Status: **Built** (PUB-10: the snippets of [setup.go](../../../internal/formats/pub/setup.go), the guide of
[guide.go](../../../internal/formats/pub/guide.go) and [guide/](../../../internal/formats/pub/guide); unit `TestR_PUB_025_*`, the kit's
setup and guide checks of `TestR_PUB_001_Conformance`; the words of [clients.ts](../../../web/src/app/features/setup/clients.ts) and
[guide-titles.ts](../../../web/src/app/features/guides/guide-titles.ts); renders `setup-pub-*`, `guides-class-pub`; PUB-11: the snippets of
`dart` run by the client as printed, in the e2e set and once by hand, and the guide's line on a private certificate authority).

The setup of a repository (R-API-030, R-UI-049) offers the clients `dart` and `flutter`, the same snippets under each client's command
(Q-PUB-54):

| Snippet | Local | Remote | Virtual | What it is |
|---|---|---|---|---|
| `configure.env`, `configure.env-powershell` | — | yes | yes | `PUB_HOSTED_URL`, the repository as the default host (Q-PUB-30) |
| `configure.hosted-local` | yes | — | — | one dependency with `hosted:`; the others keep the default host |
| `configure.token` | where reads need a token | the same | the same | `pub token add <repo> --env-var QUADER_TOKEN`; without a variable the client asks for the token (Q-PUB-55) |
| `configure.hosted` | — | yes | yes | one dependency from Quader, the rest from the default host |
| `install` | — | yes | yes | `pub add <package>:<version>` |
| `install.local` | yes | — | — | `pub add "<package>:{hosted: <repo>, version: <version>}"` |
| `publish.pubspec` | yes | — | yes | `publish_to: <repo>`, which keeps an internal package from going to pub.dev |
| `publish` | yes | — | yes | `pub publish`; on a repository open to anonymous readers `pub token add` before it |

- `hosted: <url>` beside `version:` needs `environment: sdk: ">=2.15.0"` or later [V-doc]; the guide shows the long form
  `hosted: {name: acme_core, url: …}` beside it.
- **The token** stands in no snippet: not in `pubspec.yaml`, not in `pubspec.lock`, not in a command line or the shell's history. With
  `--env-var` the client stores the variable's name alone; pasted at its question it is kept in plain text in `pub-tokens.json` of Dart's
  configuration directory [V-run 3.14.4] (H-4322).
- **A public repository** needs no token for reads, only for a publish. **A virtual** needs `read` on it and on the members for a reader,
  `deploy` on its target alone for a publisher (R-PUB-019).
- **The guide** has the CI lines (the token in the CI's secret store, `--env-var`, `--enforce-lockfile`, `publish --force`), what
  `pubspec.lock` records (the hosted URL and each archive's SHA-256 [V-run]), retracting, discontinuing and deleting, and what the
  client's messages mean, the one of a certificate authority the machine does not know among them.
- **The Flutter SDK's own downloads** (`FLUTTER_STORAGE_BASE_URL`) are files, not packages: a generic remote with the preset **Flutter SDK**
  serves them, and its client setup has the line ([generic.md](generic.md) R-GENERIC-031, Q-GENERIC-11750). The guide of `flutter` says so
  (GAP-73b, `TestR_PUB_025_TheGuideNamesTheRepositoryOfTheFlutterSDK`).

Acceptance criteria:

- Unit (`pub`): every snippet for the three classes and a public repository; the host with a port.
- e2e (`pub`): `TestR_PUB_024_PubCases` and `TestR_PUB_024_R_STOR_071_PubChecksALink` run `configure.env`, `configure.token`,
  `configure.hosted`, `configure.hosted-local`, `install`, `install.local`, `publish.pubspec` and `publish` as client-setup answers them.

### R-PUB-026 · The screens of a pub repository
Priority: **P2** · Covers: PKG-PUB-001, PKG-PUB-014

Status: **Built** (PUB-10: the facts of [pub-facts.ts](../../../web/src/app/views/packages/pub-facts.ts), the kept texts of
[kept-text.ts](../../../web/src/app/views/packages/kept-text.ts), the marks and acts of
[deprecation-mark.ts](../../../web/src/app/shared/ui/deprecation-mark.ts) and
[act-words.ts](../../../web/src/app/features/packages/act-words.ts), the upload of R-PUB-011; web unit `pub-facts.spec.ts`, `describe('pub')`
of `package-version.spec.ts`, the dialogs' specs, `repository-content.spec.ts`; renders `new-pub-*`, `repository-pub-*`, `package-pub-*`,
`package-version-pub*`).

- **New Dart and Flutter (pub) repository**, the title by the display name, offers local, remote and virtual (R-UI-067). The remote's plain
  path is the key, **Upstream URL** (`https://pub.dev/` in the field; **pub.dev** as the one-click choice), **Authentication** at None and
  **Test connection** with its stages (R-PUB-017). The virtual's is the key, **Members** and **Deployment target**. Access is the members and
  the visibility; no pub switch of its own.
- **A package's page** lists its versions newest first, with the marks **Retracted** and **Discontinued** (Q-UI-2424) and of a held version.
  The format leads with its documentation (R-UI-218): a package's name opens its newest version.
- **A version's page** shows the README first where there is one; **Details** has the description, the topics, **Requires** (the Dart SDK
  and, where named, the Flutter constraint), **Dependencies** in the pubspec's two lists, `dependencies` and `dev_dependencies`, the links
  of the pubspec and the license file under its name; the CHANGELOG has its own tab (Q-PUB-56). A dependency of the default host links to
  its package here; one of another host, of Git, of a folder or of an SDK says where it comes from. **Download** and the `dart pub add` and
  `flutter pub add` lines stand in the head. The SHA-256 stands in the details with a copy action (R-UI-283). A remote's version shows its
  README once its archive is stored (Q-PUB-33). The page says that a package has a build hook (R-PUB-004), which the Dart SDK runs when a project that
  depends on it is built (R-UI-221).
- **Retracting and discontinuing** stand in the menu of the version's head for who may publish to the local repository that holds it, in
  pub's words. One who may publish through a virtual repository alone gets no act and one sentence that names the repository the version is
  changed in, with a link (Q-PUB-53, Q-UI-2425).
- A local or virtual pub repository offers **Upload package** (R-PUB-011) above the line for `pubspec.yaml` and `dart pub publish`.

Acceptance criteria:

- Renders (`new-pub-*`, `setup-pub-*`, `repository-pub-*`, `package-pub-*`, `package-version-pub*`): the three creation flows, a package of
  three versions with a retracted one, a discontinued package, a version with README and twelve dependencies of three kinds, an empty
  repository, a long name, both schemes, wide and narrow, English and German (hard rule 11).

## Tests

### R-PUB-027 · Test suites and their cost
Priority: **P2** · Covers: PKG-PUB-001

Status: **Built** (PUB-11: the set `pub` of [pub_test.go](../../../test/e2e/pub_test.go), the e2e test upstream
[test/pubstub/e2e.go](../../../test/pubstub/e2e.go) as its own process ([cmd/pubstub](../../../test/pubstub/cmd/pubstub/main.go),
[pubstub.yaml](../../../deploy/dev/pubstub.yaml)), the leg `e2e (pub)` and the nightly's `format-pub`; go test 6.3 s, the step 40 s on a
running cluster [V-run]; [test-cost.md](../../developer/test-cost.md#85-what-the-pub-formats-e2e-leg-adds-pub-11-2026-12-20) has the
measurements). The leg's minutes in CI come with its first runs.

Each behaviour once, at the cheapest tier (Q-PUB-32): the grammar, the pubspec and the archive reader in unit tests of the leaves; the
routes, classes, merges, refusals, advisories and bounds in the integration areas `publocal`, `pubremote` and `pubvirtual` with the
requests as `dart pub` sends them (logged on 2026-12-19 [V-run]); the e2e set `pub` only for what the client itself shows.

- **The set `pub`**, one leg `e2e (pub)`, started by the format's own files alone (`e2e-legs.sh`'s word rule with `/` or `_` before the
  word, since `.pub` ends key files of apk and OpenPGP test data; it names only the format's own files below `internal/`, `cmd/`, `test/`
  and `deploy/` [V], Q-PUB-1); the client image `dart:3.14.4` by digest
  `sha256:d8305614715c7638d847ad57904cd96e4f407363b5cd11984010ec66ab8e0f47`, 345,954,416 bytes compressed for amd64 [V-live] and
  974,896,649 unpacked on arm64 [V-run], nothing installed, the dev CA mounted over the system's certificate bundle; the stub
  `test/pubstub` with one package of one version.
- **Case one**: every step runs a snippet of client-setup of the virtual, so the set fails when a snippet does. Two versions of a package
  of one line that depends on the stub's, published to the virtual and so to its deploy target by `dart pub publish --force` with the token
  from `--env-var` ("Message from server: … is published in …"); the same publish to a virtual without a deploy target prints the sentence of
  its `405` and fails. A consumer with `PUB_HOSTED_URL` at the virtual over the local and the remote of the stub resolves both packages with
  `dart pub add`; `pubspec.lock` holds no token and its `sha256` values equal Quader's. The newer version is retracted through the API;
  `dart pub get --enforce-lockfile` with an empty cache still installs it and a new project's `dart pub get` picks the older version.
- **Case two**: a revoked token, the dependency named with `hosted:`: `dart pub get` prints "Invalid token for <repo> deleted." and Quader's
  sentence, exit 69.
- **Case three** (R-STOR-071): the archive of a local repository through a signed link, then its object altered: `dart pub get` with
  `PUB_MAX_HTTP_RETRIES=1` fails with "had wrong content-hash", exit 75 [V-run: the message and the exit; seven attempts without the
  variable].
- **No size**: archives of one line under 1 KB; the bounds are unit cases of declared sizes.

Acceptance criteria:

- The leg passes in CI; [test-cost.md](../../developer/test-cost.md) gains the format's section with the measured seconds of each tier.

## Changes to other pages

Made in this change: the preset's row in R-REPO-062's table ([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row
([signatures.md](../signatures.md)); the ecosystem `Pub` named in R-VULN-003 as specified, not built
([vulnerability-scanning.md](../vulnerability-scanning.md)); the page's rows in [spec/README.md](../README.md). Made by the packages that
build the format (the plan's checklist): R-BAS-095's shape table and the interface version, the error shapes of R-BAS-058 (PUB-1, with
its ADR); R-ARCH-003's tree, R-ARCH-005's route row, R-API-079's row, R-REPO-016's formats, R-STOR-071's row (PUB-4); R-MAL-016's row,
R-SIG-044's row (PUB-5); R-REPO-079's row, R-REPO-065's probe row, R-OPS-049's row, the guide `pub` and the lookup's row of R-CUR-029
([remote-curation.md](../remote-curation.md)) (PUB-6, made); R-REPO-066's preset repository, the hint `pubSearch` in Q-CUR-166's
table, Q-ARCH-1384 of [architecture.md](../architecture.md) (PUB-7, made);
R-VULN-003's ecosystems as built and its acceptance list, the default of `vulnerabilities.matching.public_upstreams` of R-VULN-010,
R-EP-018's formats, R-AUTHZ-034's row ([authorization.md](../authorization.md)), R-API-086's row and the runtimes table of
api-and-ui.md (PUB-8, made); R-API-030's token variable, R-API-085's words and the pasted commands of R-CUR-029 (PUB-10, made).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-PUB-007 | P2 | Publishing with an attestation (`attestationUrl`): the client of the SDK 3.14.4 sends none and reads no `attestationUrl` [V-doc], so nothing would exercise it; the specification's extension is taken up when a client sends it. Quader's receipt attestation of every archive is the platform's (R-SIG-044). |

## Security notes

- **No object is made from a client's YAML.** `pubspec.yaml` is parsed as a node tree within node, depth, alias, scalar and JSON bounds
  and converted to JSON by the scalar rules of Dart's YAML reader (R-PUB-004); a duplicate key or a tag it does not resolve refuses the
  archive.
- **An archive extracts safely** for every client: the paths the client's extraction refuses (duplicates, paths outside, links that
  leave the package) are refused at a publish and at a remote's fill, so a stored archive never stops a resolution midway (R-PUB-004), and
  so is an entry a client would write through one of the archive's links. What a remote stores was read to its end, so nothing stands behind
  the first broken rule unseen (Q-PUB-62).
- **Dependency confusion.** A virtual merges versions by version, but a claim of a local's name keeps every remote's versions of that name
  out (R-PUB-018, R-REPO-023), and the first publish of a name a remote serves is a `manage` holder's decision (R-REPO-048). `publish_to`
  in the guide keeps an internal package from being published to pub.dev; internal names get no public advisories (R-PUB-020).
- **What a remote stores is what its listing names.** Every archive is held to the listing's `archive_sha256`, whatever the policy, and
  to the package and version of its path, a version by pub's equality (R-PUB-016, Q-PUB-60), and served through Quader, never by the
  upstream's own URL (R-PUB-002). An archive whose listing names no SHA-256 is stored as its upstream served it and carries
  `pub.unchecked`; it is fetched only from the address the listing names, on the upstream's origin or an `extraHosts` entry, and the
  connection test names a host outside them before a fill meets it (R-PUB-017). An archive whose pubspec Quader does not read carries
  `pub.unread`, and its row holds only what the listing says of it; without a row it is still the version its path names, so what blocks
  that version blocks the file (Q-PUB-44, Q-PUB-29510, R-PUB-016).
- **A version never changes** once published (R-PUB-010): every `pubspec.lock` `sha256` stays true, and a deleted version cannot come back
  with other bytes for 90 days.
- **Credentials.** `401` is answered only to a missing or refused credential, since the client deletes a token on `401` (R-PUB-005). The
  client sends its token only below the hosted URL and drops it on a redirect to another origin [V-run], so a signed link never sees it.
  `dart pub token add` keeps the token in a file of the user's configuration (H-4322).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-PUB-1 · A format of its own at `/api/pub/`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: files of shared packages named after a format start its e2e leg by the word rule of `e2e-legs.sh`
([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) [V]). With `.` before the word, `pub` matches 23 key files ending in `.pub` or
`.pub.asc` below `internal/formats/apk/` and `internal/openpgp/` [V]; with `/` or `_` before it, none [V].

| Option | For | Against |
|---|---|---|
| (a) ID `pub`, directories `internal/formats/pub` and `internal/formatdata/pub`; a shared package's file for the format carries the word `pub` after `/` or `_` (`wire_pub_remote.go`, `<n>_pub.sql`), and the leg's rule takes no `.` before it (chosen) | The client's and the catalogue's name; the path `/api/pub/` reads as the hosted URL of a pub repository | The leg's rule differs from the other formats' by one character |
| (b) ID `dart` | No clash with `.pub` | Flutter's users do not call their packages Dart's; the protocol and the client are pub |
| (c) ID `pubdev` | A unique word | The name of the public upstream, not of the format |

**Choice:** (a). **Applied in the spec:** R-PUB-001, R-PUB-027.

### Q-PUB-2 · The hosted URL is the repository URL, for reads and publishing

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client takes one hosted URL per repository for its listings, archives, advisories and publishing, and attaches its token to
URLs below it [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `<base>/api/pub/<p>/<r>/` for every route of every class (chosen) | One URL in `PUB_HOSTED_URL`, `hosted:`, `publish_to` and `dart pub token add`; the token reaches every route | — |
| (b) A separate publish URL | — | A second token entry and a second line in every setup |

**Choice:** (a). **Applied in the spec:** R-PUB-002, R-PUB-025.

### Q-PUB-3 · Version 2 of the API, `406` for another

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client sends `Accept: application/vnd.pub.v2+json` with every API request and reports a `406` as an incompatible client
[V-doc]; pub.dev answers `application/json` [V-live].

| Option | For | Against |
|---|---|---|
| (a) Version 2 as `application/vnd.pub.v2+json`; an `Accept` that names another version alone `406`; none, `*/*` and `application/json` version 2 (chosen) | What the specification asks; a future client is told and not misread; `curl` and a browser still read | A check per request |
| (b) Version 2 whatever `Accept` says | Simpler | A client of another version would misread the answer |

**Choice:** (a). **Applied in the spec:** R-PUB-005, R-PUB-007.

### Q-PUB-4 · The archive's address is the format's own, below the hosted URL, in every class

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: `archive_url` may name any address [V-doc]; the client sends its token only below the hosted URL and follows redirects without
it to another origin [V-run]; pub.dev keeps its archives at `api/archives/<name>-<version>.tar.gz` and redirects the specification's
deprecated path there [V-live].

| Option | For | Against |
|---|---|---|
| (a) `packages/<name>/versions/<version>.tar.gz` below `<repo>`, its storage path too, for every class; a signed link may serve it (chosen) | The token reaches it; one path for the client, `/files/` and a deploy; the deprecated path is the current one, so nothing redirects | A longer path than pub.dev's |
| (b) pub.dev's `api/archives/<name>-<version>.tar.gz` | pub.dev's form | A second path for the deprecated download |
| (c) A remote's listing keeps the upstream's `archive_url` | No rewrite | The client fetches from the upstream: nothing is stored or checked, and the owner's rule of 2026-12-15 sends no client outside Quader for an artifact's bytes |

**Choice:** (a). **Applied in the spec:** R-PUB-002, R-PUB-008, R-PUB-015.

### Q-PUB-5 · pub's name rules; one spelling per name ignoring case in a local

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client refuses names outside `^[a-zA-Z_][a-zA-Z0-9_]*$` and Dart's reserved words and warns about upper case; it matches
names exactly [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The client's rules, 64 characters at most, upper case accepted, a local refuses a second spelling that differs only in case (chosen) | What the client publishes is taken; `Acme_core` and `acme_core` cannot both live in one repository and confuse a reader | A bound pub does not have |
| (b) Lower case only | pub.dev's practice | Refuses what the client publishes with a warning only |

**Choice:** (a). **Applied in the spec:** R-PUB-003.

### Q-PUB-6 · Versions and constraints in a leaf after pub_semver 2.2.1

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: pub orders build metadata, unlike SemVer 2.0, and excludes pre-releases at an exclusive release bound [V-doc]; Quader's npm and
Cargo version leaves follow their own ecosystems' rules.

| Option | For | Against |
|---|---|---|
| (a) `internal/formats/pub/pubver`, tested against pub_semver's own test tables (chosen) | The order the client resolves in; `latest`, the advisory ranges and the exposure agree with the client | A fourth semver variant in the tree |
| (b) A shared SemVer 2.0 package | One implementation | `1.0.0+1` and `1.0.0` would be equal; pre-releases at a bound would differ from the client |

**Choice:** (a). **Applied in the spec:** R-PUB-003. *Corrected on 2026-12-24: the release is 2.2.1, which the SDK 3.14.4 builds with (its
`DEPS` pins dart-lang/tools), not the 2.2.0 of the lock file of pub's own repository, which the SDK does not read; what changes is which
identifiers are numbers (Q-PUB-61).*

### Q-PUB-7 · The pubspec is read as a YAML node tree and kept as the JSON pub writes

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the listing carries each version's pubspec as JSON converted from YAML, which the client resolves with [V-doc]; RubyGems' reader
walks a node tree within bounds ([yaml.go](../../../internal/formats/rubygems/gemfile/yaml.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) The node API of `go.yaml.in/yaml/v3` within node, depth, alias and scalar bounds, scalars resolved as Dart's YAML reader resolves them, kept as JSON (chosen) | The listing holds what the client reads in the archive; no object from a client's tags; the bounds of the precedent | A resolver of its own for plain scalars |
| (b) Decode into Go maps | Short | Go's YAML 1.1 rules read `yes` and `on` as booleans, which Dart's YAML reader keeps as strings |
| (c) Keep the YAML text and convert per request | No stored JSON | A parse per listing request |

**Choice:** (a). **Applied in the spec:** R-PUB-004.

### Q-PUB-8 · The upload does the work; the finalize confirms it

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the specification lets the server consider a publish incomplete until the finalize and refuse it there with JSON [V-doc]; the
client prints a JSON error of the finalize and only an XML error of the upload [V-run]; it retries the upload on `5xx` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The upload spools, checks and commits in one request, refusals in the XML the client prints; the finalize names the version and confirms it; 100 MiB at most (chosen) | One request does what every other format's publish does, with the platform's ingestion as it is; no state between requests; the client prints every refusal | A client stopped before the finalize leaves the version published (R-PUB-009) |
| (b) The upload stages the archive in an upload session (R-STOR-011), the finalize checks and commits | The specification's intent; refusals as "Message from server" | A session bound to a package the request has not read yet; state across replicas; a retried finalize after a commit needs the outcome kept |
| (c) The upload stages a pending version that the finalize makes visible | Nothing visible before the finalize | A state of a version no other format has, a sweep of pending versions, a pending archive in `/files/` |

**Choice:** (a). **Applied in the spec:** R-PUB-004, R-PUB-009.

### Q-PUB-9 · A version once; the same bytes again succeed; a tombstone keeps the SHA-256

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: `pubspec.lock` records each archive's SHA-256 and `--enforce-lockfile` refuses a change [V-doc]; the client retries an upload
whose answer it did not get [V-doc]; RubyGems keeps a tombstone of 90 days (Q-GEMS-8).

| Option | For | Against |
|---|---|---|
| (a) The same archive again succeeds, other bytes `409`; after a delete the same bytes may return, other bytes not for 90 days (chosen) | A retry succeeds; every lockfile stays true | A corrected archive needs a new version |
| (b) Overwrite | Fixes in place | Breaks every lockfile that names the version |

**Choice:** (a). **Applied in the spec:** R-PUB-010, R-PUB-013.

### Q-PUB-10 · `401` only without a valid credential; every `401` and `403` carries pub's challenge with the sentence

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client deletes the token on `401`, keeps it on `403`, and prints of either only the `message` of a `Bearer realm="pub"`
challenge [V-doc, V-run].

| Option | For | Against |
|---|---|---|
| (a) `401` for a missing or refused credential, `403` for a missing permission, both with `WWW-Authenticate: Bearer realm="pub", message="<sentence>"` and the JSON body (chosen) | A working token is never deleted; the reason reaches the person | A challenge on a `403`, which the client reads and HTTP does not require |
| (b) The platform's problem details and `Basic` challenge | No format code | The client prints its own lines only; a `Basic` challenge says nothing to it |

**Choice:** (a). **Applied in the spec:** R-PUB-005.

### Q-PUB-11 · A Bastion error shape of its own, `pub`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the Bastion renders its own answers in one of five shapes ([shape.go](../../../internal/bastion/engine/shape.go),
[bastion.go](../../../internal/formats/catalog/bastion.go) [V]); a write is `403 read_only` (R-BAS-029). With the shape `npm` the client
reads `{"error": "<text>"}` at `versions/new` as an invalid answer and prints nothing of a `403`'s reason [V-doc].

| Option | For | Against |
|---|---|---|
| (a) A sixth shape `pub`: the JSON body and, on `401` and `403`, the `Bearer realm="pub"` challenge with the detail; the interface version rises (chosen; PUB-1, ADR-792) | The client prints the Bastion's reason, a read-only Bastion included | A change of the Bastion's interface for one format |
| (b) The shape `npm` | No platform change | "Invalid server response" at `versions/new`; a `403` without its reason |

**Choice:** (a). **Applied in the spec:** R-PUB-023.

### Q-PUB-12 · Retraction through the `Yanker`, without a window

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: `retracted` is a flag of a listed version that new resolutions avoid and lockfiles keep [V-doc]; pub.dev allows it for seven days
after a publish as its policy; the platform's `Yanker` holds a yank with a reason ([yank.go](../../../internal/formats/yank.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) The `Yanker`; the version stays listed with `retracted: true`; no window; undo allowed (chosen) | The platform's operation and screens; lockfiles keep working | — |
| (b) pub.dev's seven days | pub.dev's rule | A policy of one public registry, not of the protocol |

**Choice:** (a). **Applied in the spec:** R-PUB-012.

### Q-PUB-13 · Discontinuation through the `Deprecator` of the package

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: `isDiscontinued` and `replacedBy` mark a package [V-doc]; the platform's `Deprecator` with the subject `package` holds an
alternate package (R-API-085, [deprecation.go](../../../internal/formats/deprecation.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) The `Deprecator`, the alternate as `replacedBy` (chosen) | The platform's operation, mark and screens | — |
| (b) A field of the format's own | — | A second way to deprecate |

**Choice:** (a). **Applied in the spec:** R-PUB-012.

### Q-PUB-14 · A local's listing is rendered per request from rows

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: PKG-PUB-013 and PKG-PUB-016 describe a stored index and an operation that recalculates it.

| Option | For | Against |
|---|---|---|
| (a) Rendered per request from rows, with an `ETag` and `304` (chosen) | Read-your-writes; nothing to recalculate; a listing is one package's rows | A render per request, a few hundred rows at most |
| (b) A stored index document per package | A read without a render | A second truth to keep in step, and the recalculation the catalogue describes |

**Choice:** (a). **Applied in the spec:** R-PUB-007.

### Q-PUB-15 · Deploy by path and the screen's upload run the publish's checks

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: PKG-PUB-013 says an archive outside the layout is "stored but never indexed"; an archive's pubspec names its identity.

| Option | For | Against |
|---|---|---|
| (a) `RawDeployer` and `ScreenPublisher` with R-PUB-009's checks; the path must be `packages/<name>/versions/<version>.tar.gz` of the pubspec (chosen) | One truth: what is stored is listed; no invisible archive | A deploy elsewhere is refused |
| (b) Store anything, list only the layout | The catalogue's wording | Files that no client sees and nobody cleans |

**Choice:** (a). **Applied in the spec:** R-PUB-011.

### Q-PUB-16 · The deprecated per-version document is served

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the specification asks servers to keep `api/packages/<name>/versions/<version>` and the archive's old path for older clients;
pub.dev answers both [V-live]; the archive's old path is Quader's own path (Q-PUB-4).

| Option | For | Against |
|---|---|---|
| (a) Served from the listing in every class (chosen) | What the specification asks; a few lines | — |
| (b) `404` | — | An older client fails |

**Choice:** (a). **Applied in the spec:** R-PUB-008.

### Q-PUB-17 · A remote keeps each listing as a document and fetches archives by the listing's `archive_url`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: pub.dev's archive URL differs from the specification's path [V-live]; the engine records the URLs a document names
(`DocumentNamedArtifacts`, [remote.go](../../../internal/formats/remote.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) `DocumentNamedArtifacts`: the listing names each archive's upstream address; the host must be the upstream's or an extra host (chosen) | Any upstream's layout; the archive is the one the listing names | An upstream with archives on another host needs its host added (H-4326) |
| (b) Derive the upstream path from the specification's deprecated path | No URL map | pub.dev answers it with a redirect, another upstream perhaps not at all |

**Choice:** (a). **Applied in the spec:** R-PUB-014.

### Q-PUB-18 · Listings fresh for 120 s, absences for 600 s

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: pub.dev answers listings with `max-age=120` and an `ETag` [V-live]; RubyGems took the upstream's 60 s (Q-GEMS-19).

| Option | For | Against |
|---|---|---|
| (a) 120 and 600 (chosen) | The upstream's own period; a refresh is a `304` | — |
| (b) 600 for both | Fewer requests | A new version an upstream published shows up to ten minutes late |

**Choice:** (a). **Applied in the spec:** R-PUB-015.

### Q-PUB-19 · Every archive is checked against `archive_sha256`, whatever the policy

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client refuses an archive whose SHA-256 differs from the listing's [V-run]; `ChecksumAlwaysVerified` exists for npm, Cargo
and RubyGems.

| Option | For | Against |
|---|---|---|
| (a) The listing's SHA-256 announced in `BeforeArtifact`; `ChecksumAlwaysVerified` (chosen) | A stored archive is the one every client accepts; nothing stored that a client refuses | — |
| (b) Only under the remote's integrity policy | The platform's default | Quader would store bytes every client refuses |

**Choice:** (a). **Applied in the spec:** R-PUB-016.

### Q-PUB-20 · A remote's served listing: the upstream's versions with Quader's addresses, held versions, its own `advisoriesUpdated`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the stored listing names the upstream's archive URLs and advisory time; a held version must stay resolvable (Q-REPO-494).

| Option | For | Against |
|---|---|---|
| (a) The known members kept, `archive_url` and `latest` rewritten, held versions appended, the upstream's `advisoriesUpdated` replaced by Quader's, the rest left out (chosen) | The client fetches through Quader and asks Quader for advisories; a stored version stays listed | Members pub.dev adds later are not passed on until the format names them |
| (b) The stored listing as stored | No rewrite | The client fetches archives from the upstream and asks it for advisories |

**Choice:** (a). **Applied in the spec:** R-PUB-015.

### Q-PUB-21 · One preset, pub.dev; no terms

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-7.

Context: pub.dev's policy restricts no mirror or proxy, keeps a discontinued package available and does not let a package be unpublished
[V-live]; its footer links Google's Terms of Service and, as "API Terms", the Google APIs Terms of Service, whose section 5e forbids
keeping cached copies of content returned from the APIs longer than the cache header permits "unless expressly permitted by the content
owner or by applicable law" [V-live]. The content is the packages, published under the licenses their authors chose, with the license file the
client requires of every publish [V-doc]; Flutter's documentation lists community mirrors of pub.dev and invites new ones [V-live]. The presets with terms
are those whose providers restrict mirroring (Anaconda, Chocolatey; R-REPO-062).

| Option | For | Against |
|---|---|---|
| (a) `pub-dev`, "pub.dev", `https://pub.dev/`, no `extraHosts`, no terms (chosen) | The packages' licenses permit the copies; the project's own documentation invites mirrors; no extra step on the plain path | A reading of the API terms that holds the listings to `max-age` would see a conflict (the plan's nearest question) |
| (b) The preset with terms that quote section 5e | Cautious | A dialog for a registry whose project invites mirrors, against the owner's plain path |
| (c) Community mirrors as presets too | Choice for users in China | Mirrors of the same content; any URL can be entered |

**Choice:** (a). **Applied in the spec:** R-PUB-017.

### Q-PUB-22 · The format's probe is the listing of `meta`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-7.

Context: a pub repository has no root document; the upstream test fails on a `404` (R-REPO-024); `api/packages/versions/new` needs a
token [V-live]. `meta` is a dependency of Flutter's SDK and of most packages; pub.dev answers its listing with 119 versions [V-live].

| Option | For | Against |
|---|---|---|
| (a) `api/packages/meta`, read as a listing, its archive's host checked (chosen) | Every mirror and proxy of pub.dev holds it; the test shows a real listing and the archive host a remote needs | An upstream of one's own packages only fails the stage (R-PUB-017) |
| (b) `api/packages/versions/new` | Every server answers it | `401` without a token, which fails the test of an anonymous upstream |
| (c) A package the administrator names in the test | Fits any upstream | A field in the test that no other format with package names has; a change of R-REPO-024 for one format |

**Choice:** (a). **Applied in the spec:** R-PUB-001, R-PUB-017.

### Q-PUB-23 · The catalogue searches through `api/search` where the upstream answers it

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-7.

Context: the repository specification has no search; pub.dev answers `api/search?q=` with ten names and `next` [V-live]; the client has no
search command [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `Search` through `api/search`, the first page; an upstream that answers `404` has none (chosen) | pub.dev's packages are found by a person curating a remote | pub.dev's API, not the specification's |
| (b) No search | — | A remote of pub.dev could only be looked up by exact name |

**Choice:** (a). **Applied in the spec:** R-PUB-017.

### Q-PUB-24 · A mirror takes literal names only

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-7.

Context: the specification lists no names; pub.dev's `api/package-names` is its own and was not read; a mirror's method `names` takes include
patterns without a wildcard ([discover.go](../../../internal/mirror/discover/discover.go) `MethodNames` [V]).

| Option | For | Against |
|---|---|---|
| (a) `MirrorLister` with `names` alone (chosen) | Works against every upstream | A pattern with a wildcard mirrors nothing beyond the names the repository holds |
| (b) pub.dev's `api/package-names` as a listing method | Wildcards | An unread API of one registry |

**Choice:** (a). **Applied in the spec:** R-PUB-017.

### Q-PUB-25 · A virtual merges by version; the first member wins a version

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a listing's versions are independent entries, each with its archive and SHA-256 [V-doc]; Composer merges by version
([formats/composer.md](composer.md) Q-COMPOSER-24), RubyGems takes a name whole because its index carries one MD5 per name (Q-GEMS-23).

| Option | For | Against |
|---|---|---|
| (a) The union by version after claims and pins, the first member in resolution order wins a version and serves its archive (chosen) | Every format's rule (R-REPO-019); a local's builds and the public versions in one list | A name nobody claims takes versions from every member (dependency confusion, closed by a claim) |
| (b) The first member that holds the name serves it whole | One member's view per name | A remote's newer versions hidden behind a local's one version |

**Choice:** (a). **Applied in the spec:** R-PUB-018.

### Q-PUB-26 · Advisories are answered from Quader's data in every class; no forward, no setting

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-8.

Context: the client asks a package's advisories only when the listing names `advisoriesUpdated`, reports them and blocks nothing
[V-doc]; OSV's `Pub` holds the GitHub advisories pub.dev serves [V-live]; Composer answers from Quader's data with no forward mode
(Q-COMPOSER-25).

| Option | For | Against |
|---|---|---|
| (a) Quader's data while the installation answers from it, every class, internal names withheld; no repository setting (chosen) | One source for the screens and the client; no name of the organization leaves Quader; nothing for a plain user to set | An advisory only pub.dev holds is missed |
| (b) A remote forwards pub.dev's advisories | pub.dev's own | Internal names cannot be withheld from a forward; two sources disagree |
| (c) A setting per repository | Choice | A switch for a report that blocks nothing |

**Choice:** (a). **Applied in the spec:** R-PUB-015, R-PUB-020.

### Q-PUB-27 · `affected[].versions` joins the record's list with the served versions its ranges affect

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-8.

Context: the client reads `versions` and ignores ranges [V-doc]; every `Pub` record of today lists its versions [V-live], but a record of
ranges alone would affect nothing in the client.

| Option | For | Against |
|---|---|---|
| (a) The record's versions joined with the served versions the ranges affect in pub's order (chosen) | A record of ranges alone still reaches the client; a local version under an advisory is named | A match per served version |
| (b) The record's versions as stored | No computation | A record without a list is silent |

**Choice:** (a). **Applied in the spec:** R-PUB-020.

### Q-PUB-28 · The format declares no runtime

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-8.

Context: R-VULN-056 shows the end of life of a runtime a package ships; `environment.sdk` constrains the SDK a consumer builds with.

| Option | For | Against |
|---|---|---|
| (a) None (chosen) | A constraint is not a shipped runtime, as RubyGems decided (Q-GEMS-28) | — |
| (b) The Dart SDK of `environment.sdk` | — | A range, not a version; the end of life would be of the consumer's SDK |

**Choice:** (a). **Applied in the spec:** R-PUB-021.

### Q-PUB-29 · Exposure by name, version and pub's constraint grammar

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-8.

Context: R-EP-012 lets a format name ranges in its own grammar.

| Option | For | Against |
|---|---|---|
| (a) Names, versions and constraints of R-PUB-003 (chosen) | The grammar a pub user writes in `pubspec.yaml` | — |
| (b) SemVer 2.0 ranges | Shared | Differs from pub at build metadata and pre-release bounds |

**Choice:** (a). **Applied in the spec:** R-PUB-022.

### Q-PUB-30 · The setup: the default host first, a single dependency second; the token by `dart pub token add`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: `PUB_HOSTED_URL` sends every package without `hosted:` to one repository; a `hosted:` dependency names another for one package;
a token is stored by `dart pub token add` or named by `--env-var` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `PUB_HOSTED_URL` at the repository (a virtual over pub.dev serves everything), `dart pub token add`; the `hosted:` form second; `--env-var` for CI; `publish_to` for publishing (chosen) | One line covers a whole project and Flutter's own packages; a lockfile names one host | A shell variable each person sets |
| (b) `hosted:` per dependency first | Explicit in the pubspec | Every dependency of an internal package needs it, its transitive ones too |

**Choice:** (a). **Applied in the spec:** R-PUB-025.

### Q-PUB-31 · No signature; the receipt attestation as every format

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: neither pub.dev nor the client knows a signature of a package [V-doc, V-live]; the specification's attestation extension is not
sent by the client of the SDK 3.14.4 [V-doc].

| Option | For | Against |
|---|---|---|
| (a) R-SIG-002's row "none"; the attestation extension deferred (chosen) | Nothing invented for a client that checks nothing | — |
| (b) Accept attestations at `attestationUrl` | The specification's extension | No client sends them |

**Choice:** (a). **Applied in the spec:** R-PUB-023, the Deferred table.

### Q-PUB-32 · One e2e set of three cases in the official Dart image; no Flutter image

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: `flutter pub` runs the SDK's `dart pub` with the same requests [V-doc]; the official `dart:3.14.4` is 346 MB compressed for amd64
[V-live], about Cargo's client image (338 MB, test-cost.md §54); a Flutter image carries the whole Flutter SDK.

| Option | For | Against |
|---|---|---|
| (a) The set `pub`: publish and resolve through a virtual with retraction; a revoked token; a link's altered bytes; `dart:3.14.4` by digest, nothing installed (chosen) | What only the client shows: its token handling, its XML and JSON printing, its lock and its content-hash check | A client image as large as Cargo's |
| (b) A Flutter image as well | `flutter pub` run | The same requests again for a multi-GB image |

**Choice:** (a). **Applied in the spec:** R-PUB-024, R-PUB-027.

### Q-PUB-33 · A remote's README is read when its archive is stored

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the listing carries the pubspec, not the README; the archive passes through the fill (`FillInspector`).

| Option | For | Against |
|---|---|---|
| (a) The README, CHANGELOG and LICENSE read from a remote's archive at its fill (chosen) | The version's page reads as a local's | A version never fetched shows the pubspec only |
| (b) The pubspec alone for a remote | Nothing read at the fill | A remote's page without README |

**Choice:** (a). **Applied in the spec:** R-PUB-026.

### Q-PUB-34 · README, CHANGELOG and the license file are cut at 512 KiB, not refused

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the three files are shown on the version's page; the client publishes them whatever their size, and a long CHANGELOG is common.

| Option | For | Against |
|---|---|---|
| (a) Each kept up to 512 KiB and marked as cut beyond (chosen) | Every archive the client makes is taken; the page's memory stays bounded | The page shows the start of a long file |
| (b) An archive with a longer file refused | The page shows every file whole | A package the client publishes to pub.dev is refused here |
| (c) A longer file not kept | Nothing cut | The page shows no CHANGELOG for a long-lived package |

**Choice:** (a). **Applied in the spec:** R-PUB-004.

### Q-PUB-35 · A node's tag is read from the source; a tag the YAML module ends elsewhere is refused

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: `go.yaml.in/yaml/v3` drops the non-specific tag `!`, under which `! 3` is the string `"3"`, its scanner ends some tags at other
characters than Dart's YAML reader does, and it refuses `%YAML 1.2` [V-run in `dart:3.14.4`].

| Option | For | Against |
|---|---|---|
| (a) The tag read at the node's line and column by the rules of Dart's scanner; a tag the module ends elsewhere, a `%TAG` handle and an escaped tag refused; the JSON bounded at 1 MiB, as aliases repeat what they stand for (chosen) | A tag read is read as the client reads it; every difference a refusal | A few valid documents are refused; a second reading of the source |
| (b) The YAML module's tags | No reading of the source | `! 3` and `!foo 3` become the number `3`: another JSON than the client's |
| (c) A YAML parser after Dart's | No difference | A parser of a hostile client's input to keep in step with another library |

**Choice:** (a). **Applied in the spec:** R-PUB-004.

### Q-PUB-36 · A path the client on Windows reads as another is refused, and so is every hard link

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the client's extraction splits a name at `/` and joins it with the platform's separator; on Windows a `\` in a name is a
separator and a `:` a drive or a stream [V-doc]. It skips a link that leaves the package and turns a hard link into a symbolic one;
`untrusted` refuses every device, and a hard link unless a format asks for it.

| Option | For | Against |
|---|---|---|
| (a) A name with `\` or `:` refused; a symbolic link inside the package kept; a hard link and a device refused, as `untrusted` does (chosen) | A stored archive extracts the same on every client's platform and stops no resolution midway | An archive made by hand with such a name is refused although Linux clients would read it |
| (b) The client's rules on Linux alone | Nothing refused that a Linux client reads | An archive that stops a Windows client's resolution is stored and served |

**Choice:** (a). **Applied in the spec:** R-PUB-004.

### Q-PUB-37 · Quader's bounds on a version and a constraint

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: pub_semver bounds neither a version nor a constraint; a version is a path segment, a stored key and part of every listing, a
constraint is read from every pubspec's dependencies and from an exposure rule.

| Option | For | Against |
|---|---|---|
| (a) A version of at most 128 bytes, a constraint of at most 1,024, as Cargo's (chosen) | Each read costs a bounded parse; far above what `dart pub` and pub.dev write | Bounds pub does not have |
| (b) No bound but the pubspec's 256 KiB | As pub | A version of kilobytes in a path, a key and every listing |

**Choice:** (a). **Applied in the spec:** R-PUB-003.

### Q-PUB-38 · A name or a version the pubspec names is refused as in a path; an archive that does not read is 422

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: the leaves refuse a name, a version and a constraint with `400` and their codes (R-PUB-003), the archive's reader with `422`
`pub_invalid_archive` (R-PUB-004); R-PUB-005 and R-PUB-009 named no status for a bad name in an upload. The client prints the message of
either status and no more [V-run].

| Option | For | Against |
|---|---|---|
| (a) The leaves' `400` and code wherever a name, a version or a constraint is met, the pubspec of an upload included; `422` only for an archive the reader cannot read (chosen) | One code page per rule, whatever carried the text; the status says whether the archive was read at all | A `400` for a request whose syntax was fine and whose content named the fault |
| (b) Every fault found inside an archive `422`, the name's included | The status says "the content" | `pub_invalid_name` with two statuses, or a second code for one rule |

**Choice:** (a). **Applied in the spec:** R-PUB-005.

### Q-PUB-39 · The listing is one route of the kind `Metadata` for every class

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: R-PUB-002 named the listing `Computed` on a local and a virtual repository and `Metadata` on a remote. A route has one kind;
`Metadata` is what the engine serves through a remote's adapter, and Cargo's index file, rendered from rows on a local repository, is one
`Metadata` route for every class ([formats/cargo.md](cargo.md) R-CARGO-002).

| Option | For | Against |
|---|---|---|
| (a) One route `pub.listing.get` of the kind `Metadata`; a local's handler renders the rows (chosen) | One route name in the limits, the Bastion and the logs; the remote's adapter needs no handler of its own (PUB-6) | A local's listing counts as metadata in the limits of R-LIM-036 |
| (b) Two routes of one path, `Computed` and `Metadata`, told apart by the class | The kinds of R-PUB-002's table | Two names for what the client asks with one request; a match by class the dispatcher does not make |

**Choice:** (a). **Applied in the spec:** R-PUB-002.

### Q-PUB-40 · The listing's `ETag` is the SHA-256 of the bytes served

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: R-PUB-007 named an `ETag` of the package's revision and the advisory state. The bytes a caller is served also depend on what
the caller may read and on the endpoint's address in `archive_url`.

| Option | For | Against |
|---|---|---|
| (a) The SHA-256 of the rendered bytes (chosen) | Two callers with two views never share a tag; any change of the bytes changes it, whatever caused it | The listing is rendered before a `304` |
| (b) The revision and the advisory state | A `304` without the render | A caller who may read fewer versions, or reads through another endpoint, is told `304` for bytes it was not served |

**Choice:** (a). **Applied in the spec:** R-PUB-007, R-PUB-008.

### Q-PUB-41 · A remote's archive Quader does not read is stored as it came, without a version's row

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-6.

Context: a remote reads every archive it fills as a publish reads it (R-PUB-004), within bounds and rules made for uploads Quader has not
seen before. An archive the upstream serves, every client installs and the listing's `archive_sha256` held may still break one of them: a
pubspec past a bound, an entry the reader refuses. RubyGems stores such a `.gem` as it came (formats/rubygems.md Q-GEMS-42).

| Option | For | Against |
|---|---|---|
| (a) Stored as it came, without a version's row; a pubspec that names another package or version than the path stays `502` (chosen) | A version the upstream serves and every client installs is installable through Quader; the checksum held it | No row: the version is not held when the upstream drops it, and an unchecked one carries no mark |
| (b) `502`, nothing stored | Everything a remote stores has a row | A version of a public package fails through Quader for a rule of Quader's publish |

**Choice:** (a). **Applied in the spec:** R-PUB-016. Narrowed by Q-PUB-44 (PUB-7): such an archive gets its listing's row; and by
Q-PUB-62: only one read to its end whose pubspec alone Quader does not take. What another version is, Q-PUB-60 says.

### Q-PUB-42 · A remote's catalogue looks a package up by its name now and names the guide `pub`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-6.

Context: `Register` takes the class `remote` only with a catalogue, the lookup by exact name at least, and kit check 22 holds a catalogue
without a search to a guide of the closed list `discover.NameGuides` ([catalogue.go](../../../internal/mirror/discover/catalogue.go) [V]).
The search through `api/search` is PUB-7's, with the connection test and the mirror (Q-PUB-23); Cargo and Composer took the same step
(formats/cargo.md Q-CARGO-48, formats/composer.md Q-COMPOSER-37).

| Option | For | Against |
|---|---|---|
| (a) The lookup by exact name and `VersionProbe` over the listing now, search `none` with a new guide `pub`; the search with PUB-7 (chosen) | A remote can be curated from its first package; the guide says where pub.dev shows a package's name | A value added to the frozen contract ([ADR-793](../../decisions.md#adr-793--the-name-guides-gain-pub)) and the screen's words for it |
| (b) The search now | The whole catalogue at once | The search's hint and an upstream without `api/search` belong with the connection test of PUB-7 |

**Choice:** (a). **Applied in the spec:** R-PUB-017; [remote-curation.md](../remote-curation.md) R-CUR-029.

### Q-PUB-43 · A listing's fill mirrors the upstream's retraction and discontinuation into the remote's rows

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: PUB-6.

Context: a held version is served from the remote's row (R-PUB-015, Q-REPO-494), with the retraction the row holds. An upstream retracts
a version after the remote stored it, and may drop it later; a retracted version is one new resolutions avoid and lockfiles keep
[V-doc].

| Option | For | Against |
|---|---|---|
| (a) Each fill of a listing, and each archive's fill from the stored listing, writes the retraction of every version the listing names and the package's discontinuation into the rows the remote holds (chosen) | A held version keeps what its upstream last said: a retracted one stays avoided; the rows say what the served listing says | A write in the fill's transaction when the listing changed a version's or the package's state |
| (b) The rows keep what the archive's fill saw | No write on a refresh | A version retracted after the fill and then dropped is served as not retracted, and new resolutions pick it |

**Choice:** (a). **Applied in the spec:** R-PUB-015.

### Q-PUB-44 · An archive Quader does not read gets the minimal row of its listing, marked `pub.unread`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.
Built: PUB-7, `InspectFill` and `commitFill` of [fill.go](../../../internal/formats/pub/fill.go).

Context: Q-PUB-41 stored such an archive without a row, so the remote did not hold its version when the upstream dropped it. A
version's row needs a pubspec of 2 B to 1 MiB ([00319_pub.sql](../../../internal/meta/postgres/migrations/00319_pub.sql) [V]); the
stored listing carries each version's pubspec, within the same bound (`maxPubspecBytes` of
[rewrite.go](../../../internal/formats/pub/rewrite.go) [V]), and it is the pubspec dart pub reads in a resolution.

| Option | For | Against |
|---|---|---|
| (a) The row of the stored listing's entry, the item property `pub.unread` with the reader's code; no migration (chosen) | The version is held when dropped and listed on the screens; the mark stands where `pub.unchecked` stands; no schema change | The row's pubspec is the listing's, not checked against the archive's; no README, CHANGELOG, license or SDK constraint (R-PUB-016) |
| (b) A column `unread` of `pub_versions` | The row says it itself | A migration for a mark the item's properties already carry |
| (c) Q-PUB-41 as it stands, no row | Nothing new | The version is lost to the remote when the upstream drops it |

**Choice:** (a). **Applied in the spec:** R-PUB-016. Narrowed by Q-PUB-62: only an archive read to its end whose pubspec alone Quader does
not take is stored so; the mark never holds the code of a bound. Narrowed by
[Q-PUB-29510](#q-pub-29510--an-unread-archive-no-listing-names-is-the-version-of-its-path): an archive the listing does not name gets the
version and the mark. Since 2026-12-25 the mark also keeps the archive out of a local
repository (R-PUB-013, [Q-STOR-2210](../storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it)).

### Q-PUB-45 · The stage Format reads the listing of `meta` as far as the probe's 64 KiB reach

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.
Built: PUB-7, `readProbeListing` of [probe_hint.go](../../../internal/formats/pub/probe_hint.go).

Context: the connection test hands a format at most 64 KiB of the probe's answer and whether it held more
([probe.go](../../../internal/proxy/upstream/probe.go) [V]). pub.dev's listing of `meta` is 76,034 bytes with 119 versions, and it begins
with `name` and `latest` [V-live 2026-12-20].

| Option | For | Against |
|---|---|---|
| (a) Read the cut listing from its start: `name`, `latest` and each version read whole; `versions` named only for a whole answer (chosen) | No change of the probe every format shares; the name, the newest version and its archive's host stand at the start | The count is missing for pub.dev; an archive named beyond 64 KiB is not checked (R-PUB-017) |
| (b) A larger bound of the probe for pub | The whole listing | A change of the shared probe and the contract for one format; the listing grows with each release of `meta` |
| (c) Another package with a short listing | Read whole | No other package is held by every mirror and proxy of pub.dev as `meta` is (Q-PUB-22) |

**Choice:** (a). **Applied in the spec:** R-PUB-017.

### Q-PUB-46 · A mirror pass plans every version of a name, within the engine's bounds

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.
Built: PUB-7, `MirrorPlan` of [mirror.go](../../../internal/formats/pub/mirror.go).

Context: the specification said that a pass fills each name's newest archive. The engine bounds a pass by the mirror's versions per
package and its prereleases (R-REPO-051, R-REPO-052); RubyGems and Composer plan every version for it to bound
([rubygems mirror.go](../../../internal/formats/rubygems/mirror.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) Every version the listing names, newest first, each with its prerelease flag; a retracted one too (chosen) | The mirror's settings decide, as for every format; a lockfile's older or retracted version is served when the upstream is away | A name with many versions stores each unless the setting bounds it |
| (b) The newest version only | The least storage | The mirror's settings decide nothing; a project pinned to an older version is not served offline |

**Choice:** (a). **Applied in the spec:** R-PUB-017.

### Q-PUB-47 · A full storage quota is a `403` with its sentence in the challenge

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.
Built: PUB-8.

Context: the platform refuses an upload over a storage quota with `507` and the sentence that names the limit (R-STOR-029, Q-STOR-7),
before the body is read. The client retries every `5xx` up to seven times, an upload's `POST` included, and a `4xx` not; a `403` it
answers with its own lines and the sentence of the challenge [V-doc, V-run] (the client facts above).

| Option | For | Against |
|---|---|---|
| (a) `403` with the sentence in the challenge and the body, as the malware gate's refusal (chosen) | The person reads which quota is full; one request, no retries | The client prints its credential advice first (R-PUB-005); a status other than every other format's |
| (b) The platform's `507` | One status for every format | Seven uploads of the same archive in about 30 s before the client gives up |
| (c) `413` | Not retried | Says the archive is too large, which is not the cause |

**Choice:** (a). **Applied in the spec:** R-PUB-021; the table of `TestR_STOR_029_EveryFormatAnswersAQuotaRefusalInItsOwnShape`.

### Q-PUB-48 · The README of a version is wiki content

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.
Built: PUB-8.

Context: the format keeps a version's README, CHANGELOG and license file beside its row (Q-PUB-34); no route of the client's API serves
them, the listing carries the pubspec alone. R-AUTHZ-034 makes the documentation Quader shows apart from the files wiki content; Composer
decided the same for the README it reads from an archive (R-COMPOSER-025).

| Option | For | Against |
|---|---|---|
| (a) The README is wiki content; the description, the topics, the CHANGELOG and the license are facts of the version (chosen) | As Composer, Go and Helm: the README operation and `hasReadme` follow the repository's wiki level; a repository can show its packages without their documentation | The `README.md` inside the archive is still read with the artifact (H-880) |
| (b) No wiki content | No wiki level to offer | The one format among those that read a README from an archive whose README ignores the wiki level |
| (c) The CHANGELOG and the license too | All the archive's texts alike | The license is what a consumer must read to use the package, and the CHANGELOG is the release notes, which R-AUTHZ-034 keeps out of the wiki |

**Choice:** (a). **Applied in the spec:** R-PUB-001, R-PUB-021; R-AUTHZ-034's row ([authorization.md](../authorization.md)).

### Q-PUB-50 · An archive's files are bounded by pub.dev's 256 MiB

Status: **Decided by the development agent** on 2026-12-19 in building package PUB-4-FIX — selected from the options below; it stands
until the owner objects. Built: `MaxUnpackedBytes` of [archive.go](../../../internal/formats/pub/archive/archive.go); test
`TestR_PUB_004_TheFilesAreBounded`.

Context: R-PUB-004 bounded the archive at 100 MiB as sent and left what it inflates to at R-ARCH-028's 2 GiB. pub.dev refuses an
archive whose gzip stream inflates to more than 256 MiB, every inflated byte counted, the bytes after the tar's end included
(`maxUncompressedSize` of `summarizePackageArchive` and `scanArchiveSurface` in `pkg/pub_package_reader`, which `app/lib/package/backend.dart`
leaves at its default; read on 2026-12-19 in `dart-lang/pub-dev` at `95314cb73`). The kit's gzip of 512 MiB of zeros showed the cost of
the larger bound ([architecture.md](../architecture.md) Q-ARCH-1395).

| Option | For | Against |
|---|---|---|
| (a) The declared sizes of the files at most 256 MiB, so the inflated stream at most that and the entries' headers (chosen) | Quader inflates no more for a package than pub.dev accepts; a bomb of any shape costs at most about 385 MiB of inflation (Q-PUB-18940), not 2 GiB | An archive whose headers, not files, take it past 256 MiB is accepted where pub.dev refuses it |
| (b) R-ARCH-028's 2 GiB | Nothing to set | Eight times what any package pub.dev holds can inflate to |
| (c) The inflated stream at most 256 MiB, counted as pub.dev counts it | pub.dev's rule to the byte | A cap of its own in the shared reader beside `StreamBytes`, for the headers of a package |

**Choice:** (a). **Applied in the spec:** R-PUB-004.

### Q-PUB-51 · A publish to a virtual without a deploy target is the platform's `405`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-PUB-019 named `403`. The decision point refuses a write to such a virtual before the format runs, for every format alike:
`405 no_deploy_target` with `Allow` (R-REPO-021).

| Option | For | Against |
|---|---|---|
| (a) `405` with pub's sentence, as JSON at `versions/new` and as XML at the upload (chosen) | One rule for every format; the client prints the sentence as the server's message | — |
| (b) `403` with the sentence in the challenge | The status the specification had | The client first advises another token (R-PUB-005), which changes nothing here |

**Choice:** (a). **Applied in the spec:** R-PUB-019.

### Q-PUB-52 · The two `GET`s of a publish are write requests

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: `versions/new` and the finalize were of the kind `Computed`, a read. On a virtual repository the decision point moves a write to
the deploy target and decides a read on the virtual itself (R-AUTHZ-009 rule 5), so a caller who may deploy to the target alone was
refused `versions/new` while the upload would have passed.

| Option | For | Against |
|---|---|---|
| (a) Both are of the kind `Upload` (chosen) | The three requests are decided alike, on the repository that stores the package; Hugging Face's write token is the precedent | While Quader refuses writes, `versions/new` is refused too, before the archive is sent |
| (b) Both stay `Computed` and the caller needs `deploy` on the virtual too | No change | `deploy` on a virtual means nothing anywhere else |

**Choice:** (a). **Applied in the spec:** R-PUB-002, R-PUB-019.

### Q-PUB-53 · A retraction and a discontinuation are set in the local, not through a virtual

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-PUB-019 let both act on the deploy target. pub has no request for either, so the only way in is the platform's operation
(R-API-085), which answers `409 not_applicable` for a virtual of every format (Q-API-442), and R-PUB-012 says so.

| Option | For | Against |
|---|---|---|
| (a) The platform's rule (chosen) | One rule for every format; the version a virtual shows may be another member's than the deploy target's, and the operation names the repository it changes | A script needs the local's key |
| (b) The operation follows the deploy target, for every format | One address for publishing and for both states | A change of R-API-085 for every format; it would miss a version another member holds |

**Choice:** (a). **Applied in the spec:** R-PUB-019.

### Q-PUB-54 · Two clients, and a local repository is named at the dependency

Status: **Decided by the development agent** on 2026-12-20 in building package PUB-10 — selected from the options below; it stands until
the owner objects. Built: [setup.go](../../../internal/formats/pub/setup.go).

Context: R-PUB-001 named the clients `dart`, `flutter` and `curl`. Q-PUB-30 puts the repository as the default host first. A local
repository holds the team's packages alone: as `PUB_HOSTED_URL` it would leave every project without `http`. `dart pub add` takes
`<package>:<descriptor>` since 2.x; the help of 3.14 writes `@`, the sources of 3.5 and 3.10 read `:` alone [V-doc], 3.14.4 reads both
[V-run].

| Option | For | Against |
|---|---|---|
| (a) `dart` and `flutter`; `PUB_HOSTED_URL` first for a remote and a virtual, `hosted:` for a local; the descriptor after `:` (chosen) | Every snippet works as it stands, on every SDK with tokens; a Flutter developer reads their own command | Two clients with the same text but the command |
| (b) `curl` as a third client, for the deploy by path | The way in for a CI without an SDK | The archive is made by `dart pub publish --to-archive`, so the SDK is there; the manual keeps the line |
| (c) `PUB_HOSTED_URL` for a local too | One form for the three classes | A project that uses one public package no longer resolves |

**Choice:** (a). **Applied in the spec:** R-PUB-001, R-PUB-025.

### Q-PUB-55 · The setup's data names the token's variable

Status: **Decided by the development agent** on 2026-12-20 in building package PUB-10 — selected from the options below; it stands until
the owner objects. Built: `SetupData.TokenVariable` of [setup.go](../../../internal/formats/setup.go), set by
[setup_snippets.go](../../../internal/api/v1/setup_snippets.go) in the credential mode `env`; kit check 8.

Context: `dart pub token add <repo> --env-var NAME` takes the name of a variable, not its value. A template writes the token as a
reference, which the API replaces whole (R-API-030), so no template could write the name alone, and the name is the operator's setting
`ui.client_setup.token_env_var`.

| Option | For | Against |
|---|---|---|
| (a) A field with the variable's name, set where the snippets read the token from it (chosen) | The snippet names the variable the page tells the reader to set; without a variable the same template leaves the option out and the client asks | One field more in the contract |
| (b) `QUADER_TOKEN` written into the template | No change of the contract | Wrong on an installation that names another variable |
| (c) `echo "${QUADER_TOKEN}" \| dart pub token add` | No change of the contract | The client keeps the token in plain text in its file, and the command's shell differs in PowerShell |

**Choice:** (a). The field holds no credential. **Applied in the spec:** R-PUB-025; R-API-030 ([api-and-ui.md](../api-and-ui.md)); the
contract's comment of `SetupData` ([architecture.md](../architecture.md)).

### Q-PUB-56 · The CHANGELOG has its own tab, the license a fold, both as text

Status: **Decided by the development agent** on 2026-12-20 in building package PUB-10 — selected from the options below; it stands until
the owner objects. Built: [kept-text.ts](../../../web/src/app/views/packages/kept-text.ts).

Context: the version's page shows the archive's CHANGELOG and license (R-PUB-026), each kept up to 512 KiB (Q-PUB-34). The server renders
Markdown of a README alone, through the README operation; both texts come with the version's metadata as they were written.

| Option | For | Against |
|---|---|---|
| (a) The tab **Changelog** as Debian's, the license file as a closed section of **Details** under its name; both as text with their line breaks (chosen) | Where a reader finds them for a Debian package; a CHANGELOG reads well as text; a file of 512 KiB does not push the facts away | No headings and links in the CHANGELOG |
| (b) The CHANGELOG rendered as the README is | Headings and links | A second rendered text per version, through a new operation of the API; worth it for every format that keeps one, not for pub alone |
| (c) Both below the README | No tab | The README's end is lost above them |

**Choice:** (a). **Applied in the spec:** R-PUB-026.

### Q-PUB-57 · The browser reads the pubspec before it uploads

Status: **Decided by the development agent** on 2026-12-20 in building package PUB-10 — selected from the options below; it stands until
the owner objects. Built: `readPubspec` of [pub-api.ts](../../../web/src/app/api/pub-api.ts).

Context: the deploy takes an archive at its own path only and names that path in its refusal (Q-PUB-15). The screen knows a file, not its
path; `pubspec.yaml` may stand anywhere in the gzipped tar.

| Option | For | Against |
|---|---|---|
| (a) The browser unpacks the archive as a stream up to its pubspec, at most 64 MiB of it, and addresses the upload by it; an archive it cannot read goes to a path the server corrects (chosen) | One upload for every archive pub writes; no field to fill | A hundred lines that read a tar |
| (b) Always the corrected path | No reader | Every archive, up to 100 MiB, is sent twice |
| (c) The name and the version as fields | No reader | Two facts the file already states, typed by hand |

**Choice:** (a). The server reads the archive again and decides alone. **Applied in the spec:** R-PUB-011.

### Q-PUB-59 · A remote does not store an archive a client would write through one of its links

Status: **Decided by the development agent** on 2026-12-24 (package SRF-TARLINK-1) — selected from the options below; it stands until the
owner objects. Built: `refusedArchive` of [fill.go](../../../internal/formats/pub/fill.go).

Context: the shared reader refuses such an archive
([Q-ARCH-1597](../architecture.md#q-arch-1597--an-archive-holds-no-entry-a-client-would-write-through-one-of-its-links)), and a remote
stores an archive Quader does not read as it came (Q-PUB-41, Q-PUB-44).

| Option | For | Against |
|---|---|---|
| (a) `502 upstream_package_mismatch`, not stored, the sentence names the entry and the link (chosen) | Quader hands out no archive it knows to hold such an entry; Conda, Hex, Ansible and Conan answer so; none of 294 archives of pub.dev holds a link | An exception to "stored as it came"; a version the upstream serves fails through Quader |
| (b) Stored as it came with `pub.unread` | Q-PUB-41 as it stands | The rule protects a local repository only. Q-PUB-41 was decided for archives whose odd parts a client refuses or skips by itself; Quader does not rely on that for this one |
| (c) `502` for every archive Quader does not read | One rule | Reverses Q-PUB-41 for real, harmless archives, such as one with a pubspec past a bound |

**Choice:** (a). A pub package runs no code at its install, so a write through a link would be more than its publisher can do otherwise.
**Applied in the spec:** R-PUB-016. One case of Q-PUB-62 since, which keeps the promise also where another rule is broken first; the code is
`content_refused` (Q-PUB-63).

### Q-PUB-60 · A remote takes an archive as its path's version by pub's equality and records the listing's spelling

Status: **Decided by the development agent** on 2026-12-24 (package SRF-PUBVERSION-1) — selected from the options below; it stands until
the owner objects. Built: `InspectFill` of [fill.go](../../../internal/formats/pub/fill.go).

Context: pub.dev lists a version in its canonical form and keeps the pubspec as published, so the archive of its
`listview_infinite_pagination` `0.0.1` says `0.0.01` [V-live]. Quader compared the two as text and answered `502`. Of 64,715 versions of
7,263 packages of pub.dev, sampled on 2026-12-24, 10 versions in 7 packages differ so, each by a leading zero alone; none names another
version or another package.

*Which archive is the one of its path*

| Option | For | Against |
|---|---|---|
| (a) The name as written, the version by `pubver.Equal` (chosen) | The equality of the row's key, the once-rule of a publish and a virtual's merge; refuses none of the sampled versions; holds for any upstream | An upstream that listed two spellings of one version would have both fills write one row; no listing of the sample does |
| (b) Only where the pubspec's canonical form is the path's text, beside equal text | What pub.dev does | A second condition for a case no upstream was seen to serve |
| (c) The name alone; `archive_sha256` binds the version | The least code | The checksum is the same upstream's word, and optional (R-PUB-015) |
| (d) The remote lists and stores the canonical form | One spelling whatever the upstream lists | The stored listing, the URL map, the delivery rules and the held versions would each need the mapping |
| (e) The text, with the refusal written down as a gap | Nothing to build | Refuses versions every client installs, and protects against nothing in them |

*Which spelling the remote records*

| Option | For | Against |
|---|---|---|
| (a) The path's, which is the listing's (chosen) | The publish time, the retraction, the held versions, a virtual's stored tier, the delivery rules, delete and restore all find a version by the listing's text; the row of an archive Quader does not read holds it too (Q-PUB-44) | The version's page says `0.0.1` over a pubspec that says `0.0.01`, as pub.dev's listing does |
| (b) The pubspec's | The text as published | The version is listed twice, and the listing's retraction does not reach its row |
| (c) The canonical form | One form | (a) for pub.dev; the breakage of (b) for an upstream that lists a version as its pubspec writes it |

*Whether a local's spelling changes with it*

| Option | For | Against |
|---|---|---|
| (a) No (chosen) | A local installs, orders and publishes such a version once; its spelling is a choice of its own, which touches the publish, the finalize, the deploy by path and the browser's upload | Advisories miss such a version; settled since by Q-PUB-61 |
| (b) The canonical form at a publish | One spelling in every class | Holds up a repair of versions that fail today |
| (c) Such a pubspec refused at a publish | What pub.dev does today | Refuses a version pub reads, such as a calendar version with a zero-padded month |

**Choice:** (a) in each, the version by pub's equality, recorded as the listing spells it, a local's spelling left to Q-PUB-61. The check
keeps an upstream from handing out another package or another version under a path, and pub itself says what another version is: every
difference it counts stays `502`. The delivery rules meet the listing's text through the canon since (Q-PUB-2380). **Applied in the spec:**
R-PUB-003, R-PUB-016.

### Q-PUB-61 · A local records a version in its canonical form; digits alone are a number

Status: **Decided by the development agent** on 2026-12-24 (package SRF-PUBLOCALVERSION-1) — selected from the options below; it stands
until the owner objects. Built: `recorded` of [routes.go](../../../internal/formats/pub/routes.go), `read` of
[publish.go](../../../internal/formats/pub/publish.go), `number` of [version.go](../../../internal/formats/pub/pubver/version.go).

Context: two texts equal under pub's equality are one version (R-PUB-003), and a remote of pub.dev records the canonical one (Q-PUB-60). A
local kept the text of the pubspec, so every comparison of texts missed it: an advisory's list in the scanning, the versions of the
advisories' answer, which the client compares with the canonical form [V-doc: `hosted.dart`], and the same archive over its copy from a
remote, a `409`. pub.dev refuses such a pubspec since February 2023 and lists the older ones in the canonical form [V-doc: `backend.dart`
of dart-lang/pub-dev].

| The pubspec writes | A local records |
|---|---|
| `0.0.01`, `2026.01.05` | `0.0.1`, `2026.1.5` |
| `1.0.0-beta.01`, `1.0.0+01` | `1.0.0-beta.1`, `1.0.0+1` |
| `1.2.3`, `1.0.0-0x10`, `1.0.0--01` | the same text |

*Which spelling a local records at a publish*

| Option | For | Against |
|---|---|---|
| (a) The canonical form wherever the version is named; the archive and its pubspec stay as published (chosen) | One spelling in a local, in a remote of pub.dev and in a virtual over both, so every comparison of texts holds without a change of shared code; refuses nothing; pub.dev's own model for its older versions | Quader names `2026.1.5` where the publisher wrote `2026.01.05` and the client goes on showing it |
| (b) The canonical form as key and address, the pubspec's as the display version | The publisher's text on some pages | Two names of one version on Quader's own pages |
| (c) As written, every comparison by pub's equality | The publisher's text everywhere | Four places to change, one of them the matcher every format shares, and each later one; two addresses of one version in a virtual |
| (d) Refused with `400`, as pub.dev does today | One text everywhere | Refuses versions pub reads and installs: a calendar version with a zero-padded month, an old public archive published again |
| (e) As it was, the gap written down | Nothing to build | An advisory of such a version does not reach the client |

*What a request by the written spelling gets*

| Option | For | Against |
|---|---|---|
| (a) A deploy by path `422 content_refused` with `canonicalPath`; the archive, the version's document and the finalize `404` (chosen) | The rules that exist: one path per archive (Q-PUB-15), which the screen's upload follows once, and a version the listing does not name is `404` | The browser sends such an archive twice |
| (b) The reads take every equal spelling | A link made by hand from the pubspec works | Two addresses per version in a local, one in a remote and a virtual; no client asks for it, since it follows `archive_url` and `Location` [V-doc] |
| (c) A deploy at any equal spelling's path is taken and stored at the canonical one | One request for a script | A `PUT` succeeds where the `GET` is `404` |

*Which identifiers of a pre-release or of the build metadata are numbers*

| Option | For | Against |
|---|---|---|
| (a) Digits alone, as pub_semver 2.2.1 (chosen) | The release the SDK 3.14.4 builds with and the newest [V-doc]; a local records the form the client computes | A signed or a hexadecimal identifier becomes a text; none of the 64,715 sampled versions holds one |
| (b) What Dart's `int.tryParse` reads, as pub_semver 2.2.0 | Nothing to change | Read from the wrong pin (Q-PUB-6); `1.0.0-0x10` would be recorded as `1.0.0-16` |
| (c) SemVer 2.0 to the letter, no leading zero in a number | The grammar 2.2.1's change log names | pub_semver reads `0.0.1-beta.01` [V-doc], and real versions are written so |

*One change or two*

| Option | For | Against |
|---|---|---|
| (a) The numbers and the spelling together (chosen) | The canonical form is made by the number rule | None |
| (b) The numbers first, then the spelling | Each half is smaller | One requirement and its tests changed twice |

**Choice:** (a) in each. The local was the one place left with a second spelling; removing it costs one assignment where every write into a
local passes, and refuses no package. The `409` of other bytes keeps the sentence of the spelling they came in. What a remote of another
upstream and a copy from it still carry is H-5018. With `dart pub` 3.14.4 a publish of `2026.01.05`, the same publish again, an install and
an install from the lock file succeed, also through a virtual, and the lock file holds `2026.01.05` [V-run, 2026-12-24].
**Applied in the spec:** R-PUB-003, R-PUB-007 to R-PUB-011, R-PUB-013, R-PUB-020, R-PUB-021, Q-PUB-6.

### Q-PUB-62 · A remote stores an archive only when Quader read it to its end

Status: **Decided by the development agent** on 2026-12-24 (package SRF-PUBWALK-1) — selected from the options below; it stands until the
owner objects. Built: `Read` and `ErrPubspec` of [archive.go](../../../internal/formats/pub/archive/archive.go), `InspectFill` of
[fill.go](../../../internal/formats/pub/fill.go).

Context: a remote stored an archive its reader refused as it came (Q-PUB-41, Q-PUB-44), but one a client would write through one of its links
(Q-PUB-59). The reader stops at the first rule an archive breaks, so Quader knows what stands behind it only of an archive it read to the
end.

| Option | For | Against |
|---|---|---|
| (a) Read to the end, or not stored; the pubspec's content alone may be refused, and such an archive keeps `pub.unread` (chosen) | Nothing stands behind the first broken rule unseen, whichever rule it is, also one the shared reader gets later; one pass, one reader; conda, Hex, Ansible, CRAN, apk, Go, Terraform and VSX answer `502` for what their reader refuses | A real archive past another rule or bound of Quader's fails through Quader instead of losing its README (H-5026) |
| (b) A second, tolerant pass over a refused archive that looks at names, types and links alone | No real archive is lost | A second reader that has to follow the first for good and needs bounds of its own, with a `502` for what it cannot finish; a refused archive is inflated twice |
| (c) `502` for every archive the reader refuses | The least code | Loses a version whose pubspec alone Quader does not take although every entry was read: the case Q-PUB-41 was decided for; protects no more than (a) |
| (d) The shared reader goes on after a refusal and collects what it refused | One pass, Q-PUB-41 in full | Going on past a bound is what the bound forbids; it changes the reader of every format for one fill |
| (e) As it was, with the gap stated | Nothing to build | Q-PUB-59 holds only for an archive that breaks no other rule first |

**Choice:** (a). The walk passes over a pubspec past its bound and reads on, so a rule broken after it is the refusal. A rule of Quader's that
is too strict for a real archive now costs its download, and says so with the entry and the rule, where it cost a README in silence.
Measured once on 2026-12-24 over archives of pub.dev: the reader refuses none of 578 and none of a second sample of 370 (241 packages, 22
archives over 16 MiB, the largest 90.8 MB), with the ratio held over the whole archive (Q-PUB-64). **Applied in the spec:** R-PUB-004,
R-PUB-016.

### Q-PUB-63 · A refusal of an upstream's archive is named as Quader's

Status: **Decided by the development agent** on 2026-12-24 (package SRF-PUBWALK-1) — selected from the options below; it stands until the
owner objects. Built: `refusedArchive` of [fill.go](../../../internal/formats/pub/fill.go).

Context: a failed download says whose failure it is, and a refusal of Quader's is never called the upstream's (R-UI-299). Q-PUB-59 gave the
link `upstream_package_mismatch`.

| Option | For | Against |
|---|---|---|
| (a) `502 content_refused` for a rule, `502 upstream_item_too_large` for a bound, the sentence begins with Quader's refusal (chosen) | Both are classed as Quader's and as repeating with every attempt already (R-CUR-034); Hex and Ansible name a bound so | `content_refused` is `422` at an upload and `502` here |
| (b) `502 upstream_package_mismatch` for all, as for the link | The link's answer stays | The tab **Downloads** calls a refusal of Quader's the upstream's |
| (c) (b), and the proxy classes every reader's refusal as Quader's | Right for the other formats as well | Changes the failure's class in every format's fill |

**Choice:** (a). The reader folds a bound and a rule into one refusal for a publish; the fill tells them apart by its cause. The refusal's
sentence names the path and carries the reader's detail. **Applied in the spec:** R-PUB-016.

### Q-PUB-64 · The compression ratio of a package archive is the archive's, not a file's

Status: **Decided by the development agent** on 2026-12-24 (package SRF-PUBRATIO-1) — selected from the options below; it stands until the
owner objects. Built: `Stream` of the shared reader, for every format since
[Q-ARCH-4300](../architecture.md#q-arch-4300--what-a-tar-reader-streams-is-held-to-the-ratio-of-the-archive-in-every-format), in `Read` of
[archive.go](../../../internal/formats/pub/archive/archive.go); test `TestR_PUB_004_TheRatioIsTheArchives`.

Context: one file that compressed by more than 100:1 refused its archive, at a publish and, since Q-PUB-62, at a remote. Three packages of
pub.dev hold such a PDF or WAV file in their example or test folder, while their archives compress by 1.4:1 to 5.9:1:

| Package | Versions refused before, of those read | Now |
|---|---|---|
| `flutter_pdfview` | 62: every one from 1.0.0+10 (2019) to 2.0.0-beta.5 (2026) | none |
| `flutter_soloud` | 17: every one from 1.0.0 to 2.0.2 | none |
| `flutter_taglib` | 1: 1.3.1 | none |

| Option | For | Against |
|---|---|---|
| (a) 100:1 over the whole archive read so far, beyond 128 KiB (chosen) | The form of [Q-ARCH-1401](../architecture.md#q-arch-1401--a-pass-that-digests-every-entry-holds-the-ratio-over-the-whole-stream) and [Q-ANS-176](ansible.md#q-ans-176--the-compression-ratio-of-a-collection-or-role-archive-is-the-archives-not-a-members); bounds the bytes inflated per byte sent, which is all a pass that keeps nothing costs; stops many small files of zeros, which passed (334 KB became 250 MiB) | The order of the files counts: a large file of zeros is refused at the start of a small archive and read behind enough other content |
| (b) 100:1 against the archive's length, known since it is spooled | The order does not count | Another form in the shared reader for one format; no real archive needs it |
| (c) No ratio, the 100 MiB and 256 MiB alone | Refuses nothing pub.dev accepts | A format may only tighten a default (R-ARCH-028) |
| (d) A higher ratio per file | Every bound keeps its form | One of these files compresses by 297:1, so the number would be near what deflate can reach; many small files of zeros still pass; a format may not raise a default |
| (e) As it was, with the gap stated | Nothing to build | A remote answers `502` for seven years of releases of a much used package |

**Choice:** (a), since 2027-01-01 beyond 64 MiB ([Q-ARCH-219290](../architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to)).
In a gzip-compressed tar the stream is compressed, not the file, so a file's own ratio says little of what the archive
costs. The bounds of entries, bytes and time stay as they are. What is kept in memory, `pubspec.yaml` and the first 512 KiB of the README,
the CHANGELOG and the license, keeps the ratio of an entry. Measured once on 2026-12-24 over 1,397 archives of 654 packages of pub.dev:
80 were refused before, all for this, and none is now. The nearest is `flutter_pdfview` 1.0.0+11, which reaches 67.6:1 while its PDF is
read. What stays refused is H-5026. With `dart pub` 3.14.4 `flutter_pdfview` 1.3.2 and `flutter_soloud` 1.0.0 install through a remote of
pub.dev, and the first from a local it was uploaded to [V-run, 2026-12-24]. **Applied in the spec:** R-PUB-004, R-PUB-016.

### Q-PUB-100 · A deploy through `/files/` is decided on its path before its body is taken

Status: **Decided by the development agent on 2026-12-24** (package SRI-RAWDEPLOY-1, SR-310) — selected from the options below; it stands
until the owner objects.

**Built:** `RawDeploy` of [deploy.go](../../../internal/formats/pub/deploy.go).

Context: a deploy, up to 100 MiB, was spooled and read whole before Quader asked whether the caller may publish the package its path names.

| Option | For | Against |
|---|---|---|
| (a) Decide on the name and the canonical version before the body where the path names them, on the coordinate the publish decides again (chosen) | A refusal costs no upload; the decision is recorded once | A path that names no package keeps the late refusal |
| (b) Decide for every format in the dispatcher, on what the path classifies as | One place | A format that writes a version otherwise in its path than in its rows would be asked twice for two coordinates, and PyPI's screen sends a bare file name that classifies as nothing |
| (c) Decide after the archive is read, as before | No code | Who may not publish learns it after the whole upload |

**Choice:** (a). It is an earlier refusal, not a bound on what a caller may send: a path that names no package still has its body read,
because the answer names the path the archive belongs at; so has the client's upload. What the archive itself says is checked after the read
as before, the ownership included. A path that writes the version otherwise is decided on the canonical path, the one the archive belongs
at.

**Applied in the spec:** R-PUB-011.

### Q-PUB-310 · A listed version whose pubspec names another is left out

Status: **Decided by the development agent** on 2026-12-24 (package SRI-PUBLISTING-1) — selected from the options below; it stands until
the owner objects. Built: `statesItself` of [rewrite.go](../../../internal/formats/pub/rewrite.go); test
`TestR_PUB_014_AListedVersionsPubspecStatesThatVersion`.

Context: a version's object of a listing states its number twice, as `version` and in its `pubspec`. The delivery rules, the archive's
address and the map of addresses follow the first; a client reads the pubspec, so an upstream could show it a version nobody had decided
on. The archive was held to its path already (Q-PUB-60).

| Option | For | Against |
|---|---|---|
| (a) Leave the object out unless its pubspec states the listing's name as written and a version equal to the object's (chosen) | The rule the archive is held to, for the same statement; what Quader cannot read in a listing is left out already (R-PUB-014) | Each pubspec is read once more |
| (b) Refuse the whole listing | Loud | One wrong object stops every update of the package |
| (c) Document it | Nothing to build | The rules and the client may decide on two numbers |

**Choice:** (a). The version is compared by pub's equality, because pub.dev lists `0.0.1` over a pubspec that says `0.0.01`. A pubspec
without a name or a version, or with either named twice, states neither; a member in another letter case is another member. Measured once on
2026-12-25 over eight listings of pub.dev with 1,412 versions, `listview_infinite_pagination` among them: none is left out [V-live].
Reading `syncfusion_flutter_charts`' 402 versions takes 8.6 ms instead of 3.4 ms. **Applied in the spec:** R-PUB-014, R-PUB-015.

### Q-PUB-2380 · The version canon of pub is its canonical form

Status: **Decided by the development agent** on 2026-12-26 (package SRF-PUBCANON-1) — selected from the options below; it stands until
the owner objects. Built: `versionCanon` of [remote.go](../../../internal/formats/pub/remote.go), `asked` of
[rewrite.go](../../../internal/formats/pub/rewrite.go), `Package` and `VersionProbe` of
[catalogue.go](../../../internal/formats/pub/catalogue.go); tests `TestR_CUR_006_*` and `TestR_PUB_017_*` of `formats/pub`.

Context: a delivery rule is stored in the format's canon and what is asked is folded by the same function (R-CUR-006). pub's canon returned
the version as written, so a rule typed `0.0.01`, as an old pubspec writes it, was kept under another text than the `0.0.1` pub.dev lists.

| Typed | Stored, asked and shown |
|---|---|
| `0.0.01`, `2026.01.05` | `0.0.1`, `2026.1.5` |
| `1.0.0-beta.02`, `1.0.0+02` | `1.0.0-beta.2`, `1.0.0+2` |
| `1.0.0+2`, `1.0.0-Beta` | the same text |

*What happens to a version typed in another spelling*

| Option | For | Against |
|---|---|---|
| (a) The canon brings the rule, the request and the question to the canonical form (chosen) | R-CUR-006's rule, which NuGet follows; the rule works and is shown as the version the listing names; the catalogue, the preview and the check of a request find the version too | An upstream that lists another text needs a lookup by equality |
| (b) Refuse such a rule | No version is rewritten | The format knows which version is meant; each other place would need the refusal too |
| (c) As it was | Nothing to build | A rule kept under a text no listing of pub.dev names |

*Where a listing is searched by equality*

| Option | For | Against |
|---|---|---|
| (a) In the plan of a version alone (`VersionProbe`) (chosen) | The one caller that asks with a canonical or a typed text | Two lookups in one type |
| (b) In every lookup of a listing | One lookup | An archive's address, a stored row and a held version are texts: a held `0.0.01` would leave the listing once the upstream names `0.0.1` (R-PUB-015), and a path no listing names would pass the archive's gate |

**Choice:** (a) in each: a rule, a request and a question are folded, and only the plan of a version searches a listing by equality.
pub.dev lists each sampled version in its canonical form (H-5018), so nothing it lists is named otherwise than before. What Quader still
compares as text for a remote of another upstream is H-5018. **Applied in the spec:** R-PUB-001, R-PUB-003, R-PUB-017, R-PUB-022,
R-CUR-006.

### Q-PUB-2420 · The pubspec is read as the YAML reader of the pinned SDK reads it

Status: **Decided by the development agent** on 2026-12-26 — selected from the options below; it stands until the owner objects.

Context: a listing carries each version's pubspec as the JSON Quader wrote (Q-PUB-7) and the client resolves with it; from the archive it
reads the same pubspec with its own reader. The Dart SDK builds its `pub` from the revisions of its `DEPS` [V-doc: `DEPS` at the tag
3.14.4], which name dart-lang/tools at the revision of this page's head; the lock file of pub's own repository, which this page followed
until 2026-12-26, names 3.1.3. Over 437 pubspecs of pub.dev both readers write the same JSON [V-run]; over documents made for the changes
between the two they do not.

| Option | For | Against |
|---|---|---|
| (a) The revision the pinned SDK's `DEPS` names (chosen) | The listing's JSON is what the client reads in the archive; the same source as pub_semver's | The comparison is run again when the pin of the Dart image moves |
| (b) The version pub's lock file names | Nothing to change | The SDK does not build with it |
| (c) The version pub.dev runs | The JSON pub.dev would write | A version nobody installs; a repository of Quader is read by the client |
| (d) The published release nearest to the revision | No source from a repository | The SDK builds from a revision, which need not be a release |

**Choice:** (a). What must agree is Quader's JSON and the client's reading of the same archive. A client of another SDK reads with its own
revision; the pin is the reference, as for everything on this page. **Applied in the spec:** R-PUB-004; how the reference is kept:
[developer/pub.md](../../developer/pub.md#the-pubspecs-reader).

### Q-PUB-2421 · What the YAML module's scanner reads otherwise is put right from the source, or refused

Status: **Decided by the development agent** on 2026-12-26 — selected from the options below; it stands until the owner objects.

Context: documents made around the indicators, line ends and blank lines of YAML showed that `go.yaml.in/yaml/v3` builds another tree than
the reference (Q-PUB-2420) beyond the tags of Q-PUB-35 [V-run].

| Option | For | Against |
|---|---|---|
| (a) The three wide line separators masked before the module reads and put back after; a key before a flow indicator, the blank lines of a plain scalar and a block's last line put right in the walk; the other forms refused with their line (chosen) | A text with such a character or blank lines is read, not refused; the rest is a refusal that says what to change | Rules beside the module's to hold against the reference |
| (b) Every such document refused | One rule | A description pasted with a line separator, or with two blank lines, refuses its package |
| (c) A YAML parser after Dart's | No difference | Q-PUB-35's reason against it |

**Choice:** (a). **Applied in the spec:** R-PUB-004.

### Q-PUB-9490 · A withdrawal moves the time of the advisories that are left

Status: **Decided by the development agent** on 2026-12-27 — selected from the options below. **Superseded by
[Q-PUB-43620](#q-pub-43620--the-time-of-the-advisories-is-the-start-of-the-current-hour)**.

Context: `advisoriesUpdated` was the newest `modified` of the advisories served, and a withdrawn record is not served. A withdrawal beside
a newer advisory left the time as it was, though the answer had changed.

| Option | For | Against |
|---|---|---|
| (a) The later of the newest `modified` served and the last withdrawal of a record that names the package, the withdrawal's time being the later of the record's `withdrawn` and `modified` (chosen) | The time moves when a record goes, and never back; the data is stored already | One more query for a package with advisories |
| (b) The time of the last import | No query per name | Every import moves the time of every package |
| (c) A stored time per package | One read | A table to keep for one field |

**Choice:** (a). A package whose only advisory was withdrawn names no time: it has no advisory, and the client asks nothing.
**Applied in the spec:** R-PUB-020, until Q-PUB-43620; [ADR-929](../../decisions.md#adr-929--a-format-reads-when-an-advisory-of-a-package-was-withdrawn-and-the-internal-names-while-the-scanning-is-off).

### Q-PUB-18940 · A package archive holds at most 65,536 entries

Status: **Decided by the development agent** on 2026-12-30 — selected from the options below; it stands until the owner objects.
Built: `MaxEntries` of [archive.go](../../../internal/formats/pub/archive/archive.go), `limits` of
[format.go](../../../internal/formats/pub/format.go); test `TestR_PUB_004_AnArchiveHoldsAsManyEntriesAsTheRegistryAdmits`.

Context: an archive was held to the 10,000 entries of R-ARCH-028. pub.dev admits 65,536 files [V-doc: `pub_package_reader`]; the largest of
1,397 archives read holds 6,828.

| Option | For | Against |
|---|---|---|
| (a) 65,536, the registry's number (chosen) | What the registry serves, a remote serves, and a package it takes can be published | The entries' headers may inflate to 128 MiB beside the files' 256 MiB |
| (b) 10,000 | The shared default | A package between the two numbers could be neither published nor cached |
| (c) PyPI's 150,000 ([Q-PYPI-380](pypi.md#q-pypi-380--a-distribution-holds-at-most-150000-entries)) | One number for two formats | No upstream serves it |

**Choice:** (a). The read keeps the entries' names alone, and those, the links and the work of following them have bounds of their own
whatever the count. **Applied in the spec:** R-PUB-004, R-PUB-016.

### Q-PUB-29510 · An unread archive no listing names is the version of its path

Status: **Decided by the development agent** on 2026-12-31 (package SRF-PUBUNREAD-1) — selected from the options below; it stands until the
owner objects. Built: `InspectFill`, `commitFill` and `putFilled` of [fill.go](../../../internal/formats/pub/fill.go), `OnItemsRemoved` of
[delete.go](../../../internal/formats/pub/delete.go).

Context: a stored archive whose pubspec Quader does not read has the row of its listing's entry (Q-PUB-44). The listing may name the
version no longer when the archive is committed, or none may be stored. A stored download, the findings, the report and the cleanup rules go
by the version a file belongs to.

| Option | For | Against |
|---|---|---|
| (a) The version of the path with the mark, and no row (chosen) | One rule for every stored archive, as for a `.gem` ([Q-GEMS-2010](rubygems.md#q-gems-2010--a-gem-a-remote-does-not-read-is-the-version-its-path-names)); no migration; a listing reads the rows and so leaves it out by itself | A version whose page has no facts; a removal goes by the version, not by the row |
| (b) A row with an empty pubspec | A removal goes by the row | A listing would state a pubspec nobody read, or every statement leaves the row out by a new column |
| (c) Neither a version nor a mark | Nothing new | No rule that goes by a version reaches the file, and no later release reads it again |

**Choice:** (a). A later fill that finds the listing's entry, or a release that takes the pubspec, writes the row. An archive of another
spelling of the name than the remote holds is `502 upstream_package_mismatch` and is not stored; one whose
commit finds the other spelling held only since its inspection stays without a version. **Applied in the spec:** R-PUB-013, R-PUB-016.

### Q-PUB-29520 · The time of the advisories moves when a record stops naming the package

Status: **Decided by the development agent** on 2026-12-31 (package SRF-PUBNAMEGONE-1) — selected from the options below. **Superseded by
[Q-PUB-43620](#q-pub-43620--the-time-of-the-advisories-is-the-start-of-the-current-hour)**, which drops its table.

Context: the sync replaces a record's affected entries and deletes a record its source no longer has. Nothing stored then names the
package, whose answer changed; a client that keeps the answer by its time has to learn of it.

| Option | For | Against |
|---|---|---|
| (a) The time a name was left, one row per name, by Quader's clock (chosen) | The time moves when a record leaves; the sync writes it where it replaces the entries | A table of one row per name; a second clock beside the source's `modified` |
| (b) The entries kept with a mark | No table | Every reader of the entries has to leave the marked ones out |
| (c) The time of the last import | No query per name | Every import moves the time of every package |

**Choice:** (a). A record whose `modified` is not later than a time of Quader's own the name has dates the name too, so that the second
clock hides no record. A backup leaves the rows out, and no import brings them back: the import that takes the ecosystem from empty to
complete, the first one or the one after a restore, sets one time for every name, `read_anew_at`, and each client asks once.
**Applied in the spec:** R-PUB-020, [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-004, R-VULN-006, until Q-PUB-43620.

### Q-PUB-29530 · A key of a flow collection whose colon two readings place apart is refused

Status: **Decided by the development agent** on 2026-12-31 (package SRF-PUBYAMLFLOW-1) — selected from the options below; it stands until
the owner objects. Built: `flowColon`, `opened` and `anchorName` of
[internal/formats/pub/pubspec](../../../internal/formats/pub/pubspec/scanner.go); tests `TestR_PUB_004_ThePubspecAsDartReadsIt`,
`TestR_PUB_004_TheScannersRulesReadThePartsOfANodeOnce`.

Context: every flow collection of at most eight tokens of YAML's indicators, a word, a tag, an anchor and an alias was read by the YAML
module and by the reader of the pinned SDK [V-run]. The two part at three places: an anchor's or an alias's name before a `:`, a `:` after an
alias or after a key that a `?` opens, and a `?` right before an alias or a `#`.

| Option | For | Against |
|---|---|---|
| (a) Refused with its line, by what stands in the source beside the key (chosen) | Q-PUB-2421's rule; what is read is read as the client reads it; each node's place in the source is read once, however often aliases repeat it | A key over several lines after a `?`, which both read, is refused too |
| (b) Put right from the source | Nothing refused | Another key or another scalar than the module's tree holds: a second parser |
| (c) Every `?` in a flow collection refused | One condition | `{? a : b}` is read alike by both |

**Choice:** (a). Both read the 437 sampled pubspecs of pub.dev alike ([V-run], 2026-12-26), so none of them holds a form the two read
apart. How the documents were read: [the test data's README](../../../internal/formats/pub/pubspec/testdata/README.md). **Applied in the spec:** R-PUB-004.

### Q-PUB-43620 · The time of the advisories is the start of the current hour

Status: **Decided by the development agent** on 2027-01-01 (package SRF-PUBADVISORYRANGE-1) — selected from the options below; it stands
until the owner objects. Built: `advisoriesOf` of [advisories.go](../../../internal/formats/pub/advisories.go),
[00436](../../../internal/meta/postgres/migrations/00436_vuln_name_left_gone.sql); test
`TestR_PUB_020_TheTimeIsTheHourWheneverThereIsAnAdvisory`. It supersedes Q-PUB-9490 and Q-PUB-29520.

Context: a client keeps the answer of a package until the listing's `advisoriesUpdated` is later than the one it holds [V-run]. The answer
depends on the records, on the versions served, which their ranges reach, and on what of them the caller reads: the claims, the copies of an
upstream's versions, the members of a virtual, the rights and the rules.

| Option | For | Against |
|---|---|---|
| (a) The start of the current hour, UTC, whenever the answer holds an advisory (chosen) | It follows every change of the answer within an hour and never goes back; nothing is stored and no statement is added | The listing of an affected package has a new `ETag` each hour; the time does not say when something changed |
| (b) The newest time of everything the answer is made of | The time of the change itself | A stored time for each kind of change, and one that is missed is not seen; a right or a claim has none |
| (c) The time of the request | Always right | The `ETag` changes at every read, and no listing is answered `304` |
| (d) A stored digest of the answer with its time | The time of the change itself | The answer differs by caller and repository, and a read would write |

**Choice:** (a). Few packages have an advisory, so few listings carry a time at all. A package without an advisory names none and its
`ETag` stays. A version's document (R-PUB-008) carries no time and does not change with the hour. A remote of Quader's in front of another
Quader drops the upstream's time and states its own, so that delays do not add up; it stores such a listing anew once an hour. Two replicas
whose clocks differ state two hours around the turn of one, which costs a client one question. **Applied in the spec:** R-PUB-020,
[vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-004, R-VULN-006, R-VULN-026.

### Q-PUB-59100 · A shared cache keeps the list every caller without a credential gets

Status: **Decided by the development agent** on 2027-01-02 (package SRF-LISTCACHEHEADER-1) — selected from the options below; it stands
until the owner objects. Built: `keptPublic` of [handlers_local.go](../../../internal/formats/pub/handlers_local.go) and `cacheControl` of
[index.go](../../../internal/formats/cran/index.go); tests
`TestR_PUB_007_ASharedCacheKeepsTheListingOfEveryCallerWithoutACredential` and
`TestR_CRAN_008_ASharedCacheKeepsTheListOfEveryCallerWithoutACredential`.

Context: the lists of pub and CRAN are kept by address in a cache in front of Quader when they say `public`. A caller who may not fill a
remote is listed what the remote stores, a caller who may is listed all its upstream has ([authorization.md](../authorization.md)
R-AUTHZ-008), and a merge goes on without a member that cannot be asked (R-REPO-020).

| Option | For | Against |
|---|---|---|
| **(a) `public` for the whole list, to a caller who sent no credential; `no-cache` for every other (chosen)** | One address has one list in the cache; the clients of a public repository ask without a credential | A client with a credential asks Quader each time, which its `ETag` makes a `304` |
| (b) `Vary: Authorization` | Each credential keeps its list | It tells neither a session nor a merge without a member apart; a cache holds a list per token |
| (c) `no-cache` for every list | One rule | A cache in front of a public repository asks Quader for every read |

**Choice:** (a). A shared cache in front of a public repository still gets the anonymous list and keeps it for a minute. Where the
repository's `cacheFillAction` is `deploy`, and through a Bastion, a caller without a credential fills no remote: the lists of a virtual
repository with a remote member and those of a CRAN remote say `no-cache` there. pub asks the plan of the merge (`Resolver.Plan`) for a caller without a credential alone. **Applied in
the spec:** R-PUB-007, [cran.md](cran.md) R-CRAN-005, R-CRAN-008.

## What this does not cover

### H-4322 · `dart pub token add` keeps the token in a file of the user's configuration

Component: the setup (R-PUB-025). Subject: a person or CI job that stores a token with `dart pub token add`. Live. The
client writes it in plain text into `pub-tokens.json` of Dart's configuration directory [V-doc]; any process that reads the home directory
has it. What makes it real: a shared machine or a CI image that keeps the home directory. The guide's CI form `--env-var` stores only the
variable's name, and so do the snippets unless a token is pasted into them (Q-PUB-55).

### H-4326 · An upstream whose archives live on another host needs that host added

Component: the remote (R-PUB-014). Subject: a remote of an upstream that names archive URLs outside its own origin (object storage, a
CDN). Live since PUB-6. Such an archive is not fetched until the host is an `extraHosts` entry; the connection test's stage Format
names the host (R-PUB-017). What makes it real: a private pub server that redirects archives to its bucket. pub.dev keeps its archives on
its own origin [V-live].

### H-5026 · A remote does not serve an archive that is past a bound or a rule of Quader's

Component: the remote (R-PUB-004, R-PUB-016, Q-PUB-62). Subject: a version its upstream serves whose archive crosses a bound of Quader's
or breaks a rule its upstream does not have. The version stays listed and its archive is `502`; a publish of it is refused too. Dormant:
none of 1,397 archives of pub.dev is refused (Q-PUB-64).

| Bound | What makes it real | The nearest real archive |
|---|---|---|
| 100:1 over the archive as it is read, beyond 64 MiB | a package with more than 64 MiB of zeros or of one repeated line among its first files | 67.6:1, `flutter_pdfview` 1.0.0+11 |
| 100:1 for each text kept in memory | a README, CHANGELOG or license of one repeated line, beyond 128 KiB | none near it |

A private pub server that takes what pub.dev refuses makes a broken rule real.

### H-5018 · A remote whose upstream lists another spelling than the canonical one keeps that spelling

Component: the remote and a copy from it (R-PUB-013, R-PUB-016, R-PUB-021). Subject: a version an upstream lists as `0.0.01`, stored by a
remote, and its copy in a local. Dormant for pub.dev: each of 64,715 versions sampled there is listed in its canonical form. The remote
records its listing's text (Q-PUB-60) and a copy carries it, so the scanning, which compares a record's list as text, does not match an
advisory that names `0.0.1` in a list alone, and a publish of the same archive over the copy is `409`. An advisory with a range matches,
and the answer to the client names `0.0.1` (Q-PUB-61). The catalogue names such a version `0.0.1` (Q-PUB-2380) while its row says
`0.0.01`, and counts it as stored
([Q-CUR-92810](../remote-curation.md#q-cur-92810--a-version-counts-as-stored-in-whatever-spelling-the-repository-holds-it)). An exposure
rule reaches it by a range or a pattern, not by its number. The delivery rules decide it in either spelling. What makes it real: a private
pub server that lists a version as its pubspec writes it.

### H-4382 · Two remote members with different archives of one version

Component: the virtual (R-PUB-018). Subject: a virtual with two remote members whose upstreams serve different bytes for the same version
of a name, with no local holding or claiming it. Live since PUB-9. The member that stores the version first wins it, whatever its position
(R-REPO-019), so the SHA-256 the virtual lists can change when the later member stores its archive first, and a merged listing cached before
names the earlier member's until it expires (two minutes for pub.dev): the client refuses that download with "wrong content-hash", and a
lockfile written before names the other archive. What makes it real: a mirror that rebuilds packages beside pub.dev. A claim or a pin of
the name to one member closes it.
