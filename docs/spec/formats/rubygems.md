# RubyGems repositories

Status: specified on 2026-12-18 for block D's RubyGems row; the class `local` is built (GEMS-1, GEMS-3, GEMS-4) with its delete, restore,
copy and signatures (GEMS-5), its view data, dependencies, advisories, runtime and exposure (GEMS-8), the remote engine's refresh of a
document by its tail (GEMS-2), the class `remote` (GEMS-6), the class `virtual` with the built index (GEMS-9), the remote's connection
test, search and mirror (GEMS-7), the setup and the screens (GEMS-10), the clients' cases and the e2e set `rubygems` (GEMS-11). Every requirement names the package of
[rubygems-plan.md](../../projektplan/plans/rubygems-plan.md) that builds it (`GEMS-<n>`); two packages change the platform (GEMS-1, the
bare token's method for every format that declares it; GEMS-2, a remote document refreshed by its appended tail), and the plan's table says
why. Facts marked [V] were read in the code at `8433f3b44` (2026-12-18).

This page specifies how Quader serves Ruby gems: the format `rubygems` with the classes `local`, `remote` and `virtual`; the compact index
Bundler and RubyGems read (`versions`, `info/<name>`, `names`); the classic index `gem install`, `gem search -r`, `gem outdated` and
`gem sources -a` still need (`specs.4.8.gz` and its two siblings, `quick/Marshal.4.8/…gemspec.rz`); the push and yank RubyGems sends; how
a remote reads rubygems.org, whose compact index lives on `index.rubygems.org`; how a virtual repository serves each gem name from one
member; the screens, the setup and the tests. Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-019 to R-REPO-023) |
| Remote request path, flights, periods, the negative cache, integrity against announced digests, presets, probes, the shadowing check, mirrors, what a remote keeps of what its upstream deleted, a version the upstream no longer offers | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-041, R-REPO-048, R-REPO-050 to R-REPO-052, R-REPO-062, R-REPO-065, R-REPO-079) |
| Ingestion, items, raw deploy, copy and move, the trash can, quotas, ranges and digests of stored content, signed download links | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-012, R-STOR-015, R-STOR-019, R-STOR-022, R-STOR-071) |
| Credentials, the 401 challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions, name and path patterns, the cache fill, virtual repositories, hidden existence, visibility | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-016, R-AUTHZ-033) |
| Yanked versions, the fetch of a version, the dependencies of a version, client setup, guides, the connection test | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-079, R-API-085, R-API-086, R-UI-049, R-UI-288) |
| Format contract, kit, untrusted input, the route table, rendering per request and the jobs that build an index | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-012, R-ARCH-028) |
| Endpoint exposure | [endpoints.md](../endpoints.md) (R-EP-012, R-EP-018) |
| Advisories, the runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-009, R-VULN-038, R-VULN-056) |
| The malware gate, signatures and receipt attestations, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-005, R-SIG-015, R-SIG-044), [bastion.md](../bastion.md) (R-BAS-019, R-BAS-095) |
| A virtual index built by a job, the precedent | [formats/conda.md](conda.md) (R-CONDA-015, R-CONDA-018) |

Covers: [features/formats/rubygems.md](../../features/formats/rubygems.md) (`PKG-GEMS-*`); `PKG-GEMS-009` to `PKG-GEMS-012` and
`PKG-GEMS-018` are deferred (the Deferred table).

External references, normative wherever this page does not say otherwise: RubyGems'
[Compact Index API](https://guides.rubygems.org/rubygems-org-compact-index-api/),
[RubyGems.org API](https://guides.rubygems.org/rubygems-org-api/),
[Security](https://guides.rubygems.org/security/) and [Specification reference](https://guides.rubygems.org/specification-reference/);
Bundler's [bundle config](https://bundler.io/man/bundle-config.1.html); the source of
[rubygems/rubygems](https://github.com/rubygems/rubygems) at RubyGems and Bundler 4.0.20.

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/rubygems/<p>/<r>` *(example)*: the source a `Gemfile` and `gem sources` name with a last slash, the host `gem push --host` takes without one |
| `<p>/<r>` | The project key and the repository key; `gems-local`, `gems-remote`, `gems-all` are example keys of the three classes |
| `<name>` | A gem's name as published: `rack`, `acme-tools`, `Acme_Core` |
| `<version>` | A RubyGems version as written: `3.2.9`, `1.0.0.rc1`, `2.0.0.pre.1` |
| `<platform>` | A gem's platform: `ruby` (pure Ruby, left out of file names and index lines), `x86_64-linux`, `arm64-darwin`, `x86_64-linux-gnu`, `java` |
| `<full>` | A file's full name: `<name>-<version>` for `ruby`, `<name>-<version>-<platform>` otherwise: `rack-3.2.9`, `nokogiri-1.19.7-x86_64-linux-gnu` |

Tags: [V] read in this repository's code at `8433f3b44`; [V-doc] read on 2026-12-18 in the source of RubyGems 4.0.20 and Bundler 4.0.20 as
installed in the image `ruby:4.0.10-slim-trixie` (`lib/rubygems/{source,request,remote_fetcher,spec_fetcher,gemcutter_utilities,package,
specification,specification_policy,safe_marshal,version,requirement,security}.rb`, `lib/rubygems/security/policy.rb`,
`lib/rubygems/resolver/api_*.rb`, `lib/rubygems/commands/{push,yank}_command.rb`, `lib/bundler/compact_index_client/{cache,parser,updater}.rb`,
`lib/bundler/fetcher.rb`, `lib/bundler/fetcher/{base,downloader}.rb`, `lib/bundler/settings.rb`) or in the Compact Index API guide;
[V-live] one request to the upstream named, on 2026-12-18; [V-run] `gem` and `bundle` 4.0.20 in `ruby:4.0.10-slim-trixie`, run on
2026-12-18 against a stand-in gem server that logged every request and answered as this page specifies; [I] inferred, proven by the test
the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| `gem install` sends `HEAD <source>versions`; on success it resolves through `info/<name>` (the compact index), else through the classic index; for the host `rubygems.org` it reads the compact index from `index.rubygems.org` | [V-doc] `source.rb` `new_dependency_resolver_set`; [V-run] | R-GEMS-005, R-GEMS-015 |
| Before it downloads a `.gem`, `gem install` fetches `quick/Marshal.4.8/<full>.gemspec.rz` and loads it with `Gem::SafeMarshal`; a missing `.rz` ends the install with a stack trace. It works without `specs.4.8.gz` | [V-doc] `resolver/api_specification.rb`, `source.rb` `fetch_spec`; [V-run] | R-GEMS-006 |
| `Gem::SafeMarshal` loads only the classes `Gem::Specification`, `Gem::Version`, `Gem::Requirement`, `Gem::Dependency`, `Gem::Platform`, `Gem::NameTuple`, `Time`, `Date`, `Rational` and two YAML placeholders, the symbols `development`, `runtime`, `name`, `number`, `platform`, `dependencies` and a fixed list of instance variables per class | [V-doc] `safe_marshal.rb` | R-GEMS-006, Q-GEMS-4 |
| `Gem::Specification._dump` is the Marshal array `[rubygems_version, specification_version, name, version, date, summary, required_ruby_version, required_rubygems_version, original_platform, dependencies, "", email, authors, description, homepage, true, platform, licenses, metadata]`; the `.rz` is zlib deflate of `Marshal.dump` of the specification | [V-doc] `specification.rb`; [V-run] a `.rz` made by `Zlib::Deflate.deflate(Marshal.dump(spec))` in Ruby 4.0.10, decoded byte by byte and loaded by `gem install` | R-GEMS-006 |
| `gem sources -a <url>` fetches `<url>specs.4.8.gz` and refuses the source when it fails; `gem search -r`, `gem fetch`, `gem list -r`, `gem outdated` and `gem update` read `specs.4.8.gz`, `latest_specs.4.8.gz` or `prerelease_specs.4.8.gz` and the `.rz` files | [V-doc] `spec_fetcher.rb`; [V-run] `gem sources -a` against a source without `specs.4.8.gz` exited 1 and wrote nothing | R-GEMS-006 |
| `gem` sends a source's credentials only from the URL's user information, as `Basic`; it reads no `.netrc` and no per-host setting | [V-doc] `request.rb`; [V-run] | R-GEMS-008, H-4230 |
| `gem` without credentials against a private source: `HEAD versions` `401`, then the three specs files `401`, then "ERROR: … bad response Unauthorized 401", exit 2 | [V-run] | R-GEMS-007, R-GEMS-008 |
| Bundler asks `versions`, then `info/<name>` only for a name whose MD5 in `versions` differs from its cached file's; a name missing from `versions` is never asked; the last line of a name carries its current MD5, a version `-<v>` on a later line removes it | [V-doc] `compact_index_client/{cache,parser}.rb` | R-GEMS-005, R-GEMS-019, R-GEMS-020 |
| Bundler revalidates a cached file with `Range: bytes=<size-1>-` and `If-None-Match`: `304` keeps it; `206` appends the tail after the overlapping byte and checks the result against `Repr-Digest` (or `Digest`), `sha-256` only, `:b64:` or `"b64"`; a mismatch, a missing digest or `416` makes it fetch the whole file; a `200` is written whole and checked against the digest, a mismatch raising `MismatchedChecksumError` | [V-doc] `compact_index_client/updater.rb`; [V-run] one `206` for an append, `206` and a `200` for a change in the middle, one `200` when Range is ignored, `416` and a `200` without a digest | R-GEMS-005, R-GEMS-016, R-GEMS-020 |
| Bundler's fetchers are tried in the order compact index, dependency API, full index; an HTTP error of the compact index makes Bundler fall back | [V-doc] `fetcher.rb` | R-GEMS-002 |
| `BUNDLE_TIMEOUT` defaults to 10 s, the open and read timeout of every request | [V-doc] `settings.rb` | R-GEMS-020 |
| Bundler sends `Basic` preemptively from `bundle config set <host> <user>:<token>` or `BUNDLE_<HOST>` (`.` as `__`, `-` as `___`, upper case) or from the source URL's user information; a mirror's credentials are keyed by the mirror's host | [V-doc] `settings.rb` `key_for`, `credentials_for`; [V-run] | R-GEMS-008, R-GEMS-023 |
| `bundle config set --global mirror.https://rubygems.org <url>` sends every request of a `source "https://rubygems.org"` to `<url>`; `Gemfile.lock` keeps `remote: https://rubygems.org/` | [V-run] | R-GEMS-023 |
| `Gemfile.lock` records `remote:` without credentials, also when the `Gemfile`'s URL carried them; a new lockfile has a `CHECKSUMS` section with each gem's SHA-256 from its info line; a download whose SHA-256 differs fails with `ChecksumMismatchError` | [V-doc] `checksum.rb`; [V-run] | R-GEMS-017, R-GEMS-023 |
| Bundler on `401`: "Authentication is required for <host>" naming `bundle config set --global <host> username:password` and `BUNDLE_<HOST>`; with credentials "Bad username or password for …"; exit 17. `403` is `AuthenticationForbiddenError`, `429` `TooManyRequests` | [V-doc] `fetcher/downloader.rb`; [V-run] | R-GEMS-007 |
| `gem push --host <h> <file>` sends `POST <h>/api/v1/gems` with `Content-Type: application/octet-stream`, the `.gem` as the body and `Authorization: <key>` verbatim, without a scheme; with `--attestation <file>` it sends `multipart/form-data` with the parts `gem` and `attestations` (a JSON array of the files' contents). A trailing slash on `<h>` gives `//api/v1/gems` | [V-doc] `commands/push_command.rb`; [V-run] | R-GEMS-008, R-GEMS-009 |
| The key comes from `GEM_HOST_API_KEY`, `--key`, the credentials file's entry for the host's URL (mode `0600`), then `rubygems_api_key`; the host from `--host`, the gemspec's `default_gem_server` or `allowed_push_host`, `RUBYGEMS_HOST`; `allowed_push_host` refuses any other host | [V-doc] `gemcutter_utilities.rb`, `push_command.rb`; [V-run] | R-GEMS-009, R-GEMS-023 |
| `gem push` and `gem yank` print the answer's body as it came, for every status; a redirect is an error; an `OTP` header is sent only with `--otp` or `GEM_HOST_OTP_CODE` | [V-doc] `gemcutter_utilities.rb`; [V-run] | R-GEMS-007 |
| `gem yank <name> -v <v> [--platform <p>] --host <h>` sends `DELETE <h>/api/v1/gems/yank`, `application/x-www-form-urlencoded`, `gem_name`, `version` and `platform` | [V-doc] `commands/yank_command.rb`; [V-run] | R-GEMS-012 |
| `gem signin` sends `POST <h>/api/v1/api_key` with `Basic` and stores the body as the key | [V-doc] `gemcutter_utilities.rb` | R-GEMS-014 |
| A `.gem` is a tar of `metadata.gz` (the specification as YAML with the tags `!ruby/object:Gem::Specification`, `Gem::Version`, `Gem::Requirement`, `Gem::Dependency`, `Gem::Platform`), `data.tar.gz` and `checksums.yaml.gz` (SHA256 and SHA512 of the other two); RubyGems refuses a gem without metadata or data or with a duplicate entry and checks `checksums.yaml.gz` | [V-doc] `package.rb`; [V-run] `gem build` | R-GEMS-004 |
| RubyGems reads a `!binary` key as its text, keeps a nil in `email`, reads an empty platform as `ruby` and reads a tar up to its first empty header | [V-doc] Psych's `visitors/to_ruby.rb`; `specification.rb` `yaml_initialize`, `platform.rb`, `package/tar_reader.rb`; [V-run] 877 gems with RubyGems 4.0.16 | R-GEMS-004, R-GEMS-006 |
| A gem name matches `[a-zA-Z0-9._-]+`, holds a letter and does not start with `.`, `-` or `_`; a version matches `[0-9]+(\.[0-9a-zA-Z]+)*(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?`, is a pre-release when it holds a letter; requirements are `=`, `!=`, `>`, `<`, `>=`, `<=`, `~>` | [V-doc] `specification_policy.rb`, `version.rb`, `requirement.rb` | R-GEMS-003 |
| A signed gem carries `<entry>.sig` beside `metadata.gz`, `data.tar.gz` and `checksums.yaml.gz`: the signer's key over the SHA-256 digest of the entry, the chain in the specification's `cert_chain` (PEM, root first, signer last); `gem cert` certificates carry `basicConstraints CA:FALSE`, key usage without extended key use; RubyGems checks them only under `-P LowSecurity` to `HighSecurity` against the certificates `gem cert --add` trusted | [V-doc] `package.rb`, `security.rb`, `security/policy.rb` | R-GEMS-027 |
| RubyGems before 2.7 signed the same way over SHA-1; of 590 signed gems of rubygems.org, one release per upload year of about 260 names, 308 are signed so: nearly all uploaded through 2016, most of 2017, some until 2019, none from 2020 on. The library verifies over SHA-256 alone (`DIGEST_NAME`, `security.rb`; `Policy#verify`, `security/policy.rb`), so RubyGems 4.0.16 refuses such a gem under every policy that verifies, and installs it without one | [V-run] the 590 gems, `Gem::Package#verify`; [V-doc] the source | R-GEMS-027, Q-GEMS-68 |
| index.rubygems.org: `versions` 25,000,282 bytes, a header `created_at: 2026-12-01T00:00:04Z` and `---`, `cache-control: max-age=60, public`, an `ETag` of its MD5, `repr-digest: sha-256="…"` and `digest`, `accept-ranges: bytes`, no `Content-Encoding` with `Accept-Encoding: gzip`; it grew by 625 bytes between two requests the same day; `info/rack` 23,159 bytes, its MD5 the `ETag` and the last `rack` line's of `versions`; an unknown gem's `info` `404 text/plain` | [V-live] | R-GEMS-015, R-GEMS-016 |
| rubygems.org: `api/v1/dependencies` answers `404` "The dependency API has gone away"; `specs.4.8.gz` 6,499,250 bytes, `latest_specs.4.8.gz` 1,707,036, `prerelease_specs.4.8.gz` 495,236 and `quick/Marshal.4.8/rack-3.2.9.gemspec.rz` 731, each `max-age=31536000`; `gems/rack-3.2.9.gem` `200`, 123,904 bytes, no redirect; an absent `.gem` `403 application/xml`; the yanked `rest-client-1.6.13.gem` `403` and absent from `info/rest-client` | [V-live] | R-GEMS-015, R-GEMS-016, R-GEMS-017 |
| gem.coop serves `versions` with the same content, `info`, `gems` and `quick/Marshal.4.8`, and answers `specs.4.8.gz` with `404` | [V-live] | Q-GEMS-22 |
| OSV's ecosystem `RubyGems`: `RubyGems/all.zip` of 5,485,865 bytes (last modified 2026-12-17); `rack`'s records are GitHub advisories with `ECOSYSTEM` ranges, the purl `pkg:gem/rack` and references into `rubysec/ruby-advisory-db` | [V-live] | R-GEMS-025 |

## The format

### R-GEMS-001 · The RubyGems format and its descriptor
Priority: **P2** · Covers: PKG-GEMS-001

Status: **Built** (GEMS-4: the format registered with the class `local`, `name`, display name, `protocolBasePath`,
`patternSubject`, `packageNames`, `priorityMembers`, `pinsAndClaims`, `ownershipDefault`, `PropertyPrefix`, `VersionFetch`, the Bastion
facts, the data port, `Yanker`, `RawDeployer` and `ScreenPublisher`, [format.go](../../../internal/formats/rubygems/format.go),
GEMS-5: `ItemsRestorer`, `RemovalLocker`, `VersionCopier`, `ItemsCopier` and the signatures,
[delete.go](../../../internal/formats/rubygems/delete.go), [copy.go](../../../internal/formats/rubygems/copy.go),
[signatures.go](../../../internal/formats/rubygems/signatures.go),
[store.go](../../../internal/formatdata/rubygems/store.go), kit `TestR_GEMS_001_Conformance`; GEMS-6: the class `remote` with its facts
(`upstreamPresets`, `probePath`, the periods, `MaxDocumentBytes`, `VersionCanon`, `DownloadUnit`, `ChecksumAlwaysVerified`, `Probes`) and
its adapter, [remote.go](../../../internal/formats/rubygems/remote.go), [presets.go](../../../internal/formats/rubygems/presets.go); GEMS-9:
the class `virtual` with its adapter, [virtual.go](../../../internal/formats/rubygems/virtual.go), and the kit's virtual exposure fixture;
GEMS-8: the view's `Describe` and `Find`,
`VersionLiner`, `DependencyRanges`, `VulnerabilityAdapter` and `Exposure`, [view.go](../../../internal/formats/rubygems/view.go),
[cleanup.go](../../../internal/formats/rubygems/cleanup.go), [dependencies.go](../../../internal/formats/rubygems/dependencies.go),
[vulnerability.go](../../../internal/formats/rubygems/vulnerability.go), [exposure.go](../../../internal/formats/rubygems/exposure.go);
GEMS-10: `clients` and the `SetupFacter`, [setup.go](../../../internal/formats/rubygems/setup.go), the guide,
[guide.go](../../../internal/formats/rubygems/guide.go)).

The format `rubygems` is registered in `internal/formats/all` ([all.go](../../../internal/formats/all/all.go) [V]). Its package is
`internal/formats/rubygems`, its data port `internal/formatdata/rubygems` (Q-GEMS-1). Its descriptor:

| Field | Value | Why |
|---|---|---|
| `name`, display name | `rubygems`, `RubyGems` | the name Ruby's users know |
| `classes` | `["local","remote","virtual"]` | PKG-GEMS-001 |
| `protocolBasePath` | `/api/rubygems/{project}/{key}/` | the source URL (R-GEMS-002) |
| `upstreamPresets` | `rubygems`, the default | R-GEMS-018, Q-GEMS-22 |
| `probePath` | `versions` | R-GEMS-018 |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `60`, `600` | Q-GEMS-19 |
| `patternSubject`, `packageNames` | `name`, `true` | patterns, claims and rules act on the gem's name (R-GEMS-003) |
| `priorityMembers`, `pinsAndClaims`, `ownershipDefault` | `true`, `true`, `enforce` | a local gem keeps remotes away from its name (R-GEMS-019) |
| `wiki`, `unlistable`, `namespaces`, `checksumSidecars` | `false`, `false`, none, `false` | gems carry no README apart; clients read the index; gems have no namespace; the checksum is in the info line |
| `clients` | `bundler`, `gem` | R-GEMS-022, R-GEMS-023 |
| `PropertyPrefix` | `gem.` | `gem.name`, `gem.version`, `gem.platform`, `gem.requiredRuby`, `gem.licenses` on every `.gem` |
| `Ecosystem` | `RubyGems` | OSV's name (R-GEMS-025) |
| `MaxDocumentBytes` | 64 MiB | an upstream's `versions`, 25 MB on rubygems.org [V-live] and growing; a build reads at most 5,000,000 version entries of it (Q-GEMS-57) |
| `VersionCanon` | the version as written (R-GEMS-003) | delivery rules and the catalogue |
| `VersionFetch` | `FetchAnyFile`: a version's `.gem` of any platform | a resolution reads many info files and `.rz` files and no `.gem`: such a read is no fetch; a version holds one `.gem` per platform, and per Ruby where it was built so, each of which a client installs (Q-GEMS-37) |
| `DownloadUnit` | `DownloadUnitVersion` | one platform's `.gem` of a version, the one a client installs |
| `ChecksumAlwaysVerified` | `true` | Bundler checks every `.gem` against the info line's `checksum`, RubyGems checks none, so the remote checks it whatever the policy (Q-GEMS-20) |
| `Probes` | `rubygems.gem.get`, `HEAD` | R-GEMS-018 |
| Bastion facts | error shape `text`; the push read with a body is refused | R-GEMS-007, R-GEMS-027 |

- The format implements, of R-ARCH-008's tables, `ItemsRestorer`, `RemovalLocker`, `VersionCopier`, `ItemsCopier`, `Yanker`,
  `RawDeployer`, `ScreenPublisher`,
  `VersionLiner`, `DependencyRanges`, `VulnerabilityAdapter` and `Exposure`; on its remote adapter `RefusalReader` (an upstream's `403` of
  a `.gem` or a `.rz` is an absence), `FillInspector`, `Catalogue`, `VersionProber`, `VersionLister`, `MirrorLister`, `ProbeHinter`,
  `ProbeNamer` and GEMS-2's append-only documents.
  It implements no `Deprecator`: RubyGems knows no deprecation.
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/rubygems`, `internal/formatdata/rubygems`
  and the composition root names it ([imports.go](../../../internal/archtest/imports.go) [V]). The format's two changes of the platform are
  the bare token's method (R-GEMS-008, GEMS-1) and the append-only remote document (R-GEMS-016, GEMS-2).
- **No seeded gem.** A new local repository starts empty; the catalogue's system-wide switch that seeds `rubygems-update` is not offered
  (Q-GEMS-31).

Acceptance criteria:

- Unit (`formats/all`): the descriptor registers; `TestR_API_079_…` holds `FetchAnyFile`; the kit runs over the format
  (`TestR_GEMS_001_Conformance`).

### R-GEMS-002 · The repository URL and the routes below it
Priority: **P2** · Covers: PKG-GEMS-002

Status: **Built** (GEMS-4, the class `local`): [routes.go](../../../internal/formats/rubygems/routes.go), every route with its own
matcher and `AuthScheme: formats.AuthSchemeBare` on the push, the yank, the signin and the owners; integration `rubygemslocal`; GEMS-5:
the signed link's route fact, no `ClientDigest` on `rubygems.gem.get` (Q-GEMS-40), the format's row of
`TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck`; GEMS-6: the remote's kinds; GEMS-9: the virtual's routes, the push and the
yank on the class `virtual`, the build served by [handlers_built.go](../../../internal/formats/rubygems/handlers_built.go), integration
`rubygemsvirtual`; SRL-GEMNAMES-1: one reading of a path, `ParseFull` of
[names.go](../../../internal/formats/rubygems/names/names.go), unit `TestR_GEMS_002_*`; SRF-GEMPLATFORM-1: the last part of a `<full>`.

The routes below `/api/rubygems/{project}/{key}/`, mounted by the dispatcher as every format's (R-ARCH-005):

| Method and path below `<repo>/` | Route | Classes | Kind | Answer |
|---|---|---|---|---|
| `GET`, `HEAD` `versions` | `rubygems.versions.get` | all | `Computed` (local), `Metadata` (remote without rules), the build (virtual, remote with rules) | R-GEMS-005, R-GEMS-016, R-GEMS-020 |
| `GET`, `HEAD` `info/<name>` | `rubygems.info.get` | all | `Computed` (local, virtual), `Metadata` (remote) | R-GEMS-005, R-GEMS-016, R-GEMS-019 |
| `GET`, `HEAD` `names` | `rubygems.names.get` | all | as `versions` | R-GEMS-005 |
| `GET`, `HEAD` `gems/<full>.gem` | `rubygems.gem.get` | all | `Download` | the `.gem` |
| `GET`, `HEAD` `quick/Marshal.4.8/<full>.gemspec.rz` | `rubygems.spec.get` | all | `Computed` (local), `Immutable` (remote), the member's (virtual) | R-GEMS-006 |
| `GET`, `HEAD` `specs.4.8.gz`, `latest_specs.4.8.gz`, `prerelease_specs.4.8.gz` | `rubygems.specs.get` | all | `Computed` (local), `Metadata` (remote without rules), the build (virtual, remote with rules) | R-GEMS-006 |
| `POST` `api/v1/gems` | `rubygems.push` | local, virtual | `Upload` | R-GEMS-009 |
| `DELETE` `api/v1/gems/yank` | `rubygems.yank` | local, virtual | `Admin` | R-GEMS-012 |
| `POST` `api/v1/api_key`; `GET`, `POST`, `DELETE` `api/v1/gems/<name>/owners[.json\|.yaml]` | `rubygems.signin`, `rubygems.owners.get`, `rubygems.owners.add`, `rubygems.owners.remove` | all | `Computed` (`GET`), `Admin` (`POST`, `DELETE`), the action `read` | `403` with the page to go to (R-GEMS-014) |

- **No dependency API.** `api/v1/dependencies` answers `404`, as rubygems.org's does [V-live]: Bundler reads the compact index first and
  only falls back to the dependency API on the compact index's failure [V-doc] (Q-GEMS-32).
- **No JSON API** of rubygems.org beyond push, yank, signin and owners: `api/v1/gems/<name>.json`, `api/v1/search.json` and
  `api/v1/versions/<name>.json` answer `404` (Q-GEMS-32; the Deferred table).
- **A `<full>`** is `<name>-<version>` for a pure gem and `<name>-<version>-<last part>` for any other file: its platform, or in a remote
  what its upstream names it by (R-GEMS-003).
- **A `<full>` has one reading** (Q-GEMS-60): the shortest valid name whose rest is a version as RubyGems writes it and, after it, nothing
  or a last part. `sorbet-static-0.5.1-universal-darwin-20` is version `0.5.1` of `sorbet-static` on `universal-darwin-20`. The route, the delivery rules, the exposure, the rows, the delete, the copy, the attestations and the remote's check all use it.
- No path collides: `gems/`, `quick/`, `info/` and `api/` are fixed first segments; `versions`, `names` and the three specs files are fixed
  names. A `<name>` and a `<full>` must be valid by R-GEMS-003; any other path answers `404`; a method a route does not take answers `405`
  with `Allow`.
- **The `.gem`'s URL is its storage path**: `gems/<full>.gem`, the path the `/files/` address shows. It is served through Quader, never
  by a signed download link of the object store: Bundler checks the SHA-256 against the info line [V-doc], `gem install` compares nothing
  (Q-GEMS-20 [V-doc]), and R-STOR-071 lets a route declare `ClientDigest.Checks` only when every client family checks (Q-GEMS-40).
- **Range and digests.** A stored blob (a `.gem`, a remote's stored `versions` and `info`, a build) is served with `Range`, `206`, an
  `ETag` and `Repr-Digest: sha-256=:<base64>:` (R-STOR-012). A document rendered per request (a local's `versions`, `info`, `names`) carries
  the `ETag` and `Repr-Digest` and ignores `Range` with a `200`, which Bundler reads in one request [V-run].
- **Absolute URLs** do not occur in any document of the format: `gem` and Bundler join every path to the source URL themselves [V-doc].

Acceptance criteria:

- A `POST` and a `DELETE` that change nothing are still of the kind `Admin`: a Bastion refuses them as writes without reading a body, and
  their action is `read`, so that every reader learns where to go instead (R-GEMS-014).
- Integration (`rubygemslocal`): each route answers its class; `info/.bad`, `gems/rack.gem`, `quick/Marshal.4.8/x.rz` answer `404`;
  `PUT versions` `405` with `Allow: GET, HEAD`; `api/v1/dependencies?gems=rack` `404`.
- Unit: each full name of a table has its one reading, and whatever is read is written back as the path it came from (fuzz); a rule that
  blocks `sorbet-static` refuses its `universal-darwin-20` file on the first fetch, and one that blocks a gem its file at a content
  address of digits alone (`TestR_GEMS_002_*`).

### R-GEMS-003 · Names, versions, platforms and requirements
Priority: **P2** · Covers: PKG-GEMS-006

Status: **Built** (GEMS-3: the grammar, [version.go](../../../internal/formats/rubygems/gemver/version.go),
[requirement.go](../../../internal/formats/rubygems/gemver/requirement.go), [platform.go](../../../internal/formats/rubygems/gemver/platform.go),
[names.go](../../../internal/formats/rubygems/names/names.go), unit `TestR_GEMS_003_*`; GEMS-4: the `409` of a second spelling and of an
equal version, `admissible` of [pushed.go](../../../internal/formats/rubygems/pushed.go) and the gem's row locked by its folded name in
[hooks.go](../../../internal/formats/rubygems/hooks.go), unit `TestR_GEMS_010_AFileOnce`, integration `rubygemslocal`; SRL-GEMNAMES-1:
`names.ReadsBack`, unit `TestR_GEMS_003_AGemWhoseFileReadsAsAnotherIsRefused`; SRF-GEMPLATFORM-1: `names.Address` and the last part of a
file name, unit `TestR_GEMS_003_TheLastPartOfAFileName`; SRF-GEMLOCAL-1: the name a push gives a file, `pushedName` of
[pushed.go](../../../internal/formats/rubygems/pushed.go), unit `TestR_GEMS_003_APushedFilesName`).

A leaf `internal/formats/rubygems/gemver` holds RubyGems' grammar (Q-GEMS-7), and `internal/formats/rubygems/names` the name rules
(Q-GEMS-6). Each refusal is `422` with its code: `rubygems_invalid_name`, `rubygems_invalid_version`, `rubygems_invalid_requirement`,
`rubygems_invalid_platform`.

- **Names** follow `Gem::SpecificationPolicy` [V-doc]: `[a-zA-Z0-9._-]+`, at least one letter, not starting with `.`, `-` or `_`, at most
  128 characters (Quader's bound [I]). A name is its own identity, as written: RubyGems and Bundler ask `info/<name>` and `gems/<full>.gem`
  with the exact spelling. **A local holds one spelling per name ignoring case**: a push of `Rack` to a repository holding `rack` answers
  `409` (Q-GEMS-6), and a reservation or an owner of `Rack` (R-AUTHZ-018 rule 1) decides who starts `rack` as well (Q-GEMS-38940). A remote holds
  each name as its upstream writes it: two spellings are two gems (Q-GEMS-38910).
- **Versions** follow `Gem::Version` [V-doc]: the grammar above; a version holding a letter is a pre-release; ordering splits on `.` and on
  the boundary between digits and letters, compares numbers numerically and strings below numbers, ignores trailing zero segments, and
  reads `-` as `.pre.`. A version is identified by its string: `1.0` and `1.0.0` are equal in order, so a local refuses the second with
  `409` (R-GEMS-010).
- **Platforms** follow `Gem::Platform` [V-doc]: `ruby`, or `<cpu>-<os>[-<version>]` such as `x86_64-linux`, `x86_64-linux-gnu`,
  `arm64-darwin`, `x64-mingw-ucrt`, `java`. It starts with a letter (Quader's rule): `1.0-java` would read as a part of the version. The
  platform of a specification, of a dependency and of a push is one as RubyGems writes it today.
- **The last part of a file name** is one of five forms (Q-GEMS-63, Q-GEMS-52540):

  | Last part | Example | Where it comes from |
  |---|---|---|
  | a platform as RubyGems writes it today | `x86_64-linux-gnu` | every class |
  | the file's content address: 8 to 64 lower-case hexadecimal digits, the beginning of its SHA-256 | `a6fa4896` | rubygems.org's name of a file built for one Ruby [V-doc] |
  | a platform in the gem's own spelling: at most 64 letters, digits, `.`, `_` and `-`, each part between hyphens beginning with a letter | `mswin32`, `i686-linux`, `x86_64-darwin10.7.0` | rubygems.org's name of a file whose specification writes its platform so [V-live] |
  | `x86-mingw32`, `x86-mswin32`, `x64-mingw32` or `x64-mingw-ucrt` with one or two Ruby versions | `x64-mingw-ucrt-3.2` | the same |
  | the rest of a version the gem writes with a hyphen, beginning with a letter: `1.0.0-beta.1` is the version `1.0.0` with the last part `beta.1` | `beta.1` | a remote's upstream that lists the version so [V-live] |

  A version holds one `.gem` per last part. A remote's files end as their upstream lists them, and a copy keeps the name. **A
  pushed file is named by its own specification** (Q-GEMS-5800):

  - a pure gem has no last part;
  - a content-addressable build ends in its content address. It is a gem for a platform whose `required_ruby_version` is one `~> X.Y.0` and
    whose `required_rubygems_version` has a lower bound of at least `4.1.0.a`, as `gem build --content-addressable` writes it [V-doc]. The
    address has 8 digits, and one more for each at which the version holds another file;
  - any other gem ends in its platform as RubyGems writes it today, however its specification spells it (`x86-linux` for `i686-linux`):
    Bundler asks for that name alone [V-run].
- **A gem's file name reads as the gem** (Q-GEMS-60). `foo-1.0-universal-darwin` in version `20` is refused, since
  `foo-1.0-universal-darwin-20.gem` is version `1.0` of `foo`: a push, a deploy and an upload answer `422 rubygems_invalid_name` with how
  the name reads, a remote's fill `502 upstream_package_mismatch` and stores nothing (H-4973).
- **Requirements** are `Gem::Requirement`'s: one or more `<op> <version>`, `op` one of `=`, `!=`, `>`, `<`, `>=`, `<=`, `~>` (`~> 2.3`
  is `>= 2.3, < 3`; `~> 2.3.1` is `>= 2.3.1, < 2.4`); none is `>= 0`. In an info line each is written `<op> <version>` with one space,
  in the order of their text, joined by `&`, as the compact index does (`ruby:< 4.1.dev&>= 3.2`) [V-live].
- **Bounds and refusals** [I] (Q-GEMS-35): a version of at most 128 characters, a platform of at most 64, a requirement of at most 32
  constraints. Quader refuses what `Gem::Version` reads but `gem build` never writes: an empty or blank version (RubyGems reads `0`),
  white space around it, and a version that is not valid once each `-` is read as `.pre.` (`1.0--1`).

Acceptance criteria:

- Unit (`rubygems/gemver`, `rubygems/names`, milliseconds): each rule above against tables taken from RubyGems' own tests
  (`test_gem_version.rb`, `test_gem_requirement.rb`, `test_gem_platform.rb`), including `1.0 == 1.0.0`, `1.0.a < 1.0`, `~>` with one, two
  and three segments, and every platform string of rubygems.org's `info/nokogiri` [V-live]; each expected answer is RubyGems 4.0.20's
  in `ruby:4.0.10-slim-trixie` [V-run].
- Unit: a table of last parts of each form is read and written back; seven digits, upper case, 65 digits, `java-17` and
  `universal-rubinius-1.2` are no last part (H-4974).
- Unit (`rubygems`): the name of a pushed file over a table: a pure gem, a platform of today, spellings of its own, a
  content-addressable build with each of its facts missing in turn, and one beside another file at its digits.

### R-GEMS-004 · A `.gem` and what is read of it
Priority: **P2** · Covers: PKG-GEMS-006

Status: **Built** (GEMS-3: the reader, its bounds and the specification,
[gemfile.go](../../../internal/formats/rubygems/gemfile/gemfile.go), [yaml.go](../../../internal/formats/rubygems/gemfile/yaml.go),
[spec.go](../../../internal/formats/rubygems/gemfile/spec.go), the scan of [yamlscan.go](../../../internal/formats/yamlscan/yamlscan.go), unit
`TestR_GEMS_004_*`; GEMS-4: the push, the deploy and the screen's
upload read it, [push.go](../../../internal/formats/rubygems/push.go), [deploy.go](../../../internal/formats/rubygems/deploy.go), the kit's
crafted gems; GEMS-6: the remote's fill, `InspectFill` of [hooks_remote.go](../../../internal/formats/rubygems/hooks_remote.go);
SRF-GEMPLATFORM-1: what a remote's file is held to, unit `TestR_GEMS_004_ARemotesFileIsWhatItsNameSays`; SRF-GEMREFUSED-1: `!binary`
keys, a nil address, the empty platform and one CR LF at the end, `real_forms_test.go` of `gemfile`; SRF-INSTALLSCRIPTS-6: `extensions`,
unit `TestR_GEMS_004_TheExtensionsOfASpecificationAreKept`).

A `.gem` is read once, at its commit (a push, a deploy, an upload, a remote's fill), with R-ARCH-028's bounds:

- **The tar** through `untrusted`'s tar reader ([untrusted](../../../internal/formats/untrusted) [V]): entries `metadata.gz`,
  `data.tar.gz`, `checksums.yaml.gz` and a `<entry>.sig` of each of them (at most 64 KiB, kept for R-GEMS-027, not checked here);
  another entry, a duplicate, a directory, a link, a path with `/`, an extension header before any entry
  ([Q-GEMS-62](#q-gems-62--the-outer-tar-of-a-gem-holds-no-extension-header)) or a signature of an entry the gem lacks refuses the gem; at
  most 16 entries. After the tar's end only zeros follow, or zeros and one CR LF as the file's last two bytes
  ([Q-GEMS-67](#q-gems-67--one-cr-lf-may-end-a-gem)). `data.tar.gz` is not unpacked: its SHA-1, SHA-256 and SHA-512 are taken while it
  streams (RubyGems' `verify_gz` also inflates it [V-doc]; Quader leaves its content to the scans of R-GEMS-025).
- **`metadata.gz`** is gunzipped within 1 MiB compressed and 4 MiB uncompressed and parsed with `go.yaml.in/yaml/v3`'s node API, never
  decoded into Go values by tag (Q-GEMS-5): the root must be a mapping tagged `!ruby/object:Gem::Specification`; a version a mapping
  tagged `!ruby/object:Gem::Version` with `version`; a requirement `!ruby/object:Gem::Requirement` with `requirements` of `[op, version]`
  pairs; a dependency `!ruby/object:Gem::Dependency` with `name`, `requirement`, `type` (`:runtime` or `:development`) and `prerelease`;
  any other `!ruby/…` tag, an anchor used more than 64 times, a nesting deeper than 32, a scalar longer than 64 KiB, more than 100,000
  nodes with every alias counted as the nodes it stands for, a merge key or a key given twice refuses the gem. A key is YAML's string or
  Psych's `!binary` text, as a string value is; it is compared decoded, also as a merge key
  ([Q-GEMS-65](#q-gems-65--a-key-may-be-binary-text-as-a-value-may)). The tree is bounded before it is built: a scan counts the bytes
  that may begin a node, refuses more than 100,000, and charges the tree's memory to the request's guard (Q-GEMS-34).
- **What is kept** of the specification: `name`, `version`, `platform`, `summary`, `description`, `authors`, `email`, `homepage`,
  `licenses`, `metadata` (string to string, at most 64 pairs), `required_ruby_version`, `required_rubygems_version`, `date`, the runtime and
  development dependencies with their requirements, `cert_chain`, `rubygems_version`, `specification_version` and `extensions`. These are the fields
  `_dump` writes (R-GEMS-006) and the facts of the version's page (R-GEMS-024). `extensions` that is no list of strings
  is kept as not known and refuses no gem. A nil in the list `email` keeps its place, one in `authors`
  or `licenses` is left out, and one in `cert_chain` refuses the gem
  ([Q-GEMS-66](#q-gems-66--a-nil-among-the-e-mail-addresses-keeps-its-place)).
- **The platform** is read as `Gem::Specification#platform=` reads it [V-doc]: the legacy
  names `mswin32`, `i586-linux` and `powerpc-darwin` become `x86-mswin32`, `x86-linux` and `ppc-darwin`, an empty one is `ruby`, any
  other is written as `Gem::Platform` writes it (`i686-darwin8` is `x86-darwin-8`), and `current`, the platform of whatever machine reads
  it, refuses the gem. **The original platform** is the member `original_platform`, else the platform as written, and is kept for the `.rz`
  alone: only ASCII letters, digits, `.`, `_` and `-`, and only where RubyGems maps it to the gem's platform; otherwise it is the gem's
  platform. No gem is refused for it. **The date** is its day, as `Gem::Specification#date=` keeps it; a day before 1900 or one the calendar
  lacks refuses the gem [I], and a specification without a date, which `gem build` never writes, gets `1980-01-02`.
- **`checksums.yaml.gz`**, when present, names digests by algorithm (RubyGems 4 writes SHA256 and SHA512 [V-run], RubyGems 2 wrote SHA1
  and SHA512, some gems of 2013 to 2018 as `!binary` text [V-run]); every digest it names must equal the entry's as read, as
  `Gem::Package#verify_checksums` requires [V-doc]. A mismatch, an algorithm other than SHA1, SHA256 and SHA512, or an entry the gem lacks
  refuses the gem.
- **A refusal** is `422 rubygems_invalid_gem` naming the entry and the rule; a name, version, requirement or platform of the
  specification outside R-GEMS-003 answers that requirement's code.
- **The file name** is `<full>.gem` of the specification's `name`, `version` and `platform`; a push takes it from the specification
  whatever the client named the file.
- **A remote's file is what its name says** (Q-GEMS-63). Its name and version are the path's, and the path's last part is the
  specification's platform, the platform exactly as the specification itself writes it, or, for a gem that is not pure, a content address
  that begins the file's SHA-256. A pure gem whose version is the path's version, a hyphen and the path's last part is that file too
  ([Q-GEMS-52540](#q-gems-52540--a-version-the-gem-writes-with-a-hyphen-is-stored-as-its-line-reads)). Any other file is
  `502 upstream_package_mismatch`, and nothing is stored. A file Quader does not read
  (Q-GEMS-42) is held to a content address all the same.

Acceptance criteria:

- Unit (`rubygems/gemfile` and `yamlscan`, milliseconds; gems made by `gem build` 4.0.20 and committed as `testdata` of a few KB [V-run], and gems built
  in the test): a pure gem and a platform gem read; a gem with a foreign tag (`!ruby/object:ERB`, `!ruby/hash-with-ivars`), an alias bomb,
  a depth of 40, a 5 MiB `metadata.gz`, a link entry, a duplicate `metadata.gz`, a missing `data.tar.gz`, a wrong SHA256 in
  `checksums.yaml.gz` are refused with their reasons.
- Unit (`rubygems/gemfile`): algorithm names in `!binary`, a nil address at each place, an empty platform and a CR LF at the end read; an
  algorithm or a member in both spellings, a `!binary` or a quoted merge key, broken base64, a nil certificate, and any other end are
  refused; a wrong digest under a `!binary` name is the refusal of a wrong digest.
- Unit (`rubygems`): a remote stores a file at its platform, at its own spelling and at 8, 12 and 64 digits of its address, and refuses one
  of another gem, version or platform, a pure gem and other bytes there.

### R-GEMS-005 · The compact index of a local repository
Priority: **P2** · Covers: PKG-GEMS-015

Status: **Built** (GEMS-3: the lines written and read, [index.go](../../../internal/formats/rubygems/index/index.go), unit
`TestR_GEMS_005_*`; GEMS-4: the files rendered from the rows and served, [versions.go](../../../internal/formats/rubygems/versions.go),
[info.go](../../../internal/formats/rubygems/info.go), each filtered by [filter.go](../../../internal/formats/rubygems/filter.go), the rows
of [00313_rubygems.sql](../../../internal/meta/postgres/migrations/00313_rubygems.sql); integration `rubygemslocal`; SRF-GEMPLATFORM-1:
the key `platform`).

A local repository renders its compact index per request from its rows (R-ARCH-012, Q-GEMS-16), format version 2 of the Compact Index
API:

```text
created_at: 2026-12-18T09:30:00Z
---
acme-tools 1.0.0,1.1.0,2.0.0.rc1 5f3c9c2b0d8e4a7b6c1d2e3f4a5b6c7d
quaderapp 0.2.0 0a1b2c3d4e5f60718293a4b5c6d7e8f9
```

- **`versions`**: the header line `created_at:` with the repository's creation time and `---`, then one line per gem name in byte order:
  the name, its unyanked versions in RubyGems' order joined by `,` (a file with a last part written `<version>-<last part>`), and the MD5
  of the gem's `info` as served. The MD5 is computed when the gem's info changes (a push, a yank, a delete, a restore) and kept with the
  gem's revision, so `versions` is rendered without rendering any `info`; for a caller who may read only some of a gem's files the MD5 is
  that of the `info` this caller is served. A gem whose entries take more than 256 KiB is written in several lines, each with the gem's
  MD5, as a built index writes it (Q-GEMS-56): no line Quader writes is longer than a Quader reads.
- **`info/<name>`**: `---`, then one line per file of an unyanked version in RubyGems' order, platform `ruby` first:
  `<version>[-<last part>] <dep>:<req>[&<req>],…|checksum:<sha256>[,ruby:<req>][,rubygems:<req>][,platform:<platform>],created_at:<RFC 3339 UTC>`.
  The dependencies are the runtime ones, by name; `ruby:` and `rubygems:` are left out when the requirement is `>= 0`; `created_at` is the
  file's publish time in Quader. **`platform:`** stands only on the line of a file at a content address, and names the platform it was
  built for: by it a client knows the line for such a file's [V-doc]. Quader keeps an upstream's value as written and writes the key itself
  where it writes such a line.
- **`names`**: `---` and one name per line, the names `versions` lists.
- A gem none of whose versions is unyanked is left out of all three; `info/<name>` of a name the repository does not hold answers `404`.
- Each is `text/plain; charset=utf-8`, `Cache-Control: no-cache`, with an `ETag` (the MD5 of the body, as rubygems.org's [V-live]),
  `Repr-Digest: sha-256=:…:`, `304` on a match; `Range` is ignored (R-GEMS-002).

Acceptance criteria:

- Integration (`rubygemslocal`): three gems of two versions each, one a platform gem and one with a pre-release; `versions`, `info` and
  `names` byte for byte; each MD5 of `versions` equals the MD5 of the `info` served; a push changes exactly its gem's line; a yank removes
  the version from both; `304` on `If-None-Match`; a `Range` header answered `200` with the whole body.
- Integration (`rubygemslocal`): the line of a pushed content-addressable build holds its address, `ruby:`, `rubygems:` and `platform:`.
- Unit: lines with `platform:` read and written back byte for byte; a gem past a piece, by a lowered bound, in lines a remote reads, its
  versions in order and its MD5 on each.

### R-GEMS-006 · The classic index: the specs files and the `.rz` of a version
Priority: **P2** · Covers: PKG-GEMS-013, PKG-GEMS-014

Status: **Built** (GEMS-3: the writer, [marshal.go](../../../internal/formats/rubygems/marshal/marshal.go), unit
`TestR_GEMS_006_*`; GEMS-4: a local's files rendered from the rows and served, [specs.go](../../../internal/formats/rubygems/specs.go),
[spec.go](../../../internal/formats/rubygems/spec.go), integration `rubygemslocal`; GEMS-6: the remote's; GEMS-9: the specs files of
the build, [build.go](../../../internal/formats/rubygems/build.go), and a virtual's `.rz` from the member that serves the name; the e2e case
of the acceptance criteria is GEMS-11's, not built).

`gem install` needs a version's `.rz`; `gem sources -a`, `gem search -r`, `gem fetch`, `gem outdated` and `gem update` need the specs files
[V-doc, V-run]. Every class serves them (Q-GEMS-3); a local renders them from its rows with a Ruby Marshal 4.8 writer in Go, the leaf
`internal/formats/rubygems/marshal`, which writes and never reads (Q-GEMS-4):

- **`quick/Marshal.4.8/<full>.gemspec.rz`**: zlib deflate of `Marshal.dump` of a `Gem::Specification` (`u:` with `_dump`'s array of
  R-GEMS-004's kept fields), its versions `U:Gem::Version`, its requirements `U:Gem::Requirement`, its dependencies `o:Gem::Dependency`
  with `@name`, `@requirement`, `@type`, `@prerelease`, `@version_requirements`, its date a `Time` with its zone ivar: only classes,
  symbols and ivars `Gem::SafeMarshal` permits [V-doc]. A nil among the e-mail addresses is written at its place (Q-GEMS-66). Its bytes are
  Ruby's own for a specification RubyGems 4 wrote: the object table, the links to a version's string met again and the encodings as
  `marshal.c` writes them [V-run]. Of an older specification the writer writes what RubyGems 4 holds of the kept fields, which a client
  loads alike, in RubyGems 4's shape (Q-GEMS-36) [I]. Rendered per request from the kept specification, a few kilobytes written in
  microseconds, and answered as immutable; nothing is stored beside the `.gem`.
- **`specs.4.8.gz`**, **`latest_specs.4.8.gz`**, **`prerelease_specs.4.8.gz`**: gzip of `Marshal.dump` of an array of
  `[name, Gem::Version, platform]` (the platform a string, the one the file is served at; Q-GEMS-61), for every
  unyanked release file, the newest release of each name and platform, and every pre-release file. A file at a content address stands in
  none of them, as in rubygems.org's [V-live]; `versions` and `info` name it. Rendered per request,
  `application/octet-stream`, with an `ETag` and `304`.
- **No index maintenance and no operation.** The files follow the rows at once; there is nothing to reindex, and R-REPO-016's
  recalculation answers `405` for the format (PKG-GEMS-013, PKG-GEMS-014).
- A remote passes its upstream's `.rz` through as an immutable file and its specs files as documents (R-GEMS-016); a virtual and a
  remote with rules serve the specs files of their build (R-GEMS-020) and each `.rz` from the member that serves its name.

Acceptance criteria:

- Unit (`rubygems/marshal`, milliseconds): the writer's output for the specifications of `testdata`'s gems equals byte for byte the `.rz`
  and specs files Ruby 4.0.10 writes of the same gems (`Marshal.dump` of the specification and of the tuples, deflated and gzipped,
  as the indexer gem `rubygems-generate_index` does [I]), committed as `testdata` of under 4 KB [V-run]; the bytes compared are the
  inflated ones, since Go's deflate and zlib's choose other blocks for the same bytes [V-run]; a field outside the permitted set is
  refused at compile time (a closed type).
- Unit: a gem built for `i686-linux` is listed as `x86-linux`, and the `.rz` and the `.gem` of that tuple answer `200`; a build's specs
  files name a remote's `mswin32` file and no content address.
- Integration (`rubygemslocal`): the three specs files list the expected tuples; `.rz` answers for every file of a version, `404` for a
  yanked one.
- e2e (`rubygems`): `gem install` from the virtual loads the `.rz` (R-GEMS-028).

### R-GEMS-007 · Errors in RubyGems' form
Priority: **P2** · Covers: PKG-GEMS-006, PKG-GEMS-008

Status: **Built** (GEMS-4): `WriteError` of [errors.go](../../../internal/formats/rubygems/errors.go), the Bastion's shape in
[bastion.go](../../../internal/formats/rubygems/bastion.go); integration `rubygemslocal`.

`gem push`, `gem yank` and `gem signin` print the body of every answer as it came, and Bundler prints its own words per status [V-doc,
V-run] (Q-GEMS-12):

- Every error on a RubyGems route is one line `<code>: <sentence>`, `text/plain; charset=utf-8`, whose sentence says what to do:
  "rubygems_version_exists: This version of quaderdemo (0.1.0) is already published with other content. Publish a new version." (`409`);
  "forbidden: This token may not publish to acme/gems-local. Ask a manager of the repository for the role Developer." (`403`) (Q-GEMS-38).
  The refusals of the chain before the handler (the credential, the action, a limit) are written alike.
- A `401` carries `WWW-Authenticate: Basic realm="Quader"`; its body names the token page.
- The Bastion answers in the shape `text` ([wire.go](../../../internal/bastion/iface/wire.go) `ErrorShapeText` [V]).

Acceptance criteria:

- Integration (`rubygemslocal`): the `409`, `403`, `401` and `422` of the push and the yank each answer one line naming the fix.

### R-GEMS-008 · Credentials: `Basic` for reads, the bare token for push and yank
Priority: **P2** · Covers: PKG-GEMS-003, PKG-GEMS-004, PKG-GEMS-005

Status: **Built** (GEMS-1: the method `bare_token` of [auth.go](../../../internal/auth/auth.go) and
[principal.go](../../../internal/httpserver/caller/principal.go), read by `credentialHeader` of [stage.go](../../../internal/auth/stage.go)
on every route that declares `AuthSchemeBare`, and the Bastion's reading on `/api/rubygems/…` in `parseCredential` of
[credential.go](../../../internal/bastion/engine/credential.go), unit `TestR_GEMS_008_ABareTokenIsReadOnRubyGemsPushAndNotOnItsReads`
over a stand-in of the dispatcher's match and `TestR_BAS_019_ABareTokenIsReadOnThePathsOfTheFormatsThatDeclareIt`; GEMS-4: the routes
and their declarations, [routes.go](../../../internal/formats/rubygems/routes.go), integration `rubygemslocal`).

- **Reads** take what both clients send: `Basic` with any user name and a Quader token as the password (R-AUTH-001), which `gem` sends
  from a source URL's user information and Bundler from `bundle config` or `BUNDLE_<HOST>` [V-doc, V-run]; `Bearer` is read as on every
  route.
- **Push, yank and signin** take `Authorization: <token>` without a scheme, which `gem` sends verbatim from `GEM_HOST_API_KEY` or its
  credentials file [V-run]: the routes `rubygems.push`, `rubygems.yank`, `rubygems.signin` and `rubygems.owners` declare `AuthSchemeBare`
  ([route.go](../../../internal/formats/route.go) [V]). The stage reads a bare well-formed token there before any lookup
  ([stage.go](../../../internal/auth/stage.go) `credentialHeader` [V]). Its method is **`bare_token`**, one name for every format that
  declares the scheme, in the request log, the metrics and the audit (Q-GEMS-10, ADR-740); the Bastion reads a bare token on
  `/api/rubygems/…` as on `/api/cargo/…`.
- No `OTP` header is read: a second factor is Quader's sign-in's, never a gem command's.
- A public repository is read anonymously; a private or internal one answers a reader without credentials `401` (R-AUTHZ-033).

Acceptance criteria:

- Unit (`auth`, `bastion/engine`): a bare token on `rubygems.push` is the token with the method `bare_token`; on `rubygems.info.get` it is
  `unsupported_scheme` without a lookup.
- Integration (`rubygemslocal`): a read with `Basic x:<token>`, a push with the bare token, a push with `Bearer <token>`, a push with a
  revoked token `401`.

## The local class

### R-GEMS-009 · Pushing a gem
Priority: **P2** · Covers: PKG-GEMS-006

Status: **Built** (GEMS-4: [push.go](../../../internal/formats/rubygems/push.go),
[hooks.go](../../../internal/formats/rubygems/hooks.go), [store.go](../../../internal/formatdata/rubygems/store.go); unit
`TestR_GEMS_009_TheAttestationsOfAPush`, `TestR_GEMS_009_AFormPastTheUploadLimitIs413`, integration `rubygemslocal`; GEMS-5: the attestations kept beside the `.gem` at
`gems/<full>.gem.attestations.json`, each bundle a `provenance` signature of the `.gem`
([signatures.go](../../../internal/formats/rubygems/signatures.go), the kit's signature case); GEMS-9: the virtual's deploy target,
R-GEMS-021).

`POST <repo>/api/v1/gems` publishes a gem to a local repository, or to a virtual repository's deploy target (R-GEMS-021):

- **The body** is the `.gem` with `Content-Type: application/octet-stream`, spooled within the repository's upload bound; or
  `multipart/form-data` with the part `gem` (the `.gem`) and the part `attestations` (a JSON array of Sigstore bundles, at most 16 of
  64 KiB each), which `gem push --attestation` sends [V-doc]. Another content type answers `415` (Q-GEMS-9).
  A form longer than the upload limit is answered `413`, wherever in it the limit falls.
- **The checks**, in order, each a refusal of its own: the caller may deploy (`403`); the `.gem` reads by R-GEMS-004 (`422`, the reason);
  the name and version are valid (`422`); the name is free of another spelling (`409`, R-GEMS-003); the version is new or the same bytes
  (R-GEMS-010); the claims and the shadowing check of R-REPO-048 allow the name (`403`); the malware gate (R-MAL-013).
- **On success** the gem's rows, the info MD5 and the revision are written in one transaction ([Host.Write]); the answer is `200`
  `text/plain` "Successfully registered gem: <name> (<version>[-<last part>])", the sentence rubygems.org writes [I], with the last part of
  the stored file's name (R-GEMS-003).
- **The attestations** are kept as signatures of the `.gem` with the scheme `sigstore-bundle` and the role `provenance` (R-GEMS-027); a
  part that is no JSON array of Sigstore bundles (each an object with a bundle's `mediaType`, its `verificationMaterial` and a
  `dsseEnvelope` or a `messageSignature`), more than 16 of them or one beyond 64 KiB refuses the push with `422 rubygems_invalid_push`.

Acceptance criteria:

- Integration (`rubygemslocal`): a raw push, a multipart push with one bundle of the test's own Sigstore root, a push of `text/plain`
  `415`, each check's refusal, a platform gem beside its pure version.

### R-GEMS-010 · A version's file is published once
Priority: **P2** · Covers: PKG-GEMS-006

Status: **Built** (GEMS-4: `admissible` of [pushed.go](../../../internal/formats/rubygems/pushed.go), checked before the spool's commit and
again in the commit's transaction under the gem's lock ([hooks.go](../../../internal/formats/rubygems/hooks.go)), the tombstone read from
the file's row in the state `deleted` with its SHA-256
([00313_rubygems.sql](../../../internal/meta/postgres/migrations/00313_rubygems.sql)); unit `TestR_GEMS_010_AFileOnce`, integration
`rubygemslocal`; GEMS-5: the delete that writes the tombstone, [delete.go](../../../internal/formats/rubygems/delete.go), and the same
check on a copy, [copy.go](../../../internal/formats/rubygems/copy.go); integration `TestR_GEMS_010_R_GEMS_013_DeleteRestoreCopyAndMove`;
SRF-GEMLOCAL-1: a build once per platform and Ruby, unit `TestR_GEMS_010_ABuildOnce`, `TestR_GEMS_010_AVersionHoldsABuildPerRuby`;
SRF-GEMCOPYBUILDS-1: a platform in another spelling, unit `TestR_GEMS_010_AHeldPlatformInAnotherSpelling`).

- A file is identified by its name: the gem, the version and the last part (R-GEMS-003). The same bytes again answer `200` with the same
  sentence, so a retried CI job passes; other bytes answer `409` for every caller (Q-GEMS-8). rubygems.org answers "Repushing of gem
  versions is not allowed" [I].
- **The same bytes under another name** are the repeat too: where the version holds them live, as after a copy from a remote, the push
  answers `200` with the held file's name and writes nothing. A copy writes the file at the source's name.
- **A content-addressable build is published once per version, platform and Ruby** (Q-GEMS-5800). A second one with other bytes answers `409`
  naming the platform and the Ruby. It stands beside a build for another Ruby, and beside the platform's file without an address.
- **A push of a platform the version holds under another spelling is refused** (`409`): `x86-mswin32` beside a copied `mswin32`. Two platforms
  RubyGems does not know are not compared (H-5016), and a copy keeps every spelling its source lists (Q-GEMS-38920).
- A version equal in order to one held but written differently (`1.0` beside `1.0.0`) answers `409`: Bundler's resolution would treat
  them as one.
- After a delete (R-GEMS-013) the same file may return with the same bytes; a tombstone keeps the deleted file's SHA-256 for 90 days, and
  other bytes under the same file name, or of a build for the same platform and Ruby, answer `409`, so no lockfile's `CHECKSUMS` line turns
  false.

Acceptance criteria:

- Integration (`rubygemslocal`): the same file twice `200`; altered bytes `409`; `1.0` after `1.0.0` `409`; delete and push again of the
  same bytes `200`, of other bytes `409`; a build for each of two Rubies `200`, a second for one of them `409`, also after its delete.
- Unit (`rubygems`): the same bytes under another name; a build beside a held one that is live, in the trash and deleted 89 and 91 days ago,
  and beside one of another Ruby or platform; a platform beside its other spelling, for a push and for a copy.

### R-GEMS-011 · Deploy by path and the screen's upload
Priority: **P2** · Covers: PKG-GEMS-007

Status: **Built** (GEMS-4): [deploy.go](../../../internal/formats/rubygems/deploy.go); unit
`TestR_GEMS_011_ADeployIsDecidedBeforeItsBodyIsKept`, `TestR_GEMS_011_ADeployNamesTheFileAsAPushDoes`; integration `rubygemslocal`.
GEMS-10: the screen's dialog, [rubygems-upload-dialog.ts](../../../web/src/app/features/repositories/content/rubygems-upload-dialog.ts),
and its upload, [rubygems-api.ts](../../../web/src/app/api/rubygems-api.ts), which reads the name, the version and the platform from the
`.gem`'s `metadata.gz` to address the deploy; web unit `rubygems-api.spec.ts`, `rubygems-upload-dialog.spec.ts`.

A `.gem` is self-describing, so the format implements `RawDeployer` and `ScreenPublisher` (Q-GEMS-15): a `PUT` to the repository's
`/files/` address and an upload on the screen run R-GEMS-009's checks and write the same rows. The path must be the one a push gives the
`.gem` (R-GEMS-003): `gems/<full>.gem`, for a content-addressable build with its address. Any other path answers `422 rubygems_deploy_path`
naming the expected one in `canonicalPath`, which the screen follows once. The screen's result names the platform read from the `.gem`,
never the address (R-UI-283). A path that names a gem is decided on its name and version before the body is taken, any other after the
`.gem` is read ([Q-GEMS-100](#q-gems-100--a-deploy-through-files-is-decided-on-its-path-before-its-body-is-taken)). The catalogue's "stored
but invisible" file elsewhere does not exist: a repository holds only gems the index lists.

Acceptance criteria:

- Integration (`rubygemslocal`): a deploy to `gems/<full>.gem` appears in `versions`; to `other/x.gem` `422`; a screen upload equals a
  push.

### R-GEMS-012 · Yank
Priority: **P2** · Covers: PKG-GEMS-008

Status: **Built** (GEMS-4; one platform: GAP-61): [yank.go](../../../internal/formats/rubygems/yank.go); unit
`TestR_GEMS_012_AYankTakesAVersionOrOnePlatform`, integration `rubygemslocal`.

`DELETE <repo>/api/v1/gems/yank` with `gem_name`, `version` and optional `platform` yanks through the platform's `Yanker`
([yank.go](../../../internal/formats/yank.go) [V], Q-GEMS-14), as the management operation of R-API-085 and the screen do:

- **A yanked version leaves the index**: `versions`, `info`, `names` and the specs files no longer list it, and its `.rz` answers `404`, as
  rubygems.org removes a yanked version from `info` and its file [V-live]. RubyGems has no yank flag in its index, so a client cannot see
  a yanked version at all; a `Gemfile.lock` that pins it fails as against rubygems.org [I]. The file stays stored and its `gems/` URL
  answers whoever may read it, so unyank restores the version.
- **`platform` yanks that platform's file alone** ([Q-GEMS-12791](#q-gems-12791--gem-yank---platform-yanks-that-platforms-file-alone)),
  every build for it where the version holds one per Ruby. The other platforms stay listed, and the version is not marked yanked.
- **A version is yanked when every file of it is.** A file pushed into a yanked version is yanked with it; one pushed beside a yanked
  platform is listed.
- **Unyank** is the screen's and R-API-085's, and lists every file of the version again: RubyGems 4 has no unyank command [V-doc]. The
  reason of a yank is the screen's; `gem yank` sends none and keeps the one a file has.
- The answer is `200` `text/plain` "Successfully deleted gem: <name> (<version>)" [I], with `-<platform>` after the version where one was
  named; a version or a platform the repository does not hold answers `404`.

| | `versions`, `info`, specs files | `.rz` | `.gem` | the version's page |
|---|---|---|---|---|
| version yanked | no file of it | `404` | served | marked **Yanked**, with the reason |
| one platform yanked | the other platforms | `404` for that platform | served | **Yanked platforms** names it, and **Files** marks its file |

Acceptance criteria:

- Integration (`rubygemslocal`): a yank removes the version from all five documents and keeps the `.gem`; a yank with `--platform` of
  a two-platform version removes that platform alone and names it in the audit event; an unyank through R-API-085 restores the lines and
  the MD5.
- Unit (`rubygems`): the states of a version whose platforms are yanked one by one, all at once and pushed after.

### R-GEMS-013 · Deleting, restoring and copying a version
Priority: **P2** · Covers: PKG-GEMS-008

Status: **Built** (GEMS-5): [delete.go](../../../internal/formats/rubygems/delete.go),
[copy.go](../../../internal/formats/rubygems/copy.go); unit `TestR_GEMS_013_TheAttestationsGoWithTheirGem`,
`TestR_STOR_019_ACopyKeepsAHeldGemsAttestations`, `TestR_GEMS_013_ACopyKeepsAYankedPlatform`, the kit's change cases,
`TestR_GEMS_013_ACopyHoldsABuildOncePerPlatformAndRuby` (SRF-GEMCOPYBUILDS-1), integration `TestR_GEMS_010_R_GEMS_013_DeleteRestoreCopyAndMove`.

A file or a version is deleted, restored from the trash can and copied or moved as every format's (R-STOR-015, R-STOR-019,
R-STOR-022): the format's `ItemsRestorer` and `RemovalLocker` keep the rows, the info MD5 and the tombstone of R-GEMS-010 with the files,
in the transaction that moves the items.

| Act | The file's row | The index |
|---|---|---|
| Delete to the trash can | `trashed`, the time kept | the version leaves `versions`, `info`, `names` and the specs files once no live `.gem` holds it |
| Restore | `live` | listed again |
| Delete for good, purge | `deleted`, the SHA-256 kept as the tombstone | stays unlisted |
| Copy, move | a `live` row in the target, from the source's row (Q-GEMS-39) | the target lists it; a move leaves a tombstone in the source |

- **Two platforms deleted apart** are independent: the version's row stays in the trash can until its last file there is purged, so each
  comes back whole ([Q-STOR-857](../storage.md#q-stor-857--the-item-store-tells-a-hook-what-another-file-still-holds)).
- **The attestations go with their `.gem`**: deleting, restoring, copying or moving a `.gem` takes its `<full>.gem.attestations.json` along;
  the attestations alone answer `409` "The attestations of <full>.gem go with it; delete the .gem, and they go with it."
- **A copy or move** takes the version whole, every platform's `.gem` and its attestations, into another local repository and runs
  R-GEMS-009's checks there: the name's claim, R-GEMS-010's once-only rule against the target's files and tombstones. Two builds of the
  version for one platform and one Ruby refuse the copy, as a second push of them does (Q-GEMS-38920). A platform or
  attestations that join a version the target holds need the gem's ownership, as their push does; other attestations of a held `.gem` are
  refused with `rubygems_version_exists` ([storage.md](../storage.md) Q-STOR-861, Q-STOR-862). A copy that brings the attestations of a held
  `.gem` notes them at the file: a later copy takes them along, a removal removes them (Q-STOR-90200).

Acceptance criteria:

- Integration (`rubygemslocal`): delete, restore and copy of a version of two platform files; the index follows each.
- Unit (`rubygems`): a version with two builds for one platform and Ruby is not copied; one with a build per Ruby is, and the same copy again
  changes nothing.

### R-GEMS-014 · Signin, owners and what RubyGems' other commands ask
Priority: **P2** · Covers: PKG-GEMS-004

Status: **Built** (GEMS-4): [signin.go](../../../internal/formats/rubygems/signin.go); integration `rubygemslocal`.

- **`gem signin`** (`POST api/v1/api_key`) answers `403` with "Create a token at <the token page's URL> and set it as GEM_HOST_API_KEY, or
  write it to ~/.gem/credentials for <repo>." (Q-GEMS-13): Quader has no password a client could exchange, and `gem` prints the body
  [V-doc]. The catalogue's `api/v1/api_key.yaml` is not served (PKG-GEMS-004 in the Deferred note of Q-GEMS-13).
- **`gem owner`** (`api/v1/gems/<name>/owners`) answers `403` with "Owners are the repository's members: <the members page's URL>."
- Both answer the same to every caller who may read the repository, whether or not the gem exists; a caller who may not is refused
  first, as on every route (`401` for a private repository without a valid token: `gem signin`'s own `Basic` with an email and a password
  is no token).

Acceptance criteria:

- Integration (`rubygemslocal`): both answers, with and without a token.

## The remote class

### R-GEMS-015 · A remote reads rubygems.org's compact index and files
Priority: **P2** · Covers: PKG-GEMS-017

Status: **Built** (GEMS-6: the remote adapter, [remote.go](../../../internal/formats/rubygems/remote.go),
[refusal.go](../../../internal/formats/rubygems/refusal.go), [handlers_remote.go](../../../internal/formats/rubygems/handlers_remote.go);
the counting stub [test/rubygemsstub](../../../test/rubygemsstub/stub.go); unit `TestR_GEMS_015_*` and the kit's remote fixtures
(`rubygems`), integration `rubygemsremote` `TestR_GEMS_015_ARemoteOfRubygemsOrg`; SRF-GEMPLATFORM-1: the names the upstream lists).

A remote repository's upstream URL is a source URL, `https://rubygems.org/` by default (R-GEMS-018). It reads:

| Remote route | Upstream request | Stored as |
|---|---|---|
| `versions` | `GET <index>versions`, refreshed by its tail (R-GEMS-016) | a document, append-only |
| `info/<name>` | `GET <index>info/<name>` | a document |
| `names` | `GET <index>names` | a document |
| `quick/Marshal.4.8/<full>.gemspec.rz` | `GET <upstream>quick/Marshal.4.8/<full>.gemspec.rz` | an immutable file |
| `specs.4.8.gz` and its two siblings | `GET <upstream><file>` | documents |
| `gems/<full>.gem` | `GET <upstream>gems/<full>.gem` | the version's file, checked (R-GEMS-017) |

- **`<index>`** is `https://index.rubygems.org/` when the upstream's host is `rubygems.org`, as both clients do [V-doc] (Q-GEMS-17), and
  the upstream URL otherwise; the preset names `index.rubygems.org` among its `extraHosts`.
- **Absence.** `info` answers `404` for an unknown gem [V-live]; a `.gem` or a `.rz` that does not exist answers `403 application/xml` on
  rubygems.org's store (both read once on 2026-12-19 [V-live]), so the format's `RefusalReader` reads a `403` with an XML body of a `.gem`
  or a `.rz` as `Missing` (a `404` of the remote, remembered for the negative period) (Q-GEMS-41); a `403` of any other path or of another
  body stays the upstream's refusal. A `.gem` its gem's info file does not list is `404` without a request.
- **A file has the name its upstream lists.** A file at a content address and one under the gem's own spelling of its platform (R-GEMS-003)
  are served at that name, and their row and their line keep it. Today's spelling of the same file is none of the upstream's: where `info`
  lists `1.0-mswin32`, `gems/acme-1.0-x86-mswin32.gem` is `404`. `gem fetch --platform` then asks the gem's own name [V-run]. A copy into a
  local repository keeps the names and the lines.
- **What is read.** A document is read before it is stored: `versions` and `names` need the `---` line within their first 4 KiB, an info
  file begins with it, a specs file is gzip; anything else, a web page above all, is `502 upstream_error` and stored nowhere. A document
  larger than `MaxDocumentBytes` is `502`.
- **An info file has at most 100,000 lines** ([Q-ARCH-1588](../architecture.md#q-arch-1588--a-remote-reads-100000-lines-of-a-gems-or-a-crates-index-file-and-50000-versions-of-a-pub-listing));
  `sorbet-static`'s, the longest found on rubygems.org, has 13,704 [V-live]. The lines are counted before the first is read. A longer file
  is `502 upstream_error` with the bound `upstream_document_lines` (R-CUR-034), and the file stored before stays. The lines are then read
  one at a time by one reader (`walkInfo`), and what a caller keeps of them is charged to the replica's memory (R-ARCH-005).
- **Measured** once on 2026-12-19 [V-run] (`gem` 4.0.16 and Bundler of Ruby 4.0.6, a new remote of rubygems.org on the local profile):
  a first `gem install rails` (66 gems) asked the upstream 216 times for 42.7 MB, `versions` whole (25.0 MB, for the client's `HEAD`), 83
  info files, 66 `.rz` and 66 `.gem` (15.7 MB), in 53 s with the native extensions built; the same install into a new `GEM_HOME` after the
  period asked 66 conditional requests, each `304`. A first `bundle install` of `gem "rails"` after it read 268 info files, 185 of them new
  to the remote; a second one with Bundler's cache sent `versions` with its `ETag` (`304`) and fetched 65 `.gem`s, none from the upstream.
- **A caller who reads only some names** (a delivery rule, a policy with name patterns) gets `versions` and `names` without the lines of
  the names it may not read; the specs files, whose Ruby Marshal the format does not read, answer `404` to that caller (Q-GEMS-43). The
  filtered file is kept for the callers of one read set, with an `ETag`, `304`, a `Repr-Digest` and one range: it grows at its end where
  the upstream's does, so a client completes its copy with the tail
  ([Q-GEMS-28260](#q-gems-28260--filtered-versions-and-names-are-kept-under-what-the-caller-reads)). A caller without a read set gets it
  filtered while it is sent, without these (H-4238). A remote with delivery rules serves the built index of R-GEMS-020 instead, filtered
  for a caller who reads fewer names (Q-GEMS-52).
- A credential configured for the remote is sent as `Basic` (R-REPO-026), the form any gem server reads from a source URL [V-doc].

```mermaid
flowchart LR
  C[gem / Bundler] -->|versions, info/name, names| R[remote]
  C -->|gems/full.gem, quick/…/full.gemspec.rz, specs| R
  R -->|"GET https://index.rubygems.org/…"| I[(index.rubygems.org)]
  R -->|"GET https://rubygems.org/…"| F[(rubygems.org store)]
  F -.->|"403 application/xml"| A["Missing: 404, remembered"]
```

Acceptance criteria:

- Integration (`rubygemsremote`, against `test/rubygemsstub`): each route's upstream request; an upstream on the host `rubygems.org`
  mapped to the stub's index host in the test's URL map; a `.gem`'s `403` answered `404` and remembered; two reads of `info` one request;
  a file at a content address and one at `mswin32` served, `x86-mswin32` `404` without a request, an address of other bytes `502`.

### R-GEMS-016 · Remote: the `versions` file grows by its tail; periods, absences and held versions
Priority: **P2** · Covers: PKG-GEMS-015, PKG-GEMS-017

Status: **Built** (GEMS-2: the engine's refresh of a document by its tail behind the remote adapter's `AppendOnlyDocuments`,
`appendTail` of [append.go](../../../internal/proxy/append.go) ([ADR-741](../../decisions.md#adr-741--the-remote-engine-refreshes-a-document-its-upstream-only-appends-to-by-its-tail),
R-REPO-027), unit `TestR_GEMS_016_*` (`proxy`, `formathost`) and integration `proxy` `TestR_REPO_027_AnAppendOnlyDocumentIsRefreshedByItsTail`;
GEMS-6: `versions` named append-only, the periods, the stored `versions` served by a ranged read of the stored object
([ADR-763](../../decisions.md#adr-763--a-stored-remote-document-is-read-by-a-range), Q-GEMS-44), the held lines of
[held.go](../../../internal/formats/rubygems/held.go), `VersionLister`, unit `TestR_GEMS_016_*` (`rubygems`, `proxy`) and integration
`rubygemsremote`).

- **`versions` is append-only** between the upstream's monthly recalculations [V-doc], 25 MB on rubygems.org without compression [V-live].
  A refresh asks `Range: bytes=<size-1>-` with `If-None-Match` (Q-GEMS-18, GEMS-2's append-only document): `304` renews it; a `206` whose
  first byte equals the stored last byte appends the rest, and the result must match the answer's `Repr-Digest` (or `Digest`); a `200`
  is the whole file; a mismatch, a `416` or a missing digest fetches the whole file. The stored document is served as stored, with `Range` and its own
  `Repr-Digest`, so a Bundler client fetches only its tail too; the range is read from the stored object, not from the document's start
  (Q-GEMS-44). `If-None-Match` with the stored digest is `304`; one range is served, several are answered whole.
- **Periods** (Q-GEMS-19): documents 60 s, the upstream's own `max-age` [V-live], since a refresh of `versions` costs a tail and an
  `info`'s a `304`; absences 600 s. A `.rz` and a `.gem` are immutable.
- **Held versions** (Q-REPO-494): `info/<name>` is served as stored, with a line appended for each file of a version the remote holds that
  the stored file no longer lists, in the stored line's form, in RubyGems' order of versions and then of platforms. An info file without
  held lines and without a line the caller may not read is the upstream's bytes; any other is rendered with an `ETag` of its own MD5. RubyGems knows no yank flag, so a held version stays resolvable by a new
  resolution, not only by a lockfile (H-4232). The specs files and `versions` are served as stored: a held version is resolved through
  `info`, which both clients read [V-doc] [I: Bundler's resolution reads `info` alone]. A held file Quader did not read adds no line and
  no entry of the built index (Q-GEMS-2010).
- **What a request reads of a stored info file**: the check of a `.gem` and its commit end at the file's line; the served file and the
  catalogue keep every line, within R-GEMS-015's bound.
- **MD5s.** A served `info` with held lines no longer has the MD5 the stored `versions` names; Bundler then asks it on every run and gets
  `304` from its `ETag` [V-doc], which costs one request per such gem and nothing else.
- **A line that does not read** (Q-GEMS-58): a line of `versions` or `names` longer than 1 MiB is passed, and the lines after it are read,
  by the build and for a filtered caller; rubygems.org's longest is 357,188 bytes. A caller from whom versions are hidden is not sent a
  line of `versions` Quader cannot parse. The stored file served whole is the upstream's bytes.
- R-REPO-079: `info/<name>` names every version of the gem it lists (a remote that stored it: the gem; one it never stored: the gem). A
  `.gem` whose version the stored `info` names on no platform is stored with the mark.

Acceptance criteria:

- Unit (`proxy`, GEMS-2): the four answers of an append refresh against a fake upstream, the digest check, the fallback.
- Integration (`rubygemsremote`): the stub appends a line; the next read after 60 s sends a `Range` request and serves the appended file,
  whose `Repr-Digest` matches; the stub rewrites the file; the next refresh fetches it whole; a version the stub removes stays in `info`.

### R-GEMS-017 · Remote: every `.gem` is checked against its info line
Priority: **P2** · Covers: PKG-GEMS-017

Status: **Built** (GEMS-6: `BeforeArtifact` of [remote.go](../../../internal/formats/rubygems/remote.go), the fill's rows of
[hooks_remote.go](../../../internal/formats/rubygems/hooks_remote.go); GEMS-RACE: `heldToLine` on `CommitEvent.Verified`;
SRF-GEMUNREAD-1: the version of a `.gem` Quader does not read; unit
`TestR_GEMS_015_ARemoteGemIsRecordedWithItsUpstreamLine`, `TestR_GEMS_017_AGemIsRecordedCheckedExactlyWhenItsFillWasHeldToItsLine`,
`TestR_GEMS_017_AGemQuaderDoesNotReadSaysSo`, `TestR_GEMS_017_AnUnreadGemOfAnotherSpellingIsAVersionOfItsOwnName`, integration
`rubygemsremote`).

RubyGems checks no `.gem` against the index; Bundler does, against the `checksum` of the info line, and records it in `Gemfile.lock`
[V-doc]. The remote announces the line's `checksum` in `BeforeArtifact` and the engine checks every `.gem` it fills against it,
`ChecksumAlwaysVerified` (Q-GEMS-20): a mismatch answers `502` and stores nothing. A `.gem` whose name's info the upstream does not
have, or whose line names no checksum, is filled unchecked and carries the property `gem.unchecked` (Q-GEMS-42, H-4239).

- **The row.** A filled `.gem` is read as a pushed one is (R-GEMS-004) and recorded with a line that names its stored SHA-256, so a held
  version keeps the line Bundler checks: the upstream's line where the stored info file has one with that checksum and the database takes
  it as it stands (Q-ARCH-1596), otherwise the line its specification gives, under the path's last part. A `.gem` that is not the file its path names (R-GEMS-004) is
  `502 upstream_package_mismatch` and stored nowhere. A `.gem` Quader does not read, one outside the bounds or the grammar of R-GEMS-004, is
  stored as it came; its property `gem.unread` holds the reader's code, and `gem.unchecked` stands beside it where nothing held the fill
  (Q-GEMS-42).
- **A `.gem` Quader does not read is a version too**, the one its path names (Q-GEMS-2010). A stored download is decided by its version, so
  a vulnerability block, a malicious finding and the rule on missing data hold for it as they did at its first fetch (R-VULN-015); findings,
  the report and the cleanup rules see it.

  | Of a `.gem` | Quader read | Quader did not read |
  |---|---|---|
  | the version, its lead `.gem` | the path's, which is the specification's but for a version written with a hyphen (Q-GEMS-52540) | the path's |
  | properties | those of the specification, `gem.version` the path's | `gem.unread`, `gem.name`, `gem.version` |
  | the row | the specification, the line | `unread`, an empty specification, the upstream's line of these bytes, else one of the path's facts |
  | a held line of `info`, the built index (R-GEMS-016, R-GEMS-020) | yes | no: Quader knows neither its dependencies nor its Ruby |
  | the version's facts, its page (R-GEMS-024, R-GEMS-025) | all | none; the page names the file, its platform, size and SHA-256 |
  | a copy to a local repository | yes | refused, with the version it belongs to ([storage.md](../storage.md) Q-STOR-2210) |
  | the removal, the next fetch (R-GEMS-013) | by its row | by its row |

  One the reader takes when the task `describe` reads the stored file again moves from the right column to the left
  ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)).
- **Checked is what the fill passed.** `gem.unchecked` is absent exactly when the engine held this fill to a SHA-256 equal to the stored
  one (`CommitEvent.Verified`), whatever the stored info file says by the commit; another request may refresh it in between (Q-GEMS-55).

  | The gate announced | The stored info file by the commit | `gem.unchecked` | The recorded line |
  |---|---|---|---|
  | the line's checksum | lists the file with it | absent | the upstream's |
  | the line's checksum | no longer lists the file, or names another checksum | absent | the specification's, with the stored SHA-256 |
  | nothing (no info file, no checksum) | anything | `true` | the upstream's if it names the stored SHA-256, else the specification's |
- A remote with `cache.storeArtifacts: false` checks a file the same way and passes it to its client without storing it
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044); kit check 32.

Acceptance criteria:

- Integration (`rubygemsremote`): the stub serves a `.gem` that differs from its line: `502`, nothing stored; a matching one stored once,
  without `gem.unchecked`.
- Unit: the info file refreshed between the gate and the commit changes neither the property nor the stored bytes' checksum in the line;
  bytes that are no gem carry `gem.unread`, and `gem.unchecked` exactly where no checksum held them, and have the version, the row and the
  line of their path. Of two `.gem` files whose names differ in case alone each has its own, and a removal takes its own.
- Integration (`rubygemsremote`): a `.gem` that is not read has the version of its path and that version's finding; a block of the finding
  refuses the stored download; no document lists the file; the delete takes the version, and the next fetch brings it back.

### R-GEMS-018 · Remote: the preset, the connection test, the probe, the catalogue, the shadowing check, the mirror
Priority: **P2** · Covers: PKG-GEMS-017

Status: **Built** (GEMS-6: the preset, `probePath`, the probe's route, the catalogue's `Lookup` and `VersionProbe` over `info/<name>`, a
lookup's text read as a gem's name, `gem install`, `gem fetch`, `bundle add` or the gem's page on rubygems.org, the guide of a gem's
name, [presets.go](../../../internal/formats/rubygems/presets.go), [catalogue_read.go](../../../internal/formats/rubygems/catalogue_read.go),
unit `TestR_REPO_065_WhatAProbeOfRubyGemsIs`, `TestR_CUR_029_ARubyGemsLookupReadsACopiedCommandOrPage`; GEMS-7: the search, the hint
and the facts of the connection test, the shadowing check, the mirror: [catalogue.go](../../../internal/formats/rubygems/catalogue.go),
[probe_hint.go](../../../internal/formats/rubygems/probe_hint.go), [mirror.go](../../../internal/formats/rubygems/mirror.go); unit
`TestR_GEMS_018_*` of [catalogue_test.go](../../../internal/formats/rubygems/catalogue_test.go) and
[probe_hint_test.go](../../../internal/formats/rubygems/probe_hint_test.go); the kit's probe and catalogue cases; integration
[rubygemsremote](../../../test/integration/rubygemsremote/catalogue_test.go); SRF-GEMPLATFORM-1: the platforms and the files of a version,
unit `TestR_GEMS_018_AVersionsFilesAreNamedByPlatformAndPlannedByName`; GAP-61: the test's stage `index`, unit
`TestR_GEMS_018_TheConnectionTestNamesWhereTheIndexAndTheSearchAre` and, in
[proxy/upstream](../../../internal/proxy/upstream/probe_rubygems_test.go), `TestR_GEMS_018_TheTestAsksTheIndexHost`).

- **The preset** `rubygems`: "rubygems.org", `https://rubygems.org/`, `extraHosts` `index.rubygems.org` without credential, no terms
  (Q-GEMS-22; R-REPO-062's row), a switched-off repository of the project `upstream` (R-REPO-066).
- **The connection test** (R-UI-288) shows the address and the policy, DNS, TCP or the proxy, TLS with the certificate, the credential,
  then the format's probe, `GET <url>versions`: the first 64 KiB of the compact index's list of every gem, which rubygems.org serves on its
  own host too [V-live]. A passing stage Format names where the catalogue searches (`searchUrl`). The format's hint fails it
  (`ProbeHinter`, [Q-GEMS-49](#q-gems-49--the-connection-test-reads-versions-on-the-source-once)).
- **The stage `index`** follows (`ProbeStager`,
  [Q-GEMS-12790](#q-gems-12790--the-connection-test-asks-the-index-host-in-a-stage-of-its-own)): `versions` where the remote reads the
  compact index (`indexUrl`, `https://index.rubygems.org/` for rubygems.org, Q-GEMS-17), under the host rule of every fetch and read to its
  first 64 KiB. It says when the upstream wrote the file (`created`, from its line `created_at`). A source that serves its own index passes
  the stage on the answer the test has.

```mermaid
flowchart LR
  F["format: GET &lt;url&gt;versions"] --> I{"index: on the source's host?"}
  I -- yes --> P["passes on that answer"]
  I -- "no, rubygems.org" --> R{"a further host of the repository?"}
  R -- no --> X["foreign_host_denied, nothing asked"]
  R -- yes --> G["GET https://index.rubygems.org/versions, 64 KiB"]
```

  The codes of the two stages:

| Code | When | The words (English) |
|---|---|---|
| `rubygems_web_page` | a success, `404` or `410` that is a web page | The address answered with a web page, not as a gem source. A gem source's URL is the one a Gemfile's source line names, such as https://rubygems.org/. |
| `rubygems_no_compact_index` | another `404` or `410` | The source serves no compact index: versions is not there. Quader reads a gem source's compact index (versions, info/&lt;name&gt;), as Bundler does. |
| `rubygems_index_unreadable` | another success without the line `---` in its first 4 KiB | The address answered, but not with a compact index's versions, whose line --- stands within its first lines. |
| `rubygems_index_host_unreadable` | stage `index`: the index host answered, but not with `versions` | The host the remote reads the compact index from answered, but not with one: a proxy or a firewall may answer in its place. The server's message says what came. |
| `foreign_host_denied` | stage `index`: the repository's further hosts do not name the index host | The remote reads this address on a host this repository may not reach; the server's message names it. Add the host to the repository's further hosts. |

  An index host that does not answer fails the stage with the connection's own reason (`egress_denied`, `name_not_found`, `timeout`, …).

- **The probe** (R-REPO-065) is a `HEAD` of a `.gem`, which downloads the `.gem` alone; its `.rz` is fetched at its first read
  ([Q-GEMS-51](#q-gems-51--a-probe-downloads-the-gem-not-its-rz)).
- **The catalogue** (R-CUR-007): `Lookup` and `VersionProbe` read `info/<name>`; `Search` asks the source's search API, the one `gem
  search` asks rubygems.org, with the hint `rubygemsSearch` ([Q-GEMS-50](#q-gems-50--the-search-is-the-sources-search-api-a-gems-name-first)):

```mermaid
flowchart LR
  q["q"] --> s["GET &lt;url&gt;api/v1/search.json?query=q&amp;page=1"] --> name{"a gem named q?"}
  name -- "on the page" --> pin["first hit: that gem"]
  name -- "not on the page, a gem's name" --> info["info/&lt;q&gt;: the gem, its newest version"] --> pin
  name -- no --> hits
  pin --> hits["the page's other hits: name, summary, version, downloads; 30 at most"]
```

  A version names each of its platforms once. A file at a content address counts as the platform its line names under `platform:`; the
  address is never shown (R-UI-283). The search reaches the first page of 30 hits [V-live]; a full page says the search went no deeper. A search API that answers `404`,
  `405`, `410` or `501` is `unavailable` with the hint `noSearch`; an answer that is no JSON array is `unavailable` too.
- **The shadowing check** (R-REPO-048) reads `info/<name>` as the gem's package document: a first push of a name the remote serves is
  `403 shadows_remote_package`.
- **The mirror** (R-REPO-051): `names` only, the gem names the include patterns name literally; rubygems.org's `names` of some 190,000
  gems is not read (Q-GEMS-50). A pass's plan is every line of the gem's `info`, newest version first, each platform's `.gem` and the pure
  gem first within a version, within the version bounds (R-REPO-052). A line whose file name does not read as that gem's file (H-4974) is
  left out of the plan and of `VersionProbe`: the remote has no path for it.

Acceptance criteria:

- Unit (`rubygems`): the hint for a web page, a `404` of `versions` and a file without `---`, rubygems.org's `versions` none; the
  search's address and the stage `index` of rubygems.org and of a source on a path; the search's pinned gem from the page and from `info`, its pages by cursor, a full
  page, a `404`, a forged cursor; the mirror's names of the include patterns; the platforms of a version with files at content addresses, and
  a plan without the lines of H-4974.
- Unit (`proxy/upstream`): the stage `index` asks the index host once and passes; a web page, a refused connection and a host that is none
  of the further hosts each fail it, the last with nothing asked.
- Kit: the probe and the catalogue's two cases (a source with a search, a search that answers `404`).
- Integration (`rubygemsremote`): the search over two pages with the full name first and no `info` read; a mirror pass with `include:
  ["rails"]` stores both versions' `.gem` and asks for no other gem; a first push of a name the remote serves `403
  shadows_remote_package` after one `info` request; the connection test asks the source and the index host once each, and a source without a
  compact index is named by its hint.

## The virtual class

### R-GEMS-019 · Virtual: each gem name whole from its first member
Priority: **P2** · Covers: PKG-GEMS-016

Status: **Built** (GEMS-9): the build's choice of a name's member, `resolve` of
[build.go](../../../internal/formats/rubygems/build.go); `info/<name>`, the `.rz` and the `.gem` through that member (GAP-59),
`builtFrom` and `owner` of [virtual.go](../../../internal/formats/rubygems/virtual.go) over the table of
[00379_rubygems_build_names.sql](../../../internal/meta/postgres/migrations/00379_rubygems_build_names.sql) (Q-GEMS-19941); unit
`TestR_GEMS_019_ANameIsTakenWholeFromItsFirstMember`, `TestR_GEMS_019_ABuildKeepsTheMemberOfEachName`,
`TestR_GEMS_019_ANameIsServedFromTheMemberItsBuildChose` and `TestR_REPO_065_WhatAProbeOfRubyGemsIsThroughAVirtualRepository`,
integration `rubygemsvirtual`.

A virtual repository serves each gem name from exactly one member: the first in resolution order that holds the name, after claims and
pins (R-REPO-019 to R-REPO-023; Q-GEMS-23), which keep a name beside a claimed prefix from no member
([Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)). Its `info/<name>`, `quick/Marshal.4.8/…` and `gems/…` of that name come from that member, so
the lines, the `.rz` and the file a client reads agree, and the checksum in `Gemfile.lock` is the member's. The catalogue's "no priority
resolution" does not apply: the compact index carries no order, and the virtual decides the member per name. The build decides it for
`versions`, `names` and the specs files and keeps the member of each name; a request for `info/<name>`, a `.rz` or a `.gem` asks that
member and no other, so it agrees with the name's `versions` line until the next build changes both (Q-GEMS-19941). A name the build does
not list, and one whose member the settings in effect no longer allow for it (the member left the repository or is switched off, a claim,
a pin, a pattern or a delivery rule), comes from the plan's members in order: the first whose `info/<name>` answers the caller, and that
member's `.rz` and `.gem` alone (Q-GEMS-54).

Acceptance criteria:

- Integration (`rubygemsvirtual`): a name in a local and a remote is served from the local whole; a claim keeps the remote's versions of
  that name out; a name only the remote holds comes from the remote; the `.gem` of the served line comes from the same member.
- Unit (`rubygems`): while a push to the first member waits for its build, `info/<name>` stays that of the member the build chose; a
  member that lost the name is asked alone; a setting that keeps the name from the member applies at once; a build writes the member of
  each name it changed.

### R-GEMS-020 · The built index of a virtual repository and of a remote with rules
Priority: **P2** · Covers: PKG-GEMS-015, PKG-GEMS-016

Status: **Built** (GEMS-9): the job, [build.go](../../../internal/formats/rubygems/build.go) and
[formatdata/rubygems/build.go](../../../internal/formatdata/rubygems/build.go) over the tables of
[00317_rubygems_builds.sql](../../../internal/meta/postgres/migrations/00317_rubygems_builds.sql) and
[00417_rubygems_build_took.sql](../../../internal/meta/postgres/migrations/00417_rubygems_build_took.sql), wired in
[wire_rubygems_index.go](../../../internal/app/wire_rubygems_index.go); who asks for a build (GAP-59),
[formatdata/rubygems/enqueue.go](../../../internal/formatdata/rubygems/enqueue.go) and the hooks of `wire_rubygems_index.go`; the build served,
[handlers_built.go](../../../internal/formats/rubygems/handlers_built.go); the key `rubygems.virtual_index_interval`,
[config/rubygems.go](../../../internal/config/rubygems.go); unit `TestR_GEMS_020_*` (`rubygems`, `config`), integration `rubygemsvirtual`
`TestR_GEMS_020_TheVirtualIndex`. The reindex (GEMS-REINDEX): `KeepsIndex` and `Reindex` of
[formatdata/rubygems/build.go](../../../internal/formatdata/rubygems/build.go), `RunIndex`'s `whole`; unit
`TestR_GEMS_020_AReindexRewritesTheBuildWhole`, `TestR_REPO_016_OnlyARepositoryWithAnIndexOfItsOwnIsReindexed`. Very many versions and
damaged input (SRF-GEMSIDX-1): [build_state.go](../../../internal/formats/rubygems/build_state.go),
[upstream_lines.go](../../../internal/formats/rubygems/upstream_lines.go), `Fold` of
[index.go](../../../internal/formats/rubygems/index/index.go); unit
[build_bounds_test.go](../../../internal/formats/rubygems/build_bounds_test.go) and
[fold_test.go](../../../internal/formats/rubygems/index/fold_test.go). The files gem by gem and what a run holds charged (SRF-GEMSMEM-1):
[build_files.go](../../../internal/formats/rubygems/build_files.go), `SpecsWriter` of
[marshal.go](../../../internal/formats/rubygems/marshal/marshal.go); unit
[build_files_test.go](../../../internal/formats/rubygems/build_files_test.go) and
[build_memory_test.go](../../../internal/formats/rubygems/build_memory_test.go).

`versions`, `names` and the three specs files of a virtual repository, and of a remote repository with delivery rules, are built by a job
(an endpoint's exposure filters the build while it is sent, Q-GEMS-52), as a Conda virtual's classic index is (R-CONDA-018; Q-GEMS-24): the files are the size of the upstream's
(25 MB of `versions`, 6.5 MB of `specs.4.8.gz` [V-live]), which no request may render (Q-ARCH-12 (d)).

- **The job** `rubygems-index` on the queue `index`, key `index:<repository id>`, one per repository and one more waiting behind it; it
  reads only what each member appended since its last run where the member's own `versions` is append-only (R-GEMS-016).
- **A change builds at once** (Q-GEMS-19940). These enqueue the job in their own transaction, without delay:
  - a push, a yank and its withdrawal (of one platform too), a deletion, a restore and a copy in a local repository: for every virtual
    repository that contains it, directly or through a nested one. Where pushes follow each other, the next build starts at the earliest as
    long after the last one as that one took, at most `rubygems.virtual_index_interval`; a change of the settings, the rules or the claims
    does not wait (Q-GEMS-38890);
  - the creation of a virtual or a remote repository: for itself. The first run fetches the `versions` of a remote member that stored none; a
    run after a gem's change does not ask it again: a read, a change of the settings and a reindex do (Q-GEMS-38870);
  - a change of a repository's settings, its delivery rules or its claims: for itself and every virtual repository that contains it, a
    global claim for every virtual RubyGems repository. A change of only its description or notes builds nothing (R-REPO-011); a remote
    that goes online does, and that build fetches its `versions`.

  A run reads the change that asked for it on whichever replica it runs, and decides no name by claims older than those its build is named
  after (Q-GEMS-38930).
- **A read finds the rest**: a new version upstream, a file a remote stored, a member that was deleted. It brings the remote members'
  `versions` up to date and compares the build's fingerprint (the repository's, each nested one's and each member's `serving_version` and
  rules, the claims of the repositories it is built from and the global ones, each member's listed files, stored `versions` and held files)
  with the members' state. Where they differ it asks for the job, which waits until `rubygems.virtual_index_interval` (default 60 s, 10 s to 1 h) has passed since the last build, and is served
  the last build meanwhile (Q-GEMS-53). A build made before a remote member had `versions` stored is not served while the member has some:
  the read asks for the job at once and waits for it as before a first build, then takes the last build.
- **What a build keeps**: the five files, and a sixth, `state`, the lines each name is served with and its member, from which the next
  run appends and a filtered caller is served; the member of each name as a row (`rubygems_build_names`), which a virtual repository's
  `info/<name>` and files are served from (R-GEMS-019): a name that left keeps its row, without a member, until `versions` is written anew; per remote member a cursor (the file's header, the offset read up to and the bytes before
  it), from which the next run reads the member's appended tail, or the member whole where its file no longer begins so.
- **Any number of versions of one gem.** A gem whose entries pass 256 KiB takes several lines, in the `state` and in `versions`, each of
  `versions` with the gem's MD5; `sorbet-static` of rubygems.org does today (Q-GEMS-56). A run's work is linear in what the members list,
  and it stops when its job does.
- **What a build does not take**: a member's `versions` over 64 MiB or 5,000,000 version entries fails the run, and the last build stays
  served (Q-GEMS-57); a line over 1 MiB is left out with a warning in the log (Q-GEMS-58); a `state` whose content does not read makes
  the run a whole one (Q-GEMS-59).
- **Its memory.** The files are written gem by gem, and what a run holds is charged to the memory guard: a run without room waits and is
  tried again, and is not recorded as a failed build (Q-GEMS-38490). What is left: H-4841.
- **The build appends.** Each run appends a line per name whose served state changed: its new versions, `-<v>` for each removed, and its
  new MD5; on the first run of a month it writes the file anew, as rubygems.org does [V-doc] (Q-GEMS-24), and on the run after a member
  left the repository or was switched off, so that the file names gems of its members alone. A Bundler client's `Range`
  request then reads only the appended lines, and the stored build serves `Range`, its `ETag` and `Repr-Digest`.
- **MD5s.** A name served from a local member carries the local's info MD5; from a remote member the upstream's MD5 when the remote serves
  its stored info unchanged, and `00000000000000000000000000000000` when the remote appends held lines or a rule removes lines, an MD5 no
  file has, so Bundler revalidates that `info` on every run and gets `304` [V-doc].
- **A name that is no longer served.** The line that removes its versions carries the MD5 of the empty document, and while `versions`
  names it, `info/<name>` answers that document (`---` and a line end) with `200`, whatever took the gem away: a yank, a delete, a rule or
  a claim. Once the file is written anew without the name, `info` answers as for any gem the repository does not have
  ([Q-GEMS-66970](#q-gems-66970--info-answers-the-empty-document-for-a-gem-versions-still-names)). A caller whose names are filtered is sent
  a `versions` without the gem, and `404` for its `info`; an upstream that fails answers its failure.
- **A reindex** (`POST …/reindex`, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-016,
  [Q-REPO-681](../repositories-and-proxy.md#q-repo-681--a-format-says-which-of-its-repositories-keep-an-index-of-their-own)) of a
  virtual repository or a remote with rules answers `202` with the job `rubygems-index` and writes the build anew, current or not: every
  name from its first member, each remote member read whole and its cursor set anew, `versions` with the run's `created_at`, as the
  month's first run does. A waiting build is upgraded to it. A local repository answers `405`, a remote without rules `400`. The
  repository's settings offer it to a holder of `manage` in the section **Indexes** with the last build's state
  ([api-and-ui.md](../api-and-ui.md) R-UI-291, Q-UI-2407; rendered `repository-settings-rubygems-index`).
- **Before the first build** a request waits up to 8 s, below Bundler's 10 s timeout [V-doc], then answers `503` with `Retry-After` and
  the sentence "The index of <repo> is being built; try again in a minute." Afterwards a request is served the last build while
  the next runs. Without a build, a build that failed for the same state answers `503` at once with "The index of <repo> could not be
  built: <reason>".
- **Who is sent the stored files.** `versions`, `names` and the specs files go out as stored only to a caller who reads whole every member the
  repository has now and every member the build was made from, through an endpoint that exposes everything. A build may be older than the
  member list: a member that has left the repository or is switched off counts as one the caller does not read, so until the next build
  every caller gets `versions` and `names` without its lines, and `404` for the specs files, as a caller whose names are filtered. A build
  that fails leaves it so until one succeeds.
- **A caller whose names are filtered** (hidden existence, R-AUTHZ-016; `PathInfo.NameFiltered` [V]), or an endpoint that exposes a part
  (R-GEMS-026), gets the build with the names it may not see left out, written from the build's `state`, the lines of a
  version it may not see left out and the name's MD5 then the 32 zeros (as on every line of a gem but its last, Q-GEMS-56); the specs files
  answer `404` to it (Q-GEMS-52). The filtered file is kept for the callers with the same reads of every member, with an `ETag`, `304` and
  a `Repr-Digest` (Q-GEMS-28260). A range of it is answered whole: the `state` is in the names' order, so the next build's file does not
  continue this one's (H-4238).

```mermaid
flowchart LR
  rq["GET versions, names, specs"] --> fp{"the build's fingerprint<br/>= the members' state?"}
  fp -- yes --> serve["the stored file<br/>ETag, Repr-Digest, Range"]
  fp -- "no: ask the job,<br/>after the interval" --> old{"a build?"}
  old -- yes --> serve
  old -- "no: wait 8 s" --> e503["503, Retry-After: 60"]
  ch["a push, yank, delete, copy in a member;<br/>a repository created; settings, rules, claims"] -- "in its transaction, at once" --> job
  job["job rubygems-index"] --> rd["members: a local's rows,<br/>a remote's tail from its cursor"]
  rd --> ap["a line appended per changed name;<br/>anew on the month's first run<br/>or when a member left"]
  ap --> st[("rubygems_builds<br/>rubygems_build_files<br/>rubygems_build_names")]
  st --> serve
```

Acceptance criteria:

- Unit (`rubygems`): the append of a run over fakes: a new name, a new version, a removed version, a changed MD5, the month's rewrite;
  the first request's `503` after its wait and a failed build's `503` at once.
- Integration (`rubygemsvirtual`): a new virtual repository over a remote is built before any request; a push to a local member, a yank of
  a version and of one platform, a delivery rule, a claim and a change of the members are each built without waiting for the interval, and
  the pushed `.gem` is served through the virtual; a read that finds another state asks for a build after the interval; a push appends one
  line; a Bundler-shaped `Range` request returns only that line and its digest checks; a filtered caller's `versions` without the
  hidden name; a reindex answers `202` and the next `versions` is written anew, without the lines of a yanked gem.
- Unit (`rubygems`): a reindex's run writes the build anew where a run of the same state does nothing.
- Unit (`rubygems`): after a member left, was switched off or is being deleted, the build made with it lists none of its gems and its specs
  files are `404`, also after a build that failed; the next build's `versions` holds no line of it. A member that joins appends its lines.
- Unit (`rubygems`): a run that a pushed gem asks for sooner after a build than that one took builds nothing and asks for the run that does;
  a change of the settings, a reindex and a first build do not wait. Integration (`rubygemsvirtual`): the same with the queue.
- Integration (`rubygemsvirtual`): the first version of a new name in a repository that is no member leaves the build current; a global
  claim elsewhere and its withdrawal are built.
- Unit (`rubygems`): a remote member without `versions` is asked by the first run, a changed configuration's and a reindex's, and by no run
  after a gem's change.
- Unit (`rubygems`, `index`): a gem in several pieces reads back whole at the next run and for a filtered caller, whose last line names
  the MD5 only when nothing was left out; a damaged state costs one whole run and a failing store none; the bounds of Q-GEMS-57 and
  Q-GEMS-58; the work grows in proportion to a gem's versions.

### R-GEMS-021 · Virtual: push and yank go to the deploy target
Priority: **P2** · Covers: PKG-GEMS-006, PKG-GEMS-008, PKG-GEMS-016

Status: **Built** (GEMS-9): `writeTarget` of [virtual.go](../../../internal/formats/rubygems/virtual.go), the push and the yank on the
class `virtual` in [routes.go](../../../internal/formats/rubygems/routes.go), the sentence of the `405` in
[errors.go](../../../internal/formats/rubygems/errors.go); integration `rubygemsvirtual`.

`gem push --host <virtual>` and `gem yank --host <virtual>` act on the virtual repository's deploy target (R-REPO-021); without one they
answer `405` "<repo> has no deployment target; push to a local repository". A push the target refuses answers the target's refusal.

Acceptance criteria:

- Integration (`rubygemsvirtual`): a push through the virtual lands in the target and is served through the virtual after the next build;
  a yank through it.

## Clients and screens

### R-GEMS-022 · `gem` and Bundler
Priority: **P2** · Covers: PKG-GEMS-003, PKG-GEMS-005

Status: **Built** (GEMS-11): the client image [test/e2e/rubygemsclients](../../../test/e2e/rubygemsclients), pinned as
`E2E_RUBYGEMSCLIENTS_IMAGE` in [tools/versions.env](../../../tools/versions.env), and the tests of
[rubygems_test.go](../../../test/e2e/rubygems_test.go); Ruby 4.0.10, gem 4.0.20 and Bundler 4.0.20 asserted on `linux/arm64` [V-run].

The clients are `gem` and `bundle` of RubyGems and Bundler 4.0.20 as the official image `ruby:4.0.10-slim-trixie` ships them, the pin of
the e2e set (R-GEMS-028). Earlier releases read the same compact index [I] and are not tested. No other client is offered: Quader sends
no person to a client outside Quader.

Acceptance criteria:

- e2e (`rubygems`): `TestR_GEMS_022_RubyGemsClients` asserts the pinned versions; `TestR_GEMS_022_RubyGemsCases` runs R-GEMS-028's cases.

### R-GEMS-023 · Setup snippets and guide
Priority: **P2** · Covers: PKG-GEMS-003, PKG-GEMS-004, PKG-GEMS-005

Status: **Built** (GEMS-10): [setup.go](../../../internal/formats/rubygems/setup.go), the host key and the URL forms of
[formats/setup.go](../../../internal/formats/setup.go) (`bundlehost`, `bundlevar`, `userinfo`, `gemhost`), the guide,
[guide.go](../../../internal/formats/rubygems/guide.go) and [guide/](../../../internal/formats/rubygems/guide/), the clients of the web,
[clients.ts](../../../web/src/app/features/setup/clients.ts); unit `TestR_GEMS_023_*` of
[setup_test.go](../../../internal/formats/rubygems/setup_test.go) and of [formats/setup_test.go](../../../internal/formats/setup_test.go),
the kit's setup check; renders `setup-rubygems-*`, `guides-class-rubygems`.

The setup of a repository (R-UI-049) offers two clients, **Bundler** first (Q-GEMS-26), then **RubyGems (gem)**:

```ruby
# Gemfile of a remote or a virtual repository
source "https://quader.example.com/api/rubygems/acme/gems-all/"

# Gemfile of a local repository: rubygems.org stays the source, the team's gems come from the block
source "https://rubygems.org"

source "https://quader.example.com/api/rubygems/acme/gems-local/" do
  gem "acme-billing"
end
```

```shell
bundle config set --global quader.example.com "token:${QUADER_TOKEN}"
export BUNDLE_QUADER__EXAMPLE__COM="token:${QUADER_TOKEN}"   # the same, folded "With an environment variable"
```

- **The host key** is the URL's host in lower case without its port, as Bundler keys a credential; its variable is `BUNDLE_` and the host
  in upper case with `.` written `__` and `-` written `___` (`q-1.example.com:8443` gives `BUNDLE_Q___1__EXAMPLE__COM`).
- **Keep `source "https://rubygems.org"`** in existing Gemfiles and send it through a virtual repository or a remote of rubygems.org
  instead, folded "As the mirror of rubygems.org": `bundle config set --global mirror.https://rubygems.org <url>` with the same per-host
  credential [V-run]. A remote of another upstream is no mirror of rubygems.org and offers none.
- **`gem`**: a local repository is added beside rubygems.org, `gem sources --add "https://token:${QUADER_TOKEN}@quader.example.com/…/"`;
  a remote and a virtual replace it, the same line followed by `gem sources --remove https://rubygems.org/`. (`gem sources --clear-all`
  clears the source cache, not the list of sources [V-doc].) The guide says that RubyGems keeps the token in plain text in `~/.gemrc` and
  prints it with `gem sources`, and that it has no other way (H-4230).
- **Push** of a local and a virtual repository: `export GEM_HOST_API_KEY="${QUADER_TOKEN}"` on a line of its own, then
  `gem push acme-billing-2.4.0.gem --host https://quader.example.com/api/rubygems/acme/gems-local` (no trailing slash), so that the
  repository's page shows the push line without the key (R-GEMS-024); the guide names the credentials file entry
  `https://quader.example.com/api/rubygems/acme/gems-local: <token>` with mode `0600`. The gemspec's
  `spec.metadata["allowed_push_host"]` set to the same URL keeps a gem from going to rubygems.org.
- **Install**: `bundle add <gem> --version <version>` and `gem install <gem> --version <version>`; a local repository's `bundle add` names
  it with `--source`.
- **A public repository** needs no credential for reads: the credential lines are left out.
- The token never appears in a `Gemfile` or `Gemfile.lock`: Bundler records `remote:` without credentials [V-run].
- The guide's CI lines (GitLab CI, GitHub Actions) set `BUNDLE_<HOST>` and `GEM_HOST_API_KEY` from the CI's secret store; its sections:
  what the class is, the configuration, where the token is kept, install, push (local, virtual), yank and delete, `Gemfile.lock` and its
  `CHECKSUMS`, and a table of the answers Quader gives and what to do.

Acceptance criteria:

- Unit (`rubygems`): every snippet for the three classes and a public repository, the mirror only for rubygems.org, the guide's host key
  and push host; (`formats`): the host key for a host with `-` and a port.

### R-GEMS-024 · The screens of a RubyGems repository
Priority: **P2** · Covers: PKG-GEMS-001

Status: **Built** (GEMS-8: a version's view data, [view.go](../../../internal/formats/rubygems/view.go), and its blocks on the
version's page, [rubygems-facts.ts](../../../web/src/app/views/packages/rubygems-facts.ts): the dependencies by type, **Requires Ruby**,
**Requires RubyGems**, the platforms, the links and the yank; renders `package-version-rubygems*`; unit `TestR_GEMS_025_*` and
`rubygems-facts.spec.ts`, integration `rubygemslocal`. GEMS-10: the description in the tab Details; the gem's page with each version's
platforms, read by `include=platforms` of the version list (R-API-029, `fillFromMetadata` of
[service.go](../../../internal/packages/view/service.go)), unit `TestR_GEMS_024_PlatformsComeFromTheFormatsMetadata`, web unit
`package-detail.spec.ts`; **Upload gem** and the `gem push` line of a local and a virtual repository,
[repository-content.ts](../../../web/src/app/features/repositories/content/repository-content.ts), web unit
`repository-content.spec.ts`; the creation flows; renders `new-rubygems-*`, `repository-rubygems-*`, `package-rubygems-versions`.
SRF-GEMPLATFORM-1: the lead file and the platforms of a version with files at content addresses, unit
`TestR_GEMS_024_AVersionsPlatformsAreNoContentAddress`, `TestR_GEMS_024_PlatformsComeFromTheFormatsMetadata`; what names such a file, [file_names.go](../../../internal/formats/rubygems/file_names.go),
unit `TestR_GEMS_024_AFileAtAContentAddressIsNamedByWhatItIsBuiltFor`, integration `rubygemsremote`).

A version's view data is read from the kept specifications of its `.gem` files. The lead is the pure gem's where the version has one, else
the first file's that is at no content address, else the first's: a file at an address is built for one Ruby and does not speak for the
version. **A content address is never shown as a platform** (R-UI-283): such a file is named by its specification's platform, any other by
its file name's last part. **Nor does one name a file**: the file's `label` (R-API-029) is its platform and the Ruby it requires,
"arm64-darwin, Ruby 4.0", and its real name a detail with a copy action
([Q-UI-2625](../api-and-ui.md#q-ui-2625--a-file-its-upstream-names-by-a-content-address-is-named-by-what-it-is-built-for)).

| Member of `metadata` | From |
|---|---|
| `gem` | the lead's name, description (where it says more than the summary), homepage, `required_ruby_version` and `required_rubygems_version` (where not `>= 0`), the RubyGems that built it, e-mail |
| `authors`, `links`, `metadata` | the lead's authors; its `metadata` keys ending in `_uri`, in its order; every other pair |
| `dependencies` | runtime and development, each with its requirement and, where not every file declares it, the platforms that do |
| `platforms` | each file, by its platform: the platform, the size, SHA-256 (a detail, R-UI-283), the Ruby it requires, whether its push kept attestations, and `yanked` where it is yanked beside files that are not |

**What an installation runs** ([api-and-ui.md](../api-and-ui.md) R-UI-221): the page says under the links that installing the version builds
a native extension and names the files that build it, which stand in **Package details** too
([Q-GEMS-8430](#q-gems-8430--the-page-says-by-the-specifications-that-an-installation-builds-an-extension)).

- **New RubyGems repository** offers local, remote and virtual (R-UI-067). The remote's plain path is the key, **Upstream URL**
  (`https://rubygems.org/` in the field; **rubygems.org** as the one-click choice), **Authentication** at None and **Test connection** with
  its stages (R-GEMS-018). The virtual's is the key, **Members** and **Deployment target**. Access is the members and the visibility.
- **A gem's page** lists its versions newest first, each with its platforms, each platform once however many files it has and none that is
  yanked; **a version's page** shows the summary, the description, the authors, the licenses, the homepage and the `metadata` links
  (`source_code_uri`, `changelog_uri`), **Requires Ruby**, **Dependencies** (runtime and development), the platform files with
  **Download**, **Platforms** and, for a platform yanked alone, **Yanked platforms** (its menu then offers **Undo yank** beside **Yank
  version**); the file of a platform yanked alone is marked **Yanked** in the tab **Files** (Q-GEMS-38900). It shows the marks of a yanked and a held version, and the `gem` and Bundler
  lines to install it. The SHA-256 and a signing certificate's fingerprint stand in the details with a copy action (R-UI-283).
- Where another format offers an upload, a local RubyGems repository offers the upload of a `.gem` (R-GEMS-011) beside its `gem push` line,
  to who may deploy; a virtual one with a deploy target too, whose upload and push go to that target (R-GEMS-021). The push line is read
  without a credential, so it names the file and the host and never the key.

Acceptance criteria:

- Web unit (`package-version.spec.ts`, `rubygems-facts.spec.ts`): of a version's files the one of a platform yanked alone carries **Yanked**
  and its download; a version yanked whole marks no file.
- Renders (`rubygems-*`, `setup-rubygems-*`): the three creation flows, a gem of three versions with two platforms, a yanked version,
  a version of twelve dependencies, both schemes, wide and narrow (hard rule 11).

## Scanning, exposure, signatures and the Bastion

### R-GEMS-025 · Advisories, the runtime, dependencies, cleanup, quotas and malware
Priority: **P2** · Covers: PKG-GEMS-001

Status: **Built** (GEMS-8 for the class `local`; a remote's fill, 2026-12-19, package SPEC-FOLLOW):
[vulnerability.go](../../../internal/formats/rubygems/vulnerability.go), [dependencies.go](../../../internal/formats/rubygems/dependencies.go),
[cleanup.go](../../../internal/formats/rubygems/cleanup.go), the facts of [facts.go](../../../internal/formatdata/rubygems/facts.go), written
by a push and by a remote's fill (`commitFill` of [hooks_remote.go](../../../internal/formats/rubygems/hooks_remote.go)), the product `ruby` of
[runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go); unit `TestR_GEMS_025_*`, `TestR_VULN_038_AGemVersionDeclaresTheRubyOfItsFiles`,
the kit's ranges and lines, integration `rubygemslocal` and `rubygemsremote`.

```mermaid
flowchart LR
  push["push, a remote's fill,<br/>delete, restore, copy"] --> spec["rubygems_files.spec<br/>one per platform"]
  spec --> facts["PutVersionFacts"]
  facts --> deps["package_dependencies<br/>runtime requirements"] --> used["Used by (R-API-086)"]
  facts --> rt["package_runtimes<br/>ruby: required_ruby_version"] --> grade["grade C at best (R-VULN-038)"]
```

- **Advisories** from OSV's ecosystem `RubyGems` (Q-GEMS-29): `RubyGems` joins `vulnerabilityEcosystems()` and `rubygems` the default of
  `public_upstreams` with `rubygems.org` and `index.rubygems.org` ([vulnerabilities.go](../../../internal/config/vulnerabilities.go) [V]);
  records are matched by the gem's name as written and their `ECOSYSTEM` ranges in RubyGems' order (R-GEMS-003). The records are GitHub's
  advisories, which carry ruby-advisory-db's [V-live].
- **The runtime** Ruby (Q-GEMS-28): each file's `required_ruby_version` is a need of the product `ruby`, read by RubyGems' requirement
  grammar against endoflife.date's release lines (R-VULN-056). A version needs what its files need together; one with a file for any Ruby
  declares none.
- **Dependencies** (`DependencyRanges`): a version's runtime dependencies with their requirements, from the specifications of its live
  files, each once; a requirement holds for a pre-release only where it names one (`Gem::Requirement#prerelease?`). A remote reads them from
  the specification of the `.gem` its fill read, with no request beyond the `.gem`'s own. A `.gem` it did not read adds nothing: a version
  that has no other file declares neither dependencies nor a Ruby (Q-GEMS-2010).
- **Cleanup** (`VersionLiner`): one line per gem name, major, minor and patch the first three numbers of the release; a version's files of
  all platforms age together; a pre-release counts in its release's line.
- **Quotas and malware**: every `.gem` counts and passes the malware gate as a whole (R-MAL-013); the gate's refusal of a push answers
  `403` with the sentence of R-GEMS-007.

Acceptance criteria:

- Unit (`rubygems`): the range of a record against versions with letters and trailing zeros; the kit's ranges and lines; a remote's fill
  writes the facts of its version.
- Integration (`rubygemslocal`): an endpoint with a range (R-EP-018). Integration (`rubygemsremote`): a fetched `.gem` with one dependency
  writes its rows of `package_dependencies` and `package_runtimes`, and its version's page names the dependency.

### R-GEMS-026 · Endpoint exposure
Priority: **P2** · Covers: PKG-GEMS-016

Status: **Built** (GEMS-8: `Exposure()`, [exposure.go](../../../internal/formats/rubygems/exposure.go), and the local class's
documents filtered by `readable` of [filter.go](../../../internal/formats/rubygems/filter.go); kit, integration `rubygemslocal`; GEMS-9: a
remote's stored `versions` filtered by version, `filteredDocument` of
[handlers_remote.go](../../../internal/formats/rubygems/handlers_remote.go), the build filtered,
[handlers_built.go](../../../internal/formats/rubygems/handlers_built.go), the kit's virtual exposure fixture, integration
`rubygemsvirtual`).

`Exposure()` names gems by name, versions by version and a range in RubyGems' requirement grammar (Q-GEMS-30). A virtual repository and a
remote with rules whose endpoint exposes a part serve the built index of R-GEMS-020 filtered to that part, a remote
without rules its stored `versions` so filtered (Q-GEMS-52), each kept under the endpoint and its exposure (Q-GEMS-28260);
`info/<name>` is filtered while sent.

Acceptance criteria:

- Integration (`rubygemsvirtual`): an endpoint exposing `rack` `~> 3.0` lists only those versions in `versions` and `info`.

### R-GEMS-027 · Signatures and the Bastion
Priority: **P2** · Covers: PKG-GEMS-006

Status: **Built** (GEMS-5): [signatures.go](../../../internal/formats/rubygems/signatures.go),
[gemx509.go](../../../internal/signatures/scheme/gemx509/gemx509.go), the scheme in
[00315_signature_scheme_gem_x509.sql](../../../internal/meta/postgres/migrations/00315_signature_scheme_gem_x509.sql); unit
`TestR_GEMS_027_*` of `gemx509`, the kit's signature and gate cases, integration `TestR_GEMS_027_ASignedGemIsJudgedByAnAnchorOfItsKey`.
The Bastion's facts are GEMS-4's ([bastion.go](../../../internal/formats/rubygems/bastion.go)).

- **The gem's own signatures** (R-SIG-002's row; Q-GEMS-27): a `.gem` with `.sig` entries is detected at its commit, with the scheme
  `gem-x509`, the role `publisher`, `embedded`. The read takes the chain from the specification's `cert_chain` (at most R-SIG-013's
  bounds), the signer from its last certificate; the check verifies each `.sig` with the signer's key over the SHA-256 of its entry, and
  requires `metadata.gz` and `data.tar.gz` to be signed. A `.sig` that does not verify so is tried over SHA-1, as RubyGems before 2.7
  signed ([Q-GEMS-68](#q-gems-68--a-genuine-signature-over-sha-1-is-a-weak-algorithm-not-an-invalid-signature)): a gem whose every
  signature the signer's key made, at least one of them over SHA-1, is `unsupported`, `weak_algorithm`, its signer shown with the hash
  SHA-1 and nothing of it kept for a trust; a signature the key made over neither is `invalid`, `signature_mismatch`, and names no hash.
  Trust comes from a **public-key** anchor holding the signer's key (R-SIG-015):
  RubyGems' certificates carry no extended key use [V-doc], so no CA anchor knows them (Q-SIG-117 [V]); the chain and its validity are
  shown, not judged (H-4233).
- **The push's attestations** (R-GEMS-009) are `sigstore-bundle` signatures of the `.gem` with the role `provenance`, judged by a Sigstore
  identity anchor as npm's provenance is.
- **The Bastion** serves the format with the shape `text`; the push is a body route it refuses (R-BAS-095); it reads the bare token on
  `/api/rubygems/…` (R-GEMS-008).

Acceptance criteria:

- Unit (`signatures/scheme/gemx509`, milliseconds, gems signed by the test with an RSA 3072 and a P-384 key as `gem cert` makes them,
  and one signed by `gem build` 4.0.20 committed as `testdata`): `valid`; a changed `data.tar.gz` `digest_mismatch`; a `.sig` by another key
  `signature_mismatch` without a hash; a `metadata.gz` without its `.sig` `malformed`; a chain of 9 certificates cut.
- Unit (the same package, the same two keys, `TestR_GEMS_027_SignatureOverSHA1IsWeak`): signed over SHA-1, with `checksums.yaml.gz`,
  without it, and in one entry of three alone: `unsupported`, `weak_algorithm`, the hash SHA-1, no evidence, no key ID and no signed
  digest; over SHA-1 by another key, with the signature of another entry, or with `data.tar.gz` changed and the checksums removed:
  `invalid`, `signature_mismatch`, no hash; `data.tar.gz` changed under its checksums `digest_mismatch`; `metadata.gz` unsigned
  `malformed`. A gem signed over SHA-1 with OpenSSL as RubyGems 2.6 signed, committed as `testdata`, reads `weak_algorithm`.
- Integration (`rubygemslocal`): a signed gem's signature is attached and judged `internal` under a public-key anchor of the signer.

## Tests

### R-GEMS-028 · Test suites and their cost
Priority: **P2** · Covers: PKG-GEMS-001

Status: **Built** (GEMS-11): the set `rubygems` of [rubygems_test.go](../../../test/e2e/rubygems_test.go), the e2e test upstream
[test/rubygemsstub/e2e.go](../../../test/rubygemsstub/e2e.go) as its own process ([cmd/rubygemsstub](../../../test/rubygemsstub/cmd/rubygemsstub/main.go),
[rubygemsstub.yaml](../../../deploy/dev/rubygemsstub.yaml)), the leg `e2e (rubygems)` and the nightly's `format-rubygems`; go test 7.7 s,
the step 49 s on a running cluster [V-run]; [test-cost.md](../../developer/test-cost.md#60-what-the-rubygems-formats-e2e-leg-adds-gems-11-2026-12-19)
has the measurements. The leg's minutes in CI come with its first runs.

Each behaviour once, at the cheapest tier (Q-GEMS-33): the grammar, the `.gem` reader, the Marshal writer and the index lines in unit
tests of the leaves; the routes, classes, merges, refusals and bounds in the integration areas `rubygemslocal`, `rubygemsremote` and
`rubygemsvirtual` with the requests as `gem` and Bundler send them (logged on 2026-12-18 [V-run]); the e2e set `rubygems` only for what
the clients themselves show.

- **The set `rubygems`**, one leg `e2e (rubygems)`, started by the format's own files alone (`e2e-legs.sh`'s word rule: `rubygems` names
  only the format's own files below `internal/`, `cmd/`, `test/` and `deploy/` [V]); the client image `ruby:4.0.10-slim-trixie` by digest
  `sha256:3716e0bb1ca5aff605c7b018f0ecab7b7990fdce96d12f01fcd62968652692c3`, 80,919,864 bytes compressed for amd64 and 204,631,984
  unpacked on arm64 with the forwarder [V-live, V-run], nothing installed; the stub `test/rubygemsstub` with one gem of one file, its
  `.rz` written by the format's Marshal writer.
- **Case one**: every step runs a snippet of client-setup of the virtual, so the set fails when a snippet does. `gem build` of two gems of
  one line in the pod, a pure one that depends on the stub's gem and a native one of the pod's platform; `gem push` through the virtual to
  its deploy target with `GEM_HOST_API_KEY`; `gem sources` with the token in the source URL, `gem search -r` names the native gem's
  platform from the built `specs.4.8.gz`, `gem install` of the native gem loads its `.rz`; a `Gemfile` naming the virtual, the credential
  in `BUNDLE_<HOST>`, `bundle add` of the pure gem with the stub's through the remote; `Gemfile.lock` holds no token and its `CHECKSUMS`
  equal the SHA-256s of both `.gem`s; `bundle lock --update` revalidates `versions` with a `304`; the guide's `gem yank`, and
  `bundle install` with the lock and empty caches fails with Bundler's words for a removed version, exit 7.
- **Case two**: a revoked token: `bundle install` exits 17 with "Bad username or password", `gem push` prints Quader's sentence.
- **No size**: gems of one line, 4,096 bytes each, the floor of a gem's tar of three entries [V-run]; the bounds are unit cases of
  declared sizes.

Acceptance criteria:

- The leg passes in CI; [test-cost.md](../../developer/test-cost.md) gains the format's section with the measured seconds of each tier.

## Changes to other pages

Made in this change: the preset's row in R-REPO-062's table ([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row
([signatures.md](../signatures.md)); the page's rows in [spec/README.md](../README.md). Made by the packages that build the format (the
plan's checklist): R-AUTH-001's paragraph and client table, the method's name in R-OPS' metrics and log fields, the tokens page, R-BAS-019's
credential (GEMS-1, with its ADR); R-ARCH-008's remote adapter interfaces and R-REPO-027's refresh of an append-only document (GEMS-2, with
its ADR); R-ARCH-003's tree, R-ARCH-005's route row, R-API-079's row and R-REPO-016's formats (GEMS-4); R-MAL-016's row, R-SIG-005's
scheme `gem-x509`, R-SIG-044's and R-SIG-063's rows, R-STOR-071's row (GEMS-5); R-REPO-079's row (GEMS-6); R-REPO-065's probe row,
R-REPO-066's preset repository and R-OPS-049's row (GEMS-7); the ecosystems of R-VULN-003, the default of
`vulnerabilities.matching.public_upstreams` of R-VULN-010, R-EP-018's formats and the runtimes table of api-and-ui.md (GEMS-8); the job
kind `rubygems-index` in architecture.md's jobs (GEMS-9); `include=platforms` of R-API-029's version list in
[api-and-ui.md](../api-and-ui.md) (GEMS-10); `CommitEvent.Verified` in R-ARCH-008's contract block and Q-ARCH-1381 in
[architecture.md](../architecture.md) (GEMS-RACE).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-GEMS-009 | P2 | rubygems.org's gem document `api/v1/gems/<name>.json`: neither `gem` nor Bundler reads it [V-doc]; a version's facts are Quader's API and page (R-GEMS-024) (Q-GEMS-32). |
| PKG-GEMS-010 | P2 | rubygems.org's search API `api/v1/search.json`: `gem search -r` reads `latest_specs.4.8.gz`, which every class serves (R-GEMS-006) [V-run]; Quader's own search covers the rest (Q-GEMS-32); a remote's catalogue asks the upstream's (R-GEMS-018). |
| PKG-GEMS-011 | P2 | The dependency API: rubygems.org removed it in 2023 [V-live]; Bundler reads the compact index first (Q-GEMS-32). |
| PKG-GEMS-012 | P2 | A gem's version list in rubygems.org's JSON: the same list is Quader's version list of a package (R-API-030); no client reads `api/v1/versions/<name>.json` (Q-GEMS-32). |
| PKG-GEMS-018 | P2 | A companion client's wrapper for `gem` and `bundle`: the setup's snippets and the clients themselves (Q-GEMS-31). |

## Security notes

- **No Ruby object is ever made from a client's bytes.** `metadata.gz` is parsed as a YAML node tree whose tags are checked against a
  closed list (R-GEMS-004); Marshal is only written, from typed fields (R-GEMS-006). The deserialization attacks of Ruby's YAML and
  Marshal therefore have no reader in Quader.
- **Dependency confusion.** A virtual repository serves a gem name whole from one member; a claim of the local's name keeps every remote
  away from it (R-GEMS-019, R-REPO-023), and the first push of a name a remote serves is a `manage` holder's decision (R-REPO-048).
  `allowed_push_host` in the guide keeps an internal gem from being pushed to rubygems.org.
- **What a remote stores is what its line names.** Every `.gem` is held to the SHA-256 of the info line Bundler will read, whatever the
  policy (R-GEMS-017); a gem whose upstream has no info line is stored unchecked and marked so (H-4239). The mark is set from the check
  the fill passed, never from a document read again, so no unchecked gem is recorded as checked (Q-GEMS-55). A gem Quader could not
  read says so too, with `gem.unread`, and is the version its path names, so what blocks that version blocks the stored file (Q-GEMS-2010).
- **A rule on a gem holds for each of its files.** A file's path has one reading (Q-GEMS-60), so no platform's file of a gem is decided as
  another gem's.
- **A remote's file is held to its name.** An upstream cannot serve another gem, version or platform under a path, nor other bytes at a
  content address (R-GEMS-004), also where no line names a checksum.
- **A file never changes** once published (R-GEMS-010): every `Gemfile.lock` `CHECKSUMS` line stays true, and a deleted file cannot come
  back with other bytes for 90 days.
- **Credentials.** `Gemfile.lock` never holds a token [V-run]; Bundler keeps it in its configuration or the environment. RubyGems keeps a
  reader's token in its source URL in `~/.gemrc` (H-4230), which the guide says. The bare token is a credential only on the four routes
  that declare it (R-GEMS-008).
- **A version the upstream yanked** stays installable from a remote that stored it (H-4232): delivery rules and the malware gate decide
  what a remote serves, not the upstream's yank.

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-GEMS-1 · A format of its own at `/api/rubygems/`

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: files of shared packages named after a format start its e2e leg by the word rule of `e2e-legs.sh`
([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) [V]); the word `rubygems` matches no tracked file below `internal/`, `cmd/`, `test/`
and `deploy/` today [V].

| Option | For | Against |
|---|---|---|
| (a) ID `rubygems`, directories `internal/formats/rubygems` and `internal/formatdata/rubygems`; a shared package's file for the format carries the word `rubygems` (`wire_rubygems_remote.go`, `<n>_rubygems.sql`) (chosen) | The project's and the catalogue's name; the word rule works as it is | A longer word than `gems` |
| (b) ID `gems` | Short; the catalogue's URL example | `gems` is also the route segment of every file, and the word rule would match it |

**Choice:** (a). **Applied in the spec:** R-GEMS-001, R-GEMS-028.

### Q-GEMS-2 · The compact index for every class, format version 2, no switch

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: PKG-GEMS-015 leaves open whether the compact index is a system-wide switch. Both clients read it first [V-doc]; rubygems.org
serves it from `index.rubygems.org` [V-live]; format version 2 adds `created_at`, which Bundler's cooldown reads.

| Option | For | Against |
|---|---|---|
| (a) The compact index for every class, format version 2, always on (chosen) | What both clients read first; one request per gem; Bundler's checksums and lockfile `CHECKSUMS` | — |
| (b) The catalogue's switch | — | A setting whose off value only sends Bundler to a removed dependency API and the full index |

**Choice:** (a). **Applied in the spec:** R-GEMS-005, R-GEMS-016, R-GEMS-020.

### Q-GEMS-3 · The classic index too

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: `gem install` loads a version's `.rz` before its download and crashes without it; `gem sources -a` refuses a source without
`specs.4.8.gz`; `gem search -r`, `fetch`, `outdated` and `update` read the specs files [V-doc, V-run].

| Option | For | Against |
|---|---|---|
| (a) Every class serves the `.rz` of each file and the three specs files (chosen) | Every `gem` command works against every repository | A Marshal writer (Q-GEMS-4); the specs files of a virtual are built (R-GEMS-020) |
| (b) The `.rz` only | `gem install` works | `gem sources -a`, the setup's own command, refuses the repository |
| (c) Bundler only | No Marshal at all | `gem install` fails, the commonest command |

**Choice:** (a). **Applied in the spec:** R-GEMS-006.

### Q-GEMS-4 · Ruby Marshal is written by a leaf of the format and never read

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: the `.rz` and the specs files are Ruby Marshal 4.8; `Gem::SafeMarshal` loads a closed set of classes, symbols and ivars
[V-doc]; no Go library writes Ruby Marshal for these classes [I].

| Option | For | Against |
|---|---|---|
| (a) `internal/formats/rubygems/marshal`: a writer of the closed set in Go, tested byte for byte against Ruby's own `Marshal.dump` (chosen) | No Ruby in the image; output within what SafeMarshal loads; the remote passes upstream bytes and never parses them | About a day of a careful encoder (object links, symbol links, encodings) |
| (b) A Ruby process in the image | Ruby writes Ruby | A runtime of 200 MB in every replica and a process per publish |
| (c) Store the `.rz` the publisher sends | — | `gem push` sends none |

**Choice:** (a). **Applied in the spec:** R-GEMS-006.

### Q-GEMS-5 · `metadata.gz` is read as a YAML node tree with a closed list of tags

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: `go.mod` holds `go.yaml.in/yaml/v3 v3.0.6` directly and `gopkg.in/yaml.v3 v3.0.1` indirectly [V]; `untrusted` has no YAML
reader [V]; the specification is YAML with Ruby tags [V-run].

| Option | For | Against |
|---|---|---|
| (a) `go.yaml.in/yaml/v3`'s node API, every tag checked against R-GEMS-004's list, bounds on size, aliases, depth and scalars (chosen) | The library the repository already pins; nothing is decoded by tag; a foreign tag refuses the gem | A walk over nodes to write by hand |
| (b) Decode into a Go struct | Less code | Tags ignored silently; an alias bomb is the decoder's to bound |
| (c) A YAML reader of `untrusted` | One home for hostile input | Duplicates a parser |

**Choice:** (a), the walk living in `internal/formats/rubygems/gemfile`. **Applied in the spec:** R-GEMS-004.

### Q-GEMS-6 · RubyGems' name rules; one spelling per name ignoring case in a local

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `Gem::SpecificationPolicy`'s rules; the name as written is the identity; a local refuses a second spelling that differs only in case (chosen) | Clients ask the exact name; no two gems a person cannot tell apart in one repository | A virtual may still serve `Rack` from one member and `rack` from another (claims decide) |
| (b) Case-folded identity | One gem per folded name everywhere | `gems/Rack-1.0.gem` and `info/Rack` are other paths to clients |
| (c) No check | Simplest | Look-alike names in one repository |

**Choice:** (a). In a remote the name as written is the key of a gem's rows (Q-GEMS-38910). **Applied in the spec:** R-GEMS-003, R-GEMS-009.

### Q-GEMS-7 · Versions, platforms and requirements in a leaf of the format

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `internal/formats/rubygems/gemver`, tested against RubyGems' own test tables (chosen) | `Gem::Version`'s ordering (letters, trailing zeros, `-` as `.pre.`) and `~>` exactly | A leaf to keep |
| (b) A SemVer library | Shared | RubyGems versions are not SemVer: `1.0.a`, `2.0.0.rc1` order differently |

**Choice:** (a). **Applied in the spec:** R-GEMS-003, R-GEMS-025, R-GEMS-026.

### Q-GEMS-8 · A file once; the same bytes again `200`; a tombstone keeps the checksum

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The same file again `200`, other bytes `409`; `1.0` beside `1.0.0` `409`; a tombstone of 90 days after a delete (chosen) | A retried CI job passes; no lockfile's checksum turns false | — |
| (b) Every repeat `409`, rubygems.org's | Strict | A retry after a lost answer fails |
| (c) Overwrite for managers | — | Every `CHECKSUMS` line of the version turns false |

**Choice:** (a). **Applied in the spec:** R-GEMS-010.

### Q-GEMS-9 · The raw push and the push with attestations

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: `gem push --attestation` sends `multipart/form-data` with `gem` and `attestations` [V-doc]; Quader reads Sigstore bundles
(`sigstore-bundle`, R-SIG-005 [V]).

| Option | For | Against |
|---|---|---|
| (a) Both forms; the attestations kept as `provenance` signatures of the `.gem` (chosen) | A trusted-publishing workflow that pushes to rubygems.org pushes to Quader unchanged; the provenance is shown and judged | A multipart reader and bounds |
| (b) Both forms, attestations dropped | Less work | Evidence received and thrown away |
| (c) The raw form only, multipart `415` | Least | A workflow with `--attestation` fails |

**Choice:** (a). **Applied in the spec:** R-GEMS-009, R-GEMS-027.

### Q-GEMS-10 · The bare token's method is `bare_token` for every format that declares it

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.
Built: GEMS-1, [ADR-740](../../decisions.md#adr-740--the-bare-tokens-method-is-bare_token-and-the-bastion-reads-it-on-the-paths-of-every-format-that-declares-it).

Context: `gem push` and `gem yank` send `Authorization: <key>` verbatim [V-run]. ADR-693 made the route name its scheme; a value without a
scheme on a route that declares `AuthSchemeBare` is read with the method `cargo_token`, and the Bastion reads it on `/api/cargo/…` alone
([decisions.md](../../decisions.md) ADR-693 [V]; [auth.go](../../../internal/auth/auth.go),
[credential.go](../../../internal/bastion/engine/credential.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) The method becomes `bare_token`; the Bastion reads a bare token on the paths of every format whose routes declare it, `/api/cargo/…` and `/api/rubygems/…` (chosen) | One name for one fact; the request log, metrics and audit do not call a gem push Cargo's; pre-alpha allows the rename | A rename across the stage, the Bastion, the grants, metrics and four pages; about a builder-day |
| (b) Keep `cargo_token` for both | No change | The audit names Cargo for a gem push |
| (c) A method per format (`rubygems_key`) | Precise | The stage would need the route's format; one more method per format to come |

**Choice:** (a). **Applied in the spec:** R-GEMS-008; Changes to other pages.

### Q-GEMS-11 · Reads take `Basic`; `gem`'s token sits in its source URL

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: `gem` sends credentials only from the source URL [V-doc]; Bundler from its configuration or the URL [V-doc, V-run].

| Option | For | Against |
|---|---|---|
| (a) `Basic` with a token as the password; the guide shows Bundler's configuration first and the URL form for `gem` with its plain-text warning (chosen) | Works for both clients as they are; the lockfile stays clean | `~/.gemrc` holds the token (H-4230) |
| (b) Anonymous reads only for public repositories, nothing else | No token on disk | A private repository unusable with `gem` |

**Choice:** (a). **Applied in the spec:** R-GEMS-008, R-GEMS-023.

### Q-GEMS-12 · Errors are one plain line

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) One sentence `text/plain`, the code in `X-Quader-Error`; the Bastion's shape `text` (chosen) | `gem` prints the body as it came; a sentence reads in a terminal | — |
| (b) Problem details JSON | The platform's default | `gem` prints raw JSON to the person |

**Choice:** (a). **Applied in the spec:** R-GEMS-007. Its header is revised by Q-GEMS-38: the code begins the line.

### Q-GEMS-13 · `gem signin` and `gem owner` answer `403` with the page to go to

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: `gem signin` exchanges a password for a key by `Basic` [V-doc]; Quader signs in by its identity providers and has no password
for a client. The catalogue's PKG-GEMS-004 names a `GET api/v1/api_key.yaml`, which rubygems.org retired.

| Option | For | Against |
|---|---|---|
| (a) `403` with the token page's URL and the two ways to set the token; owners: the members page (chosen) | The person learns where the token comes from; no credential exchange | `gem signin` does not sign in |
| (b) Issue a token for a token given by `Basic` | `gem signin` "works" | A token minted from a token, a second issuing path |
| (c) `404` | — | The person learns nothing |

**Choice:** (a). **Applied in the spec:** R-GEMS-014.

### Q-GEMS-14 · Yank through the platform's `Yanker`; the version leaves the index

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.
**Amended on 2026-12-27** by [Q-GEMS-12791](#q-gems-12791--gem-yank---platform-yanks-that-platforms-file-alone): `--platform` yanks that
platform's file alone.

Context: the platform's yank keeps a version found and installable for an exact pin ([yank.go](../../../internal/formats/yank.go) [V]);
RubyGems' index has no flag, and rubygems.org removes a yanked version from `info` and its file [V-live]. `YankChange` names a package and
a version, no file [V].

| Option | For | Against |
|---|---|---|
| (a) The `Yanker`; the version leaves the five documents, its file stays for unyank; `--platform` only for a one-platform version (chosen) | The client's meaning; one operation for the screen, the API and `gem yank`; unyank in Quader | A pinned lockfile fails, as against rubygems.org; a platform's single yank is refused |
| (b) Yank as delete | Simple | No unyank; the tombstone's 90 days block a fix |
| (c) A per-file yank of the format's own | `--platform` honoured | A second yank model beside the platform's |

**Choice:** (a). **Applied in the spec:** R-GEMS-012.

### Q-GEMS-15 · Deploy by path and the screen's upload run the push's checks

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `RawDeployer` and `ScreenPublisher` with R-GEMS-009's checks; the path must be `gems/<full>.gem` (chosen) | A `.gem` describes itself; the plain user's upload works | — |
| (b) Push only | One road | The screen has no upload where every other format has one |

**Choice:** (a). **Applied in the spec:** R-GEMS-011.

### Q-GEMS-16 · A local's compact index is rendered per request

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Q-ARCH-12 (d): per-request rendering by default, jobs by justified exception ([architecture.md](../architecture.md) [V]).

| Option | For | Against |
|---|---|---|
| (a) Rendered per request from rows; the info MD5 kept with the gem's revision; `Range` ignored (chosen) | Always current; `versions` costs a row scan, no info render | A large local repository's `versions` is fetched whole by each client that changed (a 200 instead of a tail) |
| (b) An append-only stored file, as rubygems.org's | Tails for clients | A job and a store for what a few thousand rows render in milliseconds [I] |

**Choice:** (a). **Applied in the spec:** R-GEMS-005.

### Q-GEMS-17 · A remote of rubygems.org reads the compact index from `index.rubygems.org`

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The host `rubygems.org` maps to `index.rubygems.org` for `versions`, `info` and `names`; files from the upstream URL (chosen) | What both clients do [V-doc]; the person types `rubygems.org` | A host rule in the format |
| (b) The person types `https://index.rubygems.org/` | No rule | A URL no one knows; the preset would differ from the known name |

**Choice:** (a). **Applied in the spec:** R-GEMS-015.

### Q-GEMS-18 · The remote's `versions` grows by its tail

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: rubygems.org's `versions` is 25,000,282 bytes, served without compression, `max-age=60`, with `Repr-Digest` and `Range`; it
grew 625 bytes in hours [V-live]. The engine refreshes a document by a conditional `GET` or a format's `Revalidator`, which can only renew
or refetch ([remote.go](../../../internal/formats/remote.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) A platform change: a remote adapter names documents its upstream only appends to; the engine refreshes them by `Range` from the last byte, checks `Repr-Digest`, falls back to a whole `GET` (chosen) | A refresh costs the new lines, as Bundler's own does; the period can be the upstream's 60 s | A change of the engine and the format contract (GEMS-2, an ADR) |
| (b) The engine's whole `GET` with a long period | No platform change | 25 MB per refresh: 3.6 GB a day per remote at 600 s; new gems an hour late at 3600 s |
| (c) The remote builds `versions` from what it stored | No large file | A gem the remote never stored is invisible to Bundler [V-doc] |

**Choice:** (a). **Applied in the spec:** R-GEMS-016, R-REPO-027;
[ADR-741](../../decisions.md#adr-741--the-remote-engine-refreshes-a-document-its-upstream-only-appends-to-by-its-tail).

### Q-GEMS-19 · Documents fresh for 60 s, absences for 600 s

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) 60 and 600 (chosen) | The upstream's `max-age`; with the tail refresh a renewal is a few hundred bytes or a `304` | One conditional request a minute per busy document |
| (b) 600 and 600, as Cargo | Fewer requests | A gem just published upstream is ten minutes late |

**Choice:** (a). **Applied in the spec:** R-GEMS-001, R-GEMS-016.

### Q-GEMS-20 · Every `.gem` is checked against its info line, whatever the policy

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The line's `checksum` announced in `BeforeArtifact`; `ChecksumAlwaysVerified`, as npm and Cargo (chosen) | `gem install` checks nothing itself [V-doc]; Bundler would refuse the file anyway | — |
| (b) The policy decides | Uniform | `ignore` would let a `gem` client install bytes the index does not name |

**Choice:** (a). **Applied in the spec:** R-GEMS-017.

### Q-GEMS-21 · A remote serves its upstream's `info` and holds the lines of versions it stored

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `info` as stored, held lines appended; `versions` and the specs files as stored (chosen) | The owner's Q-REPO-494; the upstream's bytes otherwise, so its MD5s and digests hold | A held version is resolvable for a new resolution (H-4232) |
| (b) Rewrite `versions` to list held versions | Consistent MD5s | A 25 MB file rewritten per remote |

**Choice:** (a). **Applied in the spec:** R-GEMS-016.

### Q-GEMS-22 · One preset, rubygems.org; no terms

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: rubygems.org's Terms of Service (last updated 25 June 2025) license public mirrors (§3(e)) and restrict no proxy or
organizational use; its Acceptable Use Policy (25 June 2025) forbids "activity that places undue burden on our servers through automated
means"; its rate limits page (undated) names 10 requests per second for the API and website, 400 pushes an hour, and nothing for the
compact index or gem downloads (read 2026-12-18 [V-live]). gem.coop mirrors rubygems.org's gems and adds namespaces, is still being built,
and serves no `specs.4.8.gz` [V-live].

| Option | For | Against |
|---|---|---|
| (a) `rubygems`, "rubygems.org", `https://rubygems.org/`, `extraHosts: index.rubygems.org`, no terms (chosen) | The registry every Gemfile names; the terms impose nothing a remote must show | — |
| (b) gem.coop as a second preset | An alternative host | A mirror of the same gems, still being built; `gem sources -a` refuses it without `specs.4.8.gz`; its URL can be typed |

**Choice:** (a). A remote stays well inside the rate limits: one tail request a minute for `versions`, conditional requests for `info`,
immutable files once. **Applied in the spec:** R-GEMS-018; R-REPO-062's row.

### Q-GEMS-23 · A virtual takes each gem name whole from its first member

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.
Built: GEMS-9.

Context: the catalogue's PKG-GEMS-016 leaves the merge open. A name's `info` carries one MD5 in `versions`, and its `.rz` and `.gem`
must agree with its lines; Conda's virtual takes each name from its first member (R-CONDA-015).

| Option | For | Against |
|---|---|---|
| (a) Each name whole from the first member that holds it, after claims and pins (chosen) | The lines, the `.rz`, the `.gem` and the MD5 come from one place; a local name shadows a public one entirely | A version only a later member holds is not offered |
| (b) A union of the members' lines per name | More versions | A merged info's MD5 belongs to no member; two members' bytes for one version |

**Choice:** (a). **Applied in the spec:** R-GEMS-019.

### Q-GEMS-24 · The index of a virtual and of a filtered remote is built by an appending job

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.
Built: GEMS-9.

Context: the files are 25 MB and 6.5 MB for rubygems.org [V-live]; Q-ARCH-12 (d) allows a job when rendering misses the latency target at
the reference size; Conda's virtual index is built by a job of the queue `index` (R-CONDA-018). Bundler fetches only a tail when the file
grew by appending, and the whole file twice when it changed in the middle [V-run].

| Option | For | Against |
|---|---|---|
| (a) A job builds the files; each run appends changed names' lines and the month's first run writes anew (chosen) | Clients read tails; the job reads only what members appended; the precedent's queue and wait | The first request of a new virtual waits for the build its creation started |
| (b) A job that writes the whole file each run | Simpler | Every push anywhere makes every client fetch 25 MB twice |
| (c) Per request | No job | 25 MB rendered per request |

**Choice:** (a). **Applied in the spec:** R-GEMS-020. *Changed on 2026-12-29: the run after a member left the repository or was switched off
writes `versions` anew too; each client fetches it whole once.*

### Q-GEMS-25 · A served `info` that differs from its member's announces an MD5 no file has

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.
Built: GEMS-9.

| Option | For | Against |
|---|---|---|
| (a) 32 zeros for a name whose served `info` has held or filtered lines (chosen) | Bundler revalidates that `info` on every run and gets `304`; never a stale file kept as current | One request per such gem per run |
| (b) The MD5 of the info as served at build time | Exact | The build would render every such `info`, which changes again with the next upstream refresh |

**Choice:** (a). **Applied in the spec:** R-GEMS-016, R-GEMS-020.

### Q-GEMS-26 · The setup: Bundler first, the source or the mirror; the token in Bundler's configuration

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The `Gemfile`'s `source` or Bundler's mirror of rubygems.org, the credential by `bundle config` or `BUNDLE_<HOST>`; `gem` with the URL form and its warning; push by `GEM_HOST_API_KEY` or the credentials file (chosen) | Bundler is how Ruby projects install; nothing secret in a repository's files [V-run] | Two clients to explain |
| (b) The token in the `Gemfile`'s URL | One line | The token in a committed file |

**Choice:** (a). **Applied in the spec:** R-GEMS-023.

### Q-GEMS-27 · A gem's X.509 signatures are read and judged by key; push attestations are provenance

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: `gem cert` signs each entry with RSA 3072 or P-384 over its SHA-256; its certificates have `CA:FALSE`, a key usage and no
extended key use [V-doc]; a CA anchor's leaf must carry `codeSigning` (Q-SIG-117 [V]); a public-key anchor verifies a signature against
the stored digest (R-SIG-015 [V]).

| Option | For | Against |
|---|---|---|
| (a) The scheme `gem-x509`, trust by a public-key anchor of the signer's key; the chain shown (chosen) | Signed gems verified with no change of the anchors; what `gem cert --add` trusts is a key in a certificate | An administrator pastes a public key, not the certificate (H-4233) |
| (b) A CA anchor that accepts a leaf without extended key use for this scheme | The certificate as anchor | A trust rule widened for one scheme |
| (c) Detected, **Scheme not supported** | Least | Signed gems exist and RubyGems can check them |

**Choice:** (a). **Applied in the spec:** R-GEMS-027; R-SIG-002's row.

### Q-GEMS-28 · A gem version declares the Ruby of its `required_ruby_version`

Status: **Decided by the development agent** on 2026-12-18, revised on 2026-12-19 building GEMS-8, whose package asks for Ruby's end of
life as `php` and `node` are read — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) None: `required_ruby_version` is a requirement on Ruby, not a runtime the gem ships | As Cargo's `rust_version` | A gem built only for an ended Ruby (`~> 2.7`, `< 3.0`) is not marked |
| (b) Ruby's end of life from `required_ruby_version`, read as a range against the release lines (chosen) | Marks a gem that runs on no supported Ruby, as npm's `engines.node` and Composer's `php` (Q-COMPOSER-28) are read; a lower bound alone always holds a supported line, so it marks nothing | — |

**Choice:** (b). **Applied in the spec:** R-GEMS-025.

### Q-GEMS-29 · Advisories from OSV's `RubyGems`

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) OSV's `RubyGems`, matched by name and `ECOSYSTEM` ranges in RubyGems' order (chosen) | The source the platform already reads; GitHub's records carry ruby-advisory-db's [V-live] | — |
| (b) ruby-advisory-db directly | The community's source | A second reader for records OSV already has |

**Choice:** (a). **Applied in the spec:** R-GEMS-025.

### Q-GEMS-30 · Exposure by name, version and RubyGems' requirement

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `ExposureAdapter` with gems, versions and a range in `Gem::Requirement`'s grammar (chosen) | The words a Ruby developer writes | — |
| (b) Gems by name only | Simplest | An endpoint cannot expose `rack` without its versions an advisory names |

**Choice:** (a). **Applied in the spec:** R-GEMS-026.

### Q-GEMS-31 · No wrapper and no seeded gem

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) No wrapper: the setup's snippets and the clients; a new local repository starts empty (chosen) | `gem` and Bundler need nothing beyond their configuration; the catalogue itself says the seed has no client impact | — |
| (b) The catalogue's companion client and the seeded `rubygems-update` | — | A client outside the clients people use; a system-wide switch without effect |

**Choice:** (a). **Applied in the spec:** R-GEMS-001; the Deferred table.

### Q-GEMS-32 · rubygems.org's JSON API and dependency API are not served

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Push, yank, signin and owners only; the JSON documents and the dependency API `404` (chosen) | No client of the supported ones reads them [V-doc, V-run]; Quader's own API and pages carry the same facts | A script written against rubygems.org's JSON does not run against Quader |
| (b) The catalogue's JSON documents | Scripts | A second API of the same facts to keep in step |

**Choice:** (a). **Applied in the spec:** R-GEMS-002; the Deferred table.

### Q-GEMS-33 · One e2e set of two cases in the official Ruby image

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The set `rubygems`: one case of push, Bundler through the virtual, `gem install`, yank and a locked install; one of a revoked token; `ruby:4.0.10-slim-trixie` by digest, nothing installed (chosen) | 81 MB compressed, the smallest client image of a format with a leg; both clients in one pod | — |
| (b) A case per command | Finer failures | Each a cluster round for what integration shows |
| (c) The alpine image (50 MB) | Smaller | musl's platform `x86_64-linux-musl` differs from most CI machines' |

**Choice:** (a). **Applied in the spec:** R-GEMS-028.

### Q-GEMS-34 · The specification's YAML tree is bounded before it is built

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: `go.yaml.in/yaml/v3` builds a node of about 205 bytes for each node of the document and stops only at a nesting of 10,000
[measured 2026-12-18: a list of 1,048,576 entries]; the worst input costs about 100 bytes of tree per byte of YAML, so the 4 MiB a
`metadata.gz` may unpack to could hold about 500 MB [measured: 214 MB for 2 MiB of `-` lines]. Its tree keeps an alias as one node
pointing at its anchor; expanding it is the reader's walk [V]. The specifications of the `testdata` gems hold 94 to 165 nodes and
are charged 51 to 90 KB [V-run]; a specification grows by about one node per file it lists.

| Option | For | Against |
|---|---|---|
| (a) A linear scan counts the bytes that may begin a node (`-`, `?` and `:` before white space or a line break of YAML, `,`, `[`, `{`; every byte of a text in UTF-16, which the module reads too); more than 100,000 refuses the gem; the tree's cost at three nodes of 256 bytes per such byte is charged to the request's memory guard before the parse; the walk then counts nodes through aliases, the nesting, each anchor's uses and each scalar (chosen) | The memory is bounded and charged before a node is built: at most about 85 MB, for the `testdata` gems under 100 KB; an alias bomb ends in the walk | The scan counts inside strings and comments too, so a description of 100,000 commas is refused |
| (b) The 4 MiB bound on the document only | Nothing to write | About 500 MB per request in the worst case, uncharged |
| (c) A streaming YAML reader of Quader's own | Exact bounds | A parser to write and keep for one format |

**Choice:** (a), in `internal/formats/yamlscan` (`Indicators`, `TreeCost`), which pub's pubspec shares; an Ansible collection's
documentation uses the scan (Q-ANS-174). **Applied in the spec:** R-GEMS-004,
[formats/pub.md](pub.md) R-PUB-004.

### Q-GEMS-35 · RubyGems' grammar with Quader's bounds; what `gem build` never writes is refused

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: `Gem::Version` reads a blank version as `0`, strips white space and reads each `-` as `.pre.` without checking the result;
`Gem::Specification#platform=` maps `current` to the platform of the machine that runs it; `#date=` reads any day `Time.utc` rolls over;
`Gem::Package#verify_checksums` takes any algorithm OpenSSL knows; a version, a platform and a requirement have no length bound
[V-doc, V-run]. `gem build` 4.0.20 writes none of these [V-run].

| Option | For | Against |
|---|---|---|
| (a) RubyGems' grammar and matching; a version of at most 128 characters, a platform of 64, a requirement of 32 constraints; a blank version, white space around one, one that is invalid once `-` is `.pre.`, the platform `current`, a day before 1900 or off the calendar, and a checksum algorithm other than SHA1, SHA256 and SHA512 refused (chosen) | One spelling per version; no field whose meaning depends on the machine that reads it; bounded work; every gem `gem build` writes reads | A hand-made specification RubyGems would read is refused, with the reason |
| (b) RubyGems' acceptance exactly | Every gem RubyGems reads, reads | ` 1.0` and `1.0` two strings of one version; `current` a different platform per reader; no bound |

**Choice:** (a). **Applied in the spec:** R-GEMS-003, R-GEMS-004.

### Q-GEMS-36 · The `.rz` of an older specification is written in RubyGems 4's shape

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.

Context: Ruby's Marshal bytes of a specification follow how RubyGems loaded it: the YAML of older RubyGems shares one requirement through
an alias, gives a dependency only `version_requirements`, holds a `Gem::Platform` as its platform, or lacks `required_ruby_version`, whose
default RubyGems shares between objects; Psych's `!binary` text is ASCII-8BIT [V-doc]. Of 300 random specifications RubyGems 4 wrote,
Ruby's and the writer's bytes are equal [measured 2026-12-18, one run]. A remote passes its upstream's `.rz` through unread (R-GEMS-015).

| Option | For | Against |
|---|---|---|
| (a) The writer writes from the kept fields, in the shape RubyGems 4 gives a specification it wrote (chosen) | One closed writer over typed fields; Ruby's bytes for every gem built with RubyGems 3 or 4 | The `.rz` of an old gem pushed to a local differs in its bytes from rubygems.org's, with the same fields |
| (b) Keep the YAML's object identities and encodings with the specification and replay them | rubygems.org's bytes for old gems too | A model of Ruby's object graph stored per version, for gems nobody builds today |

**Choice:** (a). **Applied in the spec:** R-GEMS-006.

### Q-GEMS-37 · A version is fetched by the download of any of its platforms' `.gem`

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.
Built: GEMS-4.

Context: a version holds one `.gem` per platform, or more where it was built per Ruby (R-GEMS-003); the first one pushed becomes the
version's lead file and each later one is linked beside it (`joinVersion` of [hooks.go](../../../internal/formats/rubygems/hooks.go) [V]).
`FetchLeadFile` counts the lead's download alone, `FetchAnyFile` the download of any file linked to the version
([view.go](../../../internal/formats/view.go) [V]). The attestations a push keeps beside a `.gem` are linked to no version [V].

| Option | For | Against |
|---|---|---|
| (a) `FetchAnyFile` (chosen) | The `.gem` of `x86_64-linux` is the version for its platform as much as the pure gem; the index documents, the `.rz` and the attestations stay no fetch | — |
| (b) `FetchLeadFile`, as first specified | — | Only the platform pushed first counts: a native gem whose users install its platform builds shows no `downloadCount` (R-API-079), and a cleanup rule by the last download takes a version in use for unused |

**Choice:** (a). **Applied in the spec:** R-GEMS-001.

### Q-GEMS-38 · An error line begins with its code

Status: **Decided by the development agent** on 2026-12-18 — selected from the options below; it stands until the owner objects.
Built: GEMS-4.

Context: Q-GEMS-12 put the code of a refusal in an `X-Quader-Error` header. `gem` prints the body of an answer and no header [V-doc]; the
Bastion's shape `text`, which answers the same clients, writes one line `<code>: <detail>`
([wire.go](../../../internal/bastion/iface/wire.go) `ErrorShapeText` [V]), and so does Maven's deploy (Q-MVN-22 [V]).

| Option | For | Against |
|---|---|---|
| (a) One line `<code>: <sentence>`, no header of the format's own (chosen) | The code reaches the person and the CI log `gem` prints; the installation and a Bastion answer a client alike; one renderer for the platform's text shape | The line starts with a word a person may skip |
| (b) The sentence alone, the code in `X-Quader-Error` (Q-GEMS-12) | A cleaner sentence | The code is in no client's output; a Bastion's refusal and the installation's differ; a header only this format sets |

**Choice:** (a). **Applied in the spec:** R-GEMS-007.

### Q-GEMS-39 · A copy carries the source's rows; a held version keeps its yank

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-5. **Amended on 2026-12-27** by [Q-GEMS-12791](#q-gems-12791--gem-yank---platform-yanks-that-platforms-file-alone): a file
copied into a version the target holds yanked is yanked with it; any other keeps the yank it has in the source, so no copy lists a yanked
file again.

Context: a `.gem`'s rows (the specification's facts, the info line, the publish time) are read from the bytes at the push. A copy moves
bytes already read; the target may hold the version already, with another platform, and may have yanked it.

| Option | For | Against |
|---|---|---|
| (a) The target's row is the source's; a version new in the target takes the source's yank, a held one keeps the target's (chosen) | No `.gem` read twice; the info line and the MD5 equal the source's; a yank in the target stays the target's decision | A copy of a yanked version arrives yanked |
| (b) Read every copied `.gem` again in the target | The same path as a push | Bytes read again that were read at the push; a copy costs as much as the push |
| (c) A copy always arrives unyanked | A copy is visible at once | A yanked version becomes installable again by a copy, unseen by whoever yanked it |

**Choice:** (a). **Applied in the spec:** R-GEMS-013.

### Q-GEMS-40 · The `.gem` is served through Quader, not by a signed link

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-5.

Context: R-GEMS-002 said `rubygems.gem.get` declares that its clients check the digest. R-STOR-071 lets a route declare it only when
every client family that reads it checks: Bundler compares the `.gem` with the info line's SHA-256 [V-doc], `gem install` compares nothing
(Q-GEMS-20 [V-doc]).

| Option | For | Against |
|---|---|---|
| (a) The route declares nothing; the `.gem` streams through Quader (chosen) | R-STOR-071's rule of evidence holds; Quader's own check of what it serves covers `gem install` | The download costs the installation's bandwidth |
| (b) Declare the check for Bundler's sake | The object store serves the bytes | A `gem install` through a signed link takes whatever the store holds unchecked |

**Choice:** (a). **Applied in the spec:** R-GEMS-002; R-STOR-071's row.

### Q-GEMS-41 · The store's `403` of a `.gem` or a `.rz` is the file's absence

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-6.

Context: R-GEMS-015 named the `403 application/xml` of a `.gem` rubygems.org does not hold. Read once each on 2026-12-19: an absent `.gem`
and an absent `.rz` answer the same `403` with an XML `AccessDenied` body [V-live]; a `.rz` is what `gem install` reads of every
candidate version before the `.gem`.

| Option | For | Against |
|---|---|---|
| (a) A `403` with an XML body of a `.gem` or a `.rz` is `Missing` (chosen) | Both files come from the same store; an absent `.rz` is a `404` remembered for the negative period instead of an upstream refusal asked again on each resolution | A real refusal of the store with an XML body reads as an absence for the negative period |
| (b) The `.gem` only, as first specified | Narrower | Every `gem install` of a version without a `.rz` asks the upstream again and answers a refusal |
| (c) Every `403` of a file | Simplest | A gem server that refuses a credential with `403` would look empty |

**Choice:** (a). **Applied in the spec:** R-GEMS-015.

### Q-GEMS-42 · A `.gem` without its line is filled unchecked and marked; one Quader does not read is stored without a row

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-6; the property `gem.unread`: SRL-GEMNAMES-1, 2026-12-24. Narrowed on 2026-12-26 by
[Q-GEMS-2010](#q-gems-2010--a-gem-a-remote-does-not-read-is-the-version-its-path-names):
such a `.gem` has a version and a row since then; that it is stored, and marked, stands.

Context: `BeforeArtifact` announces the checksum of the `.gem`'s info line. A gem server without a compact index has no info file, and an
info line may name no checksum; a `.gem` the checksum held may lie outside the bounds or the grammar of the format's reader (R-GEMS-004).

| Option | For | Against |
|---|---|---|
| (a) Without a line the `.gem` is filled unchecked with `gem.unchecked`; a `.gem` the reader refuses is stored without a row, with the reader's code as `gem.unread` and with `gem.unchecked` where nothing held it (chosen) | A server with only the classic index stays usable; the property says what was not checked; such a gem installs as rubygems.org serves it | Its bytes are held to nothing but the TLS of the upstream (H-4239); a gem without a row lists no version of its own (until Q-GEMS-2010) |
| (b) Refuse a `.gem` without a line | Every stored `.gem` checked | A remote of a static gem server serves nothing |
| (c) Refuse a `.gem` the reader refuses | Every stored `.gem` has a row | A public gem, checked by its line, cannot be installed |

**Choice:** (a). **Applied in the spec:** R-GEMS-017. Until 2026-12-24 an unread `.gem` carried no property, so nothing told it from a
checked one.

### Q-GEMS-43 · A caller who reads some names gets `versions` and `names` filtered while sent, and no specs file

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-6; since GEMS-9 a remote with rules serves its build, filtered the same way (Q-GEMS-52).

Context: a remote's delivery rules and a policy's name patterns hide gems from a caller. `versions` and `names` are one line per name; the
specs files are Ruby Marshal, which the format writes but never reads (Q-GEMS-4). The built index of R-GEMS-020, which a remote with rules
serves, is package GEMS-9's.

| Option | For | Against |
|---|---|---|
| (a) `versions` and `names` without the hidden names' lines, filtered while sent without `ETag` or `Range`; the specs files `404` to that caller (chosen) | No name the caller may not read; no Marshal read; replaced by GEMS-9's built index | A filtered caller fetches `versions` whole on every run (H-4238); `gem search` and `gem sources -a` fail for that caller |
| (b) Serve the stored files to every caller | Cheap | The hidden names are listed |
| (c) Wait for GEMS-9 and refuse the class `remote` with rules | No interim | A remote with rules unusable until then |

**Choice:** (a). **Applied in the spec:** R-GEMS-015. *Changed on 2026-12-29 by package GAP-54: the filtered file is kept for the callers of
one read set, with an `ETag` and a range (Q-GEMS-28260); (a) holds as written for a caller without one.*

### Q-GEMS-44 · The stored `versions` is served by a ranged read of the stored object

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-6.

Context: Bundler asks `versions` with `Range: bytes=<size-1>-` on every run [V-doc]; rubygems.org's file is 25 MB [V-live]. The engine
served a stored document by `Open`, from its first byte ([types.go](../../../internal/proxy/types.go) [V]).

| Option | For | Against |
|---|---|---|
| (a) The engine's stored document gains `OpenRange`, a ranged read of the object store or the replica's cache; the format serves the asked range from it (chosen) | A client's tail costs its bytes, not 25 MB read and thrown away | A change of the format contract ([ADR-763](../../decisions.md#adr-763--a-stored-remote-document-is-read-by-a-range)) |
| (b) `Open` and skip to the range | No contract change | Every Bundler run reads 25 MB from the object store per remote |
| (c) Ignore `Range` and send the whole file | Simplest | Every Bundler run downloads 25 MB |

**Choice:** (a). **Applied in the spec:** R-GEMS-016;
[ADR-763](../../decisions.md#adr-763--a-stored-remote-document-is-read-by-a-range).

### Q-GEMS-49 · The connection test reads `versions` on the source once

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-7. **Amended on 2026-12-27** by
[Q-GEMS-12790](#q-gems-12790--the-connection-test-asks-the-index-host-in-a-stage-of-its-own): a stage `index` asks the index host, and the
facts `indexUrl` and `created` are that stage's.

Context: the test's stage Format asks `<url><probePath>` on the upstream's host and hands the format the first 64 KiB of the one answer
(`ProbeHinter`, `ProbeNamer`, [probe.go](../../../internal/proxy/upstream/probe.go) [V]); a fact reads the answer alone
([ADR-761](../../decisions.md#adr-761--the-format-contract-gains-the-facts-of-a-probes-answer-and-composers-search-hint)).
rubygems.org serves `versions` on its own host too, `200 text/plain`, the line `created_at` before `---` [V-live 2026-12-19].

| Option | For | Against |
|---|---|---|
| (a) One `GET <url>versions`: the hint reads the answer; the facts name the compact index's address, the file's `created_at` and the search (chosen) | The contract as it stands; one request; the person sees where the remote reads | The test does not reach `index.rubygems.org` itself |
| (b) The three requests the spec planned: `HEAD` and a ranged `GET` of `versions` on the index host, then the `info` of the first gem with its MD5 | Proves the index host and one info file | A format's stage of several requests and another host is a change of the contract and of the test's engine for one format |

**Choice:** (a). **Applied in the spec:** R-GEMS-018.

### Q-GEMS-50 · The search is the source's search API, a gem's name first

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-7.

Context: rubygems.org's `api/v1/search.json?query=<q>&page=<n>` answers a JSON array of 30 gems a page, each with `name`, `info`,
`version` and `downloads` (about 27 KB for `nokogiri` [V-live 2026-12-19]); its rate limit is 10 requests a second (Q-GEMS-22). `names`
lists some 190,000 gems [V-live].

| Option | For | Against |
|---|---|---|
| (a) The first page of the search API; a text that is a gem's name pins that gem first, from the page or from its `info`; the mirror reads no `names`, only the names its include patterns name (chosen) | One request a search, as `gem search` asks; the hits carry a summary and downloads; Composer's shape (Q-COMPOSER-40) | 30 hits at most; a pattern with a wildcard mirrors only the gems the repository already holds |
| (b) A search over `names`, stored | Every gem, offline | 190,000 names held per remote, no summary; a mirror of `*` would plan the whole registry |
| (c) No search, the site's link | Nothing to build | The person leaves Quader to find a name |

**Choice:** (a). **Applied in the spec:** R-GEMS-018; remote-curation.md's hint `rubygemsSearch`.

### Q-GEMS-51 · A probe downloads the `.gem`, not its `.rz`

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-7.

Context: R-GEMS-018 asked the probe to fetch a version's `.rz` with its `.gem`. A version plan names only files the format's one
classification of a path calls content (the kit's check of the plan), and that classification is the same for every class: a `.rz` is
`computed`, the document a local repository renders from its rows (R-GEMS-006) [V]. `gem install` fetches the `.rz` of the version it
resolves; Bundler reads `info` and never a `.rz` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The `.gem` alone; the `.rz` is fetched at its first read (chosen) | No change of the classification; the client most remotes serve never asks a `.rz` | A `gem install` of a probed version after the upstream is gone misses the `.rz` |
| (b) Classify a `.rz` as content for a remote | The probe holds both | A path classified by class, against the contract's one classification and its kit check |

**Choice:** (a). **Applied in the spec:** R-GEMS-018; R-REPO-065's row.

### Q-GEMS-52 · An endpoint's exposure and a caller's hidden names filter the one build while it is sent

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-9.

Context: R-GEMS-026 asked for the built index "for that part" an endpoint exposes. A repository has one build; the endpoints that expose
a part of it, and the callers with hidden names, are many, and each build of a virtual over rubygems.org is 25 MB of `versions` [V-live].
The build keeps each name's served lines (R-GEMS-020's `state`).

| Option | For | Against |
|---|---|---|
| (a) One build per repository; an exposure and a caller's hidden names filter it while it is sent, by name and by version, from the build's `state`, without validators; the specs files `404` (chosen) | One build and one job per repository; no file per endpoint; the same filter for a policy's patterns, a rule and an exposure | Such a caller fetches `versions` whole on every run (H-4238) |
| (b) A build per endpoint that exposes a part | `Range` and validators for an endpoint's clients | A build and a job per endpoint and repository; the job would read every endpoint's exposure |
| (c) Refuse an exposure on a virtual repository | Nothing to build | The exposure of R-EP-012 does not hold for the format |

**Choice:** (a). **Applied in the spec:** R-GEMS-015, R-GEMS-020, R-GEMS-026. *Changed on 2026-12-29 by package GAP-54: the filtered file is
kept for the callers with the same reads of the members and has an `ETag` (Q-GEMS-28260); the one build and the `404` of the specs files
stay.*

### Q-GEMS-53 · A read asks for the build where the members' state changed

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-9. **Amended on 2026-12-27** by
[Q-GEMS-19940](#q-gems-19940--a-change-builds-the-virtuals-index-at-once-and-a-read-keeps-the-interval): a change Quader makes itself asks
for the build too; the read stays the way for what no write of Quader's shows.

Context: R-GEMS-020's job "runs when a member's index changes". A member's served state changes by a push, a yank, a delete, a restore,
a copy, a remote's fill or refresh, a member switched off, a rule and a claim; Conda's virtual is asked for by the read that finds its
members changed (R-CONDA-018).

| Option | For | Against |
|---|---|---|
| (a) A read compares the build's fingerprint with the members' state and asks for the job where they differ; it is served the last build meanwhile (chosen) | One place; a virtual nobody reads costs nothing; the precedent's shape | The first read after a change is served the build before it |
| (b) Every write path asks for the build of each virtual over its repository | The build starts at the change | Every writer of every member must find the virtuals over it; a missed path leaves a build stale for good |
| (c) A schedule builds every virtual each interval | No trigger to miss | A job per virtual and interval whether anything changed or anyone reads |

**Choice:** (a). **Applied in the spec:** R-GEMS-020. *Changed on 2026-12-29: a build made with a member that has left the repository or is
switched off is served without that member's gems until the next one (R-GEMS-020).*

### Q-GEMS-54 · A virtual's `info`, `.rz` and `.gem` come from the first member whose `info` answers the caller

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-9. **Amended on 2026-12-27** by
[Q-GEMS-19941](#q-gems-19941--a-virtuals-info-rz-and-gem-come-from-the-member-the-build-chose): the member the build chose serves the name;
this rule stays for a name the build does not list.

Context: R-GEMS-019 serves a name from one member. The build decides it for `versions` at its last run; `info/<name>` is a few kilobytes
and is read through the member's own handler, with the member's reads, rules and held lines.

| Option | For | Against |
|---|---|---|
| (a) The plan's members in order, after claims and pins; the first whose `info/<name>` answers the caller serves it, and its `.rz` and `.gem` alone (chosen) | The member's own answer, current at the request; the caller's reads and the member's rules decide as on the member | The `info` can come from another member than the build's line |
| (b) The member the build's `state` names | `versions` and `info` always agree | An `info` waits for a build; a caller who cannot read that member's name gets nothing where a later member serves it |

**Choice:** (a). **Applied in the spec:** R-GEMS-019.

### Q-GEMS-55 · A `.gem` is recorded checked by the check its fill passed, with a line that names its bytes

Status: **Decided by the development agent** on 2026-12-19 — selected from the options below; it stands until the owner objects.
Built: GEMS-RACE.

Context: the gate reads the info line's checksum and the engine holds the `.gem` to it (R-GEMS-017); the commit then read the stored info
file again to choose the line and the property. Between the two another request may refresh that file. A gem the upstream yanked meanwhile
was recorded `gem.unchecked` although it was checked; a gem the gate found no line for was recorded checked once the file listed it; and
a line that names no checksum left no mark at all, against Q-GEMS-42. The check's result does not reach the commit hook through the
contract: `InspectFill` and `CommitEvent` carry the stored digests only.

| Option | For | Against |
|---|---|---|
| (a) The engine hands the commit the digests it held the fill to (`CommitEvent.Verified`, [Q-ARCH-1381](../architecture.md#q-arch-1381--the-commit-of-a-fill-carries-the-digests-the-engine-held-it-to)); the mark follows them alone, and the recorded line is the upstream's only where it names the stored SHA-256 (chosen) | Exact under any refresh; an unchecked gem can never read as checked; every held line names the bytes Bundler gets | A field of the format contract |
| (b) Lock the info file's entry from the gate to the commit | The document cannot change | A `.gem`'s download holds a lock every reader of the gem's `info` waits on |
| (c) Read the stored file in `InspectFill` and carry the line in the payload | No contract change | The window shrinks but stays: the refresh can still fall between the engine's check and the hook |

**Choice:** (a). **Applied in the spec:** R-GEMS-017.

### Q-GEMS-56 · A gem of very many versions takes several lines of a build

Status: **Decided by the development agent** on 2026-12-23 — selected from the options below; it stands until the owner objects.
Built: SRF-GEMSIDX-1.

Context: the job wrote one state line per gem, of any length, and read it back with a bound: past 1 MiB of entries a gem read back
without versions, past 2 MiB every later run failed and the index stood still until a reindex, which wrote the same line again. The
longest line of rubygems.org's `versions` is 357,188 bytes (`sorbet-static`, 13,704 entries; read on 2026-12-23): a real gem takes this
path today.

| Option | For | Against |
|---|---|---|
| (a) Several lines per gem, cut at 256 KiB of entries, in the `state`, in the built `versions` and in a local's `versions`; one reader of the state without a bound per line (chosen) | The writer writes nothing a reader refuses; a filtered request holds one piece, not a gem; several lines per gem are what an appended `versions` is made of | A filtered caller's lines before a gem's last carry the 32 zeros |
| (b) No bound in the reader, one line per gem | Two lines of code | A filtered request holds a whole gem, up to twice 64 MiB; a Quader remote that reads this repository drops the line |
| (c) A bound of versions per gem; past it nobody serves the gem | Little memory | `sorbet-static` would leave the index of every virtual over rubygems.org in time |
| (d) The run fails | Smallest | One gem of one upstream stops the index of the whole repository |

A filtered caller is sent the pieces as they are read. Whether a later piece loses an entry is not known yet, so every piece but the last
carries the 32 zeros of Q-GEMS-25, and the last the gem's MD5 only when nothing was left out: a client keeps the MD5 of a gem's last line
[V-doc].

**Choice:** (a). **Applied in the spec:** R-GEMS-005, R-GEMS-020.

### Q-GEMS-57 · A build reads at most 5,000,000 version entries of one member's `versions`

Status: **Decided by the development agent** on 2026-12-23 — selected from the options below; it stands until the owner objects.
Built: SRF-GEMSIDX-1.

Context: an entry of `versions` can be two bytes long, and a build reads the whole file of a member. rubygems.org's file held 25,382,210 bytes,
200,486 gems and 1,892,904 entries on 2026-12-23, 13.4 bytes an entry.

| Option | For | Against |
|---|---|---|
| (a) 5,000,000 entries beside the 64 MiB, for the file and for its appended tail (chosen) | 2.6 times the real file, the margin 64 MiB has over its bytes: only a file of tiny entries meets it | A second number |
| (b) The 64 MiB alone | No new number | 64 MiB of the shortest entries are 33 million, over 1 GB before a file is written [computed] |

The cursor counts the entries read before it, so a file that grows by its tail meets the same bound as one read whole. A run past either
bound fails with "A member's versions is larger than the most a build reads." and the last build stays served. A local repository gets no
bound of files per gem: its versions are rows a publisher wrote one at a time, the work per gem is linear, and a bound would only refuse
a publish.

**Choice:** (a). **Applied in the spec:** R-GEMS-001, R-GEMS-020.

### Q-GEMS-58 · A line of an upstream's `versions` that does not read is left out, never sent past a view

Status: **Decided by the development agent** on 2026-12-23 — selected from the options below; it stands until the owner objects.
Built: SRF-GEMSIDX-1.

Context: a line over 1 MiB ended the build's reading without an error while the cursor moved to the end of the file, so every gem after
it was missing; a filtered caller's answer was cut there. A line the parser refuses was sent as it came to a caller from whom versions
are hidden.

| Option | For | Against |
|---|---|---|
| (a) Pass an over-long line to its end and read on, with a warning in the job's log that names the member and the gem; leave a line that does not read out for a caller with hidden versions (chosen) | One gem lacks versions instead of all after it; the view fails closed | The gem's versions of that line are missing, said in the log alone |
| (b) The run fails | Nothing is missing unsaid | One line of an upstream stops the index of the whole repository |
| (c) Read lines of any length | Nothing is missing | One line of 64 MiB is held per filtered request |

The gem's later lines then carry the 32 zeros for a caller with hidden versions. A line that is no UTF-8 does not read: the state is JSON,
which would hand it back as another name.

**Choice:** (a). **Applied in the spec:** R-GEMS-015, R-GEMS-016, R-GEMS-020.

### Q-GEMS-59 · A state that does not read costs one whole run

Status: **Decided by the development agent** on 2026-12-23 — selected from the options below; it stands until the owner objects.
Built: SRF-GEMSIDX-1.

Context: a run reads the last build's `state` first. When its content did not read, every run failed at that point and the index stood
still until a reindex.

| Option | For | Against |
|---|---|---|
| (a) Content that does not read is no old build: the run goes on as a reindex does, with a warning in the log; a failure of the store or the end of the job ends the run (chosen) | The index heals itself at the next run; an outage of the store costs no whole build | Every client fetches `versions` whole once |
| (b) Every failure of the read is no old build | One rule | A short outage of the store makes every client fetch 25 MB |
| (c) The run fails | Smallest | An administrator has to find the reason and reindex |

**Choice:** (a). **Applied in the spec:** R-GEMS-020.

### Q-GEMS-60 · A gem file's name has one reading; a gem whose name reads otherwise is refused

Status: **Decided by the development agent** on 2026-12-24 — selected from the options below; it stands until the owner objects.
Built: SRL-GEMNAMES-1.

Context: a name and a platform may both hold `-`, and `20` is a version as well as the end of `universal-darwin-20`. The core's decisions
took the longest name (`sorbet-static-0.5.1-universal-darwin` in version `20`), the handlers the reading the repository held a row of. A
rule on `sorbet-static` therefore did not hold for the first fetch of that file.

| Option | For | Against |
|---|---|---|
| (a) One reading, the shortest name whose rest is a version and a platform that starts with a letter; a gem whose own name does not read back is refused (chosen) | One answer from the path alone, the same for a rule, a row and an index; no lookup | A gem such as `foo-1.0-universal-darwin` in version `20` cannot be stored (H-4973) |
| (b) Every reading, and the one the repository holds wins | Every gem can be stored | A first fetch has no row; two gems can share a path; the core decides before a row is read |
| (c) One reading, the longest name | One answer too | Wrong for every platform that ends in a number |

Measured on 2026-12-24 in rubygems.org's `versions` (25,415,085 bytes, read once): of 1,893,232 listed files, every one whose name,
version and platform are valid by R-GEMS-003 reads back under (a). 10,845 of them, of 295 gems, have a second reading, and (c) reads each
of those wrongly. The other 1,979 files have a name (23) or a last part (1,956) R-GEMS-003 refused then; Q-GEMS-63 reads 1,892 of the
1,956, and H-4974 names the rest.

**Choice:** (a). **Applied in the spec:** R-GEMS-002, R-GEMS-003, R-GEMS-017.

### Q-GEMS-61 · The specs files name the platform a file is served at

Status: **Decided by the development agent** on 2026-12-24 — selected from the options below; it stands until the owner objects.
Built: SRL-GEMNAMES-1.

Context: `Gem::Indexer` writes the `original_platform` into a tuple, and so did Quader. `gem` asks the `.rz` of the tuple: for a gem built
for `i686-linux` it asked `legacy-1.0-i686-linux.gemspec.rz`, while the file is `legacy-1.0-x86-linux`. The member was also listed as the
gem wrote it, whatever it held.

| Option | For | Against |
|---|---|---|
| (a) The served platform in the tuples; the original platform in the `.rz` alone, where it maps to the gem's (chosen) | `gem fetch` finds the `.rz` and the `.gem` [V-run, gem 4.0.16]; the specs files and the compact index name one file alike | The tuples differ from the indexer's for a renamed platform |
| (b) The original platform, and the `.rz` at both addresses | The indexer's bytes | Two addresses of one file, each to be decided and read |
| (c) A gem with a renamed platform is refused | One spelling everywhere | Old gems that install today cannot be pushed |

**Choice:** (a). **Applied in the spec:** R-GEMS-004, R-GEMS-006.

### Q-GEMS-62 · The outer tar of a gem holds no extension header

Status: **Decided by the development agent** on 2026-12-24 (package SRF-TARLOCAL-1) — selected from the options below; it stands until the
owner objects. Built: the option `NoExtensionHeaders` in `Read` and `ReadSignatures` of
[gemfile.go](../../../internal/formats/rubygems/gemfile/gemfile.go).

Context: a PAX or a GNU long header renames the entry after it (Q-ARCH-1600). The gem format knows none: its entries have six fixed short
names. A header that renames one of them gives the gem two readings.

| Option | For | Against |
|---|---|---|
| (a) Refuse every extension header in the outer tar (chosen) | One reading of a gem; `gem build` writes none, and none of 557 real gems has one | Refuses a header that renames nothing (a time), which no tool was seen to write |
| (b) Refuse only a header that renames | Admits the time | A list of harmless records to keep |
| (c) The rule of every archive alone | Nothing to build | One header stays enough |

**Choice:** (a). `data.tar.gz` keeps the rule of its readers. **Applied in the spec:** R-GEMS-004.

In a remote the platform a file is served at is its upstream's spelling (Q-GEMS-63), so a build names that one; a file at a content address
stands in no specs file.

### Q-GEMS-63 · A file name's last part is read by a rule, and the fetched file is held to it

Status: **Decided by the development agent** on 2026-12-24 — selected from the options below; it stands until the owner objects.
Built: SRF-GEMPLATFORM-1.

Context: rubygems.org names a file by its content address, or by the platform as the gem's specification spells it. A remote read only the
platforms of today, so 1,956 listed files had no path or another gem's. A client that knows content addresses prefers such a file and has
no other name to ask for: the install failed with `404`. Such gems have been published since 2026-08 [V-live].

*How a remote comes to serve such a file:*

| Option | For | Against |
|---|---|---|
| (a) Read the last part from the path by a rule, and hold the fetched file to it (chosen) | One reader and one check for every place that reads a path; the core decides from the path alone; no lookup, no migration | The row's `platform` holds an address or an own spelling; each place that shows a platform has to know (Q-GEMS-64) |
| (b) Content addresses alone | The half that grows | 1,403 real files stay refused that the same function reads |
| (c) Take the split of a file name from the upstream's `info` | The registry's own answer | Access and delivery rules are decided from the path before any document is read; a lookup per candidate name |
| (d) Keep the gap | Nothing to build | Versions with such files cannot be installed through a remote |

*Which last parts are read*, over every file name of rubygems.org's `versions` of 2026-12-24 (1,893,317 files of 200,515 gems):

| Option | Right | As another gem | Not at all | Read before, now wrong |
|---|---|---|---|---|
| A platform of today, as before | 1,891,338 | 91 | 1,865 | – |
| (a) And an address, and a closed list of old spellings | 1,893,178 | 62 | 54 | 0 |
| (b) And an address, and any spelling whose system RubyGems knows | 1,893,181 | 63 | 50 | 2 |
| (c) And an address, any spelling whose parts begin with a letter, and the four Windows platforms with a Ruby version (chosen) | 1,893,230 | 62 | 2 | 0 |
| (d) And anything that begins with a letter | 1,892,987 | 307 | 0 | 302 |

(c) is a rule and no list. A version holds no `-` and begins with a digit, so a last part none of whose parts begins with a digit never
gives a name a second reading. An address and the Windows platforms can; both are bounded, one by its form, the other by four platforms.
The reader as built, over the file as it stood some hours later (1,893,353 files): 1,893,266 right, and the same 64 files not [V-run]. In
both, 23 files have a name R-GEMS-003 refuses.

*What the fill holds the last part to:*

| Option | For | Against |
|---|---|---|
| (a) The specification's platform, its own spelling exactly, or an address that begins the file's SHA-256 on a gem that is not pure (chosen) | What rubygems.org does: 113 of 113 platform gems read agree [V-run]; a file has one name | None seen |
| (b) Any spelling RubyGems maps to the specification's platform | No reliance on the upstream's naming | Takes a file under a name its upstream does not have; cannot tell `x86_64-netbsd` from `x86_64-windows` |
| (c) The name and the version alone | The least code | An upstream could serve another platform's file under a path, unseen where no line names a checksum |

**Choice:** (a), (c) and (a). **Applied in the spec:** R-GEMS-002, R-GEMS-003, R-GEMS-004, R-GEMS-015, R-GEMS-017, R-GEMS-018.

### Q-GEMS-64 · A row keeps the name its upstream lists; a screen names the platform; a push takes no such file

Status: **Decided by the development agent** on 2026-12-24 — selected from the options below; it stands until the owner objects.
Built: SRF-GEMPLATFORM-1.

Context: a file of a remote may be named by a content address or in the gem's own spelling (Q-GEMS-63). One version can hold 24 files at
addresses for six platforms, `prometheus-client-mmap` 1.9.0 does [V-live].

*What is recorded and shown:*

| Option | For | Against |
|---|---|---|
| (a) The row keeps the path's last part; a screen shows that part, and for an address the real platform, on a file with its Ruby (Q-UI-2625) (chosen) | The row, the upstream's line and the served path name one file alike, so held lines, delete, restore and copy need no mapping; no migration | Each place that shows a platform is looked at once |
| (b) The row keeps the specification's platform | The column always reads as a platform | 24 files would be six rows |
| (c) A second column | Both side by side | A migration, for what the kept specification says already |

*Whether a local takes such files by a push:*

| Option | For | Against |
|---|---|---|
| (a) No (chosen) | A pushed gem is stored under today's spelling, and its line, path and file agree | A local holds one build of a platform per version |
| (b) Yes | One behaviour in every class | A feature with choices of its own: the row's key, a second file's `409`, what `gem push` answers. rubygems.org itself keeps it behind a switch per account [V-doc] |

**Choice:** (a) and (a). [Q-GEMS-5800](#q-gems-5800--a-push-stores-a-build-for-one-ruby-at-its-content-address) replaces the second table: a push
takes such a file. **Applied in the spec:** R-GEMS-003, R-GEMS-005, R-GEMS-006, R-GEMS-018, R-GEMS-024.

### Q-GEMS-65 · A key may be `!binary` text, as a value may

Status: **Decided by the development agent** on 2026-12-24 (package SRF-GEMREFUSED-1) — selected from the options below; it stands until the
owner objects. Built: `keyText` of [yaml.go](../../../internal/formats/rubygems/gemfile/yaml.go).

Context: the reader took a `!binary` value and refused a `!binary` key. Gems of 2013 to 2018 name the algorithms of `checksums.yaml.gz` so.
The counts are of two samples of rubygems.org of 2026-12-24, 4,104 and 1,339 gems, all of which RubyGems' own library reads [V-run].

| Option | Refused of the samples | For | Against |
|---|---|---|---|
| (a) Every key is read as a string value is, and compared decoded (chosen) | none | One rule for keys and values; a key in both spellings is a key given twice | A metadata key can hold bytes that are no text, as a value can; the stored specification is cleaned of both |
| (b) Only in `checksums.yaml.gz` | none | The narrowest change | Two rules for one reader; a metadata key written so stays refused for nothing |
| (c) Keep the refusal | 46; 12 | Nothing to build | About one listed gem in seventy: `jwt` 1.5.4, `diff-lcs` 1.2.5, `open4` 1.3.4 |

**Choice:** (a). A number, a list or broken base64 as a key stays refused, and so does a merge key, whichever way it is written. The digests
are compared as before. **Applied in the spec:** R-GEMS-004.

### Q-GEMS-66 · A nil among the e-mail addresses keeps its place

Status: **Decided by the development agent** on 2026-12-24 (package SRF-GEMREFUSED-1) — selected from the options below; it stands until the
owner objects. Built: `Strings` of [spec.go](../../../internal/formats/rubygems/gemfile/spec.go), `entries` of
[yaml.go](../../../internal/formats/rubygems/gemfile/yaml.go), `email` of [marshal.go](../../../internal/formats/rubygems/marshal/marshal.go).

Context: a gemspec pairs its authors with their addresses by place, and an author without one is a nil: `csv` 3.3.9 names two authors and
the addresses nil and one. The reader refused the list. The samples are Q-GEMS-65's.

| Option | Refused of the samples | For | Against |
|---|---|---|---|
| (a) In `email` the nil keeps its place; in `authors` and `licenses` it is left out; in `cert_chain` it refuses the gem (chosen) | none | The place says which author has no address; a local's `.rz` stays Ruby's bytes (Q-GEMS-36) | A list of strings that may be nil |
| (b) Left out everywhere but in `cert_chain` | none | The least code | A local's `.rz` pairs an address with the wrong author |
| (c) Read as an empty string | none | Keeps the place | An address that is none, on the page and in the `.rz` |
| (d) Keep the refusal | 14; 5 of the 639 latest releases | Nothing to build | 177 of the 193 versions of `csv`, `date`, `racc`, `strscan` and `webrick`, gems of every Ruby installation |

**Choice:** (a). No gem of the samples has a nil in `authors` or `licenses`. The kept list is the specification's own, a nil as `null`; the
version's page shows the addresses alone. As built, the reader took 877 gems of rubygems.org, the latest releases of 636 of the most
downloaded names and every version of the five gems among them: none refused, and the `.rz` of all 177 with a nil address is Ruby's byte for
byte [V-run]. **Applied in the spec:** R-GEMS-004, R-GEMS-006.

### Q-GEMS-67 · One CR LF may end a gem

Status: **Decided by the development agent** on 2026-12-24 (package SRF-GEMREFUSED-1) — selected from the options below; it stands until the
owner objects. Built: the option `LineBreakAtEnd` of [tar.go](../../../internal/formats/untrusted/tar.go), set by `Read` and
`ReadSignatures` of [gemfile.go](../../../internal/formats/rubygems/gemfile/gemfile.go).

Context: some gems of 2005 to 2007 end in the zeros of their tar and the two bytes CR LF, `escape` 0.0.4 and `mocha` 0.5.1 among them. The
shared tar reader takes nothing but zeros after an archive (R-ARCH-028). The samples are Q-GEMS-65's.

| Option | Refused of the samples | For | Against |
|---|---|---|---|
| (a) Exactly CR LF as the file's last two bytes, for a gem alone (chosen) | none | Two fixed bytes have one reading; every other format keeps its rule | An option of the shared reader for gems of three years |
| (b) Any rest shorter than a tar block | none | A structural reason | Takes what no real gem holds, with room for another format's end |
| (c) Ignore what follows the tar | none | Refuses nothing RubyGems reads | Bytes no reader of Quader looks at |
| (d) Keep the refusal | 5 | No shared code touched | `escape` 0.0.4 is the latest release of a much used gem |

**Choice:** (a). Any other byte, a line feed alone, a second CR LF and anything after the first stay refused. **Applied in the spec:**
R-GEMS-004, R-ARCH-028.

### Q-GEMS-68 · A genuine signature over SHA-1 is a weak algorithm, not an invalid signature

Status: **Decided by the development agent on 2026-12-24** in building package SRF-GEMSHA1-1; it stands until the owner objects. Built:
`verifyEntries` and `signedOver` of [gemx509.go](../../../internal/signatures/scheme/gemx509/gemx509.go). Tests:
`TestR_GEMS_027_SignatureOverSHA1IsWeak`, `TestR_GEMS_027_GemSignedOverSHA1IsWeak`, `TestR_GEMS_027_SignatureByAnotherKeyIsMismatch`.

Context: RubyGems before 2.7 signed the SHA-1 of each entry's SHA-1. The check verified over SHA-256 alone and called every such gem
`invalid`: the red badge, the audit event `signature.invalid`, the alert `QuaderSignatureInvalid` and a row under Security audit for a gem
nobody changed. A `.sig` tells its hash only to who verifies it: an ECDSA signature names none, an RSA signature names it under the key. The
sample is 590 signed gems of rubygems.org, one release per upload year of about 260 names [V-run].

| Option | Of the 590 | For | Against |
|---|---|---|---|
| (a) `unsupported`, `weak_algorithm`: recognised by a second try over SHA-1, named, never accepted (chosen) | 281 `valid`, 308 `unsupported`, 1 `invalid` | R-SIG-003 as written, and what the OpenPGP and NuGet checks answer; `invalid` means "does not match" again; RubyGems itself verifies over SHA-256 alone | A gate refuses such a gem as before; an old signed release needs a release by hand (H-5041) |
| (b) `valid`, as apk's SHA-1 is (Q-SIG-512) | 589 `valid`, 1 `invalid` | Old signed gems pass a gate whose anchor holds the signer's key | Quader would call verified what RubyGems no longer verifies; apk itself verifies SHA-1 and holds an apk's data by a SHA-256, a gem of that age holds it by the SHA-1 it signs |
| (c) A state or a gate reason of its own | as (a) | The gate's answer would name the algorithm | A database constraint, an API value, a metric's label and the previews' counts, for what `reason` already carries |
| (d) The check stays, the sentence of `invalid` says an old gem may be meant | 281 `valid`, 5 `unsupported`, 304 `invalid` | The least code | 303 genuine signatures keep the badge, the event and the alert; nobody can tell a changed gem from an old one although the check can |

**Choice:** (a). The second try softens no changed gem: `invalid` becomes `unsupported` only where the certificate's key made every signature.
The one gem left `invalid` carries signatures its certificate's key did not make. SHA-512 and an entry signed without the second hash
are not tried, since none of the 590 is signed so. A verdict stored before is not rewritten. **Applied in the spec:** R-GEMS-027,
[signatures.md](../signatures.md) R-SIG-006.

### Q-GEMS-100 · A deploy through `/files/` is decided on its path before its body is taken

Status: **Decided by the development agent on 2026-12-24** (package SRI-RAWDEPLOY-1, SR-310) — selected from the options below; it stands
until the owner objects.

**Built:** `RawDeploy` of [deploy.go](../../../internal/formats/rubygems/deploy.go).

Context: a deploy was spooled and read whole before Quader asked whether the caller may publish the gem its path names.

| Option | For | Against |
|---|---|---|
| (a) Decide on the name and the version before the body where the path reads as a gem's, on the coordinate the push decides again (chosen) | A refusal costs no upload and says a push's words; the decision is recorded once | A path that names no gem keeps the late refusal |
| (b) Decide for every format in the dispatcher, on what the path classifies as | One place | A format that writes a version otherwise in its path than in its rows would be asked twice for two coordinates, and PyPI's screen sends a bare file name that classifies as nothing |
| (c) Decide after the archive is read, as before | No code | Who may not publish learns it after the whole upload |

**Choice:** (a). It is an earlier refusal, not a bound on what a caller may send: a path that names no gem still has its body read, because
the answer names the path the archive belongs at; so has a push. What the archive itself says is checked after the read as before, the
ownership included. A path never names another gem than the one stored there: a gem whose file name reads as another's is refused
(R-GEMS-003).

**Applied in the spec:** R-GEMS-011.

### Q-GEMS-2010 · A `.gem` a remote does not read is the version its path names

Status: **Decided by the development agent on 2026-12-26** (package SRF-GEMUNREAD-1) — selected from the options below; it stands until the
owner objects.

**Built:** `commitFill` of [hooks_remote.go](../../../internal/formats/rubygems/hooks_remote.go), the column `rubygems_files.unread`
(migration [00368](../../../internal/meta/postgres/migrations/00368_rubygems_files_unread.sql)).

Context: a remote stores a `.gem` its reader refuses (Q-GEMS-42). The first fetch is decided on the name and the version of the path, a
stored download on the version its file belongs to; findings, the report and the cleanup rules go by that version too.

| Option | For | Against |
|---|---|---|
| (a) Record the version of the path with a row that says it was not read, and list the row in no document Quader writes (chosen) | One rule for every stored `.gem`: the block, the findings, the report, the cleanup, the removal by the row; no index states a fact nobody read | A version whose page has no facts; the statements that render an index or facts leave the row out |
| (b) Record the version without a row | No column | The removal goes by the row: the version would stay behind its deleted file |
| (c) Decide a stored download without a version by its path | No version without facts | A second way to decide, for one format; no finding, no report, no cleanup |
| (d) Refuse what the reader refuses | Every stored `.gem` is read | A public gem that its line's checksum holds cannot be installed (Q-GEMS-42) |

**Choice:** (a).

- **No line, no entry.** A line of `info` made from an empty specification would say "no dependencies, any Ruby", which nobody read. The
  upstream's own `info` still lists the file for as long as the upstream does.
- **A column.** `versions` and the build read every row of a repository and no specification; `unread` keeps it so.
- **A file that was read speaks for its version.** Where a version has both, the summary, the facts and the page come from the files Quader
  read, whichever platform the other is for.
- **A copy takes a version whole or not at all.** A version with an unread file is refused, also when its other files were read.

**Applied in the spec:** R-GEMS-016, R-GEMS-017, R-GEMS-025.

### Q-GEMS-5800 · A push stores a build for one Ruby at its content address

Status: **Decided by the development agent** on 2026-12-26 (package SRF-GEMLOCAL-1) — selected from the options below; it stands until the
owner objects.

**Built:** `pushedName` and `admissible` of [pushed.go](../../../internal/formats/rubygems/pushed.go), `Spec.ContentAddressable` of
[spec.go](../../../internal/formats/rubygems/gemfile/spec.go).

Context: a remote and a copy keep the file names of rubygems.org (Q-GEMS-64), while a push named every file by its platform as RubyGems
writes it today. So a version held one build of a platform: a team that builds a gem per Ruby got `409` for the second. `gem push` sends the
bytes alone, so what a file is has to stand in the gem [V-doc].

*Which gem is stored at its content address:*

| Option | For | Against |
|---|---|---|
| (a) One whose specification says so: a platform, one Ruby pinned, and the lower bound on RubyGems that `gem build --content-addressable` writes (chosen) | No setting; holds for 458 of 458 such files of rubygems.org read [V-run]; every other gem keeps the name each client asks for | A gem that pins one Ruby and asks for RubyGems 4.1 by hand is addressed too |
| (b) Every gem for a platform with one Ruby pinned | Closest to what the client calls eligible | Renames gems that a RubyGems older than 4.1 installs today |
| (c) A switch of the repository | The registry's own form, per account | A setting for what the gem says itself |
| (d) Only where the platform's name is taken | The first file keeps its name | A file's name depends on the order of the pushes |
| (e) None, as before | Nothing to build | No build per Ruby |

*How any other gem for a platform is named:*

| Option | For | Against |
|---|---|---|
| (a) By the platform as its specification writes it, as rubygems.org does | One rule for a local, a remote and a copy; two platforms RubyGems does not know are two files | **Bundler cannot install a gem whose two spellings differ:** 4.0.16 and 4.1.4 ask for today's spelling alone and end at the `404` [V-run]. A gem with `platform = RUBY_PLATFORM` built on macOS is one (`arm64-darwin25`, today `arm64-darwin-25`) |
| (b) So only where RubyGems does not know the platform | Two such platforms are two files | Bundler on such a platform meets the same `404` [I] |
| (c) By today's spelling, as before (chosen) | `gem install` and Bundler both get the file with their first request [V-run] | Two platforms RubyGems does not know share one name (H-5016) |

*What "once" means for a build at an address:*

| Option | For | Against |
|---|---|---|
| (a) Once per version, platform and Ruby (chosen) | A lock file's checksum of a build stays true, and a client has one build to take for its Ruby; no two of the 458 files share the three | A rebuilt binary needs a new version, as any rebuilt gem does |
| (b) Once per file name | The simplest | Every rebuild is one more file of the version, since its bytes name it |
| (c) Once per platform | The rule of before | Refuses what the first table opens |

**Choice:** (a), (c) and (a). An address has eight digits, more only where another file of the version has them: the client writes 8 and
reads 8 to 64 [V-doc], and every address read has 8.

**Applied in the spec:** R-GEMS-003, R-GEMS-005, R-GEMS-009, R-GEMS-010, R-GEMS-011.

### Q-GEMS-8430 · The page says by the specifications that an installation builds an extension

Status: **Decided by the development agent** on 2026-12-29 (package SRF-INSTALLSCRIPTS-6) — selected from the options below; it stands
until the owner objects. **Built:** `runsOf` of
[view.go](../../../internal/formats/rubygems/view.go). Tests: the kit's cases of
[runs_test.go](../../../internal/formats/rubygems/runs_test.go), unit `TestR_GEMS_024_AStoredGemSaysWhatItsInstallationRuns`.

Context: a specification lists under `extensions` the files that build the gem's native extension where it is installed
[V-doc `ext/builder.rb`]. A version often has a gem that is already built for a platform and lists none beside the one that is built at the
installation.

| `extensions` of the version's files | Local | Remote |
|---|---|---|
| none in any | nothing | nothing |
| in every file | `extensions` | `extensions-fallback`: the upstream may have a ready-built gem no client has asked for |
| in some, or a file that was not read beside them | `extensions-fallback` | `extensions-fallback` |
| none, and a file that was not read | not known | not known |

| Option | For | Against |
|---|---|---|
| **(a) The specification's list, with a sentence of its own for a version that also has other gems (chosen)** | Known for every gem from the document Quader reads; true on a machine that gets a ready-built gem | Two sentences |
| (b) One sentence for both | One line of text | Tells the reader of a version with gems for their platform that it builds there |
| (c) The files' text too, as Debian's scripts | Says more | They are sources among the gem's others, in the archive Quader does not unpack |

**Choice:** (a). **Applied in the spec:** R-GEMS-004, R-GEMS-024.

### Q-GEMS-12790 · The connection test asks the index host in a stage of its own

Status: **Decided by the development agent on 2026-12-27** (package GAP-61) — selected from the options below; it stands until the owner
objects. Built: `ProbeStage` of [probe_hint.go](../../../internal/formats/rubygems/probe_hint.go) over `ProbeRun.Ask`
([Q-ARCH-33800](../architecture.md#q-arch-33800--a-formats-own-stage-of-the-upstream-test-asks-a-host-beside-the-upstreams)). Tests: unit
`TestR_GEMS_018_TheTestAsksTheIndexHost`, `TestR_GEMS_018_TheConnectionTestNamesWhereTheIndexAndTheSearchAre`; integration
`rubygemsremote`.

Context: a remote of rubygems.org reads `versions`, `info` and `names` on `index.rubygems.org` (Q-GEMS-17). The test asked `rubygems.org`
alone, so it passed where an egress policy, a proxy or the repository's further hosts keep the index host out, and every read of a gem's
versions then failed.

| Option | For | Against |
|---|---|---|
| (a) A stage `index` after Format: `GET versions` on the index host, its first 64 KiB, held to the line `---` (chosen) | Fails for the host a fetch fails for, and for a page a proxy answers in its place; the request, the status and the exchange stand on the screen | One request more for rubygems.org |
| (b) The same as a `HEAD` | No body | A `200` of a proxy's page passes; the file's time is not known |
| (c) The probe itself on the index host | One request | The source, which serves the `.gem`s, is no longer tested |

A source that serves its own index is not asked twice: the stage passes on the answer of the stage Format.

**Choice:** (a). **Applied in the spec:** R-GEMS-018; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-024.

### Q-GEMS-12791 · `gem yank --platform` yanks that platform's file alone

Status: **Decided by the development agent on 2026-12-27** (package GAP-61) — selected from the options below; it stands until the owner
objects. Built: `yankOf.change`, `yankable` and `versionYank` of [yank.go](../../../internal/formats/rubygems/yank.go), `copiedYank` of
[copy.go](../../../internal/formats/rubygems/copy.go), `rubygemsYankedPlatforms` of
[rubygems-facts.ts](../../../web/src/app/views/packages/rubygems-facts.ts). Tests: unit `TestR_GEMS_012_AYankTakesAVersionOrOnePlatform`,
`TestR_GEMS_013_ACopyKeepsAYankedPlatform`; integration `rubygemslocal`.

Context: a version with files of several platforms refused `--platform` with `422`. To withdraw one broken build, its team had to yank the
platforms that work too, or to delete the file, whose checksum then stays taken for 90 days. The yank is stored per file already.

| Option | For | Against |
|---|---|---|
| (a) The yank of the files built for the platform; the version is yanked when every file of it is; the screen names the yanked platforms, and **Undo yank** lists every file again (chosen) | What the command asks for; no second model, table or operation of the API | One platform is not listed again alone |
| (b) (a), with a yank and an unyank per platform in the API and on the page | Each platform apart | An act per file on a page and in the operation of R-API-085, which no other format has, for a rare case |
| (c) The refusal, as before | Nothing to build | A broken build takes the working ones with it |

**Choice:** (a). **Applied in the spec:** R-GEMS-012, R-GEMS-013, R-GEMS-024.

### Q-GEMS-19940 · A change builds the virtual's index at once, and a read keeps the interval

Status: **Decided by the development agent on 2026-12-27** (package GAP-59) — selected from the options below; it stands until the owner
objects. Built: `listChanged`, `EnqueueAbove` and `RequestBuild` of
[enqueue.go](../../../internal/formatdata/rubygems/enqueue.go), `bindRubyGemsHooks`, `rubygemsRepositoryHook` and `rubygemsChanged` of
[wire_rubygems_index.go](../../../internal/app/wire_rubygems_index.go), `fetchMissing` of
[build.go](../../../internal/formats/rubygems/build.go), `lacksMember` in `currentBuild` of
[handlers_built.go](../../../internal/formats/rubygems/handlers_built.go). Tests: unit
`TestR_GEMS_020_AFirstBuildFetchesARemoteMembersVersions`, `TestR_GEMS_020_AReadsBuildKeepsTheInterval`; integration `rubygemsvirtual`.

Context: by Q-GEMS-53 only a read asked for a build, and at most one ran per `rubygems.virtual_index_interval`. The first read after a push
was served the build before it, and a new virtual repository had no build until somebody asked. Every change of a local repository's list
already ends in one call of the data port (`SetInfoMD5`), so no write path has to be found for each kind of change.

| Option | For | Against |
|---|---|---|
| (a) A change of a local member's list, of a repository's settings, rules or claims and a creation enqueue the builds in their transaction, without delay; a read asks as before, after the interval; the job itself holds no interval (chosen) | A pushed gem is in the virtual's index as soon as its build ran; what no write shows is still found | A push below a virtual over rubygems.org starts a run that reads and writes its whole state (its memory: H-4841) |
| (b) (a), with the interval for a push as well | One run a minute whatever is pushed | A pipeline that pushes and installs waits up to a minute, the gap this closes |
| (c) The read that finds a change waits for the build | No enqueue at a write | Every read of a busy virtual waits, and a new repository still has no build |

**Choice:** (a). The job is coalesced: however many pushes come while a build runs, one more runs after it. The enqueue is taken in the
transaction's last stage, so a push holds the waiting job's row for its commit only. A remote's upstream has no write in Quader, so a new
version there stays a read's to find, and the interval keeps a busy upstream from a run per read; a read that comes while a build runs
asks for the next one after a whole interval. Amended (SRF-GEMBUILDBURST-1): the pause of the length of the last build (Q-GEMS-38890).
The first run of a new repository reads the `versions` of a remote that stored none through
the remote's own engine, as a background request; where the upstream does not answer, the build goes on without its gems, and the first
read that has the file stored waits for a build with it. Which change of the settings counts: Q-REPO-45790. **Applied in the spec:** R-GEMS-020.

### Q-GEMS-19941 · A virtual's `info`, `.rz` and `.gem` come from the member the build chose

Status: **Decided by the development agent on 2026-12-27** (package GAP-59) — selected from the options below; it stands until the owner
objects. Built: `members` of [build.go](../../../internal/formats/rubygems/build.go), `builtFrom` and `owner` of
[virtual.go](../../../internal/formats/rubygems/virtual.go), `rubygems_build_names` of
[00379_rubygems_build_names.sql](../../../internal/meta/postgres/migrations/00379_rubygems_build_names.sql). Tests: unit
`TestR_GEMS_019_ABuildKeepsTheMemberOfEachName`, `TestR_GEMS_019_ANameIsServedFromTheMemberItsBuildChose`; integration `rubygemsvirtual`.

Context: by Q-GEMS-54 a request walked the members and took the first that answered, which could be another member than the one the name's
`versions` line was made from. The build knows the member of each name; its `state` holds it in a file as large as the index.

| Option | For | Against |
|---|---|---|
| (a) The build writes the member of each name as a row, the changed names alone; a request reads one row and asks that member only (chosen) | `versions`, `info`, `.rz` and `.gem` agree at every time; one read by primary key | A table: 190,000 names take 18 MB, written once in 1.2 s [V] |
| (b) A request reads the build's `state` | No table | Tens of megabytes read per request |
| (c) The walk, with the build's member asked first | A name is served whenever any member holds it | The lines again come from another member as soon as the first does not answer |

**Choice:** (a). The member's answer is the answer: when it no longer holds the name, or its upstream fails, no other member is asked, and
the build the change started decides anew. A caller who may not read that member gets `404`, as the `versions` that caller is served leaves
the name out. A setting that takes the name from the member (it left the repository or is switched off, a claim, a pin, a pattern, a
delivery rule) applies at once: the request then walks the members as for a name no build lists (Q-GEMS-54). **Applied in the spec:**
R-GEMS-019, R-GEMS-020.

### Q-GEMS-28260 · Filtered `versions` and `names` are kept under what the caller reads

Status: **Decided by the development agent on 2026-12-29** (package GAP-54) — selected from the options below; it stands until the owner
objects. **Built:** [kept.go](../../../internal/formats/rubygems/kept.go), `filteredDocument` of
[handlers_remote.go](../../../internal/formats/rubygems/handlers_remote.go), `marksOf` and `filteredBuild` of
[handlers_built.go](../../../internal/formats/rubygems/handlers_built.go). Tests: unit `TestR_GEMS_015_AFilteredFileIsKeptPerReadSet`,
`TestR_GEMS_015_AKeptFileGrowsAtItsEnd`, `TestR_GEMS_015_AFilteredFileThatIsNotHeldIsStreamed`,
`TestR_GEMS_020_AnOldBuildListsNoLineOfAMemberTheCallerMayNotRead`,
`TestR_GEMS_020_AFilteredFileOfABuildIsKeptPerReadsOfTheMembers`, `TestR_GEMS_026_AKeptFileIsOfItsEndpointAndExposure`,
`TestR_CONDA_018_R_GEMS_015_AFilteredIndexIsHeldUpToWhatTheCacheKeeps`; integration `rubygemsremote`, `rubygemsvirtual`.

Context: by Q-GEMS-43 and Q-GEMS-52 a caller from whom names are hidden got both files filtered while they were sent, without a validator
and without a range. The read scope now states such a read as a value a key can carry ([Q-ARCH-80570](../architecture.md#q-arch-80570--a-callers-read-of-a-repository-is-a-value-a-rendition-key-can-carry)).

| Option | For | Against |
|---|---|---|
| **(a) The filtered file kept in the replica's rendition cache under the caller's read; past what the cache keeps of one document or 32 MiB, or where the memory guard has no room, streamed with the same `ETag` (chosen)** | An unchanged file is `304` without a read of the store; a remote's grown file is completed by its tail | A file per read set in the replica's cache |
| (b) An `ETag` alone, the file filtered at each download | No memory | No length, no digest and no range |
| (c) A build per read set | A build appends, so a virtual's file has a tail too | A job, a row and blobs per read set |

**Choice:** (a).

| | A remote without delivery rules | A build: a virtual repository, a remote with rules |
|---|---|---|
| The key, beside the path and the endpoint with its exposure | the stored document's digest, the delivery rules, the read set | the digest of the build's `state`, the build's time, and one mark per member the caller reads something of, sealed by the host ([Q-ARCH-88660](../architecture.md#q-arch-88660--the-fingerprint-of-a-read-set-is-made-with-a-key-of-the-installation)) |
| Each request for itself, before | the caller's read; the document brought up to date through the engine | the plan and the caller's read of every member; the remote members' `versions` brought up to date; the build chosen |
| The shared rendering reads | the stored document | the stored `state` |
| A range | one, of the kept file: what is kept of a line depends on it and on the lines before it | none: the `state` is in the names' order |

Each line of the `state` names the member it was made from, and the caller's read is asked of that member. A build that is older than a
change is served as Q-GEMS-53 has it, without the gems of a member that has left since (R-GEMS-020), and a kept file is of one build: a
member of it that the caller reads nothing of has no mark, and callers of the same marks are shown the same of it. The `ETag` is a hash of the key: a change of a gem the caller is not
shown moves it, and the caller asks once more.

**What bounds it:** a request holds a file up to the size the rendition cache keeps, an eighth of `cache.rendition_bytes` (default 256 MiB),
at most 32 MiB, its SHA-256 counted in (`boundKeptIndexes` of [wire_formats.go](../../../internal/app/wire_formats.go)). A larger file, and
one the memory guard has no room for, is streamed, and the cache notes that for at most an hour; where the cache keeps nothing, every file is
streamed (H-4238). Nothing is kept where a read has no read set or the host seals no mark; that file has no validator (H-4238).

**Applied in the spec:** R-GEMS-015, R-GEMS-020, R-GEMS-026, Q-GEMS-43, Q-GEMS-52; H-4238.

### Q-GEMS-38490 · A build writes its files gem by gem and charges what it holds

Status: **Decided by the development agent on 2026-12-31** (package SRF-GEMSMEM-1) — selected from the options below; it stands until the
owner objects. **Built:** [build_files.go](../../../internal/formats/rubygems/build_files.go), `SpecsWriter` of
[marshal.go](../../../internal/formats/rubygems/marshal/marshal.go). Tests: unit `TestR_GEMS_020_ABuildChargesWhatItHolds`,
`TestR_GEMS_020_ABuildChargesAMembersFilesBeforeItReadsThem`, `TestR_GEMS_020_TheBytesOfABuildsFiles`, `TestR_GEMS_020_AFileThatIsNotReadToItsEndLeavesNothingOpen`,
`TestR_GEMS_006_ASpecsFileIsWrittenTupleByTuple`.

Context: a run needs the versions of every name to find what changed. The six files are made of the same versions, and the store reads
them one after the other.

| Option | For | Against |
|---|---|---|
| **(a) Each file written gem by gem while the store reads it, and the versions of the names charged (chosen)** | A run holds the versions once, and the guard sees them | The specs files are walked twice: the number of their tuples stands before them |
| (b) The charge alone | Less to build | A run asks for several times the room and waits longer |
| (c) The names' versions on disk as well | The memory no longer grows with the upstream | Another store of the same state, and every run reads and writes all of it |

**Choice:** (a). The bytes of the files are the same however they are written.

| What a run holds | Charged | Until |
|---|---|---|
| a remote member's `versions` | its size, before it is read | its lines are read |
| the versions of each name: the last build's, those read, those served | their text, 64 bytes an entry and 192 a name | the run ends |
| a member's listed files | their text and 192 bytes a file, before they are read | the run ends |
| the names, versions and platforms a specs file links to | 96 bytes each | the file is written |

A member's files are charged before they are read: a statement says how many there are and how long their texts are. A request that
compares the members' state, or renders a local repository's lists, charges the files once it has read them: a statement more for each such
request would cost more than it tells.

A file is a plain reader that writes the next gem's part when it is read, not a goroutine behind a pipe: nothing runs on where the store
stops reading. A run the guard refuses says nothing of the members' state, so it is not recorded as a failed build: a request goes on
being told that the index is being built, and the queue runs the job again.

**Applied in the spec:** R-GEMS-020, H-4841.

### Q-GEMS-38870 · A run after a gem's change asks no remote member for its `versions`

Status: **Decided by the development agent on 2026-12-31** (package SRF-GEMSFETCHMISSING-1) — selected from the options below; it stands
until the owner objects. Built: `configOf`, `fetchMissing` and `RunIndex` of
[build.go](../../../internal/formats/rubygems/build.go). Test: unit `TestR_GEMS_020_AFirstBuildFetchesARemoteMembersVersions`.

Context: a remote member that stored no `versions` has to be asked once, or a new repository's first build lacks its gems. A build that a
pushed gem starts should wait for no upstream.

| Option | For | Against |
|---|---|---|
| (a) A run asks the members without `versions` only where it has no build of the same configuration: a first build, a reindex, a changed member list, setting, rule or claim (chosen) | A pushed gem is listed as fast as its members read; a remote that went online is still asked at once | A member whose upstream did not answer waits for a read, which asks it anyway |
| (b) Every run asks them | No read is needed | The gem somebody pushed to one member waits for another member's upstream |
| (c) No run asks them, a read alone does | One place | A new repository's first build lacks the gems of its remotes |

**Choice:** (a). A read brings the members' `versions` up to date itself and asks for the build at once when one appeared
(Q-GEMS-19940). **Applied in the spec:** R-GEMS-020.

### Q-GEMS-38880 · A build depends on the claims of its own repositories and the global ones

Status: **Decided by the development agent on 2026-12-31** (package SRF-GEMSREADWHOLE-1) — selected from the options below; it stands
until the owner objects. Built: `ClaimRepos` of [build.go](../../../internal/formats/rubygems/build.go), `RubyGemsClaimsFingerprint` of
[rubygems_build.sql](../../../internal/meta/postgres/queries/rubygems_build.sql). Tests: unit
`TestR_GEMS_020_TheClaimsOfABuildAreThoseOfItsRepositories`; integration `rubygemsvirtual`.

Context: a changed configuration makes a run read every remote member whole, since a name no build lists can come back. The first version of
a new name takes a claim in its repository, so it happens at every new gem.

| Option | For | Against |
|---|---|---|
| (a) The digest takes the claims of the repository, its nested ones and every member, and those of each RubyGems repository with a global claim (chosen) | A new gem elsewhere leaves the build current; the claims in effect in the virtual repository are exactly these (R-REPO-023) | Any claim of a repository that also holds a global one still counts |
| (b) The claims of every RubyGems repository | One number for all | A new name in any repository has every virtual repository, and every remote with rules, built from the beginning |
| (c) A record of every name a build kept away, so that a changed claim reads those alone | Less to read after a change that does concern the repository | A list as large as the upstream's names, for something that happens now and then |

**Choice:** (a). A member that is switched off counts, since its claims stay in effect. A change of the member list, a pattern, a pin or a
rule still reads the remote members whole. **Applied in the spec:** R-GEMS-020.

### Q-GEMS-38890 · The next build of pushes that follow each other waits as long as the last one took

Status: **Decided by the development agent on 2026-12-31** (package SRF-GEMBUILDBURST-1) — selected from the options below; it stands
until the owner objects. Built: `RunIndex` of [build.go](../../../internal/formats/rubygems/build.go), `BuildPause` of
[enqueue.go](../../../internal/formatdata/rubygems/enqueue.go), the column `took_ms` of
[00417_rubygems_build_took.sql](../../../internal/meta/postgres/migrations/00417_rubygems_build_took.sql). Tests: unit
`TestR_GEMS_020_ABuildFollowsTheLastOneAfterAsLongAsThatOneTook`; integration `rubygemsvirtual`.

Context: a changed gem enqueues the build at once (Q-GEMS-19940), and a build reads and writes files of the size of the whole index
(H-4841).

| Option | For | Against |
|---|---|---|
| (a) The pause is the length of the last build, at most `rubygems.virtual_index_interval` (chosen) | A small repository's build takes milliseconds, so a push there is built at once; a large one is built at most about half of the time | The gem pushed after a long build is listed after two of its lengths |
| (b) A fixed pause between two builds | One run per period whatever is pushed | A pipeline that pushes and installs waits, also where a build is cheap (Q-GEMS-19940 (b)) |
| (c) A setting for it | An administrator decides | A number nobody can know before the repository has grown |

**Choice:** (a). The length runs from the read of the members to the build's store; the fetch of a member's first `versions` before it is a
wait for its upstream and does not count. The run that comes too soon asks for the one that builds and ends, so no worker waits. A change
of the settings, the rules or the claims, a first build and a reindex do not wait. **Applied in the spec:** R-GEMS-020, Q-GEMS-19940.

### Q-GEMS-38900 · The tab Files marks the file of a platform yanked alone

Status: **Decided by the development agent on 2026-12-31** (package SRF-GEMYANKEDFILE-1) — selected from the options below; it stands
until the owner objects. Built: `rubygemsYankedFiles` of [rubygems-facts.ts](../../../web/src/app/views/packages/rubygems-facts.ts),
`yankedOf` of [deprecation-mark.ts](../../../web/src/app/shared/ui/deprecation-mark.ts). Tests: web unit `package-version.spec.ts`,
`rubygems-facts.spec.ts`, `deprecation-mark.spec.ts`; render `package-version-rubygems`.

Context: the version's metadata says which file is yanked beside files that are not (R-GEMS-024). Such a file leaves the index and stays
served (R-GEMS-012).

| Option | For | Against |
|---|---|---|
| (a) The mark **Yanked** of the version list under the file's name (chosen) | One look of a yank everywhere; the reader sees it where the download is | One more line in that file's cell |
| (b) A column for the state of a file | The state has a place of its own | Empty for nearly every version, and the narrow table has no room for it |
| (c) The file without its download | Nobody takes it by mistake | The file is served, and a `Gemfile.lock` may need it |

**Choice:** (a). The mark's tooltip and accessible name say what the yank does to the file: "Yanked: new installations do not pick this file;
it can still be downloaded." A version yanked whole carries the mark at its title and none at its files. **Applied in the spec:** R-GEMS-012,
R-GEMS-024.

### Q-GEMS-38910 · A remote's gem is keyed by its name as the upstream writes it

Status: **Decided by the development agent on 2026-12-31** (package SRF-GEMUNREADSPELLING-1) — selected from the options below; it stands
until the owner objects. Built: `keyOf` of [store.go](../../../internal/formats/rubygems/store.go), which every call asks that
addresses the rows of a repository of either class; a push and a yank reach a local repository alone and take its fold. Tests: unit
`TestR_GEMS_017_AnUnreadGemOfAnotherSpellingIsAVersionOfItsOwnName`, `TestR_GEMS_013_ACopyOfARemotesSpelling`,
`TestR_GEMS_024_AFileOfANameWithACapitalIsNamedInEveryClass`; integration `rubygemsremote`.

Context: a gem's name is its identity as written (R-GEMS-003), and a gem's rows are found by one key per repository, `name_fold`.

| Option | For | Against |
|---|---|---|
| (a) The name's fold in a local repository, the name as written in a remote (chosen) | Every `.gem` a remote stores has its version and its row, whichever spelling came first; the package row is keyed so already | Two keys: a caller asks `keyOf` with the repository's class |
| (b) The fold in both; the spelling of a `.gem` Quader read takes the row over | One key | A takeover moves another file's row, version and removal, and one of two gems stays without a version |
| (c) The name as written in both, and a unique index on the fold for a local | One key | A local's `409` would come from the database, after the checks that word it |

**Choice:** (a). A copy into a local repository finds the source's row by the source's key and writes the target's. A screen that names a
file by its path alone knows no class: it asks by both keys in one statement, and the file of the name as written answers. **Applied in the
spec:** R-GEMS-003, R-GEMS-017, Q-GEMS-6.

### Q-GEMS-38920 · A copy brings one build for a platform and a Ruby, and a push no second spelling of a platform

Status: **Decided by the development agent on 2026-12-31** (package SRF-GEMCOPYBUILDS-1) — selected from the options below; it stands
until the owner objects. Built: `respells` and `beside` of [pushed.go](../../../internal/formats/rubygems/pushed.go), `OnItemsCopied` of
[copy.go](../../../internal/formats/rubygems/copy.go). Tests: unit `TestR_GEMS_013_ACopyHoldsABuildOncePerPlatformAndRuby`,
`TestR_GEMS_010_AHeldPlatformInAnotherSpelling`.

Context: a local repository holds one build for a platform and a Ruby (Q-GEMS-5800). A copy keeps its source's file names, which may be an
address or the gem's own spelling of its platform (Q-GEMS-64); a push names a file by today's spelling.

| Option | For | Against |
|---|---|---|
| (a) The files of a copy are held to one build against each other; a push is held to the spellings of the live files too, a copy is not (chosen) | One rule for a build, whichever way it comes; an old gem that lists a platform in two spellings is copied whole | A version copied with two spellings keeps both |
| (b) A copy is held to the spellings too | One spelling of a platform in every local repository | A copy would refuse the second part of a version whose first part it took |
| (c) A copy renames its files to today's spelling | One name per platform | The name a lock file and the upstream's checksum line know is gone |

**Choice:** (a). A platform that names its Ruby (`x64-mingw-ucrt-3.2`) reads as the platform alone, as it does for RubyGems and for a yank of
one platform. A build at a content address stands beside its platform's own file. **Applied in the spec:** R-GEMS-010, R-GEMS-013.

### Q-GEMS-38930 · A run catches its replica up before it reads the repository and after it read the claims' digest

Status: **Decided by the development agent on 2026-12-31** (package SRF-GEMROUTINGSTALE-1) — selected from the options below; it stands
until the owner objects. Built: `readRepo` of [build.go](../../../internal/formats/rubygems/build.go), `ReadCurrent` of
[current.go](../../../internal/formats/indexbuild/current.go), `CatchUp` of [reader.go](../../../internal/repository/reader.go). Tests: unit `TestR_GEMS_020_ARunDecidesByTheClaimsItsBuildIsNamedAfter`; the
integration set `rubygemsvirtual` runs one replica and shows the build a claim asks for, not the catch-up.

Context: a change of the settings or the claims enqueues the build in its own transaction, and any replica may run it. The run reads the
repository and the claims that route a name from the replica's copies, which follow the change log within milliseconds with Valkey and
`cluster.epoch_poll_interval` without it (R-ARCH-018), and the digest of the claims, which names the build, from the database.

| Option | For | Against |
|---|---|---|
| (a) The run asks the change log for what was committed, before it reads the repository and again after the digest (chosen) | The change that asked for the run is in it; no name is decided by claims older than the digest, and a claim stored during the run has a run of its own, which finds another digest unless the claim is a global one of a repository outside the build and is withdrawn before the run ends ([H-5279](#h-5279--a-global-claim-made-and-withdrawn-during-one-run-leaves-names-out-of-the-index)) | Two short reads of the epochs per run |
| (b) The digest is taken from the replica's copy of the claims, the one the routing answers from | One read for both | The run of a changed claim on a replica that lags finds its build current, and the change waits for a read and the interval |
| (c) The build of a changed claim starts a few seconds later, as the evaluation of advisories does (Q-VULN-401) | Nothing to read | Every change waits, and a replica that lags longer is not covered |

**Choice:** (a). A replica that cannot read the change log fails the run, and the job tries again. **Applied in the spec:** R-GEMS-020.

### Q-GEMS-38940 · A reservation covers a gem's name in every spelling of case

Status: **Decided by the development agent on 2026-12-31** (package SRF-GEMRESERVEDFOLD-1) — selected from the options below; it stands
until the owner objects. Built: the descriptor's `Fold` (`names.Fold`, since
[Q-AUTHZ-66410](../authorization.md#q-authz-66410--a-reservation-and-an-owner-hold-for-every-spelling-a-format-takes-as-one-name)) and
`coveringPattern` of [reservation.go](../../../internal/authz/reservation.go). Tests: unit
`TestR_AUTHZ_018_AReservationDecidesTheFirstPublishUnderItsPattern`; integration `rubygemslocal`, "a reserved name in another spelling".

Context: a reservation names who may start a name in a local repository ([authorization.md](../authorization.md) R-AUTHZ-018 rule 1). A gem's
name is compared as written, and a local repository holds one spelling of it ignoring case (Q-GEMS-6), so whoever starts one spelling has
the name there.

| Option | For | Against |
|---|---|---|
| (a) In a local RubyGems repository a reservation covers every spelling its row stands for; the most specific decides, and of two that differ only by case the one that covers the name as written (chosen) | Who starts a name is decided once for all its spellings, on every road that asks the ownership check: a push, a deploy, a copy, a move | The format declares its key |
| (b) Every claim of the format ignores case | One rule for claims and reservations | A claim also routes names between a virtual repository's members, where `Rack` and `rack` of an upstream are two gems (Q-GEMS-38910) |
| (c) Reservations ignore case in every format | One line | Where two spellings are two packages, a reservation of a short prefix would refuse names it does not mean |

**Choice:** (a). The refusal is `403 name_reserved` with the reservation's pattern as it was written, and a name an owner starts belongs to
the reservation's owners. A claim without owners stays as written. **Applied in the spec:** R-GEMS-003,
[authorization.md](../authorization.md) R-AUTHZ-018.

### Q-GEMS-52540 · A version the gem writes with a hyphen is stored as its line reads

Status: **Decided by the development agent on 2027-01-01** (package SRF-GEMHYPHEN-1) — selected from the options below; it stands until
the owner objects.

Context: rubygems.org lists two files whose gem writes its version with a hyphen, `asciidoctor-reducer` `1.0.0-beta.1` and `1.0.0-rc.1`. A
line of the compact index ends its version at the first hyphen, so it reads as the version `1.0.0` and the last part `beta.1`, and so does
the path of the file. The specification in the gem reads as `1.0.0.pre.beta.1`, since RubyGems reads `-` as `.pre.` (R-GEMS-003).

*As what a remote records the file:*

| Option | For | Against |
|---|---|---|
| **(a) As the path and the line read: version `1.0.0`, last part `beta.1` (chosen)** | The reading of the index and of every place that decides on a path before a fill, so access, delivery rules and the vulnerability gate decide the same before and after it is stored; the row gives its own path | The pre-release stands as a file of the release; an advisory that names only the pre-release does not meet it |
| (b) As version `1.0.0-beta.1`, a pure gem | The version a person expects | `mswin32` and `beta.1` are one grammar, so no decision on a path can read it, and a rule typed for the shown version would never hold; two rows could claim one file name |
| (c) As `1.0.0.pre.beta.1`, the specification's string | What a push stores | The row no longer gives its own path |
| (d) Without a version | Smallest | Less than a gem Quader does not read has (Q-GEMS-2010) |
| (e) Refused | Nothing to build | Files the registry serves answer `502`; a mirror of the gem never completes |

*Where:*

| Option | For | Against |
|---|---|---|
| **(a) At a remote's fill alone (chosen)** | A pushed gem keeps `1.0.0.pre.beta.1`, its version as RubyGems reads it | The same gem pushed to a local and copied from a remote has two versions there, each with its own file name; a yank of the one does not reach the other's file |
| (b) In every class | One reading | A pushed gem would be listed as a file of another version |

**Choice:** (a) and (a). The path's version, a hyphen and its last part, read as a version, must be the specification's version, the gem must
be pure, and a last part that is a content address is no rest of a version. Name and bytes are held as for any file, and the row keeps the
specification as read.

```mermaid
flowchart LR
  P["path: acme-1.0.0-beta.1"] --> R["version 1.0.0,<br/>last part beta.1"]
  G["the gem's version:<br/>1.0.0.pre.beta.1"] --> E{"1.0.0-beta.1 read as<br/>a version is the gem's,<br/>and the gem is pure?"}
  R --> E
  E -- yes --> S["stored as a file of 1.0.0"]
  E -- no --> X["502 upstream_package_mismatch"]
```

**Applied in the spec:** R-GEMS-003, R-GEMS-004, R-GEMS-017, H-4974. Code: `hyphenated` and `listedAs` of
[hooks_remote.go](../../../internal/formats/rubygems/hooks_remote.go). Tests: unit
`TestR_GEMS_004_AVersionWrittenWithAHyphenIsStoredAsItsLineReads`; integration `rubygemsremote`, "a .gem whose version is written with a
hyphen".

### Q-GEMS-66970 · `info` answers the empty document for a gem `versions` still names

Status: **Decided by the development agent on 2027-01-01** (package SRF-GEMEMPTYINFO-1) — selected from the options below; it stands until
the owner objects.

Context: a build only appends to `versions` within a month (Q-GEMS-24). When nobody serves a gem any more, the file ends the gem with the
removal of its versions and goes on naming it until it is written anew.

| Option | For | Against |
|---|---|---|
| **(a) `info/<name>` answers `200` with the empty document for each name the endpoint's own `versions` lists and nobody serves, a name that left through a rule or a claim too (chosen)** | The two documents agree; the client says that the gem is not there; it tells nobody a name the same file does not show | The reason of a rule's refusal is not told to `gem` for such a name; the package's page keeps it |
| (b) `versions` is written anew at each such removal | One document to mend | Every client reads the whole file again after one yank |
| (c) `info/<name>` answers `404` for the name | No row to keep | The two documents disagree |

**Choice:** (a). It is held to the names the same endpoint's `versions` shows the same caller, so it names nothing that file does not. Local
repositories are not concerned: their two documents always agree. The build keeps the name's row with the member 0, and a run that writes
`versions` anew removes it in the transaction that stores the build; a remote with delivery rules keeps the rows of its names too. The
members are asked first, so a gem that is published again has its own `info` before the next build.

```mermaid
flowchart LR
  rq["GET info/&lt;name&gt;"] --> m{"served by<br/>a member?"}
  m -- yes --> own["the member's info"]
  m -- "no: a miss or<br/>a rule's refusal" --> n{"a row without a member, and<br/>the caller is sent versions<br/>as stored?"}
  m -- "the upstream fails" --> f["its failure"]
  n -- yes --> e["200, the empty document"]
  n -- no --> x["404 or the refusal"]
```

**Applied in the spec:** R-GEMS-020. Code: `handleInfoRoute` and `namedOnly` of [info.go](../../../internal/formats/rubygems/info.go),
`members` and `appendLine` of [build.go](../../../internal/formats/rubygems/build.go), `putBuildNames` of
[formatdata/rubygems/build.go](../../../internal/formatdata/rubygems/build.go). Tests: unit
[gone_test.go](../../../internal/formats/rubygems/gone_test.go); integration `rubygemsvirtual`, "a yank through the virtual repository" and
"a reindex writes the build anew"; end to end the yank of R-GEMS-022.

## What this does not cover

### H-4230 · `gem` keeps a reader's token in plain text in `~/.gemrc`

Component: the setup (R-GEMS-023). Subject: a person or CI job that installs with `gem` from a private repository. Live.
RubyGems sends credentials only from the source URL [V-doc], which `gem sources` writes to `~/.gemrc` and prints; any process that reads
the home directory or the command's output has the token. What makes it real: `gem` used on a shared machine or in a CI log. Bundler, the
guide's first path, keeps the token in its configuration or the environment.

### H-4232 · A version the upstream yanked stays resolvable from a remote that stored it

Component: the remote (R-GEMS-016). Subject: a version of a public gem a remote stored before the upstream yanked it. Live. RubyGems' index
has no yank flag, so a held line is offered to new resolutions too, not only to a lockfile; a gem yanked for malicious code keeps being
installable through the remote. What makes it real: a yank upstream for a security reason. The malware gate, advisories and delivery rules
decide; the owner's Q-REPO-494 keeps what the cache holds.

### H-4233 · A gem's signing certificate is shown, not judged

Component: signatures (R-GEMS-027). Subject: a signed gem. Live since GEMS-5. Trust follows the signer's key alone: the chain's
validity, expiry and the certificate's subject are read and shown, but a CA anchor cannot vouch for a RubyGems certificate, and an
administrator pastes the key, not the certificate. What makes it real: an organization that signs gems with certificates of an internal
CA and expects the CA to make them trusted.

### H-5041 · A repository's gate refuses every gem signed over SHA-1, and some have no newer release

Component: the signature check of a gem and the repository's gate (R-GEMS-027, Q-GEMS-68,
[signatures.md](../signatures.md) R-SIG-062). Subject: a gem signed by RubyGems before 2.7 in a repository that serves only artifacts with a
verified signature. Live since GEMS-5. Its signature is genuine and its algorithm not accepted, so no anchor makes it pass, the signer's
own key included: the download is refused with `not_checked`. For some of these gems, `pdf-inspector` 1.3.0 among them, no newer release
existed on 2026-12-24. The way is **Release for this repository** by a holder of `vulnerabilities:triage` (R-SIG-070), one version at a
time. What makes it real: the gate switched on over a remote of rubygems.org whose clients lock gems of 2017 and before.

### H-4234 · The month's recalculation of rubygems.org's `versions` costs one whole fetch

Component: the remote (R-GEMS-016). Subject: every remote of rubygems.org. Live. On the first refresh after the
upstream rewrites the file, the tail does not match and the engine fetches 25 MB; each virtual over the remote then writes its build anew,
and each Bundler client fetches it whole once. What makes it real: the first day of each month, about 25 MB per remote and per client.

### H-4235 · A large local repository's `versions` is fetched whole by each changed client

Component: the local's compact index (R-GEMS-005, Q-GEMS-16). Subject: a local repository read directly, not through a virtual. Live. A
rendered `versions` ignores `Range`, so after any change a client fetches it whole. What makes it real: a local of tens of thousands of gems
read directly by many clients; at a few hundred gems the file is a few kilobytes.

### H-4238 · A filtered `versions` is fetched whole after a new build, and on every run without a read set

Component: the filtered `versions` and `names` (R-GEMS-015, R-GEMS-020, Q-GEMS-28260). Live, narrowed on 2026-12-31:

| Subject | What is left |
|---|---|
| A caller from whom a virtual, or a remote with delivery rules, hides names; a client of an endpoint that exposes a part of one | `304` while the build is the same; after each new build the file is fetched whole, since its `state` is in the names' order |
| A caller without a read set: one on an endpoint whose exposure rule has a version range or leaves pre-releases out | The file is filtered while it is sent, without `ETag`, `Repr-Digest` or `Range`, and fetched whole on every run |
| A filtered file above an eighth of `cache.rendition_bytes` (32 MiB by default), or above 32 MiB | Kept by no replica: `304` while it is unchanged, else streamed whole, without a length and a `Repr-Digest` |
| The callers of one read set, after the memory guard had no room for one rendering of their file | For at most an hour, a cache entry's life, streamed as a larger file is, on that replica |

The client certificate's subject and a download link's have no read set either, and read no list of this format: the one reads ClamAV's
repository alone, the other one file.

What makes it real: hidden existence on a repository that includes rubygems.org's names (25 MB of `versions`). What would close the second:
the decision point stating such a rule as it states the others ([api-and-ui.md](../api-and-ui.md) Q-API-489).

### H-4239 · A `.gem` of a gem server without a compact index is stored unchecked

Component: the remote (R-GEMS-017, Q-GEMS-42). Subject: a remote whose upstream has no info file for a gem, such as a static index written
by `gem generate_index` without the compact index, or whose line names no checksum. Live since GEMS-6. The `.gem` is filled and served
held to nothing but the upstream's TLS; it carries `gem.unchecked`, and Bundler, which then has no checksum either, installs it. What makes
it real: a private gem server that serves only the classic index, or a compromised one. A remote of rubygems.org names every checksum.
A `.gem` that Quader does not read either is known by its path alone
([H-5024](#h-5024--a-gem-a-remote-stored-unread-is-a-version-without-facts)).

### H-4841 · A build over a very large upstream takes more memory than a default worker has

Component: the job `rubygems-index` (R-GEMS-020, Q-GEMS-57). Subject: a worker of 1536 MiB, the chart's default, whose heap gate
closes at about 1.0 GiB, that builds the index of a virtual repository or a remote with rules. The job holds the versions of every
name in memory, those of the last build and of this run; it writes its files gem by gem and charges what it holds (Q-GEMS-38490).
Not measured since: its charges come to some 0.35 GiB for rubygems.org's 1.9 million versions and to twice that for a run that reads
every member anew beside the last build; the run measured on 2026-12-23, which still held the lists of the specs files, took about
0.9 GiB of heap for 1.8 million versions. Live for a remote of rubygems.org as a tight fit: beside another job's memory on the worker
the build finds no room and its attempt ends, five attempts a job, while the last build stays served. What makes it worse: an upstream
that lists several million versions, by growth or on purpose; its build then reaches the heap gate alone and does not end.

### H-4973 · A gem whose name ends in a version and a platform is neither stored nor proxied

Component: the name rule (R-GEMS-003, Q-GEMS-60, Q-GEMS-63). Subject: a gem whose file name reads as another gem's. Live since
SRL-GEMNAMES-1; the second and the third form since SRF-GEMPLATFORM-1:

- `foo-1.0-universal-darwin` in version `20`, which reads as `foo` 1.0 on `universal-darwin-20`;
- `foo-1.0` in a version of eight or more digits, such as `20261224`, which reads as `foo` 1.0 at a content address;
- `foo-1.0-x64-mingw-ucrt` in version `3.2`, which reads as `foo` 1.0 for Windows and that Ruby.

A push answers `422`; a remote answers `404` where the upstream has a gem `foo` without that file, `502` otherwise. No file rubygems.org
listed on 2026-12-24 is one. What makes it real: an internal gem named so; it needs another name.

### H-4974 · A few files of rubygems.org have no path in a remote

Component: the remote (R-GEMS-002, R-GEMS-003, Q-GEMS-63). Subject: 64 of the 1,893,353 files rubygems.org listed on 2026-12-24, of ten
gems, `libnotify` and the gems of Rubinius most of them. Live since GEMS-6, for these files alone since SRF-GEMPLATFORM-1. Their last part
holds a part that begins with a digit and is no platform of today: `universal-rubinius-1.2`, `universal-ruby-1.8.7`, `java-17`, `1.1.1`,
`universal-.net-2.0`. 62 names read as another gem's, 2 as none.

Such a file answers `404`, or `502` where the file is fetched; a mirror pass leaves them out. What makes it real: a build that needs one of
them.

`asciidoctor-reducer` `1.0.0-beta.1` and `1.0.0-rc.1`, versions listed with a hyphen, have a path: they stand as files of the version
`1.0.0` with the last parts `beta.1` and `rc.1` (Q-GEMS-52540). A finding, a block or a rule of `1.0.0` covers them; an advisory or a rule
for the pre-release alone does not.

### H-5016 · Two platforms RubyGems does not know are one in a local repository

Component: the name of a pushed file (R-GEMS-003, Q-GEMS-5800). Subject: a gem built for two platforms whose operating system RubyGems does
not know. Live since GEMS-4. RubyGems reads `x86_64-windows` and `x86_64-netbsd` both as `x86_64-unknown`, so the second `.gem` of a version
answers `409`. What makes it real: a team that builds for two such systems on one processor; it needs a version for each.

### H-5279 · A global claim made and withdrawn during one run leaves names out of the index

A run decides each name by the claims its replica holds at that moment. A global claim of a repository that is no member, stored after the
run read the claims' digest and withdrawn before the run ends, leaves the digest as it was. The names decided in between stay out of
`versions` and `names` until a member changes them, the configuration changes or the index is rebuilt (R-REPO-016). Their `info` and their
files are served throughout (Q-GEMS-54).

### H-5024 · A gem a remote stored unread is a version without facts

Component: the remote (R-GEMS-017, Q-GEMS-2010). Subject: a `.gem` outside the bounds or the grammar of R-GEMS-004, stored with `gem.unread`.
Live since GEMS-6; of 877 gems read on 2026-12-24 none is one. Its version is the one its path names, and a block holds for it. What Quader
does not know of it stays unknown: its licence, its dependencies and its Ruby, so its page has none of them, it stands in no gem's **Used
by**, and its runtime is not graded. `info` does not keep its line once the upstream drops it, and no copy takes it. One case has no
version: a `.gem` stored before 2026-12-26 that the reader still refuses, until its cached file is deleted and fetched again. The task
`describe` reads an unread gem again once per release and after a change of the
limits ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)),
so one the reader takes by then gets all of it. What makes it real: an upstream whose gems the reader refuses. The property `gem.unread` finds them.
