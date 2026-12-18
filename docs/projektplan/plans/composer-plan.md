# Composer · PHP packages in the local, remote and virtual class

> **State (2026-12-18):** specified, nothing built, no package in work. Specified in this change:
> [formats/composer.md](../../spec/formats/composer.md) (R-COMPOSER-001 to R-COMPOSER-029, Q-COMPOSER-1 to Q-COMPOSER-32, H-4210 to
> H-4223) and on the owning pages the presets' rows of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)) and
> R-SIG-002's row ([signatures.md](../../spec/signatures.md)). Ten packages; none changes the platform's contract (the advisory sources, the
> runtimes' products and the ecosystems gain a row each). No question for the owner is open. A package that lands is deleted here in the
> same commit.

Written by the development agent on 2026-12-18 against `main` at `40bb012f8`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in the source of Composer 2.11.4 (the tag `2.11.4` of composer/composer), of composer/semver 3.6.0 or of
composer/metadata-minifier 1.0.1, or in Composer's documentation of that tag; **[V-live]** one request to the upstream named, on
2026-12-18; **[V-run]** Composer 2.11.4 in `composer:2.11.4` run on 2026-12-18 against a stand-in repository that logged every request;
**[I]** computed or inferred. Builder-days and the seconds of tests to come are estimates [I].

## Composer in one flow

A `composer install` through a virtual repository over a local and a remote of Packagist, and an upload through the same repository:

```mermaid
flowchart TB
  S["composer repo add quader composer …/api/composer/acme/composer-all<br/>composer repo disable packagist.org<br/>the token: Composer's prompt on a 401, or COMPOSER_AUTH in CI"] --> PJ["GET packages.json (COMPOSER-2)<br/>metadata-url, security-advisories api-url, filter"]
  PJ --> P2["GET p2/monolog/monolog.json on the virtual (and ~dev.json when dev is allowed)"]
  P2 --> CL{"a claim of the name<br/>in the local member?"}
  CL -- "yes" --> LL["the local's entries, rendered from rows (COMPOSER-2)"]
  CL -- "no" --> MG["union of the members' entries,<br/>the first member wins a version (COMPOSER-8)"]
  MG --> LL & RL["the remote's document: upstream's p2 expanded,<br/>dist → Quader, source dropped, minified (COMPOSER-4)"]
  LL & RL --> MIN["minified, gzip, Last-Modified a second after the previous bytes"]
  MIN --> AD["POST api/security-advisories/ packages[]=…<br/>answered from OSV's Packagist, claimed names withheld (COMPOSER-6)"]
  AD --> DL["GET dist/monolog/monolog/&lt;reference&gt;.zip from the member whose entry was served"]
  DL --> F{"remote: stored?"}
  F -- "no" --> UP["api.github.com → 302 → codeload.github.com<br/>shasum checked where given (COMPOSER-4)"]
  F -- "yes" --> OK["the stored archive; Composer checks the stated SHA-1 and writes composer.lock with Quader's URL"]
  UP --> OK
  U["curl --upload-file acme-hello-1.2.0.zip"] --> PUT["PUT acme/hello/1.2.0.zip on the virtual"]
  PUT --> DT["the deploy target: composer.json read, name and version agree, a version once (COMPOSER-2, COMPOSER-8)"]
```

## The platform, today and what Composer needs

| Topic | Today [V] | What Composer needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| Credentials | the stage reads `Basic base64(<any user>:<token>)` and `Bearer <token>` on every route, a password never as a Basic password ([identity-and-authentication.md](../../spec/identity-and-authentication.md) R-AUTH-001) | `http-basic` and `bearer` of `auth.json`, sent before any `401` [V-run] | none | R-COMPOSER-007 (COMPOSER-2) |
| An upload without a publish command | `RawDeployer` ([rawdeploy.go](../../../internal/formats/rawdeploy.go)), `ScreenPublisher` ([view.go](../../../internal/formats/view.go)); Go's module zips uploaded by `PUT` at their address ([go.md](../../spec/formats/go.md) R-GO-006) | `PUT <repo>/<name>/<version>.zip`, the raw path, the screen | none | R-COMPOSER-009 (COMPOSER-2) |
| The archive | `NewZip` reads a zip within R-ARCH-028's bounds, nothing extracted ([zip.go](../../../internal/formats/untrusted/zip.go)) | `composer.json` at the root or in the only top-level directory, Composer's rule [V-doc] | none: a leaf of the format | R-COMPOSER-010 (COMPOSER-1) |
| Composer's versions and constraints | readers of npm, PEP 440, Ansible and Cargo versions; `runtimeeol` imports npm's, PEP 440's and Ansible's ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go)) | four-part versions, `patch`, `dev-` branches, `\|\|`, `^`, `~`, stability flags [V-doc] | a leaf `formats/composer/semver` in [layers.go](../../../internal/archtest/layers.go) | R-COMPOSER-004 (COMPOSER-1) |
| Rendered documents and compression | `RenditionCache` ([host.go](../../../internal/formats/host.go)); `httpserver.Compress` wraps `/api/v1/` only ([answer_marks.go](../../../internal/api/v1/answer_marks.go)); npm and NuGet gzip their own renditions | minified documents, gzip for Composer's `Accept-Encoding` [V-run] | none: the format renders, minifies and compresses | R-COMPOSER-005 (COMPOSER-2) |
| `Last-Modified` in whole seconds | no shared rule; apk dates its merged indexes per replica a second after the previous different bytes ([alpine.md](../../spec/formats/alpine.md) Q-APK-47) | `If-Modified-Since` only [V-doc] | none: the same rule in the format | R-COMPOSER-005, Q-COMPOSER-4 (COMPOSER-2) |
| The upstream's root document | `Discoverer` resolves a discovery document before every other request of a fetch ([remote.go](../../../internal/formats/remote.go)) | `metadata-url`, `filter`, `search` of `packages.json` | none | R-COMPOSER-014 (COMPOSER-4) |
| Archives named by a document | `DocumentNamedArtifacts`: the URL map row is an archive's only address, the engine fills the document first ([remote.go](../../../internal/formats/remote.go)); a host outside `extraHosts` answers `502 foreign_host_denied` (R-REPO-043, Helm's R-HELM-013) | `dist.url` on version-control hosts and Drupal's file server, followed through `302` | none | R-COMPOSER-016 (COMPOSER-4) |
| The checksum of a remote's archive | `BeforeArtifact` announces `Digests`; `require` asks for SHA-256 or stronger; `ChecksumRequireUnsupported` for Maven and Hugging Face (R-REPO-041, [catalog.go](../../../internal/formats/catalog/catalog.go)) | a SHA-1 `shasum`, empty for every version-control host [V-doc, V-live] | none: the format declares `ChecksumRequireUnsupported` | R-COMPOSER-016 (COMPOSER-4) |
| Deprecation | `Deprecator` and `DeprecationFinder` with the subject `package` ([deprecation.go](../../../internal/formats/deprecation.go)) | `abandoned` with its replacement | none | R-COMPOSER-012 (COMPOSER-3) |
| Advisory data | `vulnerabilityEcosystems()` lists ten ecosystems without `Packagist`; `public_upstreams`' default has no `composer` ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)) | OSV's `Packagist` [V-live] | `Packagist` in the list, `composer: [repo.packagist.org, packages.drupal.org]` in the default | R-COMPOSER-026 (COMPOSER-6) |
| A qualified ecosystem | `QualifiedAdapter` reads `<Ecosystem>:<qualifier>` entries, Debian's today ([match.go](../../../internal/vuln/match/match.go)) | 837 Drupal records under `Packagist:https://packages.drupal.org/8` [V-live] | none: the adapter implements it | R-COMPOSER-026 (COMPOSER-6) |
| Attribution of a record | `SourceOf` knows `GHSA-`, `MAL-`, `RUSTSEC-` ([source.go](../../../internal/vuln/advisory/source.go)) | `DRUPAL-`, MIT, linked at drupal.org [V-live] | one case in `SourceOf` | R-COMPOSER-026 (COMPOSER-6) |
| A client's advisory request | `Host.Vulnerabilities()` with `ForNames`, `InternalNames`, `PageKey` and `Page`, behind npm's audit (R-VULN-017) and NuGet's page (R-VULN-018) ([vulnerability.go](../../../internal/formats/vulnerability.go)) | `POST api/security-advisories/` with `packages[]` [V-run] | none | R-COMPOSER-021 (COMPOSER-6) |
| The runtime's end of life | `vuln-sync-eol` keeps eleven products, no `php` ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go)) | endoflife.date's `php` [V-live], read from `require.php` | the product `php` and its reader | R-COMPOSER-026 (COMPOSER-7) |
| Error bodies | the Bastion's shape `npm` writes `{"error", "code"}` as `application/json` ([bastion.go](../../../internal/formats/catalog/bastion.go)) | a JSON body, which Composer prints [V-doc] | none | R-COMPOSER-008 (COMPOSER-2) |
| Packagist's request for a contact | Quader sends `quader/<version>` where no header is set ([factory.go](../../../internal/outbound/factory.go)); a remote's custom `User-Agent` is allowed ([validate_headers.go](../../../internal/repository/validate_headers.go)) | a contact in the `User-Agent` [V-live] | none: the remote's guide | R-COMPOSER-018 (COMPOSER-5) |
| The e2e leg's paths | the word rule `^(internal\|cmd)/(.*[/_.])?<format>([/_.]\|$)` in `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); `composer` matches no tracked file below `internal/` and `cmd/` | a list that matches Composer's files alone | none: the word rule | R-COMPOSER-029, Q-COMPOSER-1 (COMPOSER-10) |
| The client in CI | client images by set in [client-images.sh](../../../.github/scripts/client-images.sh), pins in [versions.env](../../../tools/versions.env) | `composer` 2.11.4 [V-run] | the set `composer`, the pin `E2E_COMPOSERCLIENTS_IMAGE` | R-COMPOSER-029, Q-COMPOSER-32 (COMPOSER-10) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-18 | Verdict |
|---|---|---|
| FULL.md's row "PHP Composer", four ⚪ | — | specified as one unit, all requirements P2 |
| Catalog PKG-COMPOSER-001: Composer 1 usable with locals through December 2026 | Packagist ended Composer 1 on 2025-09-01; Drupal's registry warns it is not supported [V-live] | Composer 2 only (Q-COMPOSER-2) |
| Catalog PKG-COMPOSER-003: the user's password or a token as the Basic password; `secure-http: false` for plain HTTP | a password is never a Basic password (R-AUTH-001 [V]); `secure-http` refuses `http` by default [V-run] | a token, Basic or Bearer; no `http` in the setup (Q-COMPOSER-10, Q-COMPOSER-29) |
| Catalog PKG-COMPOSER-004 and 011: `--prefer-source` clones past the system | with no `source` Composer installs the `dist` [V-run] | no `source` served by any remote (Q-COMPOSER-18) |
| Catalog PKG-COMPOSER-005: the generic deploy with a deploy-time version property; the path layout open | Go uploads by `PUT` at the address (R-GO-006 [V]); most `composer.json` files name no version [V-doc] | `PUT <repo>/<name>/<version>.zip`, the version from the path (Q-COMPOSER-11) |
| Catalog PKG-COMPOSER-006: a recalculation | the documents are rendered from rows | none: R-REPO-016 answers `405` (R-COMPOSER-002) |
| Catalog PKG-COMPOSER-007: an upstream URL and a registry URL | the entries name every archive [V-live] | one URL, `packages.json` the discovery document (Q-COMPOSER-17) |
| Catalog PKG-COMPOSER-008: download providers and a custom URL template | Drupal's entries name `ftp.drupal.org` with a SHA-1 [V-live]; GitHub's, GitLab's and Bitbucket's name their archive API [V-doc] | not offered: the entry's URL and the remote's hosts (Q-COMPOSER-20) |
| Catalog PKG-COMPOSER-009: Drupal 7 and 8, archives from `ftp.drupal.org` | `packages.drupal.org/8/` and `/7/` answer [V-live] | the preset `drupal` for `/8/` with `ftp.drupal.org`; `/7/` typed (Q-COMPOSER-22, H-4223) |
| Catalog PKG-COMPOSER-010: the merge open | R-REPO-019 | the first member wins a version (Q-COMPOSER-24) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| COMPOSER-1 | The leaves: names, versions and constraints after composer/semver 3.6.0 (normalize, stability, compare, `parseConstraints`, `matches`), the minifier and expander (streaming, one entry at a time), the archive's `composer.json` by Composer's rule, the entry of a local (the loader's keys, the checks of R-COMPOSER-010) | R-COMPOSER-003, R-COMPOSER-004, R-COMPOSER-010 (the read) | `internal/formats/composer/{names,semver,minify,archive,entry}/`, `internal/archtest/layers.go` (the leaves) | unit: composer/semver's and metadata-minifier's test tables, zips under 1 KB built in the test; about 2 s | 3 | — |
| COMPOSER-2 | The format with the class local: descriptor and every catalog fact known before a remote exists, routes (all of them, the advisories' answering `404` until COMPOSER-6), `packages.json`, both documents rendered from rows (minified, gzip, the date rule, `304`), archives, the upload by `PUT`, the raw path and the screen, a version once, errors in the shape `npm`, the store and its migration, every list through one `filter.go`, the Bastion facts; R-ARCH-003's tree, R-ARCH-005's and R-API-079's rows, the format in `api/openapi.yaml`'s enums; `docs/developer/composer.md` | R-COMPOSER-001, R-COMPOSER-002, R-COMPOSER-005 to R-COMPOSER-011 (local) | `internal/formats/composer/{format,routes,root,documents,dates,dist,upload,store,hooks,handlers_local,filter,errors,bastion}.go`, `internal/formatdata/composer/store.go`, `internal/meta/postgres/migrations/<n>_composer.sql`, `internal/meta/postgres/queries/composer.sql`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `api/openapi.yaml`, `test/integration/composerlocal/`, `docs/spec/architecture.md`, `docs/spec/api-and-ui.md`, `docs/developer/composer.md` | kit `TestR_COMPOSER_001_Conformance`; integration `composerlocal` (routes, the documents, dates and `304`, both credentials, uploads and their refusals, repeats), archives of 300 to 900 bytes, about 5 s | 4.5 | COMPOSER-1 |
| COMPOSER-3 | `abandoned` through the `Deprecator`, the delete with its cascade and the restore, the tombstone's check, copy and move, no signatures and the receipt attestation, the signed link's route fact; R-MAL-016's, R-SIG-044's, R-SIG-063's and R-STOR-071's rows | R-COMPOSER-011 (the tombstone), R-COMPOSER-012, R-COMPOSER-013, R-COMPOSER-028 (the signatures) | `internal/formats/composer/{deprecate,delete,copy,signatures}.go`, `test/integration/composerlocal/delete_test.go`, `docs/spec/malware-scanning.md`, `docs/spec/signatures.md`, `docs/spec/storage.md` | kit: signatures; integration `composerlocal` (abandoned, delete, restore, a tombstone, a copy), about 1 s | 1.5 | COMPOSER-2 |
| COMPOSER-4 | The remote: the upstream's `packages.json` as discovery, both documents as stored documents with their periods and absences, the rewrite (dist to Quader, `source` and `notification-url` dropped, entries left out and counted, held entries appended, `filter` kept and announced), the URL map rows and tokens, `shasum` announced and `ChecksumRequireUnsupported`, the stored SHA-1 stated, the classes remote and virtual and every descriptor field they need (the presets and their hosts, the probe path); the counting stub with archives on a second host and a `302`; the restore's purger | R-COMPOSER-014 to R-COMPOSER-017, R-COMPOSER-022 (remote) | `internal/formats/composer/{remote,discovery,rewrite,format}.go`, `internal/formatdata/composer/remote.go`, `internal/app/wire_composer_remote.go`, `internal/backup/fixup/composer.go`, `test/composerstub/` on `test/stubkit`, `test/integration/composerremote/` | unit: the rewrite and the tokens, 0.3 s; integration `composerremote` (two reads one request, an archive once, a mismatch, `404` remembered, `500`, `429`, held, a rule, `require` refused, the filter), packages of one file, about 4 s | 3.5 | COMPOSER-2 |
| COMPOSER-5 | The presets' repositories in the project `upstream`, the connection test's probe and hint, the probe, the catalogue's `Lookup`, `Search` and `VersionProbe`, the shadowing check over the tagged document, the mirror's `names`, the remote's guide line on the `User-Agent`; R-REPO-065's, R-REPO-066's and R-OPS-049's rows | R-COMPOSER-018 | `internal/formats/composer/{catalogue,hint,mirror}.go`, `test/integration/composerremote/catalogue_test.go`, `docs/spec/repositories-and-proxy.md`, `docs/spec/operations-and-observability.md` | unit: the hint, 0.2 s; kit: probe and catalogue; integration `composerremote` (a mirror pass, the shadowing check), about 1 s | 1.5 | COMPOSER-4 |
| COMPOSER-6 | The advisories: the adapter (`Packagist`, the qualified Drupal ecosystem), `Packagist` in the ecosystems, `composer` in `public_upstreams`' default, `DRUPAL-` in `SourceOf`, the setting `composer.securityAdvisories`, the endpoint (withholding, bounds, the rendering, the cache) and the root document's member; R-VULN-003's ecosystems and attribution, R-VULN-010's default | R-COMPOSER-021, R-COMPOSER-026 (advisories) | `internal/formats/composer/{vulnerability,advisories}.go`, `internal/config/vulnerabilities.go`, `internal/vuln/advisory/source.go`, `docs/spec/vulnerability-scanning.md` | unit (`composer`, `vuln/advisory`): the rendering of four kinds of record, the attribution, about 0.5 s; integration `composerlocal` (three seeded records: the member, a withheld name, `off`, `413`), about 1 s | 2 | COMPOSER-2 |
| COMPOSER-7 | The view data (package facts, dependencies by kind, platform packages apart, provides and replaces, suggests, README), the extractor of dependencies and of the runtime, `DependencyRanges`, `VersionLiner`, the product `php` of `vuln-sync-eol` with its reader, the runtimes row, `Exposure()` and the list filter; R-VULN-038's and R-VULN-056's lists, R-EP-018's formats | R-COMPOSER-026 (but advisories), R-COMPOSER-027 | `internal/formats/composer/{view,dependencies,cleanup,exposure}.go`, `internal/formats/composer/filter.go` (extended), `internal/formatdata/composer/facts.go`, `internal/vuln/runtimeeol/runtimeeol.go`, `internal/formats/all/runtimes_test.go`, `docs/spec/vulnerability-scanning.md`, `docs/spec/endpoints.md` | unit (`composer`, `formatdata/composer`, `vuln/runtimeeol`): the range, the kit's ranges and lines, the extractor, the runtime of three constraints, about 1 s; integration `composerlocal` (an endpoint with a range), about 1 s | 2 | COMPOSER-2 |
| COMPOSER-8 | The virtual: merged documents after claims, the first member wins a version, the archive from the member whose entry was served, the union of the filter lists, the advisories answered by the virtual, uploads to the deploy target, the restricted caller | R-COMPOSER-019, R-COMPOSER-020, R-COMPOSER-022 (virtual) | `internal/formats/composer/virtual.go`, `test/integration/composervirtual/` | unit: the merge over fakes, 0.2 s; integration `composervirtual`, the stub and two locals, about 4 s | 2 | COMPOSER-3, COMPOSER-4, COMPOSER-6 |
| COMPOSER-9 | The screens and the setup: the snippets for three classes and a public repository, the guide with its CI lines, `guide-titles.ts`, the client in the web's list, the creation flows with both presets, the upload with its version field, the version page's blocks, the renders and the manual's shot | R-COMPOSER-024, R-COMPOSER-025 | `internal/formats/composer/setup.go`, `internal/formats/composer/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/features/guides/guide-titles.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the package blocks), `docs/manual/` | unit (`composer`): every snippet, 0.2 s; web unit under 1 s; renders `composer-*` and `setup-composer-*`, about 10 tests | 2 | COMPOSER-5, COMPOSER-7 |
| COMPOSER-10 | The e2e set `composer`: the client image (`test/e2e/composerclients`, the pin), the stub in the cluster, the two cases, the leg's word in `FORMATS` and `format_paths`, `workflow_job_owner`, `pin_owner`, `e2e-composer`, the nightly's `format-composer`, the lanes' minutes, the screens' format list, test-cost.md's section | R-COMPOSER-023, R-COMPOSER-029 | `test/e2e/composer_test.go`, `test/e2e/composerclients/`, `deploy/dev/{composerstub,composer-clients}.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `web/e2e/renders/selection.ts`, `docs/developer/test-cost.md` | e2e, two cases, two packages of one file; the step about 60 s, the leg about 8 runner-minutes | 2 | COMPOSER-8, COMPOSER-5 |

Composer: 24 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | COMPOSER-1 (0 to 3), COMPOSER-2 (3 to 7.5), COMPOSER-3 (7.5 to 9), COMPOSER-8 (11 to 13) |
| 2 | COMPOSER-4 (7.5 to 11), COMPOSER-5 (11 to 12.5) |
| 3 | COMPOSER-6 (7.5 to 9.5), COMPOSER-7 (9.5 to 11.5), COMPOSER-9 (12.5 to 14.5) |
| 4 | COMPOSER-10 (13 to 15) |

The longest chain is COMPOSER-1 → COMPOSER-2 → COMPOSER-4 → COMPOSER-8 → COMPOSER-10, about 15 days. COMPOSER-3, COMPOSER-4 and COMPOSER-6
run side by side in files of their own: COMPOSER-2 declares every route (the advisories' included), the settings member
`composer.securityAdvisories` and every catalog fact known before a remote exists, and writes the root document whole (its advisories'
member from the setting and the data's state, its `filter` from a function of `discovery.go` that answers none until COMPOSER-4), so only
COMPOSER-4 changes `format.go` (the classes remote and virtual, the presets, the probe path,
`ChecksumRequireUnsupported`), and the remote's reads need no handler of their own (the engine serves documents and downloads through the
remote adapter); every list passes `filter.go`, which COMPOSER-2 writes with the name rules and COMPOSER-7 extends with the exposure view,
so COMPOSER-4 and COMPOSER-8 call it and do not change it. COMPOSER-6 and COMPOSER-7 both change `docs/spec/vulnerability-scanning.md` and
run one after the other on builder 3. COMPOSER-4 and COMPOSER-5 add cases to `composerremote`, COMPOSER-3, COMPOSER-6 and COMPOSER-7 to `composerlocal`, each in test files
of its own. The word
`composer` of the leg's list starts with COMPOSER-2's first shared file (`<n>_composer.sql`), so COMPOSER-10 adds no pattern that matches
no file.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-COMPOSER-029). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]) and §54, Cargo's leg of the same shape measured on 2026-12-18 [V]; Composer's numbers are estimates [I]
that the packages replace by measured ones in §17's table.

| Tier | Composer [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 6 (the leaves 2, the format and the platform 4) | 88 | about 1 s of the unit job's wall time |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 15: `composerlocal` 6, `composerremote` 5, `composervirtual` 4 | 200 | about 15 s over the shards the areas go into |
| e2e leg, minutes | about 8: the step about 60 s, the image's pull and load and `make dev-up` the rest, as Cargo's leg (§54: about 9 with a client image of 338 MB compressed [I]) with an image a quarter of that | 18 | 0 on a push that does not change Composer's own files; about 8 runner-minutes on one that does |
| Client image | `composer:2.11.4` by digest: 78,955,719 bytes compressed for amd64 [V-live], 218 MB unpacked [V-run] | — | 0 on other pushes: only Composer's leg loads it |
| Renders, tests / runner-minutes | about 10 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 8 (`format-composer`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: Composer's own reading of Quader: the credential it sends before any `401` from
  `COMPOSER_AUTH`, the minified documents it expands, the `shasum` it checks, the virtual's URLs it writes into `composer.lock` and installs
  from again, a `dist` installed under `preferred-install: source`, and its non-interactive stop on Quader's `401`. The classes, the merge,
  the names, the versions, the bounds, the advisories, the filter lists and the refusals are the integration areas', with the requests as
  Composer sends them (logged on 2026-12-18 [V-run]).
- **No size.** Payloads are packages of one PHP file and zips of a few hundred bytes built at test time; the bounds (1 MiB of
  `composer.json`, 20,000 versions, 1,000 advisory names) are unit cases of declared sizes and counts, not data.

**With 25 formats.** Composer adds constants and nothing per other format: three integration areas of about 15 s, about 6 unit seconds, one
leg of about 8 runner-minutes that only Composer's own paths start, one client image only that leg pulls, and about 8 minutes in a lane of
the nightly (lanes 2 and 3 ended at about 199 and 198 minutes after Conda and Cargo, lane 1 at 260 [V, §53 and §54]). Under the structure
§4.4 measured (every push starting every format's leg) a mean format cost about 28.6 runner-minutes per push and 25 formats 939 [V]; under
the owner's rule of 2026-11-20 a push of shared code runs npm's leg alone, so Composer adds 0 to such a push and about 8 to its own.

## Screens

By the owner's "simple by default" (R-UI-067): **New Composer repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (`https://repo.packagist.org/` in the field; **Packagist** and **Drupal** as the one-click choices), **Authentication**
at None and **Test connection** with its stages, whose hint tells a web page, a Composer 1 registry and metadata on a host the remote may
not reach. The virtual's is the key, **Members** and **Deploy target**. Access is the members and the visibility; the advisories' mode,
periods, mirror and delivery rules stay in the details. A local's and a virtual's page offer the upload of an archive, with a **Version**
field only when its `composer.json` names none. A version's page shows **Package**, **Dependencies** (`require` and `require-dev`, the
platform packages apart), **Provides and replaces**, **Suggests**, the README first and **Download**, the marks of an abandoned package and
a held version; `reference` and `shasum` stand in the details (R-UI-283). Rendered before landing in both schemes, wide and narrow, with a
version of README, twelve dependencies and three platform packages, an abandoned package, a dev version and the three creation flows (hard
rule 11).

## Questions for the owner

None. The nearest to one is the remote's dropped `source` (Q-COMPOSER-18): a package whose host offers no archive cannot be installed through
Quader (H-4211), which follows from the owner's rule of 2026-12-15 that no answer sends a client outside Quader for an artifact's bytes. The
second is the advisories without a forward mode (Q-COMPOSER-25): Packagist's own advisory database is not consulted (H-4214), so that no
name of the organization's dependency tree leaves Quader; both are decided and stand until the owner objects.
