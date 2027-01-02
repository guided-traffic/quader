# Composer repositories

Status: specified on 2026-12-18 for the formats of the owner's choice of that day (NuGet v2, Composer, RubyGems, sbt); built whole
(R-COMPOSER-001 to R-COMPOSER-029). Facts marked [V] were read in the code at
`40bb012f8` (2026-12-18).

This page specifies how Quader serves PHP packages to Composer: the format `composer` with the classes `local`, `remote` and `virtual`;
the Composer 2 repository Composer reads (`packages.json` and one metadata document per package and stability); the archives below it;
how a package version gets into a local repository without a publish command; how a remote reads Packagist or Drupal's registry, whose
metadata names archives on version-control hosts and on Drupal's file server; how a virtual repository merges its members' documents; the
security advisories Composer asks for; the screens, the setup and the tests. Mechanisms shared by all formats are owned by other pages and
only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-019 to R-REPO-023) |
| Remote request path, flights, periods, the negative cache, redirects, integrity against announced digests, metadata URL rewriting, presets, probes, the shadowing check, mirrors, a version the upstream no longer offers | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-039, R-REPO-041, R-REPO-043, R-REPO-048, R-REPO-050 to R-REPO-052, R-REPO-062, R-REPO-065, R-REPO-079) |
| Ingestion, items, raw deploy, copy and move, the trash can, quotas, signed download links | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-015, R-STOR-019, R-STOR-022, R-STOR-071) |
| Credentials, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions, name and path patterns, the cache fill, virtual repositories, hidden existence, visibility | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016, R-AUTHZ-033) |
| Deprecated packages, the dependencies of a version, client setup, guides | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-085, R-API-086, R-UI-049) |
| Format contract, kit, untrusted input, the route table | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-028) |
| Endpoint exposure | [endpoints.md](../endpoints.md) (R-EP-012, R-EP-018) |
| Advisories, client audits, the runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-009, R-VULN-010, R-VULN-017, R-VULN-038, R-VULN-056) |
| The malware gate, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-044), [bastion.md](../bastion.md) (R-BAS-019, R-BAS-095) |

Covers: [features/formats/composer.md](../../features/formats/composer.md) (`PKG-COMPOSER-*`); every entry is listed, none is deferred.

External references, normative wherever this page does not say otherwise: the Composer documentation's
[Repositories](https://getcomposer.org/doc/05-repositories.md), [Config](https://getcomposer.org/doc/06-config.md),
[Versions and constraints](https://getcomposer.org/doc/articles/versions.md) and
[Authentication for privately hosted packages](https://getcomposer.org/doc/articles/authentication-for-private-packages.md), and
Packagist's [API documentation](https://packagist.org/apidoc).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/composer/<p>/<r>` *(example)*: what `composer repo add` takes; `packages.json` is below it |
| `<p>/<r>` | The project key and the repository key; `composer-local`, `composer-remote`, `composer-all` are example keys of the three classes |
| `<name>` | A package name, `<vendor>/<package>` in lower case: `monolog/monolog`, `acme/hello` |
| `<version>` | A version as Composer writes it in metadata (its "pretty" version): `1.2.0`, `v3.0.0-beta.1`, `dev-main`, `2.x-dev` |
| `<normalized>` | The version normalized by Composer's rule (`version_normalized`): `1.2.0.0`, `3.0.0.0-beta1`, `dev-main`, `2.9999999.9999999.9999999-dev` |
| `<reference>` | A `dist` entry's `reference`: the commit a version-control host archived (`e371dd2…`, 40 hexadecimal digits), or a registry's own (`8.x-1.18`) |

Tags: [V] read in this repository's code at `40bb012f8`; [V-doc] read on 2026-12-18 in the source of Composer 2.11.4 (the tag `2.11.4` of
composer/composer: `src/Composer/Repository/ComposerRepository.php`, `src/Composer/Downloader/FileDownloader.php`,
`src/Composer/Util/{AuthHelper,Zip,Url,Platform}.php`, `src/Composer/Util/Http/{CurlDownloader,ResponseWarnings}.php`,
`src/Composer/Package/Loader/{ArrayLoader,ValidatingArrayLoader}.php`, `src/Composer/Policy/CooldownPolicyConfig.php`,
`src/Composer/FilterList/ComposerRepositoryFilterInformation.php`, `src/Composer/Repository/Vcs/*Driver.php`, `doc/…`), of
composer/semver 3.6.0 (`src/VersionParser.php`, `src/Comparator.php`, the version Composer 2.11.4 locks) or of composer/metadata-minifier
1.0.1; [V-live] one request to the upstream named, on 2026-12-18; [V-run] Composer 2.11.4 in the image `composer:2.11.4` (PHP 8.5.14), run on
2026-12-18 against a stand-in repository that logged every request and answered as this page specifies; [I] inferred, proven by the test
the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| Composer reads `<repo>/packages.json` first; with a `metadata-url` it reads one document per package, `%package%` replaced by the name in lower case, and `<name>~dev.json` only when the stability settings admit dev versions; it skips platform packages (`php`, `ext-*`, `lib-*`) and asks nothing else | [V-doc] `ComposerRepository.php`; [V-run] | R-COMPOSER-002, R-COMPOSER-005 |
| A URL of the root document that starts with `/` is resolved against the scheme and host of the repository URL, not its path; a `dist.url` is used as written and must be absolute | [V-doc] `canonicalizeUrl`, `ArrayLoader.php` | R-COMPOSER-002, R-COMPOSER-006 |
| A per-package document is revalidated with `If-Modified-Since` (the `Last-Modified` of the previous answer), never `If-None-Match`; `304` keeps the cached document; `404` is an absent package and costs nothing more | [V-doc] `asyncFetchFile`; [V-run] | R-COMPOSER-005 |
| A document marked `"minified": "composer/2.0"` is expanded by composer/metadata-minifier: each version lists only what differs from the one before, `"__unset"` removes a key | [V-doc] `MetadataMinifier::expand` | R-COMPOSER-005, Q-COMPOSER-3 |
| The dist cache key is the SHA-1 of the dist URL: a URL must name one content for ever | [V-doc] `FileDownloader.php` | R-COMPOSER-006, Q-COMPOSER-6 |
| A non-empty `shasum` is checked as the SHA-1 of the downloaded file: "The checksum verification of the file failed (downloaded from …)"; an empty one checks nothing | [V-doc] `FileDownloader.php`; [V-run] | R-COMPOSER-006, R-COMPOSER-016 |
| The repository's credentials go to a dist URL of the same origin (host and port) only | [V-doc] `FileDownloader.php`, `Url::getOrigin` | R-COMPOSER-007 |
| `composer.lock` records each version's `dist` as served (Quader's absolute URL, `reference`, `shasum`); `composer install` from a lock downloads those URLs and reads no metadata | [V-run] | R-COMPOSER-006, R-COMPOSER-023 |
| `auth.json` (`http-basic` keyed by `host:port`, or `bearer`) is sent before any `401`: `Authorization: Basic …` or `Bearer <token>` on every request to the host | [V-run] | R-COMPOSER-007 |
| A `401` without stored credentials: an interactive Composer asks `Username:` and a hidden `Password:` and, with `store-auths` at its default `prompt`, offers to store them in the global `auth.json`; a non-interactive one stops with "The '<url>' URL required authentication (HTTP 401). You must be using the interactive console to authenticate" | [V-doc] `AuthHelper.php`; [V-run] | R-COMPOSER-007, R-COMPOSER-024 |
| `secure-http` is `true` by default: an `http` repository URL stops Composer with "Your configuration does not allow connections to http://…" | [V-doc] `Config.php`, `doc/06-config.md`; [V-run] | R-COMPOSER-007 |
| An error answer is shown as "The "<url>" file could not be downloaded (HTTP/1.1 <status>)", followed by the first 200 bytes of a body of `Content-Type: application/json`, or by its `warning` member when it has one; a `problem+json` body is not shown | [V-doc] `CurlDownloader::failResponse`, `isJsonResponse`, `ResponseWarnings.php` | R-COMPOSER-008, Q-COMPOSER-9 |
| `preferred-install` is `dist` by default; with `source` or `--prefer-source` and no `source` in the metadata Composer installs the `dist`; the fallback from a failed `dist` to `source` is off by default (`source-fallback: false`) | [V-doc] `Config.php`, `doc/06-config.md`; [V-run] | R-COMPOSER-015, Q-COMPOSER-18 |
| `security-advisories` of the root document: with an `api-url` Composer posts the names as form fields numbered by PHP's `http_build_query`, `packages[0]=<name>&packages[1]=…` (Composer 2.10.2, logged 2026-12-19 [V-run]), at most 500 names a request, and reads `{"advisories": {"<name>": [ … ]}}`; an entry with `title`, `sources` and `reportedAt` is a full advisory (`advisoryId`, `packageName`, `remoteId`, `affectedVersions` as a Composer constraint, `cve`, `link`, `severity`) | [V-doc] `getSecurityAdvisories`, `PartialSecurityAdvisory::create`; [V-run] | R-COMPOSER-021 |
| packagist.org's `POST api/security-advisories/` (one request, 2026-12-19): `200`, `application/json`, `cache-control: no-cache, private`; the keys of an entry in the order `advisoryId` (`PKSA-…`), `packageName`, `remoteId`, `title`, `link`, `cve`, `affectedVersions` (alternatives joined with `\|`), `source`, `reportedAt`, `composerRepository`, `severity`, `sources`; a name without advisories is absent. Trimmed copy: [packagist-security-advisories.json](../../../internal/formats/composer/testdata/packagist-security-advisories.json) | [V-live] | R-COMPOSER-021 |
| Composer 2.10.2's `composer audit --locked` read Quader's rendering of four kinds of record (a `GHSA-` with four ranges, a `DRUPAL-`, a `MAL-` with `*`, explicit versions as `==V`) from a local server and listed each affected locked version (2026-12-19) | [V-run] | R-COMPOSER-021, Q-COMPOSER-44 |
| `policy.advisories.block` is `true` by default: an update leaves out every version an advisory affects ("these were not loaded, because they are affected by security advisories"); `composer audit` lists the advisories of the installed versions, and runs after every `update` and `install` | [V-doc] `doc/06-config.md`; [V-run] | R-COMPOSER-021 |
| `filter` of the root document with `metadata: true` makes Composer read each package document's `filter` member; `policy.malware.block` is `true` by default and blocks the versions a list names, also on `install` | [V-doc] `ComposerRepositoryFilterInformation.php`, `getFilter`, `doc/06-config.md` | R-COMPOSER-022 |
| A `policy.cooldown` refuses a version of a Composer repository without `published-time` with an error, unless the repository sets `require-published-time: false` | [V-doc] `CooldownPolicyConfig.php` | R-COMPOSER-005, R-COMPOSER-015 |
| An archive's `composer.json` is the one at the archive's root, else the one in its only top-level directory, ignoring `__MACOSX`, `.DS_Store` and the like; more than one top-level entry without a root `composer.json` is an invalid archive; extracting a zip with one top-level directory installs its contents | [V-doc] `Zip::locateFile`, `Platform::isMetadataPath`; [V-run] | R-COMPOSER-010 |
| A package name matches `^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]\|-{1,2})?[a-z0-9]+)*$`, is lower case, does not end in `.json`, and neither part is a reserved device name (`nul`, `con`, `com1`, …) | [V-doc] `ValidatingArrayLoader::hasPackageNamingError` | R-COMPOSER-003 |
| `composer repo add <name> composer <url>` and `composer repo disable packagist.org` write the repository and `{"packagist.org": false}` into `composer.json` | [V-run] | R-COMPOSER-024 |
| The version-control drivers write `dist` URLs: GitHub `https://api.github.com/repos/<o>/<r>/zipball/<ref>`, GitLab `<api>/repository/archive.zip?sha=<ref>`, Bitbucket `https://bitbucket.org/<o>/<r>/get/<ref>.zip`, Forgejo `<api>/archive/<ref>.zip` (`forgejo-domains` defaults to `codeberg.org`), each with an empty `shasum`; the generic Git, Mercurial and Subversion drivers write none | [V-doc] `src/Composer/Repository/Vcs/*Driver.php` | R-COMPOSER-015, R-COMPOSER-016 |
| repo.packagist.org's `packages.json`: `packages: []`, `metadata-url` `https://repo.packagist.org/p2/%package%.json`, `providers-url` without `provider-includes`, `notify-batch`, `search` and `list` on packagist.org, `security-advisories` `{metadata: true, api-url: https://packagist.org/api/security-advisories/}`, `filter` `{metadata: true, lists: {malware: {enabled: true}}, summary-url}`, `warning`; `cache-control: public, max-age=900`, `Last-Modified` | [V-live] | R-COMPOSER-014, R-COMPOSER-018 |
| repo.packagist.org's `p2/monolog/monolog.json`: minified, 86,451 bytes, 93 versions, 228,192 bytes expanded; each version with `source` (GitHub, `.git`) and `dist` (`api.github.com/…/zipball/<sha>`, `shasum` empty), `published-time`, `time`, `support`, `funding`; a document-level `security-advisories` of partial advisories; `~dev.json` 9,602 bytes, `dev-main` with `default-branch` and a branch alias; `If-Modified-Since` `304`; an unknown package `404 text/html` of 35 bytes. The largest read: `laravel/framework` 1,032,331 bytes minified, 7,469,525 expanded | [V-live] | R-COMPOSER-005, R-COMPOSER-014 |
| An `api.github.com` zipball answers `302` to `codeload.github.com`, which serves `application/zip` (218,887 bytes for one monolog commit, the same SHA-1 on two fetches, one top-level directory `Seldaek-monolog-e371dd2/`); the two requests left `x-ratelimit-used: 0`. A gitlab.com archive (`…/repository/archive.zip?sha=<ref>`) answered `200 application/zip` directly | [V-live] | R-COMPOSER-016, H-4210, H-4213 |
| packages.drupal.org/8: `metadata-url` `/files/packages/8/p2/%package%.json` (host-relative), `available-package-patterns: ["drupal/*"]`, `search`, `security-advisories` `{metadata: true, api-url: …/8/security-advisories}`, a `warning` that Composer 1 is unsupported; `drupal/token` minified, 24 versions, `dist` on `ftp.drupal.org` (`token-8.x-1.18.zip`, `reference` `8.x-1.18`) with a SHA-1 `shasum`, `published-time` | [V-live] | R-COMPOSER-016, R-COMPOSER-018 |
| Packagist's API documentation asks every client for a `User-Agent` header that includes `mailto=<address>`, so that its operators can write when the client's requests cause a problem, and says that blocking its address may otherwise be the only choice | [V-doc] packagist.org's API documentation, read on 2026-12-28 | R-COMPOSER-018 |
| wpackagist.org's `packages.json` has `providers-url` and yearly `provider-includes` and no `metadata-url`, `cache-control: no-cache` | [V-live] | Q-COMPOSER-22 |
| OSV's ecosystem `Packagist`: `all.zip` of 11,594,873 bytes, 7,651 records: 6,718 `GHSA-`, 932 `DRUPAL-` (837 of them under the ecosystem `Packagist:https://packages.drupal.org/8`, 95 under `Packagist`), 1 `MAL-`; ranges `ECOSYSTEM` (14,017), `SEMVER` (94), explicit `versions[]`; every `DRUPAL-` record links `https://www.drupal.org/sa-<rest of its id in lower case>`; its source repository, DrupalSecurityTeam/drupal-advisory-database, states the MIT licence | [V-live] | R-COMPOSER-026, Q-COMPOSER-26 |

## The format

### R-COMPOSER-001 · The Composer format and its descriptor
Priority: **P2** · Covers: PKG-COMPOSER-001

Status: **Built** (the format registered with the class `local`, the display name, `protocolBasePath`, the subject
`name`, claims and the ownership check, the raw deploy and the screen's upload (`RawDeployer`, `ScreenPublisher`), the store port and
`FetchLeadFile`, [format.go](../../../internal/formats/composer/format.go), kit `TestR_COMPOSER_001_Conformance` for the class `local`;
the class `remote` with the presets, the probe path, the periods, `ChecksumRequireUnsupported`, the probe, the catalogue's
lookup and the download unit, `remoteFacts` of [remote.go](../../../internal/formats/composer/remote.go), the kit for both classes;
the deprecation subject `package`, [deprecate.go](../../../internal/formats/composer/deprecate.go); the ecosystem; the runtime PHP and the README as wiki content (`Wiki`); the remote adapter's `FillInspector` and `FillStreamer`, [remote_fill.go](../../../internal/formats/composer/remote_fill.go), and the mark `composer.unread`; the class `virtual` with its
adapter, `virtualFacts` of [virtual.go](../../../internal/formats/composer/virtual.go), `composer` among `VirtualFormatName` of the API, the
kit's merge, unit `TestR_REPO_065_WhatAProbeOfComposerIsThroughAVirtualRepository`; `clients`,
[setup.go](../../../internal/formats/composer/setup.go)).

- **The format** `composer` (Q-COMPOSER-1): repositories of the classes `local`, `remote` and `virtual`, served at
  `/api/composer/<p>/<r>/`, for Composer 2 (Q-COMPOSER-2). Composer 1's provider files are neither served nor read; a Composer 1 client
  reads nothing of a Quader repository.
- **The descriptor** declares: the display name **Composer**, the ecosystem name `Packagist` of OSV (R-COMPOSER-026), the probe path
  `packages.json` (R-COMPOSER-018), the presets of R-COMPOSER-018, the checksum algorithm SHA-1 for a `dist` and `ChecksumRequireUnsupported` (R-COMPOSER-016), the upload
  route of R-COMPOSER-009 for the raw deploy (`RawDeployer`, [rawdeploy.go](../../../internal/formats/rawdeploy.go) [V]) and the screen's
  upload (`ScreenPublisher`, [view.go](../../../internal/formats/view.go) [V]), the deprecation subject `package` (R-COMPOSER-012), no
  signature (R-COMPOSER-028) and the runtime PHP (R-COMPOSER-026).
- **The package and its versions**: a package is a name of R-COMPOSER-003; a version is a version of R-COMPOSER-004 within it, unique by its
  normalized form.
- **Covers** the catalogue's three classes; Composer 1 locals of PKG-COMPOSER-001 are not offered (Q-COMPOSER-2): Packagist ended Composer 1
  on 2025-09-01 (the catalogue), Drupal's registry warns that Composer 1 is not supported [V-live], and the catalogue's own window for a
  Composer 1 local ends in December 2026.

Acceptance criteria:

- Kit `TestR_COMPOSER_001_Conformance`: the descriptor, the three classes, the routes of R-COMPOSER-002 answered in each class.

### R-COMPOSER-002 · The repository URL, `packages.json` and the routes below it
Priority: **P2** · Covers: PKG-COMPOSER-002

Status: **Built** (every route declared, [routes.go](../../../internal/formats/composer/routes.go), `packages.json`
of a local, [root.go](../../../internal/formats/composer/root.go), and the archive's routes; integration `composerlocal`; a
remote's `packages.json` with the upstream's filter lists, its documents and archives,
[handlers_remote.go](../../../internal/formats/composer/handlers_remote.go), integration `composerremote`; the advisories'
route and the root document's `security-advisories` (R-COMPOSER-021); a virtual's `packages.json`, documents, archives and
upload, [virtual.go](../../../internal/formats/composer/virtual.go), integration `composervirtual`).

| Route below `<repo>/` | Method | Answer |
|---|---|---|
| `packages.json` | `GET`, `HEAD` | The root document (below) |
| `p2/<name>.json`, `p2/<name>~dev.json` | `GET`, `HEAD` | A package's metadata document of its tagged or its dev versions (R-COMPOSER-005) |
| `<name>/<version>.zip` | `GET`, `HEAD`; `PUT` | A local version's archive (R-COMPOSER-006); its upload (R-COMPOSER-009) |
| `dist/<name>/<version>/<token>.<type>`, `dist/<name>~dev/<version>/<token>.<type>` | `GET`, `HEAD` | A remote version's archive, of a tagged or a dev version (R-COMPOSER-006, R-COMPOSER-016, Q-COMPOSER-36, Q-COMPOSER-55) |
| `api/security-advisories` | `POST`; `GET` with the same fields in the query | The advisories of the names asked (R-COMPOSER-021, Q-COMPOSER-34) |

- **The root document** (Q-COMPOSER-5) is JSON:

```json
{
  "packages": [],
  "metadata-url": "https://quader.example.com/api/composer/acme/composer-all/p2/%package%.json",
  "security-advisories": {"metadata": false, "api-url": "https://quader.example.com/api/composer/acme/composer-all/api/security-advisories"},
  "filter": {"metadata": true, "lists": {"malware": {"enabled": true}}}
}
```

  `security-advisories` stands while the repository answers advisories (R-COMPOSER-021); `filter` only on a remote whose upstream
  announces filter lists and on a virtual over such a remote (R-COMPOSER-022). No `notify-batch`, `search`, `list`, `providers-api`,
  `available-packages`, `providers-url` or `provider-includes` (Q-COMPOSER-5, Q-COMPOSER-30), so `composer search` and
  `composer show --available` find nothing; Quader's own search does (R-API-062). Every URL Quader writes is absolute, from the
  URL the installation or the Bastion is reached under, as every format's rendered address (R-COMPOSER-028).
- **Paths of three or four segments** are told apart by their shape alone: a local archive has three segments and ends in `.zip`, a remote
  archive starts with `dist/` and has four, a document starts with `p2/` and ends in `.json`; a vendor called `p2`, `dist` or `api` does not
  collide (Q-COMPOSER-6).
- `packages.json` on the raw path `/files/<p>/<r>/packages.json` is no Composer document: the raw path serves stored files only (the
  catalogue's note).
- The reindex of R-REPO-016 answers `405` for the format: every document is rendered from rows when it is asked (R-COMPOSER-005), so there
  is nothing to calculate again (PKG-COMPOSER-006's "recalculate").

Acceptance criteria:

- Integration (`composerlocal`): `packages.json` of each class names the repository's own `metadata-url`, `api-url` and no other member;
  the paths `p2/acme/dist.json`, `dist/acme/dist/1.0.0.zip` and `acme/dist/1.0.0.zip` reach three different handlers.

### R-COMPOSER-003 · Package names
Priority: **P2** · Covers: PKG-COMPOSER-002

Status: **Built** (the rule, the platform packages and the bound,
[names.go](../../../internal/formats/composer/names/names.go), `422 composer_invalid_name`, unit `TestR_COMPOSER_003_*`; the
refusal at an upload, the lower-case path of the documents and the archives, kit `TestR_COMPOSER_001_Conformance`; a
remote's names, a document of a name outside the rule `404` before any upstream request, an entry of another name left out and
counted, [rewrite.go](../../../internal/formats/composer/rewrite.go), unit `TestR_COMPOSER_003_ARemoteAsksNoDocumentOfANameOutsideTheRule`,
`TestR_COMPOSER_015_ARemotesDocumentServesEveryArchiveOnQuader`).

- **Composer's rule** (Q-COMPOSER-7): `<vendor>/<package>` matching
  `^[a-z0-9]([_.-]?[a-z0-9]+)*/[a-z0-9](([_.]|-{1,2})?[a-z0-9]+)*$`, at most 214 bytes [I: the bound of an npm name, which Packagist does
  not state], not ending in `.json`, neither part a reserved device name; Composer's own check [V-doc]. An upload of a name with an
  upper-case letter is refused with the name Composer suggests in lower case.
- **The name in lower case is the package**: Composer asks in lower case [V-doc], Packagist answers an upper-case path as well [V-live];
  Quader answers `p2/<name>.json` for the lower-case name only and `404` for any other spelling, which Composer never sends.
- A name a remote's upstream serves outside the rule is left out of the remote's answers with its versions and counted (R-COMPOSER-015).

Acceptance criteria:

- Unit (`composer/names`): Composer's valid and invalid names of `ValidatingArrayLoaderTest` as a table, the reserved names, `.json`, the
  suggestion for `Acme/HelloWorld`.
- Unit (`composer`): a remote answers `404` for a document or an archive of an upper-case, a `~DEV` or a malformed name and asks its
  upstream nothing.

### R-COMPOSER-004 · Versions, constraints and their order
Priority: **P2** · Covers: PKG-COMPOSER-002

Status: **Built** ([version.go](../../../internal/formats/composer/semver/version.go),
[parse.go](../../../internal/formats/composer/semver/parse.go), [constraint.go](../../../internal/formats/composer/semver/constraint.go),
[phpcompare.go](../../../internal/formats/composer/semver/phpcompare.go), `422 composer_invalid_version` and
`422 composer_invalid_constraint`, unit `TestR_COMPOSER_004_*`; the exposure, the dependencies, the runtime and the advisories use it in
their own packages).

A leaf `internal/formats/composer/semver` follows composer/semver 3.6.0 (Q-COMPOSER-8):

- **Normalization** (`VersionParser::normalize`): `v1.2` → `1.2.0.0`, `1.0.0-beta.1` → `1.0.0.0-beta1`, `1.0-RC2` → `1.0.0.0-RC2`,
  `1.2.3-p1` → `1.2.3.0-patch1`, date versions (`2026.12.18`), `dev-<branch>` kept, `<n>.x-dev` → `<n>.9999999.9999999.9999999-dev`; a
  version that does not normalize is no version. Stability: `stable`, `RC`, `beta`, `alpha`, `dev` (Composer's `VersionParser::parseStability`).
- **Order** (`Comparator`, PHP's `version_compare` over normalized versions as PHP 8.5.14 compares them, the PHP of the image
  `composer:2.11.4`, read in `ext/standard/versioning.c` of php-src's tag `php-8.5.14` [V-doc], a number past 64 bits by its digits,
  which earlier releases cut at 2^63-1): `dev` < `alpha` < `beta` < `RC` < release < `patch`.
  Quader orders a `dev-<branch>` below every numbered version and the branches among themselves by name (Composer gives them no order
  that matters: a branch matches only a constraint that names it [V-doc]); no cleanup rule relies on it (R-COMPOSER-026).
- **Constraints** (`VersionParser::parseConstraints`, `Constraint::matches`): `,` and space for *and*, `||` and `|` for *or*, `^`, `~`,
  `*` and `.*`, hyphen ranges, `@<stability>` flags and the inline alias `as`, read and matched as Composer does; used by the exposure's
  `range` (R-COMPOSER-027), the dependencies (R-COMPOSER-026), the runtime (R-COMPOSER-026) and the advisories' answer (R-COMPOSER-021).
- **Bounds**: a version at most 256 bytes and its normalized form too (`1A` followed by 250 zeros grows by `-alpha`), a constraint at
  most 1,024 bytes and 64 alternatives [I].

Acceptance criteria:

- Unit (`composer/semver`): composer/semver 3.6.0's `VersionParserTest` and `ComparatorTest` cases for normalize, stability, compare and
  `parseConstraints` copied as tables with their source named, with `ConstraintTest`'s, `MultiConstraintTest`'s and `SemverTest`'s; the
  bounds.

### R-COMPOSER-005 · A package's metadata documents
Priority: **P2** · Covers: PKG-COMPOSER-002, PKG-COMPOSER-006

Status: **Built** (the minifier and the expander, one entry at a time and bounded,
[minify.go](../../../internal/formats/composer/minify/minify.go), unit `TestR_COMPOSER_005_*`; a local's two documents
rendered from the rows through the rendition cache, gzip, `Last-Modified` and `304`, the bound of 20,000 versions at an upload,
[documents.go](../../../internal/formats/composer/documents.go), [dates.go](../../../internal/formats/composer/dates.go), unit
`TestR_COMPOSER_005_*` of the format, integration `composerlocal`; a local's `abandoned`; a remote's two
documents rendered from the stored upstream document with the held entries last,
[handlers_remote.go](../../../internal/formats/composer/handlers_remote.go), unit `TestR_COMPOSER_015_*`, integration `composerremote`;
a virtual's two documents rendered from the merge, [virtual.go](../../../internal/formats/composer/virtual.go), unit
`TestR_COMPOSER_019_*`, integration `composervirtual`; the bounds and the charge of what an upstream's document expands to,
unit `TestR_COMPOSER_005_TheVersionsOfAListAreBoundedTogether`, `TestR_COMPOSER_015_WhatADocumentUnfoldsToIsChargedWhereverItIsRead`).

- **Two documents per package**: `p2/<name>.json` lists the versions whose stability is not `dev`, `p2/<name>~dev.json` the `dev`
  ones (`dev-<branch>`, `<n>.x-dev`), each `{"minified": "composer/2.0", "packages": {"<name>": [ … ]}}`, the newest version first, as
  Packagist orders them (`3.14.0` first and `1.0.0-RC1` last of monolog's 93 [V-live]); a remote's document keeps its upstream's order, held entries
  last (R-COMPOSER-015). A name the repository holds answers `200` for both, an empty list where it has no version of that
  stability; a name it does not hold answers `404` with no body, before any upstream request a negative cache already answered
  (R-COMPOSER-017), and never a redirect.
- **Minified** (Q-COMPOSER-3): each version after the first carries only the keys that differ from the version before it, `"__unset"`
  for a key it lacks, as composer/metadata-minifier 1.0.1 writes it [V-doc]. Measured for `monolog/monolog` with `source` dropped and
  `dist` rewritten: 77,578 bytes minified against 219,417 expanded, 8,459 against 9,216 with gzip [I: computed on the live document].
  A read of the rows that starts over after a lost connection starts the document over.
- **Compressed** when the request's `Accept-Encoding` takes gzip, which Composer's sends (`deflate, gzip, br, zstd` [V-run]); the format
  renders, compresses and caches a document once per revision of its inputs (the rendition cache, `RenditionCache` of
  [host.go](../../../internal/formats/host.go) [V]); the platform's compression of JSON answers covers `/api/v1/` only
  ([answer_marks.go](../../../internal/api/v1/answer_marks.go) [V]).
- **`Last-Modified`** (Q-COMPOSER-4, Q-COMPOSER-15390): the second the database dated the document's bytes, one date for every replica, at
  least one second after the date of the different bytes served before them at the same path; the same bytes keep their date. A request whose
  `If-Modified-Since` is at or after that date answers `304`. Composer revalidates by date alone [V-doc].
- **A version's entry** is Composer's package array: for a local the keys of R-COMPOSER-015's local rule (Q-COMPOSER-15), for a remote the
  upstream's entry changed as R-COMPOSER-015 says; in every class `name`, `version`, `version_normalized`, `dist` (R-COMPOSER-006),
  `time` and `published-time` (RFC 3339; a local's the second its upload was stored, a remote's the upstream's), and `abandoned` while the
  package is deprecated (R-COMPOSER-012).
- **Bounds** (R-ARCH-028). A few bytes of a minified document can stand for a whole entry, so an upstream's document is bounded as expanded
  too (Q-COMPOSER-56); each entry is counted before it is built. A document past a bound answers `502`, and the failed download names
  Quader's bound (R-CUR-034):

  | Of an upstream's document | Bound | Key | Largest read [V-live] |
  |---|---|---|---|
  | its bytes | 64 MiB, the most a local, a remote and a virtual render | `upstream_document_bytes` | 1.03 MB (`laravel/framework`) |
  | its versions | 20,000, on an upload as well | `upstream_list_entries` | 2,588 (`aws/aws-sdk-php`) |
  | one entry, as read and as expanded | 1 MiB | `upstream_entry_bytes` | – |
  | the members of all entries as expanded | 1,000,000 | `upstream_document_values` | 50,803 (`aws/aws-sdk-php`) |
  | the text of all entries as expanded | 64 MiB | `upstream_document_bytes` | 7.48 MB (`laravel/framework`) |

  A local's document is rendered row by row, one entry in memory at a time. A remote's and a virtual's hold the entries of the whole
  document, charged to the replica's memory guard before they are built (R-ARCH-005). The document Quader writes is at most 64 MiB in
  every class, refused past it with a sentence that names the package and the bound, and charged as it grows until it is sent
  (Q-COMPOSER-28910). Without room the answer is `503 server_busy`. A local does not sum its entries as expanded: a package whose versions
  unfold to more than 64 MiB is served by the local and refused by a remote in front of it. A remote writes its own `dist` into an entry
  it read, so an entry read at its bound can be longer as the remote serves it; a remote in front of that remote then refuses the package.
  A version copied out of a remote is held to the upload's bound of an entry (R-COMPOSER-010).

Acceptance criteria:

- Unit (`composer`): the renderer over rows: the two documents split by stability, the order, minified output that composer/metadata-minifier's
  expand of a fixture turns back into the entries (vectors from its tests), the date rule on two replicas over one store
  (`TestR_COMPOSER_005_TwoReplicasDateADocumentAlike`: a change within the second is dated a second later, the same bytes keep their date),
  `304` at and after the date; a small minified document whose versions together pass the bound of
  members or of text refused at the entry that passes it; no class renders a document larger than a remote reads
  (`TestR_COMPOSER_005_ADocumentIsNoLargerThanARemoteReads`); each writer's document past 64 MiB refused with its sentence, and what it writes
  charged, without room `503`.
- Integration (`composerlocal`): an unknown name `404` for both documents; a held name with only tagged versions answers `~dev` with an
  empty list; `Accept-Encoding: gzip` answers gzip; `If-Modified-Since` of the answer's date `304`, after an upload `200` with a later date;
  a date moved in the table is the answer's, the change after it a second later, and a new date deletes those older than 30 days.

### R-COMPOSER-006 · The `dist` entry and Quader's archive addresses
Priority: **P2** · Covers: PKG-COMPOSER-006, PKG-COMPOSER-007

Status: **Built** (a local's `dist` and its archive, [dist.go](../../../internal/formats/composer/dist.go),
[handlers_local.go](../../../internal/formats/composer/handlers_local.go), integration `composerlocal`; the archive's route fact
for a signed link, `ClientDigest` of [routes.go](../../../internal/formats/composer/routes.go), R-STOR-071's row; a remote's
`dist`, its token (`tokenOf` of [dist.go](../../../internal/formats/composer/dist.go)) and the address of a dev version (Q-COMPOSER-36),
unit `TestR_COMPOSER_006_ARemotesArchiveIsAddressedByItsReference`, integration `composerremote`; a virtual's `dist`, the
member's address on the virtual's, [virtual.go](../../../internal/formats/composer/virtual.go), integration `composervirtual`;
the version's segment, `versionSegment` of [dist.go](../../../internal/formats/composer/dist.go), Q-COMPOSER-55).

- **Every `dist` a client reads names Quader** (Q-COMPOSER-6; the owner's rule that no answer sends a client outside Quader for an
  artifact's bytes, [decisions.md](../../projektplan/decisions.md)):

| Class | `url` | `type` | `reference` | `shasum` |
|---|---|---|---|---|
| Local | `<repo>/<name>/<version>.zip` | `zip` | the SHA-1 of the archive, in hexadecimal | the SHA-1 of the archive |
| Remote | `<repo>/dist/<name>/<version>/<token>.<type>`, of a dev version `<repo>/dist/<name>~dev/<version>/<token>.<type>` (Q-COMPOSER-36): `<version>` is the entry's `version` as written and `<token>` the upstream's `reference`, each where it is 1 to 128 characters of `[A-Za-z0-9._-]` starting with a letter or digit, else `h-` and the first 40 hexadecimal digits of the SHA-256 of the version or of the upstream's `dist.url` (Q-COMPOSER-55) | the upstream's, `zip` or `tar` (H-4220) | the upstream's | the upstream's when it gave one; once Quader stores the archive, the SHA-1 of the stored archive (Q-COMPOSER-21) |
| Virtual | the member's address with the virtual's `<repo>` | as the member's | as the member's | as the member's |

- **One URL, one content, one version**: Composer keys its cache by the URL [V-doc]; a local version's archive never changes
  (R-COMPOSER-011), and a remote's token changes with the upstream's `reference`, so a moved dev branch gets a new URL (R-COMPOSER-016).
  Two versions of one upstream archive (two tags on one commit) have two addresses, so a request names the version it is decided for
  (Q-COMPOSER-55).
- **`composer.lock` keeps the URL** [V-run]: a lock written through the virtual repository installs through it; the repository's address
  is part of every lock, as Packagist's `api.github.com` addresses are part of a lock written against Packagist.
- `GET` of an archive answers `application/zip` (a `tar` `application/x-tar`) with `Content-Length`, a strong `ETag` of the SHA-256,
  `Cache-Control: private, max-age=31536000, immutable` and the core's `Content-Disposition` of every file,
  `attachment; filename*=UTF-8''<version>.<type>`: the path's last segment, which the core sets and a
  format does not (R-ARCH-007, [storage.md](../storage.md) R-STOR-012).
- **A signed link** (R-STOR-071) may answer a local's archive at another origin: Composer checks the bytes against the `dist`'s `shasum`
  and follows a redirect itself, dropping `Authorization` at another origin [V: `FileDownloader` and
  `AuthHelper::stripCredentialHeadersOnRedirect` of Composer 2.11.4]. The `dist` route of a remote declares no client digest: its entry
  states the stored archive's SHA-1 only once the remote stored the archive, and a `composer.lock` written before keeps the upstream's
  `shasum`, empty for every archive of a version-control host.

Acceptance criteria:

- Unit (`composer`): the token of a 40-hexadecimal reference, of `8.x-1.18`, of `trunk/@123` (hashed), of a reference of 129 characters;
  the version's segment of `1.18.0`, `dev-main` and `dev-feature/x` (hashed).
- Integration (`composerlocal`): the `dist` of an uploaded version names `<repo>/acme/hello/1.0.0.zip` with the archive's SHA-1 as
  `reference` and `shasum`, and the archive answers with those bytes.

### R-COMPOSER-007 · Credentials and the `401`
Priority: **P2** · Covers: PKG-COMPOSER-003

Status: **Built**: both credentials and the challenge are the platform's on every route of the format, the `401` in the
body of R-COMPOSER-008, [errors.go](../../../internal/formats/composer/errors.go); integration `composerlocal`.

- **Two forms, both the platform's** (Q-COMPOSER-10): `Authorization: Basic base64(<any user>:<token>)` (Composer's `http-basic`) and
  `Authorization: Bearer <token>` (Composer's `bearer`), read by the authentication stage as on every route (R-AUTH-001); a password is
  never a Basic password (R-AUTH-001). No form of Composer's own is added. Both proven by Composer [V-run].
- **The `401`**: a private repository answers a request without a credential `401` with `WWW-Authenticate: Basic realm="quader"`, the
  challenge of every format's routes (R-AUTH-002), and the body of R-COMPOSER-008 with R-AUTH-002's code; an interactive Composer then asks for a user name and the
  token as password and offers to store them (R-COMPOSER-024) [V-doc].
- **HTTPS**: Composer refuses `http` by default (`secure-http`) [V-run]; the setup never offers `secure-http: false` (R-COMPOSER-024).
- **Same origin**: every `dist` a client reads is on the repository's origin (R-COMPOSER-006), so Composer sends the credential with every
  download [V-doc]; nothing Quader writes names a credential in a URL.
- A public repository (R-AUTHZ-033) answers reads without a credential; an upload needs one.

Acceptance criteria:

- Integration (`composerlocal`): a private repository: no credential `401` with the Basic challenge; Basic with the token as password and
  any user name `200`; Bearer `200`; a wrong token `401`; a public repository's documents and archives without a credential `200`, its
  upload `401`.

### R-COMPOSER-008 · Errors in Composer's form
Priority: **P2** · Covers: PKG-COMPOSER-002

Status: **Built**: [errors.go](../../../internal/formats/composer/errors.go), the codes `composer_archive_mismatch`,
`composer_version_exists` and `composer_too_many_versions`; unit `TestR_COMPOSER_008_EachStatusAnswersInComposersShape`, integration
`composerlocal`.

- **Shape** (Q-COMPOSER-9): an error on a Composer route answers `Content-Type: application/json` and `{"error": "<detail>", "code":
  "<code>"}`, the body of the Bastion's shape `npm` ([bastion.go](../../../internal/formats/catalog/bastion.go) `ShapeNPM` [V]); Composer
  prints its status line and the body's first 200 bytes [V-doc], so the detail is a sentence that names the cause first.
- **The absent package** answers `404` without a body (R-COMPOSER-005); an absent archive, version or route `404` with the body.
- **Statuses**: `400 malformed_request` (a request Composer would not send), `401` (R-COMPOSER-007), `403` (an action the caller may not
  take, a version the delivery rules hold back, the malware gate), `404`, `405` (an upload to a remote, or to a virtual without a deploy
  target), `409` (R-COMPOSER-011), `413` (an archive over the bound), `422` (an archive R-COMPOSER-010 refuses), `429` with `Retry-After`
  (the platform's limits; Composer waits up to 60 s and retries three times [V-doc]), `502` and `503` (R-COMPOSER-017).

Acceptance criteria:

- Unit (`composer`): each status's body and type. Integration (`composerlocal`): a refused upload prints Quader's detail in Composer's
  error, checked on the body Composer reads (the first 200 bytes).

## The local class

### R-COMPOSER-009 · Uploading a version
Priority: **P2** · Covers: PKG-COMPOSER-005

Status: **Built** ([upload.go](../../../internal/formats/composer/upload.go),
[hooks.go](../../../internal/formats/composer/hooks.go), the table `composer_versions` (migration 00312) and its data port
[store.go](../../../internal/formatdata/composer/store.go); integration `composerlocal`; the `405` of an upload to a remote;
the upload through a virtual repository, R-COMPOSER-020, integration `composervirtual`; the screen's dialog with
its version field, R-COMPOSER-025).

Composer has no publish command (the catalogue). A version gets into a local repository by its archive (Q-COMPOSER-11):

- **`PUT <repo>/<name>/<version>.zip`** with the archive as the body (`curl --upload-file`), `deploy` on the name; the path's `<name>` and
  `<version>` name the version. Answers: `201` with `{"name": …, "version": …, "dist": {…}}`, the entry's `dist` (R-COMPOSER-006); the same
  bytes again `200` (R-COMPOSER-011).
- **The raw deploy** `PUT /files/<p>/<r>/<name>/<version>.zip` is the same upload (`RawDeployer` [V]), as Go's module zips
  ([go.md](go.md) R-GO-006); any other raw path in a Composer repository is refused `422` naming the path the archive goes
  to, and answers the memory guard's `503 server_busy` where the replica has no room to read the archive
  (`TestR_COMPOSER_009_ADeployAtAnotherPathThatHasNoRoomIsNoRefusal`).
- **The screen's upload** (`ScreenPublisher` [V]) takes the archive alone: the name from its `composer.json`, the version from its
  `version` member or, where it has none, from the field the screen asks for with the dialog's other fields (R-COMPOSER-025).
- **The version**: the path's, normalized by R-COMPOSER-004; a `composer.json` that names a `version` must name the same normalized
  version, else `422`; a version of stability `dev` is refused `422` (Q-COMPOSER-13), and a team that installs a branch of its own package
  keeps a `vcs` repository for it. The `name` of `composer.json` must be the path's name, else `422`.
- **What is stored**: the archive as an item at `<name>/<version>.zip`, the version row with the entry of R-COMPOSER-015's local rule, and
  the package's revision that changes its documents. A virtual repository's upload goes to its deploy target (R-COMPOSER-020).
- **The shadowing check** (R-REPO-048): the first upload of a name a remote member of a virtual repository over the local serves is refused
  `403 shadows_remote_package` unless the caller holds `manage` (R-COMPOSER-018).

Acceptance criteria:

- Integration (`composerlocal`, archives of a few hundred bytes built in the test): an upload `201` and the version in both documents as
  its stability says; the raw path the same; a `composer.json` with another name `422`; with another version `422`; `dev-main` `422`; an
  upload without `deploy` `403`; to a remote `405`.

### R-COMPOSER-010 · What is read of an archive
Priority: **P2** · Covers: PKG-COMPOSER-005, PKG-COMPOSER-006

Status: **Built** (the read, [archive.go](../../../internal/formats/composer/archive/archive.go),
[entry.go](../../../internal/formats/composer/entry/entry.go), [check.go](../../../internal/formats/composer/entry/check.go),
[phpext.go](../../../internal/formats/composer/entry/phpext.go), `422 composer_invalid_archive`, unit `TestR_COMPOSER_010_*`;
the upload that reads it, [upload.go](../../../internal/formats/composer/upload.go), integration `composerlocal`).

- **A zip only** (Q-COMPOSER-12), read with the untrusted reader (`NewZipDeclared` of [zip.go](../../../internal/formats/untrusted/zip.go),
  R-ARCH-028): no two spellings of one name, no links, no encryption, store and deflate only, at most 200,000 entries, folders included, and
  32 MiB of their names ([Q-COMPOSER-15600](#q-composer-15600--an-archive-holds-at-most-200000-entries)), the sizes within its bounds. Nothing
  is extracted.
- **`composer.json`** is found as Composer finds it [V-doc]: at the archive's root, else in its only top-level directory, entries such as
  `__MACOSX/` and `.DS_Store` ignored; none, or more than one top-level entry without a root file, is refused `422` with Composer's
  sentence. A second spelling of the one found (`Composer.json` beside it) refuses the archive; one in another folder does not
  (Q-ARCH-1586). It is UTF-8 JSON of at most 1 MiB within R-ARCH-028's JSON bounds, an object, no key named twice in one object. Its
  entry as a document writes it, with `<`, `>` and `&` as six bytes each, must stay 4 KiB below 1 MiB, the most a remote reads of one entry
  (R-COMPOSER-005); a longer one is refused with `422 composer_invalid_archive`. Every
  refusal of this requirement, a bound of the untrusted reader included, is `422 composer_invalid_archive`.
- **Checked** (Composer's `ValidatingArrayLoader` [V-doc], Q-COMPOSER-33) on `version` and the members the entry keeps (Q-COMPOSER-15):
  the loader's errors refuse the archive naming each member in Composer's words (`name : must be present`, `require.acme/lib : invalid
  version constraint (…)`); its warnings drop what they name, as Packagist keeps such a package (a `homepage` that is no http(s) URL, a
  keyword outside its characters, a licence that is no string, a branch alias that is no numeric branch). `name` is R-COMPOSER-003's;
  `version`, when present, a string or an integer R-COMPOSER-004 normalizes; each name of `require`, `require-dev`, `conflict`,
  `provide` and `replace` of Composer's characters `[A-Za-z0-9_./-]`, never the package itself, no conflict with a package it replaces,
  with a constraint R-COMPOSER-004 reads or `self.version`; a link name outside Composer's name rule (`Acme/Lib`) is kept, as Composer
  only warns; `type`, `license`, `description`, `keywords`, `homepage`, `time`, `autoload`, `bin` (no `..` segment, no character a shell
  proxy cannot hold), `extra`, `authors`, `support`, `funding`, `suggest`, `include-path`, `php-ext`, `scripts`, `archive` and
  `autoload-dev` of the types Composer reads. A key the entry drops is not checked (`source`, `dist`, `transport-options`, `config`); a
  member whose value is `null` is left out.
- **The README** is read with it, at the upload and at a remote's fill (R-COMPOSER-025, Q-COMPOSER-7450).
- **Not checked**: what the code does, the autoload paths against the archive's files, `scripts` (Composer runs no dependency's scripts),
  the licence's text.

Acceptance criteria:

- Unit (`composer/archive`, `composer/entry`): a root `composer.json`; one in the only top-level directory beside `__MACOSX/`; two
  top-level entries without a root file refused; `Composer.json` beside `composer.json` refused, `Tests/Composer.json` not; a `composer.json` of 1 MiB + 1 byte refused; an
  archive of 10,001 entries read, one that declares 200,001 refused (Composer 2.11.4's `ZipTest` cases rebuilt
  in the test); each kind of bad member named (its `ValidatingArrayLoaderTest` providers as tables). Archives built in the test, under
  1 KB each.
- Unit (`composer`), the bound of an entry lowered: a longer entry refused and nothing stored
  (`TestR_COMPOSER_010_AnEntryTooLongForADocumentIsRefusedAtTheUpload`); the largest one admitted, with the longest name, version,
  replacement and address, read by a remote (`TestR_COMPOSER_015_ARemoteReadsWhatALocalRenders`).

### R-COMPOSER-011 · A version is uploaded once
Priority: **P2** · Covers: PKG-COMPOSER-005

Status: **Built** (a version once, the repeat and `1.2.0` against `v1.2.0`, checked before the archive is stored and
again under the package's lock, [upload.go](../../../internal/formats/composer/upload.go),
[hooks.go](../../../internal/formats/composer/hooks.go); the trashed version and the tombstone, `admitVersion` of
[upload.go](../../../internal/formats/composer/upload.go), also for a copy's target; unit
`TestR_COMPOSER_011_ATrashedOrDeletedVersionIsUploadedOnce`, integration `composerlocal`).

- **Once** (Q-COMPOSER-14): an upload of a normalized version the package holds answers `200` with the stored `dist` when its bytes are the
  stored archive's (a CI job that runs twice), else `409 composer_version_exists`. `1.2.0` and `v1.2.0` are one version: an upload of
  `v1.2.0` with the stored bytes answers `200` with the stored version's `dist`, and stores nothing at its own path.
- **A tombstone** keeps a deleted version's SHA-256 (R-STOR-019): its upload again answers `409` unless the bytes are the deleted
  archive's, which restores nothing and answers `409` naming the trash can (R-COMPOSER-013). A version in the trash can answers `409`
  naming the trash can for any bytes. Each is `composer_version_exists`, and a copy or move into the repository is refused with it.
- Every `composer.lock` that recorded a version's `shasum` stays true.

Acceptance criteria:

- Integration (`composerlocal`): the same bytes twice `201`, `200`; other bytes `409`; `v1.0.0` after `1.0.0` `409`; after a delete,
  other bytes `409`.

### R-COMPOSER-012 · Abandoned packages
Priority: **P2** · Covers: quader-only

Status: **Built** (a local's, [deprecate.go](../../../internal/formats/composer/deprecate.go), the table
`composer_abandoned` (migration 00314), rendered by [documents.go](../../../internal/formats/composer/documents.go); unit
`TestR_COMPOSER_012_*`, integration `composerlocal`; a remote's, the mark of the upstream's tagged versions' document
recorded at its fill (`OnFill` of [remote.go](../../../internal/formats/composer/remote.go)), unit
`TestR_COMPOSER_012_AnUpstreamsAbandonedIsTheRemotesMark`, integration `composerremote`).

- **Composer's `abandoned`** (`true`, or the name of the package to use instead) is the platform's deprecation of a package (R-API-085,
  Q-COMPOSER-16): the `Deprecator` of [deprecation.go](../../../internal/formats/deprecation.go) [V] with the subject `package`, no reasons,
  the alternate package as `abandoned`'s name, no message (Composer's metadata carries none). Set and cleared by the management operation
  of R-API-085 with `deploy` on the package. A version, a range, a message, reasons, an alternate version or the package itself as its
  replacement answer `422 validation_failed`; a name the repository does not hold `404`. The audit event is `package.metadata_changed`.
- **Shown** in the API's package list and filter (`deprecated=true`) and on each version (`deprecation` with `alternatePackage`), as every
  format's deprecation.
- **Rendered** into every version's entry of both documents while it stands; Composer's `composer audit` fails on abandoned packages by
  default (`audit.abandoned: fail` [V-doc]) and `policy.abandoned` can block them.
- **A remote** shows the upstream's `abandoned` as the version's deprecation (`DeprecationFinder`, R-API-085) and passes it in its entries
  (R-COMPOSER-015): each fill of a package's tagged versions' document records the mark its first entry, the newest, states in
  `composer_abandoned`, sets, changes or clears it, with no audit event, since no one in Quader changed it. A remote's mark is not set
  through the management operation (`422 not_applicable`, as every remote's).

Acceptance criteria:

- Integration (`composerlocal`): a package marked abandoned with `acme/new-hello` shows `"abandoned": "acme/new-hello"` in every version of
  both documents and the deprecation in the package list's filter; cleared, it shows none.

### R-COMPOSER-013 · Deleting, restoring, copying and moving a version
Priority: **P2** · Covers: quader-only

Status: **Built** (a local's, [delete.go](../../../internal/formats/composer/delete.go),
[copy.go](../../../internal/formats/composer/copy.go): the version row follows its archive in the transaction that removes, restores or
copies it; kit `TestR_COMPOSER_001_Conformance` (revision and copy checks), integration `composerlocal`; a remote's archive
deleted and its version promoted into a local, unit `TestR_COMPOSER_016_AFilledArchiveIsAVersionOfTheRemote`,
`TestR_COMPOSER_013_ARemotesVersionIsPromotedIntoALocal`, integration `composerremote`).

- **Delete** moves the archive and the version row to the trash can (R-STOR-019); the documents leave the version out from the next
  revision. **Restore** brings both back unchanged (the same `dist`, `reference` and `shasum`).
- **Copy and move** (R-STOR-015) take the version row with its entry, its README, its dates (Q-COMPOSER-35) and the archive; into a local the address
  becomes `<name>/<version>.zip` of the target with the same SHA-1 `reference`. A move leaves a tombstone in the source, so the version
  cannot be moved back there. The target's checks are an upload's: its claim, the bound of 20,000 versions
  (`composer_too_many_versions`) and R-COMPOSER-011's once (`composer_version_exists`); the audit event names `copiedFrom`. A remote's stored version copied into a local keeps its entry but
  for `dist`, which the local writes, and `source` and `notification-url`, which no entry of Quader carries (a promotion of what a remote
  fetched). That entry has the bound of an upload's (R-COMPOSER-010), its `time` not counted; a longer one is not copied, with
  `422 composer_invalid_archive`. An archive the fill marked `composer.unread` is not copied (R-COMPOSER-016). What the entry says is not compared with the
  `composer.json` inside ([H-5049](../../security/file-transfer.md#h-5049--a-version-copied-out-of-an-npm-cargo-or-composer-remote-keeps-the-facts-its-upstream-stated)).
- **A remote's archive** deleted is gone for good (R-STOR-018, no trash can): the row that names it, found by the archive's SHA-256,
  becomes the version's tombstone, and the next request fetches and stores the archive again with the row live; the upstream decides
  its bytes, as at the first fetch. An earlier archive of a dev version, which the row no longer names, takes no row with it.
- A delete of the last version leaves the name answered `404`.

Acceptance criteria:

- Unit (`composer`), the bound of an entry lowered: a remote's version with a longer entry is not copied and nothing is stored; the
  longest one an upload admits is copied and read by a remote (`TestR_COMPOSER_013_ACopyOutOfARemoteIsHeldToTheEntrysBound`).
- Integration (`composerlocal`): delete, the documents without the version, restore with the same `shasum`; a copy to a second local
  serves the same bytes at its address.
- Integration (`composerremote`): a remote's archive deleted leaves the tombstone and is fetched again once; a remote's version copied
  into a local serves its entry without `source` and the same bytes at the local's address.

## The remote class

### R-COMPOSER-014 · A remote reads the upstream's `packages.json` and per-package documents
Priority: **P2** · Covers: PKG-COMPOSER-007, PKG-COMPOSER-009

Status: **Built** ([discovery.go](../../../internal/formats/composer/discovery.go), `UpstreamRequest` and `PrepareFill` of
[remote.go](../../../internal/formats/composer/remote.go), the store's remote side
[formatdata/composer/remote.go](../../../internal/formatdata/composer/remote.go), the purger of
[fixup/composer.go](../../../internal/backup/fixup/composer.go) and migration 00316 for R-REPO-067's purge; unit
`TestR_COMPOSER_014_ARemoteAsksTheAddressesItsUpstreamNames`, the kit's discovery cases, integration `composerremote` with the counting
stub [composerstub](../../../test/composerstub/stub.go)).

```mermaid
sequenceDiagram
    participant C as composer
    participant Q as Quader (composer-remote)
    participant P as repo.packagist.org
    participant G as api.github.com / codeload.github.com
    C->>Q: GET packages.json
    Q-->>C: 200, metadata-url and api-url of the remote
    Q->>P: GET packages.json (the discovery document)
    P-->>Q: metadata-url https://repo.packagist.org/p2/%package%.json
    C->>Q: GET p2/monolog/monolog.json
    Q->>P: GET p2/monolog/monolog.json (If-Modified-Since when stored)
    P-->>Q: 200, minified, 93 versions
    Q-->>C: 200, each dist on Quader, no source
    C->>Q: GET dist/monolog/monolog/e371dd2….zip
    Q->>G: GET repos/Seldaek/monolog/zipball/e371dd2…
    G-->>Q: 302 codeload.github.com, then 200 application/zip
    Note over Q: shasum checked where the upstream gave one; stored as an item
    Q-->>C: 200, the stored archive
```

- **The upstream URL** is a Composer 2 repository's URL, the path before `packages.json`, normalized with a last slash
  (`https://repo.packagist.org/`, `https://packages.drupal.org/8/`, another Quader's `<repo>/`) (Q-COMPOSER-17). The catalogue's separate
  "registry URL" and "upstream URL" (PKG-COMPOSER-007) are one URL: the upstream's metadata names every archive's address.
- **The discovery document** (`Discoverer`, [remote.go](../../../internal/formats/remote.go) [V]) is the upstream's `packages.json`, stored,
  revalidated under the metadata period and read for its `metadata-url` (required: a document without one answers `502`, and the
  connection test's hint names Composer 1, Q-COMPOSER-2), its `filter` (R-COMPOSER-022) and its `search` (R-COMPOSER-018). Each URL is resolved as Composer resolves it:
  absolute, or host-relative against the upstream URL's scheme and host [V-doc]. A `metadata-url` on a host that is neither the
  upstream's nor in `extraHosts` answers `502 foreign_host_denied`.
- **Addresses**: a package's documents are the `metadata-url` with `%package%` replaced by `<name>` and by `<name>~dev`; archives are the
  entries' `dist.url` (R-COMPOSER-016).
- **What a remote stores**: the upstream's documents as fetched (they are the input of every answer, R-COMPOSER-015); each archive as an
  item at `dist/<name>/<version>/<token>.<type>` or `dist/<name>~dev/<version>/<token>.<type>` (Q-COMPOSER-36); a version row with the upstream's entry as
  it came when its first archive is stored, so the screens and the cleanup see a remote's versions as a local's and a version the
  upstream drops stays served (R-COMPOSER-017). The purge of a
  restore that left the remote caches out removes the items, the stored documents, the version rows and the abandoned marks (R-BAK-008);
  the removal of a retired well-known upstream's repository removes the rows as well (R-REPO-067, migration 00316).
- **Credentials to the upstream** are the remote's (R-REPO-024): Basic or Bearer to the upstream's origin and to the hosts that receive
  them; another Quader takes the remote's `bearer`.
- **Who reads what is stored** is Quader's alone: an upstream's account decides only what the remote may fetch; once stored, a version is
  read by whoever the remote's members, visibility and grants allow ([CLAUDE.md](../../../CLAUDE.md), "A remote's restrictions end where
  the data is stored").

Acceptance criteria:

- Integration (`composerremote`, the counting stub `test/composerstub` serving a `packages.json`, two packages' documents and their
  archives on a second host): the root document and a package document twice, one upstream request each; an archive fetched from the
  second host once and then served without a request; a host-relative `metadata-url` resolved against the host; a `metadata-url` on a host
  outside `extraHosts` `502`; the purge of a restore leaves no row and the next read asks the upstream again.

### R-COMPOSER-015 · Remote: the document a client reads
Priority: **P2** · Covers: PKG-COMPOSER-004, PKG-COMPOSER-007, PKG-COMPOSER-011

Status: **Built** ([rewrite.go](../../../internal/formats/composer/rewrite.go),
[handlers_remote.go](../../../internal/formats/composer/handlers_remote.go), the counter
`quader_composer_remote_entries_left_out_total` of [metrics.go](../../../internal/formats/composer/metrics.go); unit
`TestR_COMPOSER_015_ARemotesDocumentServesEveryArchiveOnQuader`, `TestR_COMPOSER_015_ADocumentWithoutAnEntryQuaderReadsIsNone`;
`TestR_COMPOSER_015_ASmallDocumentThatUnfoldsPastTheBoundIsRefused`; the
kit's delivery and held cases, integration `composerremote` with the requests Composer sends).

The remote renders each document from the stored upstream document per request (the `Rewrite` of the remote adapter [V], R-REPO-043),
its versions expanded within the bounds of R-COMPOSER-005, and caches the rendition:

- **Expanded, changed, minified again**: the upstream's document is expanded (`composer/2.0`) or read as it is (not minified); for each
  version:
  - `dist.url` becomes Quader's address (R-COMPOSER-006), `dist.shasum` as R-COMPOSER-016 says; the upstream URL becomes a row of the
    remote's URL map (`DocumentNamedArtifacts`, [remote.go](../../../internal/formats/remote.go) [V]), the only address its archive is
    fetched from.
  - `source` is dropped (Q-COMPOSER-18): a client never clones from outside Quader, `--prefer-source` and `preferred-install: source`
    install the `dist` [V-run], and what a curation rule holds back cannot be fetched past it (PKG-COMPOSER-011).
  - A version without a `dist`, with a `dist` that is not `zip` or `tar`, or whose `dist.url` is not absolute `http` or `https` is left out
    and counted (Q-COMPOSER-18, H-4220): Composer could not install it through Quader and reports it as not found. A package on a generic
    Git, Mercurial or Subversion host, whose entries carry only a `source`, is such a one.
  - `notification-url` is dropped (Q-COMPOSER-19): Quader reports no download to the upstream.
  - Everything else stays as the upstream wrote it (Q-COMPOSER-19): `require` with its platform packages, `require-dev`, `conflict`,
    `provide`, `replace`, `suggest`, `autoload`, `extra` with `branch-alias`, `default-branch`, `abandoned`, `time`, `published-time`,
    `support`, `funding`, `homepage` and the other links the author wrote.
- **The document level**: `packages` of the one name; the upstream's `security-advisories` member is dropped (Quader answers advisories
  itself, R-COMPOSER-021); the upstream's per-package `filter` is kept (R-COMPOSER-022).
- **An entry Quader cannot read costs only its version**: an entry whose `name` is not the document's name, whose `version` does not
  normalize or whose stability is not its document's (a `dev` version in the tagged versions' document, Q-COMPOSER-36) is left out and
  counted; a document of which no entry is read is no document (`502`), and a stored one stays. A document whose entries are read but
  none has a `dist` Quader serves lists none (Q-COMPOSER-39). The counter
  `quader_composer_remote_entries_left_out_total{repo, reason}` counts each fill's left-out entries by reason: `name`, `version`,
  `stability`, `no_dist`, `dist_type`, `dist_url`.
- **Held versions** (R-REPO-079): the entries of the versions the remote stored that the upstream's document no longer lists are appended
  from their version rows, with R-REPO-079's mark on the screens; a client's `composer.lock` keeps installing them.
- **Delivery rules** (R-CUR-001) act on the name and the normalized version: a held-back version is left out and its archive answers
  `403 not_allowed_in_repository` without an upstream request.

Acceptance criteria:

- Unit (`composer`): over a stub document: `source` and `notification-url` gone, `dist` rewritten, a version without `dist`, a `phar` dist and
  a relative URL left out and counted, the document-level `security-advisories` gone and `filter` kept, a held version appended once, the
  output expanded equal to the input's other keys.
- Integration (`composerremote`): the requests Composer sends (the log of 2026-12-18 [V-run]): the rendered document has no `source`;
  a rule that holds back `1.1.0` leaves it out and answers its archive `403`.

### R-COMPOSER-016 · Remote: archives, their hosts and their checksums
Priority: **P2** · Covers: PKG-COMPOSER-007, PKG-COMPOSER-008

Status: **Built** (`BeforeArtifact` and `NamingDocument` of [remote.go](../../../internal/formats/composer/remote.go),
[hooks_remote.go](../../../internal/formats/composer/hooks_remote.go); `namesHeld` on `CommitEvent.Verified`;
an address per version, `archive` of [remote.go](../../../internal/formats/composer/remote.go); what the fill
reads of an archive, [remote_fill.go](../../../internal/formats/composer/remote_fill.go); a lost archive, `distVersion` of
[handlers_remote.go](../../../internal/formats/composer/handlers_remote.go), unit `TestR_REPO_025_ALostArchiveIsFetchedAgain`; unit
`TestR_COMPOSER_016_*`, the kit's checks 28 and 39, integration `composerremote` with the stub's archives behind a `302` to a second host).

- **The address is the entry's** (Q-COMPOSER-20): the remote fetches the upstream `dist.url` the URL map row holds, following redirects by
  R-REPO-039 (the credential to no other origin, `https` never to `http`, at most 5). An archive asked before its document (a lock after a
  purge) makes the engine fill the document its address names first, the tagged or with `~dev` the dev versions' (Q-COMPOSER-36), and
  read the map again; still none answers `404`.
- **Hosts**: a URL on a host that is neither the upstream's nor in `extraHosts` answers `502 foreign_host_denied` (R-REPO-043,
  Q-COMPOSER-20) until an administrator adds the host to `extraHosts`, as for a package on a self-hosted GitLab; the presets carry the hosts
  their archives are on (R-COMPOSER-018). No download provider or URL template is configured (PKG-COMPOSER-008):
  the metadata names the archive.
- **`shasum`** (Q-COMPOSER-21, R-REPO-041): an upstream `shasum` of 40 hexadecimal digits is the expected SHA-1 of the archive; under the
  default `verify-if-available` a difference answers `502 upstream_integrity_mismatch`, a security event and nothing stored. An empty
  `shasum` (every GitHub, GitLab and Bitbucket archive [V-doc]) announces nothing: the archive is stored with the digests Quader computes
  (H-4210). Once stored, the entry states the stored archive's SHA-1. `require`, which asks for a SHA-256 or stronger, is not applicable:
  the format declares `ChecksumRequireUnsupported` and a remote with it answers 422 with the reason `not_for_kind`, as Maven's (Q-MVN-32); `ignore` and
  `pass-through` act as R-REPO-041 says.
- **Immutables**: a stored archive never changes and is never fetched again (R-REPO-041), unless its object is lost: then the version is
  read from the package's document and the archive fetched as one that is not stored; where no document names it, the answer is the `503`
  of a lost file ([R-REPO-025](../repositories-and-proxy.md#r-repo-025--remote-request-path)). A dev branch that moved has a new `reference` and
  so a new address; the earlier archive stays stored and answers its own address, which older locks name (H-4216).
- **What a remote reads of an archive** (Q-COMPOSER-7450, Q-COMPOSER-7451): once, at the fill, a zip's README, within the bounds of an
  upload, while the zip streams to its client. Nothing in it refuses the fill.

  | The archive | Served | README | Copied into a local |
  |---|---|---|---|
  | a zip Quader's reader takes | yes | the one R-COMPOSER-025 names | yes |
  | a zip without a `composer.json` where Composer looks | yes | none | yes |
  | a zip the reader refuses, its `composer.json` spelled twice or too large among them | yes | none | no: it carries `composer.unread` (R-STOR-019) |
  | a tar | yes | none: Quader reads no tar of Composer's | no (Q-COMPOSER-12) |
- **One upstream archive, two versions** (two tags on one commit, Q-COMPOSER-55): each version has its own address, its own item, its
  own row and its own delivery decision; the bytes are fetched once per version and stored once (blobs are deduplicated, R-STOR-001).

  | Asked | `distVersion` decides | The fill records | The removal of its archive |
  |---|---|---|---|
  | `dist/<name>/1.0.0/<ref>.zip` | `1.0.0`'s rules | `1.0.0`'s entry and row | `1.0.0`'s row, by its address and SHA-256 |
  | `dist/<name>/1.0.1/<ref>.zip` | `1.0.1`'s rules | `1.0.1`'s entry and row | `1.0.1`'s row |
- **The version row** of an archive's first storing holds the upstream's entry as it came (R-COMPOSER-014); a later archive of the same dev
  version updates the row's entry. The entry is the stored document's at the commit, and only one that names what the engine held the
  archive to (`CommitEvent.Verified`): another request may refresh the document while the archive downloads (Q-COMPOSER-54).

  | The fill was held to | The stored document by the commit | Recorded |
  |---|---|---|
  | the entry's SHA-1 | lists the archive with that `shasum` | the entry as the document has it by then |
  | the entry's SHA-1 | lists it with another `shasum` or none, or no longer lists it | nothing: `502`; the next request reads the document again |
  | nothing (an empty `shasum`, `ignore`, `pass-through`) | lists the archive | the entry as the document has it by then |
  | nothing | no longer lists it | nothing: `502` |

Acceptance criteria:

- Integration (`composerremote`): an archive whose bytes differ from the stub's `shasum` `502` and no item; an empty `shasum` stored and
  then stated as the stored SHA-1; a remote created with `checksumPolicy: require` `422`; a `302` from the stub's API host to its files host followed without the credential; a `dist` on a host
  outside `extraHosts` `502`; an archive asked first after a purge filled through its documents.
- Unit: the document refreshed between the gate and the commit records each row of the first table above; two tags on one commit, in
  either order, one held back by a rule: its address `403`, the other's served and recorded as that version, also after a refresh that
  reorders the entries, and the removal of one archive takes its own version's row; each row of the README's table; a second read of a dev
  version's earlier archive leaves the row of the later one.

### R-COMPOSER-017 · Remote: periods, absences and the upstream's failures
Priority: **P2** · Covers: PKG-COMPOSER-007

Status: **Built** (the periods of `remoteFacts` and `DeletedStoredVersions` of
[remote.go](../../../internal/formats/composer/remote.go), the absence of
[handlers_remote.go](../../../internal/formats/composer/handlers_remote.go); unit `TestR_COMPOSER_017_AnAbsentDocument`, the kit's check
24, integration `composerremote`).

- **Periods**: the root document and each package document are fresh for `cache.metadataTtlSeconds` (`600`; Packagist states
  `max-age=900` [V-live]) and revalidated after it with the stored `Last-Modified` and `ETag`; an upstream `404` is remembered
  `cache.notFoundTtlSeconds` (`600`), so that Composer's lookup of every name of a tree in every repository stays cheap.
- **Absences**: the upstream's `404` of a `p2/<name>.json` the remote never stored is the package's absence, answered `404`, unless the
  remote holds a version of the package, which is then listed alone; a `404` of a document the remote had stored keeps its stored copy
  served, as every remote's (R-REPO-029, Q-REPO-494), and marks the versions the remote holds as gone from the upstream (R-REPO-079). A
  `404` of the `~dev` document is an empty list where the tagged document exists. Packagist answers a removed package `404` [V-live].
- **Failures**: any other failure of the upstream answers `502` with R-COMPOSER-008's body naming the upstream, never `404`; a stored
  document past its period is served while the upstream fails, as every remote's (R-REPO-026); a `429` of the upstream answers `503` with
  its `Retry-After`.

Acceptance criteria:

- Integration (`composerremote`): an unknown package `404`, then no upstream request within the period; the stub's `500` with nothing
  stored `502`; a package the stub drops after the remote stored a version stays served with that version, which carries R-REPO-079's
  mark; a stub that answers `429` `503` with `Retry-After`.

### R-COMPOSER-018 · Remote: the presets, the connection test, the probe, the catalogue, the shadowing check, the mirror
Priority: **P2** · Covers: PKG-COMPOSER-007, PKG-COMPOSER-009

Status: **Built** (the presets' facts, [presets.go](../../../internal/formats/composer/presets.go), and so their
switched-off repositories of the project `upstream` (R-REPO-066); the probe, unit `TestR_REPO_065_WhatAProbeOfComposerIs`; the lookup
and `VersionProbe` (Q-COMPOSER-37); the reading of what Packagist and Drupal.org offer to copy (Q-COMPOSER-38),
[catalogue_read.go](../../../internal/formats/composer/catalogue_read.go), unit
`TestR_CUR_029_AComposerLookupReadsWhatPackagistAndDrupalOfferToCopy`; the search, the versions as Packagist shows them, the
hint and the facts of the connection test, the shadowing check, the mirror: [catalogue.go](../../../internal/formats/composer/catalogue.go),
[probe_hint.go](../../../internal/formats/composer/probe_hint.go), [mirror.go](../../../internal/formats/composer/mirror.go), `Display`
of [version.go](../../../internal/formats/composer/semver/version.go); unit `TestR_COMPOSER_018_*` of
[catalogue_test.go](../../../internal/formats/composer/catalogue_test.go), [probe_hint_test.go](../../../internal/formats/composer/probe_hint_test.go)
and [semver_test.go](../../../internal/formats/composer/semver/semver_test.go); the kit's catalogue cases; integration
[composerremote](../../../test/integration/composerremote/catalogue_test.go)).

- **The presets** (R-REPO-062, Q-COMPOSER-22), each a switched-off repository of the project `upstream` from the release that brings the
  format (R-REPO-066):

| `id` | Display name | `url` | `extraHosts` | Catalogue hosts | Default |
|---|---|---|---|---|---|
| `packagist` | Packagist | `https://repo.packagist.org/` | `api.github.com`, `codeload.github.com`, `gitlab.com`, `bitbucket.org`, `codeberg.org`, no credential (the archive hosts of the version-control drivers [V-doc]; `codeload.github.com` the redirect of every GitHub archive [V-live]) | `packagist.org`, its search | yes |
| `drupal` | Drupal | `https://packages.drupal.org/8/` | `ftp.drupal.org`, no credential (every project's archive [V-live]) | none: the search is on the upstream's host | |

  Neither carries terms (Q-COMPOSER-23): Packagist publishes no terms of service (`/terms` and `/tos` answer `404` [V-live]) and its API
  documentation asks for a contact in the `User-Agent`, at most 10 concurrent requests and revalidation by `If-Modified-Since` [V-live];
  Drupal.org's terms of service (updated 16 July 2025) restrict no mirror or proxy [V-live].
- **Packagist's contact.** The preset `packagist` asks for one (`AsksContact`): every remote of `repo.packagist.org`, `upstream/packagist`
  included, sends the address set in **Settings › General** as `quader/<version> (mailto=<address>)` to `repo.packagist.org`, and one with
  the preset's URL also to `packagist.org`. The archive hosts get `quader/<version>`. Without an address none gets more. A remote's own
  `User-Agent` header wins at the hosts it goes to ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-11280, R-REPO-036).
- **The connection test** (R-UI-288) ends with the format's probe, `GET <url>packages.json`: it passes when the answer is a JSON object with a
  `metadata-url`. A passing stage Format names where the documents and the search are (`metadataUrl`, `searchUrl`, a path from `/` on the
  probe's host; `none` without a search; [ADR-761](../../decisions.md#adr-761--the-format-contract-gains-the-facts-of-a-probes-answer-and-composers-search-hint)).
  The format's hint fails it (`ProbeHinter`, [Q-COMPOSER-42](#q-composer-42--the-hint-reads-the-answer-alone-a-metadata-url-on-another-host-is-the-first-documents-502)):

| Code | When | The words (English) |
|---|---|---|
| `composer_v1_only` | a JSON object with `providers-url` or `provider-includes` and no `metadata-url` | The address serves only the metadata of Composer 1. Quader reads repositories of Composer 2, whose packages.json names a metadata-url. |
| `composer_web_page` | a success, `404` or `410` that is a web page | The address answered with a web page, not as a Composer repository. A Composer repository's URL is the one before packages.json, such as https://repo.packagist.org/. |
| `composer_root_unreadable` | another success, not above the 64 KiB the test reads | The address answered, but not with a Composer repository's packages.json, which names a metadata-url. |

- **The probe** (R-REPO-065): `HEAD` of an archive, "an archive of a package version".
- **The catalogue** (R-CUR-007): `Lookup` by exact name (the package's two documents), a name outside R-COMPOSER-003 refused `422
  validation_failed` before any request; `Search` through the `search` template of `packages.json`
  ([Q-COMPOSER-40](#q-composer-40--the-search-is-the-one-packagesjson-names-a-packages-full-name-first)) with the hint `composerSearch`:

```mermaid
flowchart LR
  q["q"] --> name{"a package's name?"}
  name -- yes --> docs["p2/&lt;q&gt;.json, p2/&lt;q&gt;~dev.json"] --> pin["first hit: the package, its newest version"]
  name -- no --> tpl
  pin --> tpl["GET the search, %query% = q, %type% empty"] --> next["its next, same scheme, host and path"] --> hits["up to 100 hits: name, description, downloads, abandoned"]
```

  Packagist's search is on `packagist.org` (15 hits a page), Drupal's on the upstream's host (50 a page), each `{results[], total,
  next}` [V-live]. A virtual hit (`"virtual": true`, a name others provide) is left out, an abandoned one flagged `deprecated`; a search
  that answers `404`, `405`, `410` or `501` or a host the remote may not reach is `unavailable` with the hint `noSearch`. An upstream
  without `search` searches `none` with the guide `composer` ("A package", `monolog/monolog`). `VersionProbe` names a version's archive.
  The catalogue reads the upstream's `packages.json` from the stored copy, else through the catalogue's keeper
  ([R-CUR-008](../remote-curation.md#r-cur-008--the-catalogues-calls-no-cache-fill-a-budget-of-their-own-short-caching-bounds)): once,
  then again after `cache_ttl` with its validators.
  The lookup takes the name in any case and asks it in lower case, the only spelling Composer asks (R-COMPOSER-003). A version is named
  as Packagist and `composer show` print it, `1.2.0` and `2.x-dev`, and read back in any of Composer's forms
  ([Q-COMPOSER-41](#q-composer-41--a-version-is-named-as-packagist-shows-it)). What a person copies is read as the package it names
  ([Q-COMPOSER-38](#q-composer-38--a-lookup-reads-composers-commands-packagists-page-and-a-drupal-project-page)):

  | Copied from | Text | Read as |
  |---|---|---|
  | Packagist's page, a README | `composer require monolog/monolog`, also `req`, `r`, `global require`, `php composer.phar …` | `monolog/monolog` |
  | Drupal.org's page | `composer require 'drupal/token:^1.15'` | `drupal/token`; a constraint names no version |
  | A framework's guide | `composer create-project laravel/laravel example-app` | `laravel/laravel` |
  | `composer.json`, a lock or a log | `monolog/monolog:3.8.1`, `monolog/monolog:^3.0` | `monolog/monolog`, version `3.8.1`; none for `^3.0` |
  | The address bar | `https://packagist.org/packages/monolog/monolog#3.8.1` | `monolog/monolog`, version `3.8.1` |
  | The address bar | `https://www.drupal.org/project/token/releases/8.x-1.15` | `drupal/token`, version `1.15.0` |

- **The shadowing check** (R-REPO-048) reads a name's tagged document as its package document.
- **The mirror** (R-REPO-051): `names` only, the names the include patterns name literally; a pass's plan is every version of both
  documents, newest first, each its archive, within the version bounds (R-REPO-052).

Acceptance criteria:

- Unit (`composer`): the hint: a web page `composer_web_page`, wpackagist's shape `composer_v1_only`, a JSON answer without `metadata-url`
  `composer_root_unreadable`, Packagist's and Drupal's shapes none; the facts of Packagist's and Drupal's `packages.json`; a version's
  display form, injective and read back; the search's pinned name, its pages, a forged cursor; the lookup's versions in display form.
- Kit: the probe and the catalogue's three cases (Packagist's shape, no `search`, a `search` that answers `404`).
- Unit (`composer`, milliseconds): the lookup's reading of every row of the table above, a constraint without a version, and the shape
  error of `monolog`, a platform package and another site's address.
- Integration (`composerremote`): the search of the stub's `packages.json` over two pages and a full name first; a mirror pass with
  `include: ["acme/hello"]` stores its versions and asks for no other name; a first upload of a name the remote serves `403
  shadows_remote_package`.

## The virtual class

### R-COMPOSER-019 · Virtual: merged documents, the first member wins a version, claims
Priority: **P2** · Covers: PKG-COMPOSER-010

Status: **Built** (the adapter and the virtual's routes, [virtual.go](../../../internal/formats/composer/virtual.go); unit
`TestR_COMPOSER_019_EachVersionComesFromTheFirstMemberThatHasIt`, `TestR_COMPOSER_019_R_COMPOSER_022_TheDocumentIsServedOnTheVirtualsAddress`,
`TestR_COMPOSER_019_ALocalMembersPartHasTheBoundOfADocument`,
the kit's merge; integration `TestR_COMPOSER_019_R_COMPOSER_020_AVirtualRepositoryMergesItsMembers`).

- **A document** (`<name>.json` and `<name>~dev.json` alike) is the union of the members' entries for the name (strategy `Merge`,
  R-REPO-019), after claims, in the members' resolution order (tier, position) (Q-COMPOSER-24). Composer itself stops at the first
  repository that has a package (the catalogue); a virtual repository gives the merge instead, so a local's `1.3.0` and Packagist's other
  versions of one name are one list.
- **Claims decide first** (R-REPO-023): a name a local member holds is claimed, so no remote member is asked for it and a public package of
  the same name cannot add a version (dependency confusion); a manual claim `acme/*` keeps every such name from the remote members.
  A name nobody claimed is merged from every member (H-4221).
- **The same normalized version in two members**: the entry of the first member in the resolution order is served; a remote member's stored
  version ranks as a cached version (tier `remote cached`), so the entry comes from the member the archive will come from.
- **An archive** comes from the member whose entry was served: the virtual's address is the member's with the virtual's `<repo>`
  (R-COMPOSER-006), resolved through the members by path. A remote member's archive is served only where the virtual's document names it
  for the caller, else `404` (Q-COMPOSER-48).
- **A document of which the caller reads no entry** answers `404`, a `~dev` document of a package with tagged versions only included
  (Q-COMPOSER-50).
- **The root document** names the virtual (R-COMPOSER-002): its `security-advisories` by its own mode (R-COMPOSER-021), its `filter` the
  union of its remote members' lists (R-COMPOSER-022, Q-COMPOSER-49).
- A member that cannot answer, or whose document passes a bound of R-COMPOSER-005, is left out and the merge goes on, the answer marked
  partial (R-REPO-020). A local member's part is bounded as a rendered document is, 64 MiB of its entries as they are before minifying;
  past it the virtual's document is refused and the sentence names the member, for without it another member's entry would stand for its
  versions. The part and the merge charge every entry they write to the memory guard; a guard without room fails the request with `503 server_busy` and leaves no member out. A caller who may not fill a remote
  member sees its stored versions only (R-AUTHZ-008); a name the caller may not read in a member is left out (R-AUTHZ-009).

Acceptance criteria:

- Unit: each version from the first member over parts in any order; a local's version over a remote's; a remote's stored version over an
  earlier remote's entry; a held version; a member the caller may not fill.
- Integration (`composervirtual`, two locals and a remote on the stub): a name of the three lists the locals' `1.0.0` and the remote's other
  versions, `1.0.0`'s archive from the first local; a name the first local claims as `acme/*` hides the stub's version and the stub is
  never asked; a caller who may not fill the remote sees its stored versions only.

### R-COMPOSER-020 · Virtual: uploads go to the deploy target
Priority: **P2** · Covers: PKG-COMPOSER-010

Status: **Built** (`writeTarget` of [virtual.go](../../../internal/formats/composer/virtual.go), the upload's route on both
classes, [routes.go](../../../internal/formats/composer/routes.go); integration
`TestR_COMPOSER_019_R_COMPOSER_020_AVirtualRepositoryMergesItsMembers`).

- `PUT <virtual>/<name>/<version>.zip` goes to the virtual's deploy target as an upload to that local repository, with its checks, the
  shadowing check included (R-REPO-048); without a target it answers `405` (R-REPO-021).
- The `dist` its answer names is the virtual's address of the version.

Acceptance criteria:

- Integration (`composervirtual`): an upload through the virtual lands in its target and is in the merged document; without a target
  `405`.

## Advisories and filter lists

### R-COMPOSER-021 · Security advisories answered by Quader
Priority: **P2** · Covers: quader-only

Status: **Built** (the setting, the root document's member and the route on a local and a remote,
[advisories.go](../../../internal/formats/composer/advisories.go), [settings.go](../../../internal/formats/composer/settings.go); unit
`TestR_COMPOSER_021_TheModeFollowsTheSettingAndTheInstallation`, `TestR_COMPOSER_021_FourKindsOfRecordAreRenderedAsComposerReadsThem`,
`TestR_COMPOSER_021_TheRoutesAnswerFromQuadersData`, integration `TestR_COMPOSER_021_TheAdvisoriesAreAnsweredFromQuadersData`;
the virtual's, integration `composervirtual`).

Composer asks the repository for the advisories of every package it resolves and, by default, leaves out every version an advisory
affects (`policy.advisories.block`) and lists them in `composer audit` [V-doc, V-run]. Quader answers from its own advisory data
(Q-COMPOSER-25), on local, remote and virtual repositories, and sends nothing out:

- **The setting** `composer.securityAdvisories`, a member of every class: `local` or `off`. A document that sets none is `local` while the
  installation's `vulnerabilities.enabled` (R-VULN-025) is `true` and the OSV source is not `off`, else `off`. An explicit `local` while
  `vulnerabilities.enabled` is `false` answers as `off`.
- **The root document** carries `"security-advisories": {"metadata": false, "api-url": "<repo>/api/security-advisories"}` while the mode
  is `local` and the `Packagist` data is `complete`; otherwise it carries none, and a direct request answers `404` for `off` and `503
  vulnerability_data_unavailable` while the data is not complete (as NuGet's R-VULN-018).
- **The request**: `POST` with form fields `packages[<n>]=<name>` (Composer's, at most 500 names [V-doc, V-run]) or `packages[]=<name>`,
  or `GET` with the same query; at most 1,000 names and 256 KiB, else `413 payload_too_large`; a compressed body `415`; `read` on the
  addressed repository. A name outside R-COMPOSER-003 is ignored.
- **The answer** `{"advisories": {"<name>": [ … ]}}`: the names internal for an audit through the addressed repository (R-VULN-010) are
  withheld; for every other name the non-withdrawn advisories of the ecosystem `Packagist` (one query for the whole request), each as below.
  Of a claimed name the versions copied from an upstream are named, the repository's own are withheld:
  `affectedVersions` is the list of the copies the caller may read and the advisory affects, `==V` each
  ([Q-VULN-41140](../vulnerability-scanning.md#q-vuln-41140--a-page-or-document-that-names-the-upstreams-copies-is-kept-per-set-of-them)).

| Field | Value |
|---|---|
| `advisoryId`, `remoteId` | The canonical identifier (`GHSA-…`, `DRUPAL-…`, `MAL-…`) |
| `packageName` | The name |
| `title` | The summary; for a malicious record without one, `Malicious code in <name>`; else the identifier (Drupal's records have no summary [V-live]) |
| `link` | R-VULN-017's `url` rule: `https://github.com/advisories/<GHSA id>` when the identifier or an alias is a GHSA identifier, else `https://osv.dev/vulnerability/<id>` |
| `cve` | The first `CVE-` alias in sorted order, else `null` |
| `affectedVersions` | The affected ranges as Composer constraints joined with ` \|\| `: `>=A,<F`, `>=A,<=L`, `>=A`, `<F` for `introduced: "0"`, `*` for every version, `==V` for each explicit version no range of its entry holds; versions as the record writes them, ordered by R-COMPOSER-004 (Q-COMPOSER-44) |
| `source` | The attribution's name (R-VULN-003): `GitHub Advisory Database`, `Drupal security advisories`, `OpenSSF malicious-packages` |
| `sources` | `[{"name": <source>, "remoteId": <id>}]` |
| `reportedAt` | `published`, else `modified`, as `YYYY-MM-DD HH:MM:SS` UTC, Packagist's form [V-live] |
| `severity` | `critical`, `high`, `medium`, `low`; `malicious` as `critical`; `none` and unknown as `null` |
| `composerRepository` | `<repo>` |

  Composer matches `affectedVersions` against the installed versions itself; no version is sent. A name's advisories are listed newest
  first; one record with several entries of the name is one advisory. Composer parses every constraint and fails the whole request on one
  it cannot read [V-doc], so a part R-COMPOSER-004 cannot parse is left out, and a record left with none is not listed (Q-COMPOSER-44).
- **A virtual repository** in mode `local` answers itself and consults no member; its internal names are those of R-VULN-010's table.
- **The answer is rendered per request**, as npm's audit in mode `local` is (Q-COMPOSER-43), and carries
  `Cache-Control: private, max-age=600`; the request counts in `quader_vuln_audit_requests_total{format="composer"}` (R-VULN-024).

Acceptance criteria:

- Unit (`composer`): the rendering of a GHSA record with a CVE alias, a DRUPAL record, a MAL record and a record with explicit versions;
  the constraint text matched by R-COMPOSER-004 against the record's ranges for the versions on both sides of each bound.
- Unit (`composer`, the routes over a fake of the advisory data): the member and `503` while the data is not complete; withholding; the
  same bytes for the same names in another order; `GET`; `413` for 1,001 names and for 256 KiB.
- Integration (`composerlocal`, the advisory store seeded with three records of a few hundred bytes): the root document's member; `POST`
  of four names answers two, a `GHSA-` and a `DRUPAL-` record; a name a local claims withheld through the local and answered through a
  remote; a repository without the setting on an installation whose OSV source is `off` names no member and answers `404`; 1,001 names
  `413`.

### R-COMPOSER-022 · The upstream's filter lists are passed through
Priority: **P2** · Covers: PKG-COMPOSER-002

Status: **Built** (the remote's, `filterLists` of [discovery.go](../../../internal/formats/composer/discovery.go),
the root document's `filter` of [root.go](../../../internal/formats/composer/root.go), the document's `filter` kept by
[rewrite.go](../../../internal/formats/composer/rewrite.go); unit `TestR_COMPOSER_022_ARemoteAnnouncesItsUpstreamsFilterLists`,
integration `composerremote`; the virtual's union, `memberLists` of
[discovery.go](../../../internal/formats/composer/discovery.go) and `unionFilters` of [virtual.go](../../../internal/formats/composer/virtual.go),
unit `TestR_COMPOSER_022_TheFilterListsOfTheServedMembersAreJoined`, integration `composervirtual`).

- **A remote whose upstream announces filter lists** (`filter.metadata: true` and lists `enabled`, Packagist's `malware` [V-live]) announces
  the same lists in its root document with `metadata: true` and no `summary-url` or `api-url`, and keeps each document's `filter` member as
  the upstream wrote it (Q-COMPOSER-27); Composer then reads the marks from the documents it fetches anyway and blocks what
  `policy.malware.block` blocks [V-doc]. A list name Composer reserves is dropped by Composer itself [V-doc].
- **A virtual repository** announces the union of its remote members' lists, each list as the first member in the resolution order names
  it, a member whose root document cannot be read left out (Q-COMPOSER-49); a document joins the `filter` entries of the members whose
  entries it serves, each list's entries in the members' order and an entry once. The union counts a member the caller may not read. A
  list's name is a word its upstream chose; it names no package and no member.
- **Quader acts on no list itself**: a marked version is stored, scanned and served as any other (H-4219); Quader's own protection is the
  malware gate (R-MAL-013), the advisories of `MAL-` records (R-COMPOSER-021) and the delivery rules (R-CUR-001).

Acceptance criteria:

- Integration (`composerremote`): the stub's root document with a `malware` list and a document with a `filter` entry: the remote's root
  document announces `malware`, the rendered document keeps the entry; a stub without `filter` gives none.
- Integration (`composervirtual`): the virtual's root document announces the remote member's `malware` list, its merged document keeps the
  entry of the version it serves from that member.

## Clients and screens

### R-COMPOSER-023 · Composer
Priority: **P2** · Covers: PKG-COMPOSER-004

Status: **Built** (the e2e set `composer`, [composer_test.go](../../../test/e2e/composer_test.go), the client image
[test/e2e/composerclients](../../../test/e2e/composerclients), the stub in the cluster [cmd/composerstub](../../../test/composerstub/cmd/composerstub);
`TestR_COMPOSER_023_*`).

| Client | Reads | Writes | Its own difference |
|---|---|---|---|
| `composer` (tested: 2.11.4, the pin of the client image) | `packages.json`, both documents of every name of a tree, archives, advisories | — | the credential before any `401`, from `auth.json` or `COMPOSER_AUTH`; minified documents; `If-Modified-Since` only; `shasum` checked; Quader's `dist` URLs in `composer.lock`; advisories posted and versions blocked by default; `secure-http` |
| `curl` | archives | the upload `PUT` (R-COMPOSER-009) | Basic or Bearer by hand |

- Composer 2.2 and later read every route this page serves [I: `metadata-url` since 2.0, `security-advisories` and `filter` read since
  later 2.x releases, which a client before them ignores]; the plain path names Composer 2.11.
- Tools that read a Composer repository (Renovate, Dependabot) read the same documents [I]; Quader writes nothing beyond the protocol.
- **`composer install --prefer-dist`** is the catalogue's recommended mode and Composer's default; with `--prefer-source` the client
  installs the same `dist`, as no `source` is served (R-COMPOSER-015) [V-run].
- Quader ships no wrapper around Composer: Composer and `curl` are the plain path.

Acceptance criteria: R-COMPOSER-029's e2e set.

### R-COMPOSER-024 · Setup snippets and guide
Priority: **P2** · Covers: PKG-COMPOSER-003

Status: **Built** (the client `composer` and its templates, [setup.go](../../../internal/formats/composer/setup.go), the
fact `keepsPackagist` (Q-COMPOSER-51), the guide [guide.go](../../../internal/formats/composer/guide.go) with
[guide/](../../../internal/formats/composer/guide/), the captions of [clients.ts](../../../web/src/app/features/setup/clients.ts);
unit `TestR_COMPOSER_024_*` of [setup_test.go](../../../internal/formats/composer/setup_test.go), the kit's check of the setup, renders
`setup-composer-*` and `guides-class-composer`).

The client setup (R-API-030) gives each class its snippets (Q-COMPOSER-29); the token is typed into Composer's own hidden prompt or
read from the environment or standard input, never written into a command, a URL or a file the snippet writes:

| Class | Configure (in the project) | Credential | Install | Upload |
|---|---|---|---|---|
| Local | `composer repo add <name> composer <repo>` (Packagist stays) | the first `composer install` asks: any user name, the token as password, stored in the global `auth.json` when Composer offers it; in CI `COMPOSER_AUTH='{"bearer": {"<host>": "'"$QUADER_TOKEN"'"}}'` | `composer require <name>` | `composer archive --format=zip --file=<file>`, then `curl --fail-with-body --config - -T <file>.zip <repo><name>/<version>.zip` with `user = "quader:${QUADER_TOKEN}"` on standard input (Q-COMPOSER-53) |
| Remote | the same and `composer repo disable packagist.org`; a remote of another upstream than Packagist keeps Packagist (Q-COMPOSER-51) | the same | `composer require <name>` | none: a remote takes no upload |
| Virtual | the same and `composer repo disable packagist.org` | the same | `composer require <name>` | the same `curl`, to the deploy target (R-COMPOSER-020) |

- **The repository's name** in `composer.json` is the key with every character but letters, digits, `-` and `_` written `-`, and
  `quader-` before a key that starts with a digit (`registryname` of [setup.go](../../../internal/formats/setup.go), as Cargo's registry):
  the key `composer.all` is `composer-all`.
- **A public repository** gets the configure lines without the credential's caption; an upload still needs the token.
- **Left out of the plain path**, each with its reason in the guide: `composer config http-basic.<host> <user> <token>` and `bearer.<host>`
  (the token in the shell's history and the process list), credentials in the repository URL (Composer would write them into
  `composer.lock`), `secure-http: false` (the credential in plain text), Packagist kept beside a virtual repository over it (Composer would
  ask both and take a name from the first that has it).
- **CI**: the guide's GitLab CI and GitHub Actions lines set `COMPOSER_AUTH` from the CI's secret; the upload's line builds the archive
  with `composer archive --format=zip` and names the version from the tag (`$CI_COMMIT_TAG`, `$GITHUB_REF_NAME`).
- The guide (R-UI-049) explains the plain path once: one repository over the virtual repository, Packagist disabled, the organization's
  packages uploaded by CI from their tags.

```mermaid
flowchart LR
  s["Set up client"] -->|"composer repo add"| j["composer.json"]
  j -->|"composer install"| q["Quader<br/>401"]
  q -->|"Composer's prompt<br/>or COMPOSER_AUTH"| a["auth.json"]
  a --> q
  t["tag v1.3.0"] -->|"composer archive<br/>curl --config -"| q
```

Acceptance criteria:

- Unit (`composer`, `TestR_COMPOSER_024_…`): every snippet for the three classes and a public repository; no snippet holds the token in a
  URL, an argument or a written file; the repository name of the key `composer.all`; a remote of Drupal keeps Packagist.
- Web unit and the renders `setup-composer-*` (R-COMPOSER-025).

### R-COMPOSER-025 · The screens of a Composer repository
Priority: **P2** · Covers: PKG-COMPOSER-001

Status: **Built** (the creation flows of the three classes over the format's presets, the upload dialog
[composer-upload-dialog.ts](../../../web/src/app/features/repositories/content/composer-upload-dialog.ts) with the archive's
`composer.json` read in the browser, [composer-archive.ts](../../../web/src/app/api/composer-archive.ts) (Q-COMPOSER-52), the abandoned
package's banner and its acts in Composer's word, [package-version.ts](../../../web/src/app/features/packages/package-version.ts) and
[deprecation-dialog.ts](../../../web/src/app/features/packages/deprecation-dialog.ts); web unit `composer-archive.spec.ts`,
`composer-upload-dialog.spec.ts`, the Composer cases of `package-version.spec.ts` and `deprecation-dialog.spec.ts`; renders
`new-composer-local`, `repository-composer-upload`, `package-version-composer-abandoned`; no render shows a dev version, which a local
never holds and the renders' remote never fetches. The lists' mark in Composer's word, `deprecatedWord` of
[deprecation-mark.ts](../../../web/src/app/shared/ui/deprecation-mark.ts); web unit `R-COMPOSER-025 …` of `deprecation-mark.spec.ts` and
`package-list.spec.ts`. The view data, [view.go](../../../internal/formats/composer/view.go), the README read out
of the archive (`ReadReadme` of [archive.go](../../../internal/formats/composer/archive/archive.go)) once, at the upload and
at a remote's fill, into the version's row (migration 00385, Q-COMPOSER-7450), the search by description and keyword from the version's
attributes, and a version's page with **Package**, the dependencies, **Provides and replaces**, **Conflicts** and **Suggests**,
[composer-facts.ts](../../../web/src/app/views/packages/composer-facts.ts); unit `TestR_COMPOSER_025_AVersionIsDescribedByItsEntryAndItsArchivesReadme`,
`TestR_COMPOSER_025_TheReadmeIsReadBesideComposerJSON`, `TestR_COMPOSER_025_AFillReadsTheArchivesReadme`, `TestR_COMPOSER_025_TheSearchAttributesHoldNoNUL` (a NUL character left out of the
search's attributes, which the database's JSON may not hold), web unit `composer-facts.spec.ts`, integration `composerlocal` and `composerremote`, renders
`package-version-composer`, `package-version-composer-details`, `package-composer-versions`).

By the owner's "simple by default" ([R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **New Composer repository** offers local, remote and virtual. Local: the key. Remote: the key, **Upstream URL** with
  `https://repo.packagist.org/` in the field and **Packagist** and **Drupal** as the one-click choices, **Authentication** at None and
  **Test connection** beside the URL with its stages (R-UI-288) and the hint of R-COMPOSER-018. Virtual: the key, **Members** and **Deploy
  target**. Periods, mirror, delivery rules, advisories' mode and notes stay in the details.
- **The upload** on a local's or a virtual's page: the archive, the package its `composer.json` names, and a **Version** field only when
  its `composer.json` names none (R-COMPOSER-009, Q-COMPOSER-52).
- **Abandoned** is Composer's word on the page and in every list: the banner **Abandoned.** with the package to use instead, the mark
  **Abandoned** beside the package in the lists, the search's hits and suggestions and the tab Upstream, the acts **Mark as abandoned**,
  **Change abandonment** and **Undo abandonment**, a dialog that asks the package to use instead and no message (R-COMPOSER-012).
- **A version's page** shows **Package** (name, version, type, released, published, license, PHP it needs, homepage and support links),
  **Dependencies** grouped as `require` and `require-dev`, each with its constraint, platform packages (`php`, `ext-…`) apart, linked to its
  page where the repository holds it, **Provides and replaces** and **Conflicts** where there are any, **Suggests**, the README first where
  the archive has one (wiki content, [authorization.md](../authorization.md) R-AUTHZ-034), and **Download** of the archive; an abandoned package carries the deprecation mark with its replacement (R-API-085), a held version
  R-REPO-079's mark, a dev version its branch. `reference` and `shasum` stand in the version's details with a copy action, never as a
  column or a title (R-UI-283).
- **A plugin's code** runs inside Composer in every project that allows the plugin; the page says so under the links
  ([api-and-ui.md](../api-and-ui.md) R-UI-221). A plugin is a package of the type `composer-plugin`, or `composer-installer` as Composer 1
  named it, in any case.
- **The README** is the file `composer.json`'s `readme` names below the package's directory, else `README.md` there in any case, at most
  64 KiB of it, whatever the archive's size. The page reads the version's row alone.
- Package lists, the search and the suggestions find packages by name and by description (R-API-062).
- Every view reads again by itself (R-UI-213), every load shows the spinner (R-UI-217), and the page has one scrollbar (R-UI-215).

Acceptance criteria:

- Renders `composer-*` (both schemes, 390, 1,024 and 1,440 px): a version with README, twelve dependencies of both kinds and three
  platform packages; an abandoned package; a dev version; the three creation flows; the connection test's hint; the upload with and
  without the version field.

## Scanning, exposure, signatures and the Bastion

### R-COMPOSER-026 · Advisory matching, the runtime, dependencies, cleanup, quotas and malware
Priority: **P2** · Covers: quader-only

Status: **Built** (the advisories and their attribution,
[vulnerability.go](../../../internal/formats/composer/vulnerability.go), `SourceOf` of
[source.go](../../../internal/vuln/advisory/source.go), the ecosystem and the default of `public_upstreams` in
[vulnerabilities.go](../../../internal/config/vulnerabilities.go); unit `TestR_COMPOSER_026_AnAdvisoryMeetsAPackageByItsNameInLowerCase`
over two of Drupal's records trimmed from OSV, `TestR_VULN_003_SourceOf`; the runtime, `ProductPHP` and `composerReader` of
[runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go), the dependencies and the runtime of
[facts.go](../../../internal/formatdata/composer/facts.go), written by the upload, the fill and the copy and by the task describe,
[dependencies.go](../../../internal/formats/composer/dependencies.go), [cleanup.go](../../../internal/formats/composer/cleanup.go); unit
`TestR_COMPOSER_026_TheEntryNamesItsDependenciesAndItsPHP`, `TestR_COMPOSER_026_AConstraintIsBelowAVersionAtItsCeiling`,
`TestR_VULN_038_TheVerdictOnARuntime` over endoflife.date's `php` of 2026-12-19, the kit's ranges and lines, integration `composerlocal`).

- **Advisories** (R-VULN-009, Q-COMPOSER-26): `VulnerabilityAdapter` with the OSV ecosystem `Packagist` [V-live]; a record's package is
  matched by its name in lower case, its ranges by R-COMPOSER-004's order (`ECOSYSTEM` and `SEMVER` alike). Drupal's records under
  `Packagist:https://packages.drupal.org/8` are read under the same names (`QualifiedAdapter` of
  [match.go](../../../internal/vuln/match/match.go) [V], the qualifier `https://packages.drupal.org/8` and no other). `Packagist` joins the
  ecosystems of `vulnerabilityEcosystems()` ([vulnerabilities.go](../../../internal/config/vulnerabilities.go) [V], R-VULN-003), and
  `vulnerabilities.matching.public_upstreams` gains `composer: [repo.packagist.org, packages.drupal.org]` as its default, so a remote of
  either preset is matched with `matchPublicAdvisories: auto`.
- **Attribution** (R-VULN-003): a `DRUPAL-` record is attributed to `Drupal security advisories`, `MIT` (the licence of
  DrupalSecurityTeam/drupal-advisory-database [V-live]), linked at `https://www.drupal.org/sa-<rest in lower case>` (`SourceOf` of
  [source.go](../../../internal/vuln/advisory/source.go) [V]); `GHSA-` and `MAL-` as today.
- **The runtime** (R-VULN-038, R-VULN-056, Q-COMPOSER-28): PHP, by the constraint of `require.php` of the version's entry, read with
  R-COMPOSER-004; endoflife.date's product `php` [V-live] joins the products `vuln-sync-eol` keeps
  ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go) [V]); a version without `require.php` declares none.
- **Dependencies** (R-API-086): `require` by name with its constraint, platform packages left out; `DependencyRanges` answers `RangeHolds`
  for a candidate the constraint admits and `RangeOutside` for one it does not. `require-dev` is shown and never matched.
- **Cleanup rules** read R-COMPOSER-004's order; `VersionLiner` gives major, minor and patch, the first three numbers of the normalized
  version, a pre-release those of its release, and every numbered version is in the package's one line; a dev version is its own line
  `dev-<branch>` (Q-COMPOSER-46). No version is protected by the format. Quotas count every archive as every stored
  file.
- **Malware**: every archive is scanned and gated as every stored file (R-MAL-013); ClamAV reads zip. When the gate holds a file back the
  answer is `403` with R-COMPOSER-008's body (R-MAL-016's row).

Acceptance criteria:

- Unit (`composer`): the advisory's names and ranges, a Drupal record under its qualified ecosystem, a qualifier of another registry left
  out; the kit's ranges and lines (`2.0.0.0` major 2, minor 0, patch 0); `DependencyRanges` over `^1.2`, `~1.2.0`, `>=1.0 <1.5 || ^2.0`; the runtime of
  `>=8.1`, `^7.4 || ^8.0` and a version without `require.php`. Unit (`vuln/advisory`): the attribution of `DRUPAL-CORE-2018-001`.

### R-COMPOSER-027 · Endpoint exposure
Priority: **P2** · Covers: quader-only

Status: **Built** ([exposure.go](../../../internal/formats/composer/exposure.go), the view in `readable` and `listedName` of
[filter.go](../../../internal/formats/composer/filter.go) over both documents, the archives and the advisories; unit
`TestR_COMPOSER_027_ARangeIsAConstraintOfAtMost256Bytes`, `TestR_COMPOSER_027_TheAdvisoriesWithholdANameTheEndpointHides`, the kit's checks
29 and 35, integration `composerlocal`).

The format implements `Exposure()` (R-EP-018), so its repositories can be served on an endpoint with `exposure: rules` (Q-COMPOSER-31):

| Dimension (R-EP-012) | For Composer |
|---|---|
| `packages` | globs over the name |
| `versions` | globs over the normalized version, in the form a rule's version is written in (`1.2.0`, Q-COMPOSER-41, R-EP-012), and `range`: a constraint of R-COMPOSER-004, at most 256 bytes (`^1.2`, `>=1.0 <2.0`), a pre-release in the range of its release |
| `prereleases` | a version of stability `RC`, `beta` or `alpha`; `dev` versions are prereleases too |
| `distTags` | none: Composer has no tags |

- Filtered: both documents (a hidden version's entry left out, a name with none left `404`), archives of hidden versions `404`, the
  advisories of a hidden name withheld.
- Under `/files/` an archive is decided by the version its path names, a remote's `dist/<name>/<version>/…` too
  ([Q-EP-78360](../endpoints.md#q-ep-78360--a-stored-file-whose-path-names-no-version-is-not-exposed)). An archive whose address holds a
  hash in the version's place is decided by the version of its stored row, under `/files/` as on the package route: by the exposure rules,
  by the delivery rules, by what an examination keeps (remote-curation.md R-CUR-015) and by a discard. One that is not stored is decided by
  the version of its entry in the upstream's document, before its fetch. A virtual repository decides a remote member's archive the same way,
  by that member's rules, and takes one they refuse from the next member that serves it. The version an
  address names is the same wherever the core reads it: the delivery rules, the vulnerability gate of a miss, the download's unit and a
  discard decide the archive by it.

Acceptance criteria:

- Unit (`composer`): the range's edges (`^1.2`, `>=1.0 <2.0`, 257 bytes). Integration (`composerlocal`): an endpoint whose rule admits
  `>=1.1` lists `1.1.0` and not `1.0.0`, and answers `404` for `1.0.0`'s archive.

### R-COMPOSER-028 · Signatures and the Bastion
Priority: **P2** · Covers: quader-only

Status: **Built** (the Bastion's facts, [bastion.go](../../../internal/formats/composer/bastion.go), the archives
immutable; the declaration of no signature with the receipt attestation of every archive,
[signatures.go](../../../internal/formats/composer/signatures.go), R-SIG-044's and R-SIG-063's rows; kit
`TestR_COMPOSER_001_Conformance`).

- **Signatures** (R-SIG-022): the format declares none. Neither Packagist nor Composer knows a signature of a package; Composer checks a
  `dist` against its `shasum`, which is no signature. R-SIG-002's row is made with this page. `Attests` "every archive": Quader's receipt
  attestation of each stored archive (R-SIG-044's row).
- **The Bastion** (bastion.md) serves a Composer repository by its rules alone: archives are Downloads, immutable, with `Content-Length`
  and a strong `ETag` of their SHA-256; `packages.json` and the package documents are documents with their `Last-Modified` and `304`,
  rendered for the Bastion's URL (R-COMPOSER-002); the advisories are `Volatile`, passed through; an upload is refused `403 read_only` in
  the shape `npm` without the body being read.

Acceptance criteria:

- Kit: the signature declaration, the attestation's subjects, no gate, and the Bastion facts.

## Tests

### R-COMPOSER-029 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Status: **Built** (each package its own tier's cases; the kit, the unit tests of the format and integration
`composerlocal` for R-COMPOSER-002 to R-COMPOSER-011, about 4 s; R-COMPOSER-011 to R-COMPOSER-013 in `composerlocal`, 2.8 s
measured, archives of 300 to 400 bytes; the remote's unit tests and kit cases, under 0.1 s, and `composerremote` over the
counting stub [composerstub](../../../test/composerstub/stub.go), 6.5 and 8.9 s measured in two local runs, of which 2.4 and 4.6 s are
its eleven cases and the rest the stack's start, archives of a few hundred bytes; the catalogue's, the hint's and the
display's unit tests, under 0.1 s, and three cases in `composerremote`, 0.8 s measured, search pages of two hits; the advisories' unit tests, 0.3 s measured
for the package's four, two OSV records and Packagist's trimmed answer of 2 to 3 KB, and R-COMPOSER-021 in `composerlocal`, 2.5 s
measured, of which 0.03 s its five cases and the rest the stack's and a second replica's start, three records; the view's, the range's, the README's, the
extractor's and the runtime's unit tests, under 0.5 s each package measured, zips of a few hundred bytes and 64 KiB for the cut, the
runtime over a 7 KB endoflife.date file; R-COMPOSER-025 to R-COMPOSER-027 in `composerlocal`, 4.5 s measured of which the three cases
take under a second, three archives of 400 to 600 bytes; the virtual's
three unit tests and the kit's merge, under 0.1 s, and `composervirtual` over the counting stub and two locals, 4.1 s measured, of which
2.9 s its six cases, archives of a few hundred bytes and two advisory records; the e2e set `composer`, the leg
`e2e (composer)` and the nightly's `format-composer`; four unit tests, 0.1 s measured, documents of 2 to 80 KB).

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | names, versions and constraints (composer/semver's tables), the minifier, the archive reader, the entry, the renderer and its dates, the rewrite, the tokens, the advisories' rendering, the hint, the snippets, the range; the kit's checks | strings, documents and zips of a few hundred bytes built in the test | about 6 |
| Integration `composerlocal` | R-COMPOSER-002 to R-COMPOSER-013, R-COMPOSER-021, R-COMPOSER-027 | archives of 300 to 900 bytes built in the test; three advisory records | about 6 |
| Integration `composerremote` | R-COMPOSER-014 to R-COMPOSER-018, R-COMPOSER-022 | the counting stub `test/composerstub` with packages of one file, its archives on a second host, a search of two hits a page | 6.5 measured, R-COMPOSER-018's search, mirror and shadowing 0.8 of it |
| Integration `composervirtual` | R-COMPOSER-019 to R-COMPOSER-022 for the virtual | the same; two advisory records | 4.1 measured |
| e2e `e2e (composer)` | two cases, one per thing Composer does differently (R-COMPOSER-023), and R-STOR-071's case of a link | the image `composer:2.11.4`; three archives of one PHP file, one built by Composer in the pod and two by the test and the stub, each under 1 KB | go test 11.3 (the smoke test 0.9, the installation about 2.1, the cases 2.5 and 1.0, the link case 4.2); the step 76 s with the client image built and loaded [V-run]; the leg about 8 runner-minutes [I] |

- **The e2e cases** (Q-COMPOSER-32), in the client pod with a `COMPOSER_HOME` and a cache of each case's own below `/tmp`,
  `COMPOSER_CAFILE` and `CURL_CA_BUNDLE` naming the stack's CA, and the virtual repository `composer-all` (a local as deploy target and a
  remote of the stub), configured by the snippets `client-setup` renders and the guide's `COMPOSER_AUTH` line for CI: (1) `composer archive`
  and curl's `PUT` of the upload snippet to the virtual; in a project with `preferred-install: source`, the configure snippet's `composer repo
  add` and `composer repo disable packagist.org`, the token in `COMPOSER_AUTH` as Bearer, and the install snippet's `composer require` of
  the uploaded package, which requires the stub's; `composer.lock` names the virtual's `dist` URLs and the stored archives' SHA-1 for both,
  no `source`, and both are installed from their `dist`; `composer update` with the cache sends `If-Modified-Since` for every document and
  gets `304` from every packages replica (Q-COMPOSER-15390); `composer install` from the lock
  with an empty cache; (2) the same require with a revoked token in `COMPOSER_AUTH`: Composer stops on Quader's `401` without a prompt
  ("required authentication (HTTP 401)", "You must be using the interactive console to authenticate"; it prints no body of the answer).
  R-STOR-071's case: `composer require` of a fresh archive of a local repository through a `307` to a link of the object store, and after
  the object was altered in the bucket `composer install` from the lock refuses it ("The checksum verification of the file failed").
- The set is `composer`; it runs on a push only when Composer's own files change (the word rule of `.github/scripts/e2e-legs.sh`, which
  takes Composer's own files of the shared packages and no other format's [V]), and in the nightly as `format-composer`. Its client image is
  the official Composer image pinned by digest,
  `docker.io/library/composer:2.11.4@sha256:d301f89c4b4af25be5c735b80cac42e3caaa06c638006b10fa81ab39c4d92646` [V-live, the index's digest
  2026-12-19], 78,955,719 bytes compressed for amd64 [V-live] and 223 MB unpacked for arm64 with the forwarder [V-run], with the forwarder
  of every client image (`test/e2e/composerclients`, the set `composer` of `.github/scripts/client-images.sh`). The pod runs as a user
  without privileges under the Pod Security level `restricted`.
- **Not a test**: the advisories through Composer (`composer audit`, the update's blocking) and the filter lists are Composer's reading of
  R-COMPOSER-021 and R-COMPOSER-022, logged on 2026-12-18 [V-run] and proven in the integration tier with the requests as Composer sends
  them; the e2e cluster holds no OSV data. The set's `composer require` runs Composer's audit after the install and prints "No security
  vulnerability advisories found." [V-run, 2026-12-19]; no case asserts it.

## Changes to other pages

Other pages hold what this format adds to them: the presets' rows in R-REPO-062's table ([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row
([signatures.md](../signatures.md)); the page's rows in [spec/README.md](../README.md);
R-ARCH-003's leaves, its tree, R-ARCH-005's route row and R-API-079's row; R-MAL-016's row,
R-SIG-044's and R-SIG-063's rows, R-STOR-071's row; R-REPO-065's probe row, R-REPO-066's preset repositories,
R-REPO-079's rows, R-OPS-049's row, the remote's row of R-STOR-071, R-CUR-029's guide and names, the metric's row of R-OPS-008 and the
manual's list of upstream registries; the mirror's column of R-OPS-049's row, the hint `composerSearch` of Q-CUR-166's table,
the contract's `ProbeNamer` of R-ARCH-008; the ecosystems and the attribution of R-VULN-003, the default of
`vulnerabilities.matching.public_upstreams` of R-VULN-010, R-VULN-056's products and readers, R-VULN-038's list of declared runtimes
and the formats R-EP-018 names.

## Deferred

None of the catalogue's entries. Not offered, each with its decision: Composer 1 (Q-COMPOSER-2), the download providers and URL templates
of PKG-COMPOSER-008 (Q-COMPOSER-20: the metadata names every archive), `search`, `list` and `providers-api` (Q-COMPOSER-30),
and a preset of Drupal 7's registry (Q-COMPOSER-22): `https://packages.drupal.org/7/` is typed as the URL, the host of its archives added
to `extraHosts`.

## Security notes

- **No client leaves Quader for a package's bytes.** Every `dist` names Quader and no `source` is served (R-COMPOSER-015): a curation
  rule, the malware gate and the delivery rules cannot be passed by `--prefer-source`, and a client needs no route to GitHub, GitLab,
  Bitbucket or Drupal's file server. The links an author wrote (`homepage`, `support`) stay theirs.
- **Dependency confusion.** A virtual repository merges names; a claim of the local's name keeps every remote away from it
  (R-COMPOSER-019, R-REPO-023), and the first upload of a name a remote serves is a `manage` holder's decision (R-REPO-048). A name nobody
  claimed is merged (H-4221). The setup disables Packagist beside the virtual repository, so Composer asks Quader alone (R-COMPOSER-024).
- **What a remote stores is what its entry names.** An upstream `shasum` is held (R-COMPOSER-016). The entry recorded for the archive is
  the one of the version its address names, which the delivery rules decided (Q-COMPOSER-55), and names the SHA-1 the archive was held
  to, never one the upstream wrote for other bytes after the check (Q-COMPOSER-54). Archives of version-control hosts announce none, and
  Quader stores what it fetched first and serves those bytes for ever (H-4210). No record says an archive was checked: every `shasum`
  Quader states is the stored archive's (Q-COMPOSER-21). A version copied into a local keeps the upstream's entry
  ([H-5049](../../security/file-transfer.md#h-5049--a-version-copied-out-of-an-npm-cargo-or-composer-remote-keeps-the-facts-its-upstream-stated)).
- **A version never changes** once uploaded (R-COMPOSER-011): every `composer.lock` that recorded its `shasum` stays true, and a deleted
  version cannot come back with other bytes. A remote's archive an administrator deleted comes back with what its upstream serves at
  the next request, held to the entry's `shasum` where the upstream gives one (R-COMPOSER-013).
- **Credentials stay out of URLs, arguments and files the setup writes**: Composer's prompt or `COMPOSER_AUTH` (R-COMPOSER-024); every
  archive is on the repository's origin, so the credential goes nowhere else (R-COMPOSER-007).
- **Archives are untrusted input**: read with the untrusted zip reader, never extracted; `composer.json` within R-ARCH-028's bounds
  (R-COMPOSER-010), the README the same way, at most 64 KiB of it, and a `readme` that leaves the package's directory is none
  (R-COMPOSER-025). An upstream's document is bounded as sent and as expanded, and what it expands to counts against the replica's memory
  (R-COMPOSER-005).
- **The README is wiki content** ([authorization.md](../authorization.md) R-AUTHZ-034): a caller who reads the artifacts and not the wiki
  gets no README and no `hasReadme`; the documents carry the description alone.
- **Advisories leak no internal name**: Composer posts every name of a tree; Quader answers from its own data and sends nothing out
  (R-COMPOSER-021), and a claimed name is withheld (R-VULN-010), as is a name an endpoint's exposure rules hide (R-COMPOSER-027).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-COMPOSER-1 · A format of its own at `/api/composer/`

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: files of shared packages named after a format start its e2e leg by the word rule of `e2e-legs.sh`
([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) [V]); the word `composer` matches no tracked file below `internal/` and `cmd/` today [V].

| Option | For | Against |
|---|---|---|
| (a) ID `composer`, directories `internal/formats/composer` and `internal/formatdata/composer`; a shared package's file for the format carries the word `composer` (`wire_composer_remote.go`, `<n>_composer.sql`) (chosen) | The client's name, which the catalogue and every PHP developer use; the word rule works as it is | — |
| (b) ID `php` or `packagist` | The language; the public registry | A format is named by its client; Packagist is one upstream of many |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-001, R-COMPOSER-029.

### Q-COMPOSER-2 · Composer 2's metadata only; no Composer 1 provider files

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer 2 reads `metadata-url` and ignores the provider files where it is present [V-doc]; Packagist ended Composer 1 on
2025-09-01 (the catalogue) and its `packages.json` lists no `provider-includes` [V-live]; Drupal's registry warns that Composer 1 is not
supported [V-live]; the catalogue's Composer 1 window for a local ends in December 2026.

| Option | For | Against |
|---|---|---|
| (a) Composer 2 only: `metadata-url` served and read; a remote of an upstream without one is refused with a hint (chosen) | One protocol; no SHA-256-addressed provider files to build, store and keep in step | wpackagist.org, which serves provider files only [V-live], cannot be a remote's upstream |
| (b) Serve provider files for locals too | Composer 1 clients of a local | A client no public registry serves any longer; a second renderer for a few weeks of the catalogue's window |
| (c) Read provider files from an upstream | wpackagist | A remote of SHA-256-addressed include files for one registry of WordPress plugins |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-001, R-COMPOSER-014, R-COMPOSER-018.

### Q-COMPOSER-3 · The documents are minified, and compressed when asked

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: `monolog/monolog` rewritten is 77,578 bytes minified and 219,417 expanded, 8,459 and 9,216 with gzip; `laravel/framework` is
1,032,331 bytes minified and 7,469,525 expanded as Packagist serves it [V-live, I]. The platform's compression covers `/api/v1/` only [V];
npm and NuGet compress their own renditions [V].

| Option | For | Against |
|---|---|---|
| (a) Minified as composer/metadata-minifier writes it, gzip when the request takes it, both cached as renditions (chosen) | The protocol's own form, which Packagist serves; a seventh of the bytes for a large package before compression; the cache holds the small form | A minifier and an expander to keep exact, against the library's tests |
| (b) Expanded, with gzip | No minifier | Seven times the bytes rendered, cached and hashed for a large package |
| (c) Minified, no gzip | No compression | Ten times the bytes on the wire for every document |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-005.

### Q-COMPOSER-4 · A document is dated the second it was made, a second after the different one before

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer revalidates a document with `If-Modified-Since` only, in whole seconds [V-doc]; a document changes with an upload, a
remote's fill, a stored archive (its `shasum`), a claim, a rule, a deprecation or an exposure, and only some of these have a time. apk
reads dates the same way and its merged indexes take this rule ([alpine.md](alpine.md) Q-APK-47).

| Option | For | Against |
|---|---|---|
| (a) The second the replica rendered the bytes, at least a second after the date it gave the previous different bytes of the path; the same bytes keep their date (chosen) | Every change a replica serves is newer for a client; nothing to store; one rule for the three classes | Another replica dates by its own clock (ended by Q-COMPOSER-15390) |
| (b) The newest time among the inputs (the package's revision, the stored upstream document) | One date for every replica | A claim, a rule or an exposure that changes a document leaves its date, and Composer keeps the old document |
| (c) No `Last-Modified` | Never a wrong `304` | Every run downloads every document of a tree again |

**Choice:** (a) with [Q-COMPOSER-15390](#q-composer-15390--one-table-dates-the-documents-for-every-replica): the date is the
database's, not the replica's. **Applied in the spec:** R-COMPOSER-005.

### Q-COMPOSER-5 · The root document names the metadata, the advisories and the filter lists only

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the catalogue leaves open which optional fields the system emits (PKG-COMPOSER-002).

| Option | For | Against |
|---|---|---|
| (a) `packages: []`, `metadata-url`, `security-advisories` while answered, `filter` where a remote's upstream lists; no `notify-batch`, `available-packages`, `search`, `list` or `providers-api` (chosen) | What Composer needs to resolve, install and audit; no download report leaves Quader; an unknown name is a fast `404` from rows | `composer search` finds nothing; Composer asks every name of a tree, also those Quader does not hold |
| (b) `available-packages` for a local | Composer skips names the local does not hold | A list of every name in every root document; a virtual over a remote cannot list |
| (c) `notify-batch` | Download counts from the client | Quader counts its own downloads; a report to Packagist of an organization's installs is no plain default |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-002.

### Q-COMPOSER-6 · Archive addresses: a local's by version, a remote's by reference

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Superseded in part by [Q-COMPOSER-55](#q-composer-55--two-versions-of-one-upstream-archive-have-an-address-each) (a remote's address
names its version before the token).

Context: Composer keys its download cache by the URL [V-doc], so a URL must name one content; a dev branch's archive changes with every
commit while its version stays `dev-main` [V-live]; a version may contain characters a path segment cannot hold (`dev-feature/x`), and a
path's `%2F` is decoded to `/` by the platform ([path.go](../../../internal/repository/path.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) Local `<name>/<version>.zip` (a version never changes there and a local holds no dev version); remote `dist/<name>/<token>.<type>`, the token the upstream's `reference` or a hash of the upstream URL (chosen) | One URL per content in every class; the upload's path is the download's; three and four segments tell the two apart | A remote's address does not say its version; the screens do |
| (b) `<name>/<version>/<reference>.zip` everywhere | One layout | A version of `/` breaks the path; a local has no reference to give |
| (c) `<name>/<sha256>.zip` | Content-addressed | The upload's path would need the digest before the upload |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-002, R-COMPOSER-006.

### Q-COMPOSER-7 · Composer's name rule; the name in lower case is the package

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Composer's `hasPackageNamingError` rule, lower case only, one package per name (chosen) | What `composer validate` and Packagist enforce [V-doc]; Composer asks in lower case [V-doc] | — |
| (b) Names of any case, folded | A name an older tool wrote in capitals | Composer refuses such a name itself; two spellings of one package to keep apart |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-003.

### Q-COMPOSER-8 · Versions and constraints in a leaf that follows composer/semver 3.6.0

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer's versions are not Semantic Versioning: four parts, `patch` above a release, `dev-` branches, `<n>.x-dev`, stability
flags, `|` and space in constraints [V-doc]. The platform holds npm's, PEP 440's, Ansible's and Cargo's readers, none of them Composer's [V].

| Option | For | Against |
|---|---|---|
| (a) A leaf `formats/composer/semver` that follows composer/semver 3.6.0's `VersionParser` and `Comparator`, tested with its own tables (chosen) | The order and the matching Composer applies, so an advisory's range, an exposure's range and the runtime mean what Composer means | About 600 lines to keep in step with the library's next release |
| (b) A Semantic Versioning library | Code that exists | `1.0.0.0`, `patch`, `dev-main` and `||` read wrong or not at all |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-004.

### Q-COMPOSER-9 · Errors in npm's JSON shape

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer prints the first 200 bytes of an error's body of `Content-Type: application/json`, or its `warning` member, and nothing of
`application/problem+json` [V-doc]; the Bastion's shapes are `problem`, `npm`, `text`, `distribution` and `galaxy` ([bastion.go](../../../internal/formats/catalog/bastion.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) `{"error": "<detail>", "code": "<code>"}` as `application/json`, the shape `npm` at the Bastion too (chosen) | Composer shows the detail; no new shape in the contract | The detail shows as JSON after Composer's status line |
| (b) `{"warning": "<detail>"}` and a new Bastion shape `composer` | Composer prints "Warning from <url>: <detail>" as a line of its own | A contract change of the Bastion's shapes for a line of output |
| (c) Problem details | The platform's own | Composer prints the status alone |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-008, R-COMPOSER-028.

### Q-COMPOSER-10 · Basic with the token as password, and Bearer; no scheme of its own

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer sends `http-basic` as `Basic` and `bearer` as `Bearer` [V-run]; the authentication stage reads both on every route, a Basic
password only as a token (R-AUTH-001 [V]).

| Option | For | Against |
|---|---|---|
| (a) The platform's Basic and Bearer (chosen) | No platform change; Composer's interactive prompt asks for a user and a password, which a token answers | A user name that means nothing |
| (b) Bearer only | One form | Composer's prompt writes `http-basic`; a first install could not store the credential |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-007.

### Q-COMPOSER-11 · An upload is a `PUT` of the zip at its address

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer has no publish command (the catalogue, [V-doc]); Go's module zips are uploaded the same way ([go.md](go.md) R-GO-006 [V]).
The catalogue's deploy-time version property (PKG-COMPOSER-005) is the generic raw deploy's.

| Option | For | Against |
|---|---|---|
| (a) `PUT <repo>/<name>/<version>.zip`, the raw path the same, the screen reading `composer.json` (chosen) | One `curl` line in CI; the version from the tag the job runs for, as an archive from Git has no `version` | The name is written twice, in the path and in `composer.json` |
| (b) A multipart form with a version field | One endpoint for any path | A form for one archive and one string |
| (c) The version only from `composer.json` | No path to write | Most packages' `composer.json` names no version, as Composer recommends [V-doc] |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-009.

### Q-COMPOSER-12 · The archive is a zip read as Composer reads it

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Zip only, `composer.json` at the root or in the only top-level directory, by Composer's rule (chosen) | `composer archive`'s default and every version-control host's archive; what Quader accepts Composer installs | A tar a team builds by hand is refused |
| (b) Zip and tar | Every archive Composer extracts | A second untrusted reader for a rare upload |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-010.

### Q-COMPOSER-13 · A local holds tagged versions only, no `dev-` branches

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: a dev version's content changes with every commit while its version stays; a local's versions never change (R-COMPOSER-011).

| Option | For | Against |
|---|---|---|
| (a) Refuse a `dev` stability on upload (chosen) | A version once holds without an exception; every lock of a local's version stays true | A team that installs a branch keeps a `vcs` repository for it |
| (b) A dev version replaced by each upload, its earlier archives kept by reference | Branch builds from CI | A mutable version in a class whose rule is immutability, and a cleanup of its own |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-009.

### Q-COMPOSER-14 · A version once; the same bytes again answer `200`

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `409` for other bytes, `200` for the same, by normalized version; the tombstone's digest after a delete (chosen) | A CI job that runs twice passes; every lock's `shasum` stays true; Cargo's and Go's rule | — |
| (b) Replace on upload | A fix without a new version | Every lock written before breaks on its `shasum` |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-011.

### Q-COMPOSER-15 · A local's entry is the `composer.json` keys Composer's loader reads

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer's `ArrayLoader` reads `name`, `version`, `type`, `target-dir`, `extra`, `bin`, `license`, `time`, `published-time`, `dist`,
`source`, the five link kinds, `suggest`, `autoload`, `autoload-dev`, `include-path`, `php-ext`, `homepage`, `keywords`, `description`,
`authors`, `support`, `funding`, `abandoned`, `notification-url`, `archive`, `scripts`, `default-branch`, `installation-source` and
`transport-options` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The loader's keys as `composer.json` gives them, but those Quader writes (`version`, `version_normalized`, `dist`, `time` where `composer.json` has none, `published-time`, `abandoned`) and those no repository may set (`source`, `notification-url`, `installation-source`, `transport-options`, `default-branch`) (chosen) | What Packagist's entries carry; root-only keys (`config`, `repositories`, `minimum-stability`) never reach a consumer | — |
| (b) The whole `composer.json` | Nothing to choose | A package's `repositories` or `config` in a consumer's metadata, which Composer ignores and a reader misreads |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-005, R-COMPOSER-009.

### Q-COMPOSER-16 · `abandoned` is the platform's package deprecation

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The `Deprecator` with the subject `package` and the replacement as the alternate (chosen) | Marked as every format's deprecation (R-API-085); `composer audit` reports it [V-doc] | Composer's `abandoned` is per version in the metadata; Quader writes it into every version |
| (b) Only what `composer.json` says at upload | No operation | A package is abandoned after its last release, never in it |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-012.

### Q-COMPOSER-17 · A remote reads Composer 2 upstreams; the root document is its discovery document

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the catalogue names an upstream URL for archives and a registry URL for metadata (PKG-COMPOSER-007); Packagist's metadata names
archives on version-control hosts and Drupal's on its file server [V-live].

| Option | For | Against |
|---|---|---|
| (a) One URL, the repository's; `packages.json` read as the discovery document; the entries name the archives (chosen) | What a person types is what Composer takes; no second address that can disagree | — |
| (b) A registry URL and an archive URL | The catalogue's two fields | One of them is ignored by every Composer upstream in use |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-014.

### Q-COMPOSER-18 · A remote drops `source` and leaves out a version without a usable `dist`

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the owner's rule that no answer sends a client outside Quader for an artifact's bytes (2026-12-15,
[decisions.md](../../projektplan/decisions.md)); Composer with `--prefer-source` or `preferred-install: source` clones `source`
[V-doc], and with no `source` installs the `dist` [V-run]; the generic Git, Mercurial and Subversion drivers write no `dist` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) Drop `source` everywhere; leave out a version with no `dist` Quader can serve (chosen) | No clone past curation, the gate or the rules (PKG-COMPOSER-011); a client needs no route to any host but Quader | A package whose host offers no archive cannot be installed through Quader |
| (b) Keep `source` for dev versions | Branch checkouts for development | Clones from outside Quader, which the owner's rule excludes |
| (c) Fetch `source` with Git and serve an archive | Every version installable | A Git client in the remote (Terraform's is that format's own, [git_source.go](../../../internal/formats/terraform/git_source.go) [V]) and Mercurial and Subversion besides |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-015.

### Q-COMPOSER-19 · What else a remote changes in an entry

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `notification-url` and the document's `security-advisories` dropped, `filter` kept, every other key as the upstream wrote it (chosen) | No report of installs to the upstream; one source of advisories, Quader's; Composer resolves `require`, `replace`, `provide`, platform packages and branch aliases as it would from Packagist | — |
| (b) Keep the upstream's `security-advisories` | Packagist's partial advisories for free | Two sources, one of which knows no internal name |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-015.

### Q-COMPOSER-20 · A remote follows the `dist` URL as written; no download templates

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the catalogue offers download providers and a custom template with positional placeholders (PKG-COMPOSER-008) and leaves open
whether the custom one is supported; every Composer upstream read names its archives in its entries [V-live], and Drupal's carry SHA-1
`shasum`s [V-live].

| Option | For | Against |
|---|---|---|
| (a) The entry's URL, the hosts in `extraHosts`, the presets carrying their hosts (chosen) | Nothing to configure; what Composer would fetch is what Quader fetches | A package on a host no preset names needs that host added |
| (b) Providers and a template | Archives from `git.drupalcode.org` instead of `ftp.drupal.org` | A second address per version that can disagree with the entry and its `shasum` |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-016.

### Q-COMPOSER-21 · `shasum`: the upstream's checked, the stored archive's stated

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the archives of GitHub, GitLab and Bitbucket come with an empty `shasum` [V-doc, V-live]; Drupal's with one [V-live]; Helm's remote
states a stored archive's digest the same way ([helm.md](helm.md) R-HELM-013 [V]); R-REPO-041's `require` asks for SHA-256 or stronger [V].

| Option | For | Against |
|---|---|---|
| (a) Check a given `shasum` under R-REPO-041's policy, `require` not applicable as the digest is SHA-1; state the stored archive's SHA-1 once stored (chosen) | Composer checks the bytes Quader serves from the second install on; a changed archive upstream changes nothing served | A lock written before the first storing carries an empty `shasum` |
| (b) Pass the upstream's `shasum` through | The upstream's word | An empty `shasum` for every GitHub package, for ever |
| (c) Declare the check always on (`ChecksumAlwaysVerified`) | No policy to set | Every GitHub archive would be refused |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-006, R-COMPOSER-016.

### Q-COMPOSER-22 · Two presets: Packagist and Drupal

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: R-REPO-062's rule (Q-REPO-321): a public registry of the format's ecosystem whose address is the same for every user, whose probe
answers without a credential, and that the remote serves with a URL and hosts alone. The owner kept one Helm preset because none of Helm's
was leading (2026-12-17). Packagist is Composer's default registry; every Drupal 8 and later site requires packages.drupal.org/8 for its
modules (the catalogue's PKG-COMPOSER-009) [V-live]; wpackagist serves Composer 1 only [V-live]; packages.drupal.org/7 answers too
[V-live], for Drupal 7, which no longer receives core support [I].

| Option | For | Against |
|---|---|---|
| (a) `packagist` (default) and `drupal` (`/8/`) (chosen) | The two registries a PHP team uses; both pass the probe and need hosts alone | — |
| (b) Packagist alone | One choice | A Drupal team types the URL and the file host |
| (c) Also wpackagist and Drupal 7 | More one-click choices | A preset that fails its test; a registry of an ended release |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-018, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062.

### Q-COMPOSER-23 · No terms on either preset; a contact in the `User-Agent` is the operator's

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: a preset carries terms only where the provider restricts use (R-REPO-062; Anaconda's alone today). Packagist publishes no terms of
service and asks in its API documentation for a `User-Agent` with a contact, at most 10 concurrent requests and `If-Modified-Since`,
warning that it may block addresses otherwise [V-live]; Drupal.org's terms restrict no proxy [V-live].

| Option | For | Against |
|---|---|---|
| (a) No `Terms`; the remote's guide names the custom `User-Agent` header for a contact (chosen) | Nothing to confirm where nothing is restricted; the contact is the operator's to give, never Quader's | A remote without it sends `quader/<version>` with no contact |
| (b) Terms for Packagist's best practices | A dialog before use | A confirmation of practices that are no terms; Quader revalidates and bounds its flights already |

**Choice:** (a) with
[Q-REPO-77070](../repositories-and-proxy.md#q-repo-77070--the-contact-address-is-a-setting-of-the-installation-and-goes-only-to-a-registry-that-asks):
the operator gives the contact once, for the installation. **Applied in the spec:** R-COMPOSER-018.

### Q-COMPOSER-24 · A virtual repository: the first member wins a version

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the catalogue leaves the merge open (PKG-COMPOSER-010); Composer stops at the first repository that has a name.

| Option | For | Against |
|---|---|---|
| (a) The union by normalized version after claims, the first member in the resolution order wins a version (chosen) | Every format's rule (R-REPO-019); a local's own builds and the public versions of one name in one list | A name nobody claims takes versions from every member (H-4221) |
| (b) The first member that has the name serves it whole | Composer's own rule | A remote's newer versions hidden behind a local's one version, or the reverse |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-019.

### Q-COMPOSER-25 · Quader answers `security-advisories` from its own data; no forward mode

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer posts every name of a tree to the repository's `api-url` and blocks affected versions by default [V-run]; npm's audit has a
`forward` mode with withholding rules of its own (R-NPM-038), NuGet an `upstream` pass-through (R-VULN-018). OSV's `Packagist` holds
GitHub's and Drupal's advisories [V-live].

| Option | For | Against |
|---|---|---|
| (a) `local` or `off`; `local` by default while advisory data is on (chosen) | No name of the organization leaves Quader; one source for the screens and the client; nothing to forward | An advisory only Packagist's own database holds is missed (H-4214) |
| (b) Also `upstream`: forward to Packagist's API | Packagist's database too | The names of a tree posted to Packagist, withholding to build again |
| (c) Pass the upstream's partial advisories in the documents | No request | Identifiers and ranges only, no titles; none for a local |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-021.

### Q-COMPOSER-26 · Drupal's records match the same names; `DRUPAL-` is attributed to Drupal's database

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: 837 of OSV's 932 `DRUPAL-` records name the ecosystem `Packagist:https://packages.drupal.org/8`, 95 plain `Packagist` [V-live]; a
`drupal/<module>` name on packages.drupal.org is the project drupal.org publishes, and its versions are those Drupal's registry serves
[V-live]. An adapter may read a qualified ecosystem (`QualifiedAdapter` [V]).

| Option | For | Against |
|---|---|---|
| (a) Read the qualifier `https://packages.drupal.org/8` under the plain names; attribute `DRUPAL-` to Drupal's database, MIT, linked at drupal.org (chosen) | Every Drupal module's advisory reaches a remote of the preset and a virtual over it; the source named as GHSA's and RustSec's are | A `drupal/` name another registry served would match too, which no registry does today [I] |
| (b) Plain `Packagist` only | No qualifier | 837 advisories of Drupal's modules unseen |
| (c) Match qualified records only through a remote of packages.drupal.org | Exact | A local copy of a module and a virtual's merged view lose them |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-026.

### Q-COMPOSER-27 · The upstream's filter lists are passed through and Quader acts on none

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Packagist announces a `malware` list whose marks stand in each package document's `filter` [V-live]; Composer blocks marked
versions by default, on `install` too [V-doc]; Packagist removes a malicious package entirely as well (`404` [V-live]).

| Option | For | Against |
|---|---|---|
| (a) Announce the lists with `metadata: true` and keep the documents' marks; Quader itself acts on none (chosen) | Composer protects as it would against Packagist, at no cost; Quader's own gate and `MAL-` advisories stay its own protection | A client that turned the policy off installs a marked version Quader stored (H-4219) |
| (b) Also hold back a marked version | Protection without the client's policy | An upstream's list deciding what Quader serves, beside the delivery rules that are for that |
| (c) Drop the lists | One source | Composer's malware protection lost through Quader |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-022.

### Q-COMPOSER-28 · The runtime is PHP, from `require.php`

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: a version's `require.php` is the PHP it runs on [V-doc]; endoflife.date's `php` lists the lines with their end of security support
(8.1 ended 2025-12-31, 8.2 ends 2026-12-31) [V-live]; a version that cannot run on any supported line grades C at best (R-VULN-038).

| Option | For | Against |
|---|---|---|
| (a) PHP by `require.php`, read with R-COMPOSER-004 (chosen) | The runtime every PHP package names; the grade says when a package needs an ended PHP | `ext-*` requirements are not judged |
| (b) No runtime | Nothing to read | A package for PHP 7 only grades as one for PHP 8 |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-026.

### Q-COMPOSER-29 · The setup: `composer repo`, the token through Composer's prompt or `COMPOSER_AUTH`

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer 2.11's `composer repo add` and `repo disable packagist.org` write the repository [V-run]; on a `401` Composer asks for a
user and a hidden password and offers to store them [V-doc]; `COMPOSER_AUTH` holds `auth.json`'s content in the environment [V-doc];
`composer config bearer.<host> <token>` takes the token as an argument [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `composer repo` for the repository, Composer's prompt on a workstation, `COMPOSER_AUTH` in CI (chosen) | The token is never an argument, a URL or a file the snippet writes; Composer stores it where it reads it | The first install asks for a user name that means nothing |
| (b) `composer config --auth bearer.<host> <token>` | One line | The token in the shell's history and the process list |
| (c) `auth.json` written beside `composer.json` | Explicit | A file with the token in the project, one `git add` from a leak |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-024.

### Q-COMPOSER-30 · No search, list or providers API

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) None of the three (chosen) | Composer resolves, installs and audits without them; Quader's own search finds every package (R-API-062) | `composer search` and `composer show --available` find nothing through Quader |
| (b) `search` over stored packages and a remote's upstream | The command works | A second search with its own paging and limits for a command the screens answer |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-002.

### Q-COMPOSER-31 · Exposure by name, version and Composer constraint

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Globs over the name and the version, `range` a Composer constraint, `prereleases` by stability (chosen) | What a person writes in `composer.json` is what an endpoint's rule takes | — |
| (b) Globs only | Nothing to parse | "1.x and later" cannot be said |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-027.

### Q-COMPOSER-32 · One e2e set of two cases in the official Composer image

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)): a format adds a small, constant amount; one case per thing
its client does differently. The official image `composer:2.11.4` is 78,955,719 bytes compressed for amd64 [V-live].

| Option | For | Against |
|---|---|---|
| (a) Two cases: an install through the virtual over a local and the stub, with the lock and a locked install; a revoked token (chosen) | Composer's own reading of Quader (the credential before the `401`, the minified documents, `shasum`, the lock's URLs, `--prefer-source` on a `dist`) once | The advisories and the filter lists are shown in the integration tier only |
| (b) Also `composer audit` against seeded advisory data | The client's audit | OSV data or a seed in the cluster for one line of output the integration tier proves with Composer's request |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-029.

### Q-COMPOSER-33 · `composer.json` is checked by Composer's loader, and more strictly where Composer would misread it

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Composer's `ValidatingArrayLoader` reports errors and warnings; Packagist refuses a package with an error and drops what a
warning names [V-doc]. A link name outside Composer's name rule is only a warning, and the loader then skips its check of the name's
characters; the loader casts a float or a boolean `version` to a string (`1.10` becomes `1.1`), reads `time` with PHP's `DateTime`,
which takes "tomorrow", and checks neither `autoload-dev` nor `archive`, whose wrong type stops Composer's `ArrayLoader` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The loader's errors and warnings on the kept members, stricter where Composer misreads: a link's characters always checked, `version` a string or an integer, `time` a date of the forms packages write, `autoload-dev` and `archive` of their types, a key named twice refused (chosen) | What `composer validate` and Packagist accept, but for an archive Composer could not read or would read otherwise | A package with `"version": 1.5` or a `time` of "tomorrow", which Packagist takes, is refused |
| (b) The loader as it is | Exactly Packagist's acceptance | A link that can never resolve, a version stored as another, an entry that stops a client's install |
| (c) Every link name by Composer's name rule | One rule for all names | Refuses packages Composer and Packagist read, whose links name `Acme/Lib` |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-010.

### Q-COMPOSER-34 · The advisories' address has no trailing slash

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the page named the advisories' route `api/security-advisories/`, Packagist's spelling. A Bastion forwards a read with a body
only on a route its format declares, and a declared route is matched by whole segments, none of them empty
([bastion.md](../bastion.md) R-BAS-095, `BodyRoute` of [bastion.go](../../../internal/formats/catalog/bastion.go) [V]): a trailing slash
is an empty segment, and the catalog refuses the format's facts. Composer posts to the root document's `api-url` as written [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The route is `api/security-advisories` and the root document names it so (chosen) | The Bastion's rule as it is; Composer reads any `api-url` | Another spelling than Packagist's |
| (b) The Bastion's body routes accept a trailing slash | Packagist's spelling | A change of the Bastion's interface for one spelling |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-002, R-COMPOSER-021.

### Q-COMPOSER-35 · A copy keeps the version's dates

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: a version's entry carries `time` and `published-time` (R-COMPOSER-005); a copy or move (R-STOR-015) stores the version in a second
repository. Composer orders nothing by these dates; `composer outdated` and the screens show them.

| Option | For | Against |
|---|---|---|
| (a) The target's row keeps the source's entry and dates, the audit event names `copiedFrom` (chosen) | A promoted version is the same release in every repository; one `composer.lock` reads the same entry through either | When it reached the target is read in the audit log, not in the entry |
| (b) The target's `published-time` is the copy's second | The entry says when the target got it | The same version shows two release dates; a promotion looks like a new release |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-013.

### Q-COMPOSER-36 · A dev version's archive on a remote is addressed below `<name>~dev`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a remote fetches an archive from the address its document's entry names, a row of the remote's URL map (R-COMPOSER-016). An
archive asked before any document of its package was stored (a lock installed after a purge) makes the engine fill the document the
format names for the archive's path first: `NamingDocument` of `DocumentNamedArtifacts` names one document per path
([remote.go](../../../internal/formats/remote.go) [V]). A package has two documents, and `dist/<name>/<token>.<type>` does not say which
of them names the archive. Packagist lists a version only in the document of its stability: monolog's tagged versions' document lists 93
versions and no `dev` one [V-live, 2026-12-19].

| Option | For | Against |
|---|---|---|
| (a) A dev version's archive is at `dist/<name>~dev/<token>.<type>`; `NamingDocument` names the dev versions' document for it and the tagged versions' for any other; an entry in the document of the other stability is left out and counted (`stability`) (chosen) | One document per archive, as the engine's contract has it; the address says the stability as the documents' names do | A second shape of a remote's archive address |
| (b) One address; `NamingDocument` names the tagged versions' document | One shape | A dev archive asked first after a purge answers `404` until a client reads the dev versions' document, or the contract names two documents per path |
| (c) The archive's address in a column of the version row | No second shape | The row exists only after the first fill, and the case is the archive asked before any fill |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-002, R-COMPOSER-006, R-COMPOSER-014, R-COMPOSER-015, R-COMPOSER-016.

### Q-COMPOSER-37 · A remote's catalogue looks a package up by its name now and names the guide `composer`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.

Context: a format with the class `remote` registers only with a catalogue, the lookup by
exact name and `VersionProbe` at least, and a probe route ([catalogue.go](../../../internal/formats/catalogue.go),
[formats.go](../../../internal/formats/formats.go) [V]); kit check 22 refuses `search: none` without a guide of the closed list
`discover.NameGuides`, and no guide of the list points at Packagist. The owner's complaint of 2026-12-18 that a first lookup on a remote
found nothing asks the lookup to find a package by the name its upstream shows.

| Option | For | Against |
|---|---|---|
| (a) The lookup by exact name over both documents and `VersionProbe` now, search `none` with a new guide `composer`; the search through the discovery document's `search` with the mirror (chosen) | A remote can be curated from its first package; the guide says where Packagist and Drupal.org show a package's name | A value added to the frozen contract ([ADR-735](../../decisions.md#adr-735--the-name-guides-gain-composer)) and the screen's words for it |
| (b) The whole catalogue, the search included, now | The tab Upstream complete at once | The search's template, its hosts and the presets' catalogue hosts belong with the mirror and the connection test |
| (c) A guide of another format (`npm`) | No contract change | The screen sends the reader to npm's site |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-018; [remote-curation.md](../remote-curation.md) R-CUR-029.

### Q-COMPOSER-38 · A lookup reads Composer's commands, Packagist's page and a Drupal project page

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: the measurement of 2026-12-19 on the presets Packagist and Drupal: of 25 lookups, people type a bare name in either case, a command,
`name:constraint` and a page's address (Q-CUR-286). Composer reads a name and its constraint by `VersionParser::parseNameVersionPairs`: the
first `=`, `:` or space ends the
name [V-doc]. A constraint names a set of versions, not one; the lookup's version filters the first page by text (Q-CUR-288).

| Option | For | Against |
|---|---|---|
| (a) The name as Composer splits it; a version only where the constraint normalizes to one (`3.8.1`, `v3.8.1`, `3.8.1@dev`, `dev-main#<ref>`); a constraint opens the package with its newest versions (chosen) | The filter shows the version the text named and never an empty page for `^3.0`; the same rule as the version canon | `composer require monolog/monolog 3.8.1` in two words reads the name alone |
| (b) A constraint filters the versions it matches | The page shows what Composer would pick from | A filter by text cannot say `^3.0`; Composer's solver in the lookup |
| (c) Drop every version | Simple | `…#3.8.1` and `name:3.8.1` lose what they named |

Drupal.org names a project's page by the project alone and its releases `<core>.x-<version>` (`8.x-1.15`) where Drupal's repository lists
`1.15.0` [V-live]. The page reads as `drupal/<project>` on any Composer remote, the release as the version after the core line. Core's
page `drupal.org/project/drupal` reads as `drupal/core`, core's Composer package: Packagist lists its versions, Drupal's repository names it
without a version and has no `drupal/drupal` [V-live].

**Choice:** (a). **Applied in the spec:** R-COMPOSER-018; [remote-curation.md](../remote-curation.md) R-CUR-029.

### Q-COMPOSER-39 · A document whose entries offer no dist Quader serves lists none

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: Drupal's document of a project's dev versions lists its branches as Git sources with `"dist": null` (`drupal/token~dev.json`,
one entry `dev-1.x` [V-live]); if a document of which no version is served were a failure, every lookup on the preset Drupal would be one, and
so would the install of a client whose `minimum-stability` is `dev`.

| Option | For | Against |
|---|---|---|
| (a) A document whose entries are read but none has a `dist` Quader serves lists none, its entries counted as left out; a document none of whose entries is read stays a `502` (chosen) | The same answer as for one such version (R-COMPOSER-015): Composer reports the version as not found; the lookup finds the tagged versions | A package with source-only versions looks empty rather than broken |
| (b) The catalogue skips the dev document's `502` | The lookup works | A client's install still fails |
| (c) Keep the `502` | — | Every Drupal project fails the lookup and a dev install |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-015.

### Q-COMPOSER-40 · The search is the one packages.json names, a package's full name first

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: the owner's complaint of 2026-12-18 that a first try on a fresh remote finds nothing. Packagist's and Drupal's `packages.json`
name a `search` template, `https://packagist.org/search.json?q=%query%&type=%type%` and `/8/search.json?s=%query%`; both answer
`{results[], total, next}`, 15 and 50 hits a page [V-live]. Packagist's search for `monolog` names `monolog/monolog` first; Drupal's for
`token` names `drupal/token` first, and for `drupal/token` three other projects and not `drupal/token` [V-live, one request each].

| Option | For | Against |
|---|---|---|
| (a) The template `packages.json` names, as `composer search` asks it, `next` followed on the same address up to 100 hits; a text that is a package's name read from the package's documents first and named as the first hit; the hint `composerSearch` (chosen) | One rule for every Composer repository; `drupal/token` found on Drupal as on Packagist; no Site beside the search (kit check 22) | Two document reads before the search for a text shaped as a name; a contract value (ADR-761) |
| (b) The template alone | No extra reads | `drupal/token`, the form Drupal.org shows, finds nothing on Drupal |
| (c) Packagist's API by its address, no search elsewhere | Packagist's whole API | Drupal and every private repository search nothing |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-018; [remote-curation.md](../remote-curation.md) Q-CUR-166's table.

### Q-COMPOSER-41 · A version is named as Packagist shows it

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: Composer's normalized forms are `1.2.0.0` for `1.2.0` and `2.9999999.9999999.9999999-dev` for `2.x-dev`; Packagist, `composer show` and
the documents print `1.2.0` and `2.x-dev`.

| Option | For | Against |
|---|---|---|
| (a) The canon is the display form of the normalized version: a fourth part `0` dropped, a dev branch's nines as `x`, kept where the short form would read back as another version (a date's `2026.12.18.0`) (chosen) | A person reads the version they know; `1.2.0`, `v1.2.0` and `1.2.0.0` still fold to one, so a rule matches all three | The canon differs from the order key, which stays the normalized form |
| (b) The normalized form in the canon, the display form beside it | Nothing in the canon changes | Two names per version in the API and the rules |
| (c) The version as the upstream wrote it | Exactly Packagist's | `v1.2.0` and `1.2.0` two versions to a rule |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-018.

### Q-COMPOSER-42 · The hint reads the answer alone; a metadata-url on another host is the first document's 502

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: the plan named a hint `composer_metadata_host` for a `metadata-url` on a host the remote may not reach. `ProbeHinter` reads the
answer and nothing else (ADR-329); the remote's hosts are not in it.

| Option | For | Against |
|---|---|---|
| (a) No such hint: the stage Format names the documents' address (`metadataUrl`, ADR-761), and the first document answers `502 foreign_host_denied` with the host (chosen) | The contract's rule stands; the address is on the screen | The test passes for an upstream whose documents the remote cannot read |
| (b) The remote's hosts in `ProbeAnswer` | The test fails where the documents would | A contract change for one format's case; Packagist's and Drupal's own documents are on the upstream's host [V-live] |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-018.

### Q-COMPOSER-43 · The advisories' answer is rendered per request

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: NuGet's page is cached (R-VULN-018). It holds a whole ecosystem and is costly to render; a
Composer request names the packages of one tree, up to 500 [V-doc], and is answered by one indexed query, as npm's audit in mode `local`
is (R-VULN-017). The page cache is NuGet's (`vuln_nuget_page`, 32 MiB).

| Option | For | Against |
|---|---|---|
| (a) Render per request, `Cache-Control: private, max-age=600` (chosen) | Nothing to flush; a change of the data, a claim or a repository is in the next answer; NuGet's pages keep the cache | One query per request |
| (b) Cache per replica, data epoch, claim holders and name set | A repeated request costs no query | Each tree is its own entry and evicts NuGet's pages; the cache renamed and shared across formats |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-021.

### Q-COMPOSER-44 · `affectedVersions` names the versions as the record writes them and only constraints Composer reads

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: Composer parses each advisory's `affectedVersions` with composer/semver and fails the whole request on one it cannot read [V-doc].
Drupal's records list every affected version in `versions[]` beside the range that holds them (58 for `DRUPAL-CORE-2018-001`
[V-live]). Packagist joins alternatives with `|`, Drupal's database and this page with ` || ` [V-live].

| Option | For | Against |
|---|---|---|
| (a) Versions as written, ordered by R-COMPOSER-004; an explicit version only when no range of its entry holds it; a part composer/semver cannot parse left out, and a record without parts not listed; ` \|\| ` (chosen) | Every answer is one Composer reads; the constraint stays short; it reads as the record | A record whose every version is unreadable is not shown to the client (the screens show it) |
| (b) Normalized versions (`1.0.0.0`) | One form | Reads unlike any record or Packagist's answer |
| (c) Every explicit version as `==V` | Literal | Drupal's answers grow by every listed version |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-021.

### Q-COMPOSER-45 · A version's README is read from its stored archive when its page asks

Status: **Superseded** by [Q-COMPOSER-7450](#q-composer-7450--a-versions-readme-is-read-once-and-kept-in-its-row) on 2026-12-27. Decided by the development agent on
2026-12-19.

Context: Packagist shows the README of a package's archive; composer.json's `readme` names it, `README.md` by default [V-doc]. Quader keeps a
version's entry and its archive, no README. Cargo and npm receive theirs with the publish and keep it in their rows.

| Option | For | Against |
|---|---|---|
| (a) Read at the request from the stored archive, at most 16 MiB of it, the README cut at 64 KiB (chosen) | No migration, nothing to keep in step, a remote's version shows its README as a local's | Each view of a version's page reads the archive once for the facts and once for the README; a larger archive shows none |
| (b) A column of the README, written by the upload, the fill and the copy | One read of a row | A migration and a fill of every stored version; the text held twice |
| (c) The README in the version's generic attributes | No migration | 64 KiB in a row every list reads |

**Choice:** (a), until Q-COMPOSER-7450.

### Q-COMPOSER-46 · Every numbered version is in one version line

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: the cleanup's conditions compare a version only with the versions of its own line ([storage.md](../storage.md) R-STOR-038); a
line is a group of versions, not their major and minor.

| Option | For | Against |
|---|---|---|
| (a) One line for every numbered version, the first three of the normalized version's numbers; a dev branch a line of its own, `dev-<branch>` (chosen) | "Not in the current major" and "older patch of an older minor" compare across majors and minors, as for npm and Cargo | — |
| (b) A line per `<major>.<minor>` | As first written | Each line holds one minor: neither condition ever selects a version |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-026.

### Q-COMPOSER-48 · A remote member's archive through a virtual is served only where the virtual's document names it

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: a remote's own archive request reads the version's row and its entry first (`handleRemoteDist`), so the delivery rules and the
caller's reads decide before the upstream is asked. Through a virtual the engine walks the members by path; a `dist/` path names a token,
not a version, and the engine's fetch asks the remote member without a version's check.

| Option | For | Against |
|---|---|---|
| (a) Read the virtual's document for the caller first; an archive it does not name is `404` (chosen) | The document and the archive agree: what a client cannot see it cannot fetch, a claimed name's archive included; the merged document is cached, so the check is one cache read | One document read per archive request on a miss of the merged-metadata cache |
| (b) The engine's walk alone | No read | A version the document leaves out (a claim, a delivery rule, a member the caller may not read) is fetched by its address |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-019.

### Q-COMPOSER-49 · A virtual's filter lists are the union of its remote members' lists; a member that cannot answer is left out

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: the virtual's `packages.json` is the first document Composer reads; its `filter` only says which lists the documents may mark
(Q-COMPOSER-27).

| Option | For | Against |
|---|---|---|
| (a) The union of the lists each remote member stored from its upstream, each list as the first member names it; a member whose root document cannot be read left out (chosen) | As a merge leaves out a member that cannot answer (R-REPO-020); one unreachable upstream does not stop every install | While that member is out, its lists are not announced and Composer does not read its marks |
| (b) `502` while any member cannot answer | Every list announced or none | One upstream's outage stops every install through the virtual |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-022.

### Q-COMPOSER-50 · A virtual's document of which the caller reads no entry answers `404`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: a local answers `p2/<name>~dev.json` with an empty list when it holds tagged versions of the name only. Composer reads a `404` of
a package's document as a repository that does not have the package [I].

| Option | For | Against |
|---|---|---|
| (a) `404` when no entry is left for the caller (chosen) | One rule for a name no member holds, for a name every entry of which the caller may not read and for an empty stability; nothing tells the caller the name exists | The virtual answers an empty `~dev` unlike a local |
| (b) An empty list when any member holds the name | As a local | A caller who may read none of its entries learns that the name exists |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-019.

### Q-COMPOSER-51 · A remote of another upstream than Packagist keeps Packagist in the setup

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: a Drupal site requires `drupal/*` from packages.drupal.org/8 and everything else (Symfony, Guzzle) from Packagist [V-doc]; a
remote of Drupal serves Drupal's packages alone. The setup reads the remote's URL (`SetupFacter`).

| Option | For | Against |
|---|---|---|
| (a) `composer repo disable packagist.org` for a remote of Packagist and a virtual; a remote of another upstream keeps Packagist (chosen) | The Drupal remote's setup works as pasted; the plain path for everything through Quader stays the virtual | Composer asks Packagist directly for what the remote lacks |
| (b) Every remote disables Packagist | One rule | A Drupal project's `composer install` fails on its first Symfony package |
| (c) No remote disables Packagist | One rule | A remote of Packagist is passed by every name Composer finds first at Packagist |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-024.

### Q-COMPOSER-52 · The upload dialog reads `composer.json` in the browser

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: the dialog asks **Version** only when the archive's `composer.json` names none (R-COMPOSER-025), and the address of an upload
names the package and the version (R-COMPOSER-009). `composer archive` writes a zip of deflated entries through PHP's
`ZipArchive` [I]; browsers decompress deflate with `DecompressionStream` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The dialog reads the zip's central directory and `composer.json` (at most 1 MiB, at the root or in the one top folder) in the browser (chosen) | The package is named before the upload, the field appears only when needed, the address is the archive's own | A reader in the web client beside the server's |
| (b) A first request that only reads the archive on the server | One reader | The archive sent twice, or a stored draft |
| (c) Always ask the version | No reader | A field a plain user fills with what the archive already says |

An archive the browser cannot read goes to `package.zip`; the server's `422 content_refused` names the archive's own path, which the
dialog follows once (R-COMPOSER-009). **Choice:** (a). **Applied in the spec:** R-COMPOSER-025, H-4284.

### Q-COMPOSER-53 · The upload's `curl` reads the token from standard input

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: R-COMPOSER-024 keeps the token out of every argument; `curl -H "Authorization: Bearer $QUADER_TOKEN"` puts it into curl's argument
list, which the process list shows [V-doc]. `curl --config -` reads options from standard input [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `curl --config -` with `user = "quader:${QUADER_TOKEN}"` from a here-document (chosen) | The token in no argument; Basic with any user is R-COMPOSER-007's | Three lines instead of one |
| (b) `-H "Authorization: Bearer $QUADER_TOKEN"` | One line | The token in the process list |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-024.

### Q-COMPOSER-54 · An archive is recorded only with an entry that names what its fill was held to

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the
owner objects.

Context: the gate reads the entry's `shasum` and the engine holds the archive to it (R-COMPOSER-016); the commit records an entry of the
document. Another request may refresh the document in between, for as long as the archive downloads. Read again at the commit, an entry the
upstream rewrote with another `shasum` would be recorded for bytes held to the old one. Unlike a
`.gem` (Q-GEMS-55), an archive does not name its version, so the entry cannot be rebuilt from the bytes; the commit learns what the
archive was held to (`CommitEvent.Verified`, [Q-ARCH-1381](../architecture.md#q-arch-1381--the-commit-of-a-fill-carries-the-digests-the-engine-held-it-to)).

| Option | For | Against |
|---|---|---|
| (a) Record the stored document's entry only where it names the SHA-1 the archive was held to, else `502` and nothing stored; an archive held to nothing takes its address's entry (chosen) | Every recorded entry describes the bytes held to it; the next request holds the archive to what the document says by then, or answers `404` | A refresh in the window costs one download and one `502` |
| (b) Record the refreshed entry as it is (before) | No refusal | An entry with another `shasum`, and perhaps another `require`, recorded for these bytes |
| (c) Write the held SHA-1 into the refreshed entry's `dist` | No refusal | An entry no upstream wrote: the members of one document with the checksum of another |
| (d) Carry the gate's entry to the commit | The entry the gate read, also of a version the upstream dropped | A contract field for one format's window, holding an entry the upstream has replaced |

**Choice:** (a). An archive held to nothing (an empty `shasum`, or a policy that compares none) is tied to no entry by its bytes, so the
entry of its address is recorded, as without a refresh. Nothing Composer records says an archive was checked: the row's digests and every
`shasum` Quader states are the stored archive's, so an unchecked archive cannot read as checked. **Applied in the spec:** R-COMPOSER-016.

### Q-COMPOSER-55 · Two versions of one upstream archive have an address each

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until
the owner objects.

Context: two tags on one commit share `reference`, `dist.url` and `shasum`. An address made of the `reference` alone,
`dist/<name>/<token>.<type>` (Q-COMPOSER-6), would be one for both entries and tell neither the handler nor the commit which version is asked.

| Option | For | Against |
|---|---|---|
| (a) The version's segment in the address, `dist/<name>/<version>/<token>.<type>`: the entry's `version` where it is a token, else its hash (chosen) | A request names its version: one entry, one rule decision, one item, one row; the files tree shows versions before hashes (R-UI-283) | An upstream archive of two versions is fetched once per version (stored once); a branch with a slash is a hash in the address |
| (b) One address; the version `distVersion` admitted carried to the commit | No second fetch | The stored item is one version's: the other version's request finds it and is decided by the first's rules |
| (c) One address, served while any of its versions is admitted | No second fetch | A rule on one version stops nothing its sibling admits; an item cannot lead two versions |
| (d) The first entry at the address (before) | None | The order of the upstream's document decides which version is refused, served and recorded |

**Choice:** (a). A client reads each version's own `dist.url` and its lock keeps it; a held-back version answers `403` at its address before
the upstream is asked, the other is served at its own. Each stored version has its item, its row (with the upstream's entry) and its
`shasum` stated from its stored archive; the two items share one blob. The removal of one archive takes the row of the version its address
names, not the other's of the same SHA-256. **Applied in the spec:** R-COMPOSER-002, R-COMPOSER-006, R-COMPOSER-014, R-COMPOSER-016.

### Q-COMPOSER-56 · What a minified document expands to is bounded as a whole and charged

Status: **Decided by the development agent** on 2026-12-23 — selected from the options below; it stands until
the owner objects.

Context: a version of a minified document names only what differs from the one before. Bounds on the number of versions and on each entry do not
bound their sum: 29 KB with 1,500 members in the first of 670 versions stand for a million members, and at those bounds a document of about 1.5
MiB for some 100 GB [I]. Read on
repo.packagist.org on 2026-12-23 [V-live]:

| Package | Versions | Members as expanded | Text as expanded |
|---|---|---|---|
| `laravel/framework` | 1,330 | 29,652 | 7.48 MB |
| `aws/aws-sdk-php` | 2,588 | 50,803 | 5.31 MB |
| `symfony/symfony` | – | – | 4.72 MB |

| Option | For | Against |
|---|---|---|
| (a) A running sum with a bound: 1,000,000 members and 64 MiB of text over all entries as expanded, counted before each entry is built and charged as it grows (chosen) | One place every reader passes; 20 times the members and 8 times the text of the largest document read; 64 MiB is a rendered document's bound already | A request may hold up to 1,000,000 members, charged |
| (b) Keep the differences and expand while writing | The memory of one entry | The filter, the merge and the held versions take whole entries: all three rewritten for memory that (a) bounds and charges |

**Choice:** (a). The entries of one document share their values, so a reader is charged each entry's list of members and the copies of the
document's text; a virtual repository's merge writes the text of every entry and is charged that as well. A refusal of the memory guard
says nothing of the document: it is the answer (`503 server_busy`), never a `404` of an archive or a member left out. **Applied in the
spec:** R-COMPOSER-005, R-COMPOSER-015, R-COMPOSER-019.

### Q-COMPOSER-57 · The commit of an archive reads its document without a charge

Status: **Superseded** on 2026-12-30 by
[Q-ARCH-150040](../architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it):
the document is read before the transaction, where a wait for memory holds nothing, and charged as by every other reader.

Context: the commit of a remote's archive reads the stored document again, inside the transaction that records the version
(Q-COMPOSER-54). A charge waits up to 30 s for room in a remote's fetch (Q-ARCH-1566).

| Option | For | Against |
|---|---|---|
| (a) No charge in the commit (chosen) | No transaction waits for memory | What this one read holds is seen by the heap gate alone |
| (b) Charge it as every other reader | One rule | The wait holds a database connection, which a request that holds memory may need to finish; at its end a fetched archive is thrown away |

**Choice:** (a). The document passed the bounds of Q-COMPOSER-56 when it was stored, and they hold here too. For the same reason the entries
of the versions a remote holds are charged after their rows are read, not while. **Applied in the spec:** R-COMPOSER-005.

### Q-COMPOSER-7450 · A version's README is read once and kept in its row

Status: **Decided by the development agent on 2026-12-27** — selected from the options below; it stands until the owner
objects. It supersedes Q-COMPOSER-45.

Context: a README read out of the stored archive at every view costs a read of the archive each time. The upload has the archive on the spool
and reads its `composer.json`; a remote's fill can read it too.

| Option | For | Against |
|---|---|---|
| **(a) The upload and the fill read it into the version's row; a copy takes it along (chosen)** | An archive of any size shows its README; a view reads one row and no object | At most 64 KiB more per version in the database; a remote's zip larger than an upload's part is spooled whole and no longer staged (R-STOR-118), and a remote that stores nothing holds it back until it has read it |
| (b) The page reads a range of the stored archive, whatever its size | Nothing stored twice | Several requests to the object store at each view, and no list knows whether there is a README |
| (c) A higher bound than 16 MiB | One number | The cost of every view grows with it |

**Choice:** (a). The text is kept as the file's bytes, at most 64 KiB, with its name below the package's directory; a blank file is none.
A list of versions reads whether there is one, never its text. A version stored before this shows none until it is uploaded or fetched
again: before the first stable release nothing is migrated.

**Applied in the spec:** R-COMPOSER-010, R-COMPOSER-013, R-COMPOSER-016, R-COMPOSER-025.

### Q-COMPOSER-7451 · A remote marks an archive Quader's reader refuses, not one whose `composer.json` says something else

Status: **Decided by the development agent on 2026-12-27** — selected from the options below; it stands until the owner
objects.

Context: since the fill opens the archive, [storage.md](../storage.md) Q-STOR-2210 asks which archives it marks, so that no copy takes
them. An upload holds the archive's `composer.json` to the address and to the loader's rules. An upstream writes its entries itself, and an
entry may add the name or the version its archive leaves out.

| Option | For | Against |
|---|---|---|
| **(a) What the reader refuses: a broken or unbounded zip, a `composer.json` spelled twice or too large (chosen)** | A local never holds an archive Quader cannot read; every archive that reads stays copyable | The entry is still not compared with the archive ([H-5049](../../security/file-transfer.md#h-5049--a-version-copied-out-of-an-npm-cargo-or-composer-remote-keeps-the-facts-its-upstream-stated)) |
| (b) Everything an upload refuses | A copy is exactly an upload | Refuses the copy of versions the remote serves by their entry, whose archive has no `composer.json` or one without the version's own name |
| (c) Nothing | No refusal more | A local lists an archive its own upload would refuse as unreadable |

**Choice:** (a). **Applied in the spec:** R-COMPOSER-013, R-COMPOSER-016; [storage.md](../storage.md) Q-STOR-741, Q-STOR-2210, Q-STOR-8750.

### Q-COMPOSER-15390 · One table dates the documents for every replica

Status: **Decided by the development agent on 2026-12-28** — selected from the options below; it stands until the owner
objects. **Built:** `writeDoc` of [documents.go](../../../internal/formats/composer/documents.go), `docstamp.Of`
([docstamp.go](../../../internal/formats/docstamp/docstamp.go)), the table `document_stamps` (migration 00397). Amends Q-COMPOSER-4; closes the
gap that two replicas dated documents by their own clocks.

Context: with dates per replica `composer update` gets a full answer of unchanged bytes from each replica it reaches first, and a replica whose
clock is behind could answer `304` to a change. What dates are kept, and why one per document and not one
per content, is [alpine.md](alpine.md) Q-APK-45390. Open here: whether callers who read different parts of a package share its date.

| Option | For | Against |
|---|---|---|
| **(a) One date per path, endpoint and address, whoever asks (chosen)** | A client is told of every change between two of its answers, also of its caller's access: a version that comes into reach shows at the next `composer update` | Callers who read different parts of one package by turns get full answers, a few kilobytes each, and each turn writes the row |
| (b) One per caller's part as well, as each replica kept them for a local and a virtual repository | `304` for each of them | The new part can be older than the client's copy, which then stays until the package changes or the cache is cleared |

**Choice:** (a), as a remote's documents had it. Callers seldom read different parts of one package. The endpoint's rules are no part of the key either. **Applied in the spec:** R-COMPOSER-005, R-COMPOSER-023.

### Q-COMPOSER-15600 · An archive holds at most 200,000 entries

Status: **Decided by the development agent on 2027-01-02** — selected from the options below; it stands until
the owner objects. **Built:** `MaxEntries`, `MaxNameBytes`, `Limits` and `locate` of
[archive.go](../../../internal/formats/composer/archive/archive.go); unit `TestR_COMPOSER_010_AnArchiveOfManyFilesIsRead`,
`TestR_COMPOSER_010_TheDirectoryHasTheFormatsOwnBounds`.

Context: generated clients of cloud services pass the 10,000 entries of R-ARCH-028. Their upload was refused, and a remote served them
without their README. Of 29 archives of Packagist's packages chosen for their many files, the largest is `microsoft/microsoft-graph-beta`
v3.12.0 with 88,749 entries and 13,758,351 bytes of names; 14 pass 10,000 [V-live].

| Option | For | Against |
|---|---|---|
| (a) 10,000 entries and 16 MiB of names | The shared default | Packages in use cannot be uploaded |
| (b) 200,000 entries and 32 MiB of names (chosen) | More than twice the most seen of both; the bounds of a Go module zip and a JAR, read by the same reader ([Q-GO-350](go.md#q-go-350--a-module-zip-holds-at-most-200000-entries), [Q-GO-781](go.md#q-go-781--the-names-of-a-module-zips-entries-may-take-32-mib), [Q-MVN-27750](maven.md#q-mvn-27750--a-jars-facts-are-read-up-to-200000-entries)) | More memory for a read, bounded by both figures |

**Choice:** (b). Every other bound stays: 2 GiB declared in all, a ratio of 100:1, 1 MiB of `composer.json`, the read's 30 seconds. The
32 MiB count the names as the archive holds them. What the reader keeps of the entries is charged to the request's work memory
([Q-ARCH-169330](../architecture.md#q-arch-169330--what-an-archive-reader-keeps-of-the-entries-is-charged-while-it-reads)); the search for
`composer.json` keeps nothing per entry. Measured once on a development machine, 200,000 entries hold 67 MiB of heap with short names and
133 MiB with 32 MiB of them; 103 and 164 MiB are charged, the time `archive/zip` reads of an entry included.

A remote's archive stored before under the lower bounds carries `composer.unread`. The next release reads it once more from the store, and its
README appears then ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)).
**Applied in the spec:** R-COMPOSER-009, R-COMPOSER-010, H-4284,
[R-ARCH-028](../architecture.md#r-arch-028--resource-limits-for-untrusted-package-content).

### Q-COMPOSER-28910 · What is written while rows are read is charged without a wait

Status: **Decided by the development agent on 2027-01-01** — selected from the options below; it stands until
the owner objects. **Built:** `rowsMeter` of [document_text.go](../../../internal/formats/composer/document_text.go).

Context: a local's document and a local member's part of a virtual repository's are written entry by entry while the package's rows are
read, and that reading holds a database connection. A charge of the memory guard may wait for room.

| Option | For | Against |
|---|---|---|
| **(a) The first 256 KiB are charged before the rows are read, with the wait; every further step at once or not at all (chosen)** | No database connection waits for memory; most packages need the first step alone; what is written is charged before it is written | A large document on a replica without room is refused at once where a wait might have helped; the client asks again |
| (b) Every step waits | One kind of meter | The wait holds a connection that a request holding memory may need to finish |
| (c) Everything is charged after the rows were read | No wait and no refusal while they are read | The guard learns of the document when it is already held |

**Choice:** (a). The refusal is `503 server_busy` with a `Retry-After` of one second. **Applied in the spec:** R-COMPOSER-005, R-COMPOSER-019.

## What this does not cover

A version copied out of a remote states what its upstream's entry says, which nothing compared with the archive:
[H-5049](../../security/file-transfer.md#h-5049--a-version-copied-out-of-an-npm-cargo-or-composer-remote-keeps-the-facts-its-upstream-stated).

### H-4210 · A remote's archive from a version-control host is checked against nothing its publisher stated

Component: the remote (R-COMPOSER-016). Subject: every archive of GitHub, GitLab, Bitbucket and Codeberg, which Composer's drivers list with
an empty `shasum` [V-doc]; Packagist's packages are nearly all such [V-live]. **Live** under `verify-if-available`: Quader stores the bytes
it fetched first and serves them for ever, but nothing tells whether those were the bytes the publisher's commit archived. What makes it
real: a host or a path to it that serves other bytes at the first fetch. GitHub's archives were the same on two fetches [V-live].

### H-4213 · One credential per remote: GitHub's API limit cannot be raised apart

Component: the remote and R-REPO-024. Subject: the `packagist` preset's archives on `api.github.com`, whose anonymous limit is 60 requests
an hour. **Dormant**: two archive requests left `x-ratelimit-used: 0` [V-live], so archive redirects do not seem to count. What makes it
real: GitHub counting them; a GitHub token can only be the remote's credential, which would go to Packagist as well.

### H-4214 · Advisories only Packagist's own database or FriendsOfPHP hold are not reported

Component: the advisories (R-COMPOSER-021). Subject: records of Packagist's security advisories (`PKSA-…`) and of
FriendsOfPHP/security-advisories without a GitHub or Drupal record in OSV. **Live** for every such record; how many there are is not
measured [I].

### H-4215 · With advisories off, `composer audit` says none were found

Component: the advisories (R-COMPOSER-021). Subject: a repository in mode `off`, or one whose `Packagist` data is not complete. **Live** in
that mode: the root document carries no `security-advisories`, and Composer reports "No security vulnerability advisories found." as it
does for a repository without advisories; the screens say that the data is off or incomplete, Composer cannot.

### H-4216 · Every commit of a dev branch a client installs is stored

Component: the remote (R-COMPOSER-016). Subject: dev versions (`dev-main`), whose archive changes with every commit. **Live** where clients
install dev branches through a remote: each commit installed is one stored archive under the one version until a cleanup rule removes it.

### H-4219 · A version an upstream's filter list marks is served to a client that does not block it

Component: the filter lists (R-COMPOSER-022, Q-COMPOSER-27). Subject: a version Packagist marks as malware while it is still listed.
**Live** for a client with `policy.malware.block: false` and for any client reading the archive by URL: Quader acts on no list; its malware
gate and `MAL-` advisories are its own protection.

### H-4220 · A `dist` other than zip or tar is left out

Component: the remote (R-COMPOSER-015). Subject: entries of the types `gzip`, `xz`, `phar`, `rar` or `7z`. **Dormant**: no such entry was
seen in the documents read [V-live].

### H-4221 · A name no claim covers is merged from every member

Component: the virtual repository (R-COMPOSER-019). Subject: a package a local holds under a name its claims do not cover, while a remote
member serves the same name. **Live** until a claim exists: a public version can be resolved for an internal name (dependency confusion);
the first upload of a name a remote serves is a `manage` holder's decision (R-REPO-048), a later public version is not stopped.

### H-4284 · An archive the screen cannot read and whose `composer.json` names no version cannot be uploaded on the screen

Component: the upload dialog (R-COMPOSER-025, Q-COMPOSER-52). Subject: a zip whose `composer.json` names no version and the browser's reader
does not find: an entry compressed otherwise than stored or deflate, a zip beyond 4 GiB, or one of more than 65,535 entries
(Q-COMPOSER-15600) whose `composer.json` is none of the first 65,535. **Dormant**: `composer archive` deflates, and only packages of that
many files meet the last. The dialog asks no version for an archive it cannot read, and the server refuses an upload whose version it cannot
tell; `curl` with the version in the address uploads it.
