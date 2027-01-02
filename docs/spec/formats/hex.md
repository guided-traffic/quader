# Hex repositories

Status: specified on 2026-12-20, the owner's order of that day ("CRAN, Editor-Erweiterungen und Hex so einplanen"; Hex built after
Conan, after the open security gaps of the following week, after CRAN and the editor extensions). Built: the leaves of the term formats
(HEX-2, 2026-12-21: R-HEX-005's term reader, R-HEX-008's encoder and decoder), the leaf of the registry (HEX-4, 2026-12-21:
R-HEX-004's messages and signature, R-HEX-016's verification), the platform's keys for a remote (HEX-1, 2026-12-21: R-HEX-006 in
part), the class local (HEX-6 and HEX-7, 2026-12-21: R-HEX-007 to R-HEX-015), the class remote (HEX-8, 2026-12-21: R-HEX-016, R-HEX-017; HEX-9,
2026-12-21: R-HEX-018), what the scanners, the cleanup and an endpoint know of both (HEX-11, 2026-12-21: R-HEX-024 to R-HEX-026) and the
class virtual (HEX-10, 2026-12-21: R-HEX-019, R-HEX-020) and a remote's following of a release the upstream replaced and of a change of
its keys (HEX-REPLACE, 2026-12-21: R-HEX-016, R-HEX-017) and the signed registry resources kept by their input (HEX-CACHE, 2026-12-21:
R-HEX-012); the rest is not built. Every requirement names the package of
[hex-plan.md](../../projektplan/plans/hex-plan.md) that builds it (`HEX-<n>`); one package changes the
platform (HEX-1: a remote repository of a format that declares it gets a signing key, R-HEX-006), and the plan's table says why. Facts
marked [V] were read in the code at `d489f5349` (2026-12-20).

This page specifies how Quader serves the packages of the BEAM languages (Elixir, Erlang, Gleam) to Mix and rebar3: the format `hex` with
the classes `local`, `remote` and `virtual`; the Hex repository of registry v2 (the signed, gzipped Protocol Buffers resources `names`,
`versions` and `packages/<name>`, the tarballs below `tarballs/`); the signing key each Quader repository signs its registry with and
that the client is told to trust; the part of the Hex HTTP API that `mix hex.publish`, `mix hex.retire` and `mix hex.info` call; how a
remote reads and verifies hex.pm; how a virtual repository merges its members per version; the screens, the setup and the tests.
Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the virtual resolution, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-019 to R-REPO-023) |
| Remote request path, periods, the negative cache, integrity against announced digests, presets, the upstream test, the shadowing check, mirrors, a version the upstream no longer offers, the signing keys of a repository | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-041, R-REPO-048, R-REPO-051, R-REPO-062, R-REPO-079, R-REPO-080) |
| Ingestion, raw deploy, copy and move, the trash can, quotas | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-022, R-STOR-071) |
| Credentials, the 401 challenge, sealed secrets | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002), [architecture.md](../architecture.md) (R-ARCH-021) |
| Actions, name patterns, the cache fill, virtual repositories, hidden existence, visibility | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-033) |
| Yanked versions, the dependencies of a version, client setup, guides, the connection test, hashes as details | [api-and-ui.md](../api-and-ui.md) (R-API-085, R-API-086, R-UI-049, R-UI-283, R-UI-288) |
| Format contract, kit, untrusted input, the route table | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-028) |
| Endpoint exposure | [endpoints.md](../endpoints.md) (R-EP-012, R-EP-018) |
| Advisories, internal names, the runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-009, R-VULN-010, R-VULN-017, R-VULN-056) |
| The malware gate, signatures, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-044), [bastion.md](../bastion.md) (R-BAS-019) |

Covers: [features/formats/hex.md](../../features/formats/hex.md) (`PKG-HEX-*`); `PKG-HEX-006` is deferred ([Deferred](#deferred)).

External references, normative wherever this page does not say otherwise: the [Hex specifications](https://github.com/hexpm/specifications)
(cited below as "the specifications": `registry-v2.md`, `registry-signing-keys.md`, `registry/*.proto`, `package_tarball.md`,
`package_metadata.md`, `endpoints.md`), read at commit `714275f357d5` (2026-12-16); the Hex client for Mix
([hexpm/hex](https://github.com/hexpm/hex)) and the library it vendors ([hexpm/hex_core](https://github.com/hexpm/hex_core)).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/hex/<p>/<r>` *(example)*: what the client takes as the repository's URL; every registry resource and tarball is below it |
| `<api>` | `<repo>/api`: what `HEX_API_URL` names for a publish; every API route is below it |
| `<p>/<r>` | The project key and the repository key; `hex-local`, `hex-remote`, `hex-all` are example keys of the three classes |
| `<name>`, `<version>` | A package name and a version as Hex writes them: `jason`, `1.4.4` |

"The client" is Mix with the Hex client 2.8.0 unless rebar3 is named. "hex.pm" is the public repository `https://repo.hex.pm` and its API
`https://hex.pm/api`.

Tags: [V] read in this repository's code at `d489f5349`; [V-doc] read on 2026-12-20 in the source of the Hex client 2.8.0 (tag `v2.8.0`
of hexpm/hex, commit `a0e90d9519ae`, 2026-12-07: `lib/hex/{state,repo,auth,update_checker}.ex`, `lib/hex/registry/server.ex`,
`lib/hex/remote_converger.ex`, `lib/hex/utils.ex`, `lib/mix/tasks/hex.{repo,publish,build,info,search,audit}.ex`), of hex_core 0.22.0
(the version Hex 2.8.0 vendors, commit `e15d3a2e3ad6`: `src/{hex_core,hex_repo,hex_registry,hex_api,hex_api_release,hex_api_oauth,hex_cli_auth,hex_tarball}.erl`),
of rebar3 3.28.1 (commit `bb0f19329970`: `apps/rebar/src/{rebar_hex_repos,rebar_pkg_resource,rebar_state}.erl`,
`apps/rebar/src/vendored/r3_hex_core.erl`) and 3.27.0 (`619df55d9dab`, the diff of its vendored hex_core), of rebar3_hex 7.5.1
(`src/rebar3_hex_{publish,client}.erl`), of Gleam 1.19.2 (`compiler-core/src/hex.rs`, `hexpm/src/lib.rs`, `compiler-cli/src/hex/auth.rs`),
of the specifications as above and of hex.pm's server at `288b29d6f772` (`lib/hexpm/repository/{package,release_retirement}.ex`, its
name rule and its retirement's rule); [V-live] one
request to hex.pm, builds.hex.pm, OSV or endoflife.date on 2026-12-20; [V-run] Mix 1.20.5 with Hex 2.8.0 on Erlang/OTP 29.2 in
`elixir:1.20.5-otp-29-slim` and rebar3 3.28.1 (its release escript) in `erlang:29.2-slim`, both `linux/arm64`, run on 2026-12-20 against a
stand-in repository that signed its registry with an RSA key of its own, served the API routes this page names and logged every request;
[I] inferred, proven by the test the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| Mix's dependency resolution reads `packages/<name>` of each dependency and `tarballs/<name>-<version>.tar` of each version it fetches; it reads neither `names` nor `versions`; an optional dependency's `packages/<name>` is read too, and its `404` is a warning ("Failed to fetch record for decimal from registry") | [V-run] | R-HEX-004, R-HEX-012 |
| The client checks a `packages/<name>`: gunzip, decode `Signed`, verify the signature with the repository's configured public key (RSA, SHA-512, PKCS#1 v1.5, the field `signature`) or, for a repository configured with root keys, the `signatures` entries through the key lists, then decode `Package` and compare its `name` with the name asked for and its `repository` with the name the client configured the repository under | [V-doc] `hex_registry.erl`, `hex_repo.erl`; [V-run] | R-HEX-004, R-HEX-006, Q-HEX-6 |
| A repository configured with one public key is verified with that key alone; the client reads no key list and no `x-hex-freshness` header of it (the stand-in served neither and Mix and rebar3 accepted its files) | [V-doc] `registry-signing-keys.md`; [V-run] | R-HEX-006, Q-HEX-3 |
| `mix hex.repo set hexpm --url <url> --public-key <file> --no-oauth-exchange` stores the URL, the key's text and `oauth_exchange => false` for `hexpm` in `~/.hex/hex.config`; configuring `hexpm` with a key drops hex.pm's root keys | [V-run]; [V-doc] `hex.repo.ex`, `repo.ex` | R-HEX-022 |
| `HEX_REPOS_KEY` is the key of the repository `hexpm` alone; Mix sends it as `Authorization: <key>` without a scheme on every request below the repository URL but `installs/hex-1.x.csv`; set to the empty string it sends `Authorization: ` with an empty value | [V-doc] `state.ex`, `repo.ex`; [V-run] | R-HEX-007, Q-HEX-8 |
| Without `--no-oauth-exchange` (the default for the repository `hexpm`) Mix trades the repository key before its first request: `POST <api_url>/oauth/token`, `Content-Type: application/vnd.hex+erlang`, the key as `client_secret`; `api_url` is `https://hex.pm/api` unless `HEX_API_URL` names another; a failed exchange stops the resolution with "Failed to exchange API key for OAuth token" | [V-doc] `repo.ex`, `hex_cli_auth.erl`, `hex_api_oauth.erl`; [V-run] with `HEX_API_URL` at the stand-in | R-HEX-007, Q-HEX-9, H-4450 |
| `HEX_MIRROR` and `HEX_TRUSTED_MIRROR` keep hex.pm's root keys for `hexpm`: Mix 2.8.0 then asks the mirror for `keys/intermediate` and stops: "A mirror has to serve the key lists and the freshness header of the repository" | [V-run] | Q-HEX-2, Q-HEX-33 |
| rebar3 3.28.1 with `HEX_MIRROR` sets `repo_verify` and `repo_verify_origin` to false: it fetches from the mirror and checks no signature | [V-doc] `rebar_hex_repos.erl`; [V-run] | Q-HEX-33, H-4454 |
| The update check of Mix reads `<hexpm url>/installs/hex-1.x.csv` without a credential, once in 24 hours; a failure prints "Failed to check for new Hex version" and the status; an empty body is "no newer version" | [V-doc] `update_checker.ex`, `repo.ex` `find_new_version_from_csv`; [V-run] | R-HEX-009 |
| A registry resource answered with an `ETag` is asked again with `If-None-Match`, and a `304` is used from the cache | [V-run] | R-HEX-004 |
| rebar3 3.28.1 takes a tarball's `200` only with an `etag` header: without one it fails with "Request for package … failed: status code 200" | [V-doc] `rebar_pkg_resource.erl`; [V-run] | R-HEX-004, Q-HEX-16 |
| `mix.lock` records each package as `{:hex, :<name>, "<version>", "<inner checksum>", [<build tools>], [<deps>], "hexpm", "<outer checksum>"}`; `rebar.lock` records `pkg_hash` (inner) and `pkg_hash_ext` (outer); each is checked at a later fetch | [V-run] | R-HEX-005, R-HEX-017 |
| `mix hex.publish package --yes` sends one `POST <api>/packages/<name>/releases?replace=false` with the tarball as the body, `Content-Type: application/octet-stream`, `Expect: 100-continue`, `Accept: application/vnd.hex+erlang` and `Authorization: <HEX_API_KEY>`; without `--yes` it first sends `GET <api>/repos/hexpm/packages/<name>` without a credential and, on a `404`, `GET <api>/users/me` with it | [V-run]; [V-doc] `hex.publish.ex`, `hex_api_release.erl` | R-HEX-010, R-HEX-015 |
| The client decodes an API answer only when its `Content-Type` is `application/vnd.hex+erlang` (the Erlang external term format, read by a safe decoder); any other body is shown as the status's phrase; a `422` body `{"message", "errors"}` is printed as "Validation error(s)" and each error | [V-doc] `hex_api.erl`, `utils.ex`; [V-run] | R-HEX-008 |
| After a publish Mix prints "Package published to <html_url or url> (<outer checksum>)" from the answer | [V-run] | R-HEX-010 |
| `mix hex.publish` (package and docs) needs ExDoc and sends `POST <api>/packages/<name>/releases/<version>/docs` after the release; `mix hex.docs fetch` reads `<repo>/docs/<name>-<version>.tar.gz` with the repository key | [V-doc] `hex.publish.ex`; [V-run] | R-HEX-013 |
| `mix hex.retire <name> <version> <reason> --message <text>` sends `POST <api>/packages/<name>/releases/<version>/retire` with a term body; `--unretire` sends `DELETE` to the same path; `mix hex.publish --revert <version>` sends `DELETE <api>/packages/<name>/releases/<version>` | [V-run] | R-HEX-014 |
| `mix hex.info <name>` reads `GET <api>/packages/<name>` and prints `meta.description`, `releases`, `retirements`, `configs["mix.exs"]` and `downloads` | [V-doc] `hex.info.ex`; [V-run] | R-HEX-015 |
| `mix hex.owner list` reads `GET <api>/packages/<name>/owners`; `mix hex.search` searches hexdocs.pm, not a repository | [V-run]; [V-doc] `hex.search.ex` | Q-HEX-20 |
| `mix deps.get`, `mix hex.outdated` and `mix hex.audit` print a version's `advisories` and `retired` status from `packages/<name>`; `mix hex.audit` exits non-zero when a locked version has either | [V-doc] `remote_converger.ex`, `hex.audit.ex` | R-HEX-024 |
| rebar3 3.28.1 forces the URL of a repository named `hexpm` to `rebar_packages_cdn` (default `https://repo.hex.pm`); a `{repos, [...]}` entry for `hexpm` is merged over hex_core's defaults, so `repo_public_key` with `repo_root_keys => undefined` verifies with one key; `HEX_REPOS_KEY` is sent as `Authorization: <key>` and is not traded | [V-doc] `rebar_hex_repos.erl`, `rebar_state.erl`; [V-run] | R-HEX-022, Q-HEX-32 |
| rebar3 3.27.0, the version `erlang:29.2-slim` ships, vendors a hex_core without root keys; 3.28.1 vendors the one of this page | [V-doc] the diff of the two tags | R-HEX-021 |
| Gleam 1.19.2 reads `https://repo.hex.pm/` and `https://hex.pm/api/` from constants and verifies with hex.pm's RSA key compiled in; it reads no variable for another repository | [V-doc] `hexpm/src/lib.rs`, `compiler-core/src/hex.rs` | R-HEX-021 |
| A package name is 2 to 63 bytes of `\A[a-z][a-z0-9_]*\z` and does not end with `_` (hex.pm's server) | [V-doc] hex.pm `package.ex` | R-HEX-003 |
| hex.pm refuses 107 reserved names for a new package; it still lists 17 names of an older rule (`addressBook`, `yEnc`, `wax_`, `t__`) and 3 reserved ones (`elixirc`, `search`, `stats`) among 23,947; every one of its 190,005 versions is read by Elixir's `Version` and has no build metadata | [V-doc] hex.pm `package.ex`; [V-live] `versions` on 2026-12-21 | R-HEX-003 |
| hex.pm refuses a release's version with build metadata or a pre-release over 64 bytes, and a requirement over 255 bytes or with `!=` | [V-doc] hex.pm `lib/hexpm/ecto/{version,changeset}.ex`, `requirement.ex` | R-HEX-003 |
| Hex 2.8.0 resolves with hex_solver 0.3.2: its requirement reader is Elixir's without `!=` and `!`; a range admits a pre-release and the solver prefers releases (`Version.prioritize/2`) | [V-doc] `lib/hex/solver/{requirement,constraints/range,constraints/version}.ex`; [V-run] ten cases on 2026-12-21 ([Q-HEX-80](#q-hex-80--a-range-is-read-by-the-order-alone-as-mixs-solver-reads-it)) | R-HEX-003, R-HEX-024, R-HEX-025 |
| hex.pm's `packages/jason`: 2,275 bytes gzipped, 2,851 decoded; `Signed` with the RSA `signature` (256 bytes) and one `signatures` entry (ECDSA, key id `3a82e611…`); `Package` with `name` "jason", `repository` "hexpm", 20 releases with the fields 1, 2, 3, 5 and 7; `Cache-Control: public, max-age=3600`; `x-hex-freshness: expires=…; key=…; sig=…` about 23 hours ahead | [V-live] | R-HEX-016, Q-HEX-21 |
| hex.pm's `names` 390,492 bytes gzipped (682,731 decoded), `versions` 409,402 (1,818,760), both with `x-hex-freshness`; `keys/intermediate` 775 bytes, `keys/signing` 418; `public_key` hex.pm's RSA key of 2,048 bits (the one Gleam compiles in) | [V-live] | R-HEX-016, R-HEX-018 |
| hex.pm's `tarballs/jason-1.4.4.tar`: 26,112 bytes, `Cache-Control: max-age=604800`; its outer SHA-256 `c5eb0cab…` and its `CHECKSUM` `B9226785…` are the two checksums Mix wrote into `mix.lock` | [V-live]; [V-run] | R-HEX-005, R-HEX-017 |
| OSV's `ecosystems.txt` names `Hex`; `Hex/all.zip` was 1,509,436 bytes with 553 records (427 of the EEF's CNA, 126 GitHub advisories, 2 withdrawn) over 131 package names, and 1,518,096 bytes with 556 records on 2026-12-21; 464 `affected` entries carry no `package` (ranges of a source repository, for Erlang/OTP itself); `purl` `pkg:hex/<name>`, ranges `SEMVER` | [V-live] | R-HEX-024, Q-HEX-34 |
| `builds.hex.pm/installs/hex-1.x.csv` lists the Hex client's releases with a SHA-512 and the Elixir versions each supports (2.8.0 for Elixir 1.12.0 and later) | [V-live] | R-HEX-027 |

## The format

### R-HEX-001 · The Hex format and its descriptor
Priority: **P2** · Covers: PKG-HEX-001

Status: **Built in part** (2026-12-21, package HEX-6): the format `hex` with the class local, its descriptor with every fact known
before a remote exists, [format.go](../../../internal/formats/hex/format.go), and `Yanker`, `ItemsCopier` and `ItemsRestorer` (package HEX-7);
package HEX-8: the class remote and its facts, [remote.go](../../../internal/formats/hex/remote.go); package HEX-11: the OSV ecosystem,
`VersionLiner`, `DependencyRanges` and `Exposure`; package HEX-10: the class virtual, [virtual.go](../../../internal/formats/hex/virtual.go);
kit `TestR_HEX_001_Conformance` of the three classes. The preset's connection test comes with HEX-9; package HEX-12: the clients Mix and
rebar3, the setup and the README as wiki content (`Facts.Wiki`, Q-HEX-121).

- **The format** `hex` (Q-HEX-1): repositories of the classes `local`, `remote` and `virtual`, served at `/api/hex/<p>/<r>/`, for Mix
  with the Hex client and for rebar3 (Q-HEX-30). Every class is a Hex repository a client configures as its `hexpm` (Q-HEX-6).
- **The descriptor** declares: the display name **Hex**; the OSV ecosystem `Hex` (R-HEX-024); signing keys of the kind `rsa` with the
  rotation `announce`, for the remote class too (R-HEX-006, Q-HEX-4); the route kinds of R-HEX-002; the authentication scheme `bare` on
  every route (R-HEX-007); the preset `hex-pm` and the connection test's probe of `names` (R-HEX-018); `ChecksumAlwaysVerified` and the
  digest a remote announces before a tarball's fetch (R-HEX-017); a `RawDeployer` and a `ScreenPublisher` (R-HEX-011); a `Yanker`
  (R-HEX-014); `VersionLiner`, `DependencyRanges`, `Exposure` (R-HEX-024, R-HEX-025); no runtime (Q-HEX-35); the probe of R-REPO-065,
  a `HEAD` of a tarball (R-HEX-017); the Bastion's error shape `erlang-term` (Q-HEX-8120).
- **The package and its versions**: a package is a Hex name (R-HEX-003); a version is one release and one tarball.

Acceptance criteria:

- Kit `TestR_HEX_001_Conformance`: the descriptor, the three classes, every route of R-HEX-002 answered in each class.

### R-HEX-002 · The repository URL, the client's repository name and the routes
Priority: **P2** · Covers: PKG-HEX-002

Status: **Built** (2026-12-21, packages HEX-6 to HEX-8, HEX-10): every route declared, [routes.go](../../../internal/formats/hex/routes.go), and answered by the
class local; integration `TestR_HEX_006_To_R_HEX_012_ALocalRepository` ([repository_test.go](../../../test/integration/hexlocal/repository_test.go)); the reads on a
remote, [remote_serve.go](../../../internal/formats/hex/remote_serve.go), whose writes answer `405`; a virtual (R-HEX-019, R-HEX-020). The API's reads are `Volatile`, not `Computed` (Q-HEX-58).

| Method and path below `<repo>/` | Kind | Classes | Answer |
|---|---|---|---|
| `GET`, `HEAD` `names` | Metadata | all | The `Names` resource (R-HEX-012) |
| `GET`, `HEAD` `versions` | Metadata | all | The `Versions` resource (R-HEX-012) |
| `GET`, `HEAD` `packages/<name>` | Metadata | all | The `Package` resource (R-HEX-012, R-HEX-016, R-HEX-019) |
| `GET`, `HEAD` `tarballs/<name>-<version>.tar` | Download | all | The tarball (R-HEX-005, R-HEX-017) |
| `GET`, `HEAD` `docs/<name>-<version>.tar.gz` | Download | all | The documentation tarball (R-HEX-013) |
| `GET`, `HEAD` `public_key` | Computed | all | The repository's primary public key, PEM (R-HEX-006) |
| `GET`, `HEAD` `installs/hex-1.x.csv` | Computed, a constant answer | all | An empty `200`, to every caller (R-HEX-009) |
| `POST` `api/packages/<name>/releases` | Upload | local, virtual | A publish (R-HEX-010) |
| `GET` `api/packages/<name>/releases/<version>` | Volatile | all | One release's information (R-HEX-015, Q-HEX-64) |
| `DELETE` `api/packages/<name>/releases/<version>` | Delete | local, virtual | A revert (R-HEX-014) |
| `POST`, `DELETE` `api/packages/<name>/releases/<version>/retire` | Admin | local, virtual | Retire, unretire (R-HEX-014) |
| `POST`, `DELETE` `api/packages/<name>/releases/<version>/docs` | Upload; Delete | local, virtual | The documentation of a release (R-HEX-013) |
| `GET` `api/packages/<name>`, `GET` `api/repos/hexpm/packages/<name>` | Volatile | all | The package's information (R-HEX-015) |
| `GET` `api/users/me` | Volatile | all | The caller (R-HEX-015) |

- **The client's name for the repository is `hexpm`** (Q-HEX-6): the setup replaces the client's default repository with the Quader
  repository (R-HEX-022), so a dependency without `repo:` resolves through Quader, and a client uses one Quader repository; a virtual
  repository joins locals and remotes behind that one URL (R-HEX-019).
- **Every other path** below `<repo>/` answers `404`, below `<repo>/api/` with R-HEX-008's term body, and refuses a token sent without a
  scheme with `401` (R-HEX-007). Not served: `keys/intermediate` and `keys/signing` (Q-HEX-3), `repos/<org>/…` (Q-HEX-27),
  `policies/<name>`, the dependency policies of an organization that `HEX_POLICY` names (Deferred), `api/oauth/token` (Q-HEX-9), the API's
  owners, search, keys, organizations and `publish` (Q-HEX-20).
- The raw path `/files/<p>/<r>/…` serves the stored tarballs and documentation read-only and takes a deploy at
  `tarballs/<name>-<version>.tar` alone (R-HEX-011).
- The reindex of R-REPO-016 answers `405` for the format: every resource is rendered from rows (Q-HEX-16; PKG-HEX-015's recalculation).

Acceptance criteria:

- Integration (`hexlocal`): each route answers its kind; `tarballs/jason-1.4.4.tar` reaches the download handler and
  `tarballs/jason-1.4.4.tgz` answers `404`; `keys/intermediate` and `repos/acme/packages/x` answer `404`; the reindex `405`.

### R-HEX-003 · Package names, versions and requirements
Priority: **P2** · Covers: quader-only

Status: **Partly built** (HEX-3: the rules, [hexver](../../../internal/formats/hex/hexver/hexver.go), unit `TestR_HEX_003_*`; the `422`
of a publish and a deploy and the `404` of a route are package HEX-6's).

- **A new name** (Q-HEX-15, Q-HEX-52) is hex.pm's rule: 2 to 63 bytes of `[a-z][a-z0-9_]*`, not ending with `_`, and none of hex.pm's 107
  reserved names (`elixir`, `kernel`, `rebar3`, `con`, `www`, …) [V-doc]. A publish or a deploy of any other name answers `422`.
- **A name already published** may be of hex.pm's older rule, upper-case letters and a `_` at the end included (`addressBook`, `wax_`;
  17 of hex.pm's 23,947 names [V-live 2026-12-21]): a route and a remote read `[a-z][a-zA-Z0-9_]*` of 2 to 63 bytes (Q-HEX-53); a route
  with another name answers `404`. Names are compared as written.
- **An application's name** (`app` of a release and of each dependency, Q-HEX-23620) is 1 to 255 bytes: a letter, then letters, digits, `_`,
  `-`, `.` and `@`. Without an `app` the application has the package's name. A publish or a deploy of a tarball with another `app`, its
  own or a dependency's, answers `422` with a sentence that names the field; a remote leaves such an `app` out and lists the release.
- **A version** is a Semantic Version 2.0 as Elixir's `Version` reads it ([package_metadata.md](https://github.com/hexpm/specifications/blob/main/package_metadata.md)):
  `<major>.<minor>.<patch>` of at most 14 digits each, an optional pre-release after `-` and build metadata after `+`. Versions are
  ordered by Elixir's `Version.compare`: the three numbers, a pre-release before its release, pre-release identifiers one by one, a
  number before text, numbers by value, text by bytes; build metadata does not order. **A release's version** carries no build metadata
  and a pre-release of at most 64 bytes (hex.pm's rule, Q-HEX-50), so no two releases of a package differ in build metadata alone.
- **A requirement** is Elixir's `Version.Requirement`: comparisons `==`, `>`, `>=`, `<`, `<=` and `~>` joined by `and` and `or`, `and`
  binding first, `==` when no operator is written; at most 255 bytes; `!=` and `!` refused (Q-HEX-51). `~> 1.4` admits `>= 1.4.0 and
  < 2.0.0`, `~> 1.4.2` admits `>= 1.4.2 and < 1.5.0`, and neither a pre-release of its upper bound. With Hex's `allow_pre: false` a
  `>`, `>=` or `~>` admits a pre-release only when its own operand is one; `==`, `<` and `<=` decide by the order alone (Elixir's
  `match_op?/3`).
- The leaf `internal/formats/hex/hexver` holds the name rules, the version, the order, hex.pm's sort key and the requirement; nothing
  else in the format parses them.

Acceptance criteria:

- Unit (`hex/hexver`): Elixir 1.20.5's own cases of `Version.parse`, `Version.compare`, `Version.parse_requirement` and `Version.match?`
  (`version_test.exs` at `v1.20.5`) and cases beyond them, 305 lines with Elixir's recorded verdict; `~>` with two and three parts;
  `and`/`or`; a pre-release admitted and not; `!=` and a requirement past 255 bytes; a release's version with build metadata; a name of
  1, 2, 63 and 64 bytes, with an upper-case letter, ending with `_`, reserved, and hex.pm's older names.

### R-HEX-004 · The registry resources
Priority: **P2** · Covers: PKG-HEX-003

Status: **Built** (HEX-4: the messages, the signature with one key and the verification, [registry](../../../internal/formats/hex/registry/registry.go),
unit `TestR_HEX_004_*`; 2026-12-21, package HEX-6: the answers, their headers and the bound of what Quader renders, [render.go](../../../internal/formats/hex/render.go),
unit `TestR_HEX_012_*`, integration `hexlocal`).

- **Encoding** (the specifications' `registry-v2.md` and `registry/*.proto`): each of `names`, `versions` and `packages/<name>` is a
  `Signed` message (`payload` = 1, `signature` = 2) whose payload is a `Names`, `Versions` or `Package` message, gzip-compressed.
  `signature` is the RSA signature (PKCS#1 v1.5) of the payload's SHA-512 by the repository's primary key (R-HEX-006); the field
  `signatures` (3) is not written (Q-HEX-3).
- **`Package`**: `name`, `repository` = `hexpm` (Q-HEX-6) and per release `version`, `inner_checksum` (32 bytes), `outer_checksum` (32
  bytes), `dependencies` (each `package`, `requirement`, `optional` when true, `app` when it differs from the name; no `repository`,
  Q-HEX-7), `retired` (R-HEX-014), `advisory_indexes` into the package's `advisories` (R-HEX-024) and `published_at` (seconds and nanos
  of the release's creation in Quader). Releases are written in R-HEX-003's order, oldest first.
- **`Names`**: `repository` = `hexpm` and each package with `updated_at` (the newest change of its releases); **`Versions`**:
  `repository` = `hexpm` and each package with its versions in order, the indexes of its retired ones and of those with advisories
  (`with_advisories`). Both list what the caller may read (Q-HEX-16).
- **Headers**: `Content-Type: application/octet-stream`; `Cache-Control: private, no-cache` (the specifications ask a repository whose
  resources differ per user to keep shared caches out; Q-HEX-16); a strong `ETag`, the digest of the resource's input (Q-HEX-118), and
  `304` to a matching `If-None-Match`; a tarball's
  `200` carries a strong `ETag` too, which rebar3 requires [V-run].
- **Bounds** (hex_core's defaults, which a client applies [V-doc]): a decoded resource Quader renders stays below 16 MiB less 2 KiB, the
  room of its signature in the file the bound counts (Q-HEX-46); a package with more releases than fit answers `500` with an error in
  the log, never a cut resource (Q-HEX-16).
- The leaf `internal/formats/hex/registry` encodes and decodes the five messages with `protowire`, keeps the fields it does not know when
  it decodes (a remote's upstream adds fields) and writes them again after the known ones, and signs and verifies (Q-HEX-44, Q-HEX-47).
  A file is read in bounds before its signature is checked: 16 MiB decompressed, at most 16 `signatures` entries, at most 2,000,000
  fields (Q-HEX-46).

Acceptance criteria:

- Unit (`hex/registry`): hex.pm's `packages/jason` (2,275 bytes, a fixture) decodes to its 20 releases and verifies with hex.pm's RSA key
  and with its root keys (R-HEX-016); a payload encoded by the leaf decodes in hex_core 0.22.0's field order (golden bytes); an unknown
  field kept; a signature over another payload refused; the longest payload rendered read back from its file, by a lowered bound.
- Integration (`hexlocal`): the `ETag` and `304` of `packages/<name>` and of a tarball.

### R-HEX-005 · The package tarball
Priority: **P2** · Covers: PKG-HEX-004

Status: **Partly built** (HEX-2: the term reader, [erlterm](../../../internal/formats/hex/erlterm/erlterm.go); HEX-5: the tarball, its
checksums, its metadata and its README, [tarball](../../../internal/formats/hex/tarball/tarball.go); both unit `TestR_HEX_005_*`; the
`422` and `413` of a publish and the tarball stored with its checksums built 2026-12-21 by package HEX-6, unit `TestR_HEX_005_*` and
`TestR_HEX_010_*` of [publish_test.go](../../../internal/formats/hex/publish_test.go); the remote's tarball read by `ReadPublished`, package HEX-8, R-HEX-017).

- **The tarball** (the specifications' `package_tarball.md`) is an uncompressed tar of `VERSION` (`3`), `CHECKSUM`, `metadata.config`
  and `contents.tar.gz`. Quader reads it as untrusted input in a stream (R-ARCH-028): at most 16 MiB, `contents.tar.gz` at most 128 MiB
  decompressed (hex_core's limits [V-doc]), no other member, no member twice, no member that is no file, `VERSION` `3` only (Q-HEX-14).
  The members may come in any order.
- **The inner checksum** is the SHA-256 of `VERSION`, `metadata.config` and `contents.tar.gz` concatenated; `CHECKSUM` must hold it in
  hexadecimal, 64 digits of either case, as hex_core decodes it (Q-HEX-54); Hex writes upper case. **The outer checksum** is the SHA-256
  of the whole tarball. Both are stored with the release and written into `Package` (R-HEX-004); a tarball is stored as it came and
  never rebuilt.
- **`metadata.config`** is a file of Erlang terms read by the bounded reader of the leaf `internal/formats/hex/erlterm` (Q-HEX-14): at
  most 1 MiB, of it at most 128 KiB beside the list `files` (Q-HEX-600), at most 32 levels deep, `{<<"key">>, Value}.` forms of binaries (`/utf8` segments too), strings, atoms, integers,
  lists, tuples and maps, read as hex_core's lexer and `erl_parse` read them (Q-HEX-40); a key twice, an integer outside int64 and a
  segment type other than `utf8` are refused, an atom is read as its text (Q-HEX-41, H-4522). Read: `name`,
  `version`, `app`, `description`, `licenses`, `links`, `build_tools`, `elixir`, `files`, `requirements` (both forms Hex has written: a
  list of property lists with `name`, and `{Name, PropertyList}` pairs), `extra`; `links` and a requirement's properties as a list of
  pairs or a map; `build_tools`, when the file names none, guessed from the files at the root as hex_core guesses them (`mix.exs`,
  `rebar.config`, `rebar`, `Makefile`, `Makefile.win`). A field of another type than Hex writes is refused. The name and version must be
  those of the tarball's path and of R-HEX-003 (a name of the older rule too, Q-HEX-53); every requirement names a valid name, once, and a
  requirement of R-HEX-003; every `app` is an application's name of R-HEX-003.
- **`contents.tar.gz`** is walked in a stream within bounds and nothing of it is written to a disk: at most 10,000 entries, at most
  100:1 over the whole stream beyond 64 MiB (Q-ARCH-219290), an entry the client's extraction refuses (a path or a link that leaves the directory) refused, and
  so are one a client would write through a link of the archive (Q-ARCH-1597), a hard link and a device (Q-HEX-54). An entry with two
  extension headers of a kind is refused in both tars (Q-ARCH-1600). The walk finds the README (Q-HEX-55); beyond it `contents.tar.gz` is
  read only by the malware gate (R-HEX-024).
- Every bound crossed is a `413` marked with the key of the bound it crossed (`errs.BoundHex…` of
  [bounds.go](../../../internal/errs/bounds.go), R-CUR-034: the tarball's bytes, the members' declared bytes, a member's bytes, the
  unpacked bytes, the entries, the entry names' bytes, the ratio, the levels of `metadata.config`); every other fault is a `422`.

Acceptance criteria:

- Unit (`hex/tarball`, `hex/erlterm`): hex.pm's `jason-1.4.4.tar` (26,112 bytes, a fixture) gives its metadata and both checksums as
  `mix.lock` records them, and its README; a `CHECKSUM` that does not match, a fifth member, a member twice, `VERSION` `2`, a
  `contents.tar.gz` past its bound (a declared size, no data) or its ratio, an entry that leaves the directory, a term nested past 32
  levels and a `metadata.config` past its bound are refused, each bound marked; both requirement forms; the members in any order; a list
  of 9,000 files is read, 128 KiB of a description are not.

### R-HEX-006 · The repository's signing key and its public key
Priority: **P2** · Covers: PKG-HEX-007, PKG-HEX-009

Status: **Built in part** (2026-12-21, package HEX-1): a remote of a format that declares `SigningKeys.Remotes` gets its key at its creation,
listed and rotated as a local's ([remote_test.go](../../../internal/repokeys/remote_test.go), ADR-835). 2026-12-21, package HEX-6: Hex's
declaration of the kind `rsa` and the rotation `announce`, the local's resources signed with the primary key and `public_key`
([render.go](../../../internal/formats/hex/render.go), the data port's `PublicKey` and `SignRegistry`, which signs in the port and hands
the format the signature alone, [Q-ARCH-1503](../architecture.md#q-arch-1503--a-formats-code-asks-its-data-port-for-a-signature-and-never-holds-an-opened-key)), integration `hexlocal`: a resource verifies with its
repository's key and not with another's. Package HEX-8: `SigningKeys.Remotes`, a remote's resources signed with its own key,
integration `hexremote`. Package HEX-12: the fingerprint Mix prints, the API's `sshFingerprint` of a key of the kind `rsa`
([rsa.go](../../../internal/repokeys/rsa.go) `RSASSHFingerprintOf`, Q-HEX-124), unit `TestR_HEX_006_TheFingerprintIsTheOneMixPrints`, and
the keys panel's one file `public_key`, the primary key's.

- **Every Hex repository of every class has its own RSA key** in the platform's custody (R-REPO-080; the kind `rsa`: generated with
  4,096 bits in the transaction that creates the repository, importable as a PEM key of 2,048 to 8,192 bits, the private part a sealed
  secret of R-ARCH-021) and signs every registry resource it serves with its primary key (Q-HEX-2, Q-HEX-3). The client is told to trust
  that key and no other: a remote's upstream key decides only what the remote stores (R-HEX-016).
- **A remote gets a key too** (Q-HEX-4): `formats.SigningKeys.Remotes` declares that the format's remotes have keys; the custody
  (`repoRef.keyed`, `lookup`, `OnCreated`), the API's `FormatSigningKeys.remotes` and the keys panel honour it (R-REPO-080, ADR-835). No
  other format declares it, and their remotes answer `not_applicable` as before. The preset `hex-pm` gets its key when it is switched on
  the first time ([Q-REPO-249560](../repositories-and-proxy.md#q-repo-249560--a-preset-gets-its-first-key-from-the-act-that-switches-it-on)).
- **Rotation `announce`** (Q-HEX-5): a next key is generated or imported beside the primary and shown with its fingerprint; resources are
  signed by the primary alone (a Hex client holds one key); the promotion switches the signing key at once, and every client must be set up
  with the new key: until then it refuses what the repository serves. Root keys (Q-HEX-3) would avoid that and are not served. The key
  screen says so before the promotion.
- **`<repo>/public_key`** answers the primary key's PEM (`SubjectPublicKeyInfo`, `text/plain`) to a caller who may read the repository
  (Q-HEX-10); without a primary key, which a restore can leave, it and the registry answer `503 unavailable` with a sentence that says so.
  The API of R-REPO-080 serves the primary and the next key. The screens show the key's fingerprint as Mix prints it (`mix hex.repo show`:
  `SHA256:` and the unpadded Base64 of the SHA-256 of the key's SSH encoding) beside the custody's, as a detail (R-UI-283).

Acceptance criteria:

- Unit (`formats`, `repokeys`): a format that declares `Remotes` gets a key for a remote at its creation; one that does not still refuses
  a remote with `not_applicable`; the fingerprint of a key in Mix's form (the stand-in's key of 2026-12-20 and Mix's output as the case).
- Integration (`hexlocal`, `hexremote`): a resource of each class verifies with its `public_key` and not with another repository's; after a
  promotion the new key verifies and the old does not.

### R-HEX-007 · Credentials and anonymous callers
Priority: **P2** · Covers: PKG-HEX-013

Status: **Built** (2026-12-21, package HEX-6): the scheme `bare` on every route and `hex` in `bareTokenFormats`; unit
`TestR_BAS_019_*` (`bastion/engine`), integration `hexlocal`. A path that is no route declares no scheme, so a token sent without a scheme
is no credential there and is refused with `401` and the challenge, a valid one too, as on Cargo's and RubyGems' paths (R-AUTH-001); a
request without a credential, or with the token as `Bearer` or Basic, gets the `404`.

- **The token as Hex sends it** (Q-HEX-8): every route declares the scheme `bare` (`formats.AuthSchemeBare` [V]), so `Authorization:
  <token>` is read as a Quader token besides `Bearer` and Basic; the Bastion's `bareTokenFormats` names `hex` ([credential.go](../../../internal/bastion/engine/credential.go) [V]).
  An empty `Authorization` is no credential (the main installation's `credentialHeader` and the Bastion's `authorization` [V]): the caller
  is anonymous.
- **An anonymous caller** reads a public repository and an internal one only after it logs in (R-AUTHZ-033); otherwise a route answers
  `401` with `WWW-Authenticate: Basic realm="quader"`, never `404`, so a private repository's names stay hidden (R-AUTHZ-009). Mix shows
  a registry `401` as the dependency's failure to fetch [V-doc]. `installs/hex-1.x.csv` is the one route every caller reads, and no
  credential is read there (R-HEX-009).
- **No OAuth exchange** is served (Q-HEX-9): `api/oauth/token` answers `404`; the setup turns the client's exchange off (R-HEX-022), so the
  token is never sent to hex.pm (H-4450).

Acceptance criteria:

- Integration (`hexlocal`): `Authorization: <token>`, `Bearer <token>` and Basic read the same caller; `Authorization: ` (empty) is
  anonymous; an anonymous caller of a private repository gets `401` for `packages/<name>` of a name that exists and of one that does not.
- Unit (`bastion/engine`): a bare token on `/api/hex/…` is read, on another format's path refused.

### R-HEX-008 · Errors and the API's term format
Priority: **P2** · Covers: quader-only

Status: **Built** (HEX-2: the encoder and decoder, [etf](../../../internal/formats/hex/etf/etf.go), unit `TestR_HEX_008_*`; 2026-12-21,
package HEX-6: the answers and the sentences, [errors.go](../../../internal/formats/hex/errors.go), unit `TestR_HEX_010_*`, integration `hexlocal`). A
Bastion answers its own refusals by the same rule (R-HEX-026).

- **Below `<repo>/api/`** every answer, error or not, is `Content-Type: application/vnd.hex+erlang`: an Erlang external term (version
  131) of a map with binary keys, encoded by the leaf `internal/formats/hex/etf` (Q-HEX-13). An error is `{"status": <code>, "message":
  "<sentence>"}`, a refused publish `422` with `"errors": {"<field>": "<sentence>"}`, which Mix prints under "Validation error(s)"
  [V-run].
- **A request's term body** (the retire's reason and message) is decoded by the same leaf within bounds: at most 64 KiB and 32 levels;
  maps, lists (charlists too), tuples, binaries, integers within int64, and atoms of at most 255 characters read as text, Latin-1 ones of
  releases before OTP 26 too (Q-HEX-42); never an atom created, a fun, a reference, a pid, a port, a float, a bitstring or a compressed
  term read, nor an improper list or a map with a key twice; anything else is `400`.
- **Below `<repo>/` but `api/`** an error is `text/plain` with the sentence; the client shows a registry failure by its status [V-doc].
- The sentences name the cause in Quader's words: the publish's refusals (R-HEX-010), `403` with the action the caller lacks, `401`, the
  quota and the malware gate (R-MAL-016's row).

Acceptance criteria:

- Unit (`hex/etf`): the encoder's bytes for a map of binaries, integers, lists and nested maps equal Erlang's `term_to_binary` (golden
  bytes written down from OTP 29.2); the decoder reads hex_core 0.22.0's retire body (53 bytes, written by OTP 29.2's `term_to_binary/1`
  of the map Hex 2.8.0 builds) and refuses a fun, a reference, a term past its bound, an atom past 255 characters.
- Integration (`hexlocal`): a refused publish's body decodes to `errors`.

### R-HEX-009 · The installs file
Priority: **P2** · Covers: PKG-HEX-005

Status: **Built** (2026-12-21, packages HEX-6 and ANON-ROUTE): the route's constant answer in [routes.go](../../../internal/formats/hex/routes.go),
kit, integration `hexlocal`.

`<repo>/installs/hex-1.x.csv` answers `200`, `text/csv`, an empty body with its `ETag`, to every caller (Q-HEX-19): Mix reads it without a
credential once a day, and an empty list is "no newer Hex version" [V-doc], so Mix never hints at a newer Hex client. The route declares a
constant answer (Q-HEX-113, [architecture.md](../architecture.md) Q-ARCH-1500): the dispatcher gives it before the repository is looked up
and reads no credential, so a private, an internal, a hidden and a missing repository name get the same bytes, and the file tells nobody
which repositories exist. A Bastion answers it itself, alike
([R-BAS-019](../bastion.md#r-bas-019--credentials-at-the-bastion)), and an endpoint that admits no anonymous request answers it `401` ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-724). Quader
stores no such file and fetches none from an upstream; a deploy of it is refused (R-HEX-011).

Acceptance criteria:

- Integration (`hexlocal`): a reader, an anonymous caller of the private repository and of a name that does not exist, and a caller with a
  token that is no token get the same empty `200` of `text/csv` with its `ETag`; the anonymous caller's next `names` hears the challenge.

## The local class

### R-HEX-010 · Publishing with `mix hex.publish`
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package HEX-6): [publish.go](../../../internal/formats/hex/publish.go), [hooks.go](../../../internal/formats/hex/hooks.go); unit `TestR_HEX_010_*`, kit,
integration `hexlocal`. `deploy` is checked on the release once the body is read (the coarse check before it, Q-HEX-60).

- **`POST <api>/packages/<name>/releases`** (Q-HEX-11) by a holder of `deploy` on the name (R-AUTHZ-005): the body is spooled within
  R-HEX-005's bound (`Expect: 100-continue` answered after the coarse check), read as R-HEX-005 says, and committed through the ingestion
  of R-STOR-003 as `tarballs/<name>-<version>.tar` with its release row. The `<name>` of the path must be the tarball's.
- **The answer** is `201` with `{"version", "html_url", "url"}`: `html_url` the version's page in Quader's UI, `url` the API path of the
  release. Mix prints "Package published to <html_url> (<outer checksum>)" [V-run].
- **A version once** (Q-HEX-12): a version the repository holds answers `201` again when the bytes are the same tarball and changes
  nothing; other bytes answer `422` "acme_tiny 0.1.1 is published; a published version is never replaced", also with `replace=true`, for
  every caller. A version in the trash counts as held until it is purged.
- **Refusals** answer `422` with the field: a name or version of R-HEX-003 refused, the path's name not the tarball's, a broken tarball, a
  requirement that names an invalid name or requirement; `403` without `deploy`; `413` past the bound; the quota of R-STOR-071; the malware
  gate holds the version as for every upload (R-MAL-013).
- `owner` in the query (`--organization`) is ignored: Quader's members decide who publishes (Q-HEX-20).
- **rebar3_hex** sends the same request (`rebar3_hex_client:publish` calls `hex_api_release:publish` [V-doc]); a staged answer is never
  sent: a publish is served at once, and no release waits for a person's approval; the malware gate and the delivery rules alone hold one
  back.

Acceptance criteria:

- Integration (`hexlocal`): the request as Mix 2.8.0 sends it (headers and query of the log of 2026-12-20, a tarball of one module,
  under 6 KB): `201`, the release listed in `packages/<name>` with both checksums; the same bytes again `201`; other bytes `422` with
  `replace=true` too; a name of one letter `422`; without `deploy` `403`.

### R-HEX-011 · Deploying a tarball by its path or on the screen
Priority: **P2** · Covers: PKG-HEX-014

Status: **Built** (2026-12-21, package HEX-6): the `RawDeployer` and the `ScreenPublisher`'s declaration, [deploy.go](../../../internal/formats/hex/deploy.go),
integration `hexlocal`; through a virtual (HEX-10), integration `hexvirtual`. 2026-12-22, package HEX-12: **Upload package**
([hex-upload-dialog.ts](../../../web/src/app/features/repositories/content/hex-upload-dialog.ts), [hex-api.ts](../../../web/src/app/api/hex-api.ts),
Q-HEX-126), web unit tests, render `repository-hex-upload`.

- **`PUT /files/<p>/<r>/tarballs/<name>-<version>.tar`** (the format's `RawDeployer`) is the publish of R-HEX-010 with the files API's
  answer; any other path, `installs/` and `docs/` included, answers `422` with the path the tarball belongs at.
- **The screen's upload** (`ScreenPublisher`) takes a `.tar` file and publishes it the same way.
- Both reach a virtual repository's deploy target (R-HEX-020).

Acceptance criteria:

- Integration (`hexlocal`): a deploy by path lists the release; a deploy to `packages/x` and to `installs/hex-1.x.csv` answers `422`.

### R-HEX-012 · The registry rendered from rows
Priority: **P2** · Covers: PKG-HEX-015

Status: **Built** (2026-12-21, package HEX-6): the table `hex_releases` (migration `00332_hex.sql`), the data port
[store.go](../../../internal/formatdata/hex/store.go), [render.go](../../../internal/formats/hex/render.go); unit `TestR_HEX_012_*`, kit, integration `hexlocal`.
2026-12-21, package HEX-CACHE: a resource signed once per input and kept in the replica's rendition cache (`writeSigned` of
[render.go](../../../internal/formats/hex/render.go), Q-HEX-117 to Q-HEX-119); unit `TestR_HEX_012_AResourceIsSignedOncePerInput`,
`TestR_HEX_012_EachViewIsAnInputOfItsOwn`, `TestR_HEX_012_AKeyPromotedDuringTheReadSignsNothing`, `TestR_HEX_016_ARemotesResourceFollowsItsRows`, `TestR_HEX_019_AVirtualsResourceFollowsItsMembers`,
integration `hexlocal`. "Held by the malware gate" is a tarball found infected and not released (Q-HEX-59).

- **Rows**: a release row per version (the name, the version, both checksums, the metadata R-HEX-005 reads, the dependencies, the
  retirement, the documentation's presence, the time of creation) in the format's tables; the tarball and the documentation are items of
  the repository's storage at `tarballs/<name>-<version>.tar` and `docs/<name>-<version>.tar.gz`.
- **Rendered per request, signed once per input** (Q-HEX-16, Q-HEX-117): `names`, `versions` and `packages/<name>` are rendered from the
  rows the caller may read (a release whose name a permission pattern hides is absent; a package without a visible release answers
  `404`), signed with the primary key and served with R-HEX-004's headers. The input of a resource is its payload, the primary key's
  public part, the render version and the toolchain; the same input gives the same bytes (gzip without a time and a name, the RSA
  signature deterministic). The `ETag` is the input's SHA-256 (Q-HEX-118): a matching `If-None-Match` is `304` before anything is
  signed. The signed file is kept in the replica's rendition cache under the input (Q-HEX-119), so a caller's view, a row, an advisory
  or a key that changes is another input and never meets an entry of the old one:

  | Event | What changes in the input |
  |---|---|
  | publish, copy, move | a release more in the payload |
  | retirement, its new message, unretirement | the release's `retired` |
  | revert, the trash, a deletion, the malware gate's hold, a cleanup | a release less |
  | a remote's upstream replaced a release (Q-HEX-108) | the release's checksums |
  | a change of a remote's keys (Q-HEX-110) | the rows are dropped; the next payload is of rows the new keys checked |
  | a member of a virtual added, removed or failing | the merged releases |
  | an advisory | `advisories` and the releases' indexes |
  | a promotion of the repository's key | the key's public part |
  | the caller's permissions or the endpoint's exposure rules | the releases the payload lists |
- A release in the trash and one the malware gate holds are absent; a retired one is listed with its retirement (R-HEX-014).

Acceptance criteria:

- Integration (`hexlocal`): three releases of a package, one in the trash: `packages/<name>` lists two, `versions` names two, `names`
  the package; a caller whose permission excludes the name gets `404` and a `names` without it. Two reads of `packages/<name>` sign it
  once, a retirement between them makes the next read sign again, and a caller whose permission excludes the name never gets it.
- Unit: each event of the table gives a new `ETag` and one signature, an unrelated change (another package's publish, a documentation)
  none; a `304` signs nothing, also after an eviction; two views get two inputs.

### R-HEX-013 · Documentation tarballs
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package HEX-7) for the class local: [docs.go](../../../internal/formats/hex/docs.go), the reader
[tarball/docs.go](../../../internal/formats/hex/tarball/docs.go); unit `TestR_HEX_013_*`, kit, integration
`TestR_HEX_013_ADocumentationIsPublishedServedReplacedAndDeleted` ([docs_test.go](../../../test/integration/hexlocal/docs_test.go)); a remote's documentation
is R-HEX-017's (HEX-8). Package HEX-12: **Documentation** on the release's page with its download.

- **`POST <api>/packages/<name>/releases/<version>/docs`** (Q-HEX-17) by a holder of `deploy` on the release who owns the package
  (R-AUTHZ-018, asked again in the commit): a gzipped tar, stored at
  `docs/<name>-<version>.tar.gz` as an item of the release's version. `201` with `{"url"}`, the tarball's address, and in `Location` the
  release's page (Q-HEX-63). A release the repository does not serve answers `404` before the body is read.
- **Untrusted input** (R-ARCH-028): read as the client unpacks it, with `contents.tar.gz`'s rules for paths, links and devices (Q-HEX-54);
  nothing of it is unpacked anywhere. `422` with the field `docs` for a body that is no gzipped tar; `413` past a bound, which names its
  key (`errs.WithBound`):

  | Bound | Value | Key |
  |---|---|---|
  | The tarball | 16 MiB | `hex_docs_bytes` |
  | Unpacked | 128 MiB | `hex_docs_unpacked_bytes` |
  | Entries | 10,000 | `hex_docs_entries` |
  | The entries' names together | 16 MiB | `hex_docs_name_bytes` |
  | Unpacked to packed | 100:1, beyond 64 MiB | `hex_docs_ratio` |

- **A second documentation replaces the first** with `deploy` alone (Q-HEX-61): documentation is not the release, and `mix hex.publish
  docs` sends it again. A publish that finds another one stored meanwhile answers `409`.
- **`DELETE …/docs`** (`mix hex.publish docs --revert <version>`) by a holder of `delete` moves it to the trash; the release stays; `204`,
  `404` without documentation.
- **`GET <repo>/docs/<name>-<version>.tar.gz`** serves it for `mix hex.docs fetch`: `application/gzip`, its SHA-256 as the strong `ETag`,
  `Cache-Control: private, no-cache`, since a publish replaces it. Whoever reads the package reads it (Q-HEX-66). Quader does not render
  documentation (Q-HEX-17): this command and the download on the release's page are the ways to it.
- **It follows its release** into the trash, back out of it, out of the repository and into a copy (R-HEX-014, Q-HEX-67). A remote's belongs
  to its release's version too, whichever of the two files a client asked first.

Acceptance criteria:

- Integration (`hexlocal`): a documentation tarball of two HTML files (under 2 KB) published, fetched, replaced, deleted.

### R-HEX-014 · Revert, retirement, removal and copies
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package HEX-7) for the class local: [revert.go](../../../internal/formats/hex/revert.go), [retire.go](../../../internal/formats/hex/retire.go),
[copy.go](../../../internal/formats/hex/copy.go), migration `00339_hex_retirement_message.sql`; unit `TestR_HEX_014_*`, kit, integration
`TestR_HEX_014_R_HEX_015_RetirementRevertInformationAndCopy` ([retire_test.go](../../../test/integration/hexlocal/retire_test.go)); a remote's retirement (HEX-8), integration `hexremote`;
a virtual's operations (HEX-10), integration `hexvirtual`.

- **Revert** (Q-HEX-18): `DELETE <api>/packages/<name>/releases/<version>` by a holder of `delete` moves the release and its
  documentation to the trash (R-STOR-022), as the screen's delete does; `204`, `404` for a release the repository does not serve. A
  restore brings both back. hex.pm's time limits on a revert are not Quader's.
- **Retirement**: `POST …/retire` with the term `{"reason", "message"}` by a holder of `deploy` runs the format's `Yanker` (R-API-085);
  `DELETE …/retire` unretires; `204`, also when nothing changes. The reason is one of `other`, `invalid`, `security`, `deprecated`,
  `renamed`, the message 3 to 140 characters or left out (hex.pm's rule [V-doc], Q-HEX-65). A retired release may be retired again with
  another reason. Refusals: `422` with the field `reason` or `message`; `400` for a body that is no term or no map; `413` past 64 KiB
  (`hex_term_bytes`).
- **One text for the platform** (Q-HEX-62): the platform's yank and Hex's retirement are the same state.

  | Hex's retirement | The platform's yank reason |
  |---|---|
  | `other` with a message | the message |
  | another reason with a message | `security: The token leaks.` *(example)* |
  | another reason without a message | `security` |

  A yank whose reason starts with one of the four words and `: ` sets that reason, any other text `other`. The platform's reason holds
  up to 512 characters; `Package` and the API's answers carry its first 140. The mark, the banner, the menu and the dialog say **Retired**
  and what Mix does.
- **What clients see**: a retired release is written with `retired` in the next `Package`; Mix warns of it and `mix hex.audit` fails on
  it [V-doc]. Its tarball stays served.
- **A remote's retirement is its upstream's** (R-HEX-016); on a remote the platform's yank answers `422 not_applicable` and Mix's routes
  `405`; a virtual's go to its deploy target (R-HEX-020).
- **Copy and move** between Hex repositories take the whole version: the tarball, the documentation and the release row with its
  retirement; the target renders and signs it with its own key. Fields of an upstream's file Quader does not know stay with the remote. A version the target holds with other bytes, or in its trash, is refused
  as R-HEX-010 says; the same tarball again changes nothing, and its documentation joins the held release. The first release of a name in
  the target is claimed as a publish claims it.

Acceptance criteria:

- Integration (`hexlocal`): revert and restore; retire with `security` and a message, the `Package` field, unretire; a copy to another
  local listed there.

### R-HEX-015 · The package's information and the caller
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, packages HEX-7, HEX-8 and HEX-10) for every class: [info.go](../../../internal/formats/hex/info.go); unit `TestR_HEX_015_*`, kit, integration
`TestR_HEX_014_R_HEX_015_RetirementRevertInformationAndCopy`. A virtual's is of what its members hold
([Q-HEX-103](#q-hex-103--the-packages-information-of-a-virtual-is-of-what-its-members-hold)).

- **`GET <api>/packages/<name>`** and **`GET <api>/repos/hexpm/packages/<name>`**: `404` for a name the caller may not read or the
  repository does not hold, else `200` with what `mix hex.info` prints [V-doc]:

  | Member | Value |
  |---|---|
  | `name`, `repository`, `url`, `html_url` | the name, `hexpm`, the API's address, the package's page |
  | `meta` | `description`, `licenses`, `links` of the newest release that is no pre-release, else of the newest |
  | `releases` | the releases the caller may read, newest first: `version`, `url`, `inserted_at` (`nil` where the upstream named no publication time, Q-HEX-111), `has_docs` |
  | `retirements` | version → `{reason, message}` |
  | `configs` | `mix.exs`: `{:<name>, "~> <version>"}`, `rebar.config`: `{<name>, "<version>"}`, of the release `meta` is of; with an OTP application of another name `{:<app>, "~> <version>", hex: :<name>}` and `{<app>, "<version>", {pkg, <name>}}`, `<app>` in quotes where it is no plain atom (Q-HEX-23620) |
  | `downloads` | `{}`: Quader counts downloads on its own pages, not here |

- **`GET <api>/packages/<name>/releases/<version>`** (Q-HEX-64), what `mix hex.info <name> <version>` prints: `version`, `checksum` (the
  outer one), `inserted_at` (`nil` as above), `updated_at`, `has_docs`, `retirement` (always there, `nil` for none), `url`, `html_url`, `requirements`,
  `configs`, `meta` (`app`, `build_tools`, `elixir`). `requirements` is a map by name: a dependency an upstream's release names twice stands
  once, as its first entry says.
- **`GET <api>/users/me`**: `{"username", "email", "organizations": []}` of the caller; anonymous `401`. An empty organization list keeps
  Mix from asking whom to publish for [V-doc]. A service account is `sa:<name>`, a CI identity `ci:<name>`, both without an address
  (Q-HEX-68).
- Every answer is the caller's own: `Cache-Control: no-store`.

Acceptance criteria:

- Integration (`hexlocal`): both answers decoded and their fields; an anonymous `users/me` `401`.

## The remote class

### R-HEX-016 · Remote: what is read from the upstream and how it is checked
Priority: **P2** · Covers: PKG-HEX-008, PKG-HEX-016

Status: **Built** (HEX-4: the verification, [keylists.go](../../../internal/formats/hex/registry/keylists.go) and
[freshness.go](../../../internal/formats/hex/registry/freshness.go); 2026-12-21, package HEX-8: the upstream's files read, checked
([verify.go](../../../internal/formats/hex/verify.go)) and kept as rows ([remote.go](../../../internal/formats/hex/remote.go), the data port
[remote.go](../../../internal/formatdata/hex/remote.go)), the settings' keys checked at a save
([validate_hex.go](../../../internal/repository/validate_hex.go)); unit `TestR_HEX_016_*`, kit, integration `hexremote`
([remote_test.go](../../../test/integration/hexremote/remote_test.go)); 2026-12-21, package HEX-REPLACE: a replaced release taken
(`replaceHeld` of [remote.go](../../../internal/formats/hex/remote.go)), a change of the keys drops what they checked (the descriptor's
`UpstreamEvidence`, R-REPO-011)).

- **The upstream** is a Hex repository URL (`https://repo.hex.pm/` by the preset, R-HEX-018). The remote reads `packages/<name>` when a
  client asks it and the stored rows are older than the metadata period (R-REPO-025), and a tarball when a client asks one the remote
  does not hold. It never forwards the client's credential (R-REPO-024).
- **Verification before anything is stored** (Q-HEX-21): with the hex.pm preset, `signatures` through hex.pm's three root keys (ECDSA
  P-384, threshold 2, the lowest key list version 3; carried by the preset as `hex.upstreamRootKeys`), the key lists `keys/intermediate`
  and `keys/signing` (read and cached as the specifications' `registry-signing-keys.md` says, each list's own expiry kept) and the
  `x-hex-freshness` header, whose `expires` must not have passed (each check as hex_core 0.22.0's `hex_registry.erl` makes it, Q-HEX-45);
  for another upstream, `signature` through `hex.upstreamPublicKey`, the
  RSA key the repository is set up with (required when the upstream is not hex.pm, PKG-HEX-008). Then `name` and `repository` are held to
  the name asked and to `hex.upstreamRepositoryName` (`hexpm` by default). A resource that fails any check is `502`
  `hex_upstream_unverified` (Q-HEX-75), whose sentence names the file, what is wrong and what helps (R-UI-299), and stores nothing;
  the remote keeps serving what it held (R-REPO-026). A file past a bound of Quader's is `502` `upstream_item_too_large` with the bound.
- **An `app` that is no application's name** (R-HEX-003) is left out of the release's row, of a dependency and of the tarball's metadata alike.
- **What a read costs a replica** (R-ARCH-005): every read of an upstream's registry file (a fill, a mirror's pass, the search, the lookup of
  a package, the connection test) charges the memory guard what it holds while it holds it: the file, what it unpacks to while it unpacks,
  before any signature is checked, and what is decoded of it. A replica without room answers `503` `server_busy`, never the upstream's
  failure, and stores nothing
  ([Q-HEX-170](#q-hex-170--a-read-of-a-registry-file-charges-what-it-unpacks-to-and-what-is-decoded-of-it)).
- **The keys of the settings** (Q-HEX-72): a remote needs root keys or a public key (field code `hex_upstream_key_required`); the root keys are
  used where both are set. The public key is an RSA key of 2048 to 8192 bits; a shorter one answers 422 with `weak_key`, a larger one with
  `public_key` ([Q-SIG-68460](../signatures.md#q-sig-68460--every-rsa-key-entered-to-verify-with-has-2048-to-8192-bits)). A create from the preset's URL gets hex.pm's. A threshold is 2, or 1 for a single root key; the lowest version 3
  is hex.pm's keys' alone.
- **A change of the keys** (`hex.upstreamRootKeys`, `hex.upstreamPublicKey`, `hex.upstreamRepositoryName`) drops every package, `names`
  and key list the remote stored, in the update's transaction (Q-HEX-110, R-REPO-011). The next request reads them anew; while the upstream
  fails, it answers the failure (R-UI-299), never what the old key checked. The held tarballs stay.
  A key taken out stays out after a restore, which drops the same documents and disables a remote whose root keys fell below two or that
  has none left ([Q-REPO-61180](../repositories-and-proxy.md#q-repo-61180--the-upstream-keys-of-every-format-are-one-part-and-a-remote-left-with-weaker-keys-is-disabled)).
- **The periods** (Q-HEX-71): a package and the key lists are fresh for 600 s, an absence for 600 s; no request is conditional. A key the
  upstream changed within the period answers `502` until the lists are read again.
- **Stored as rows** (Q-HEX-22): each release of the verified `Package` with its checksums, dependencies, retirement and publication
  time; the remote renders its own `Package` from them as R-HEX-012 does and signs it with its own key (R-HEX-006). A release the upstream
  no longer lists stays listed while the remote holds its tarball (R-REPO-079, Q-REPO-494); a release it does not hold is dropped with the
  upstream's listing. Where the verified `Package` names another outer checksum for a held release, the upstream replaced it: its row
  wins and the held tarball goes, in the same transaction (Q-HEX-74, Q-HEX-108, R-HEX-017). A requirement is
  kept as written, one Hex does not read included. A release Quader cannot list is left out (Q-HEX-76). hex.pm's advisories are not
  copied (R-HEX-024); the fields Quader does not know are kept and served.
- **`names` and `versions`** of a remote list only the packages and releases whose tarball it holds (Q-HEX-24), where `packages/<name>`
  lists every release of the upstream's: a tool that walks a repository by `names` sees no more than that. Neither client reads them in a
  resolution [V-run].
- **The upstream's credential** (`Authorization` as the upstream wants it, R-REPO-024) is sent as the repository's settings say; hex.pm's
  public repository needs none.

Acceptance criteria:

- Unit (`hex/registry`): hex.pm's `packages/jason` verified through hex.pm's root keys, key lists and freshness header at the time it was
  fetched; a repository hex_core 0.22.0 signed verified; with root keys made in the test, a threshold met and missed, a key list's version
  below the lowest, a rollback, a conflict, a root key revoked that must stay so, an expired key list and an expired freshness.
- Integration (`hexremote`, the stub of R-HEX-027 with test root keys): a package read, verified, rendered under the remote's key; a
  resource signed by an unknown key, one with an expired freshness header, one whose `repository` is another and one whose name is
  another are `502` and store nothing; a release the stub drops stays listed while its tarball is held; an upstream with `hex.upstreamPublicKey`
  read the same way; a release the stub replaces listed with its new checksum; a change of the keys drops the lists and the search's
  names, an upstream that is down then answers `502`, and an outage without a change serves the stored package.

### R-HEX-017 · Remote: tarballs held to the outer checksum
Priority: **P2** · Covers: PKG-HEX-016

Status: **Built** (2026-12-21, package HEX-8; the replaced release, package HEX-REPLACE): [fill.go](../../../internal/formats/hex/fill.go),
[remote.go](../../../internal/formats/hex/remote.go) (`BeforeArtifact`, `ProbeContent`, `replaceHeld`); unit `TestR_HEX_017_*`,
`TestR_REPO_065_WhatAProbeOfHexIs`, kit, integration `hexremote`.

- A tarball is fetched from `<upstream>/tarballs/<name>-<version>.tar` only for a release the verified `Package` lists, and the
  remote announces its outer checksum before the fetch (`ChecksumAlwaysVerified`, R-REPO-041): a tarball whose SHA-256 differs is `502`
  and not stored (Q-HEX-23). The tarball is then read within R-HEX-005's bounds, as the client reads it and not by the rules of a publish
  (Q-HEX-73), and its inner checksum held to the release's; one that does not hold is `502` `upstream_package_mismatch`, not stored.
- `docs/<name>-<version>.tar.gz` of a remote is fetched from the upstream the same way, without a checksum to hold it to, and stored as the
  documentation of the release (R-HEX-013). It is not asked for again while the release is held (Q-HEX-109, H-4669).
- **A release the upstream replaced** (R-HEX-016) loses its tarball for good, as every removed file of a remote, and with it its version,
  documentation, dependencies and counts (R-HEX-012); `proxy.upstream_replaced` names the release and both checksums (Q-HEX-112). The next
  request fetches the new tarball, held to the new checksum and scanned as a new file. A fetch of the old file that runs meanwhile is
  refused (Q-HEX-108). A copy in a local repository stays as it is.
- The release's dependencies are written with its tarball (R-API-086), so what a remote holds counts among a package's dependents.
- **The probe** (R-REPO-065) is a `HEAD` of a tarball, as Cargo's, pub's and RubyGems' are [V]: it downloads that tarball. Mix and
  rebar3 read `packages/<name>`, which names every release, and fetch the tarball themselves [V-run]; `packages/<name>` is no probe.
- A remote with `cache.storeArtifacts: false` checks a file the same way and passes it to its client without storing it
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044); kit check 32.

Acceptance criteria:

- Integration (`hexremote`): a tarball fetched once for two clients; one whose bytes the stub changes is `502` and the cache stays empty;
  a `HEAD` of a tarball the remote does not hold answers and stores it in the background; a release the stub replaces loses its tarball and
  version, the event is written, and the new tarball is fetched.

### R-HEX-018 · Remote: the preset, the connection test, the catalogue, the mirror
Priority: **P2** · Covers: PKG-HEX-016

Status: **Built** (2026-12-21). Package HEX-8: the preset with its keys ([presets.go](../../../internal/formats/hex/presets.go)), its
repository `upstream/hex-pm` and the lookup of a package by its exact name. Package HEX-9: the hints and the stages of the connection test
([probe_hint.go](../../../internal/formats/hex/probe_hint.go)), the search ([catalogue.go](../../../internal/formats/hex/catalogue.go)) and
the mirror ([mirror.go](../../../internal/formats/hex/mirror.go)). Unit `TestR_HEX_018_…` of
[probe_hint_test.go](../../../internal/formats/hex/probe_hint_test.go) and [mirror_test.go](../../../internal/formats/hex/mirror_test.go),
kit checks of the probe and the catalogue, integration `hexremote`
([catalogue_test.go](../../../test/integration/hexremote/catalogue_test.go)).

- **The preset** `hex-pm` (R-REPO-062, Q-HEX-25): **hex.pm** at `https://repo.hex.pm/`, the default, no extra host (its tarballs and key
  lists are on the same host [V-live]), with `hex.upstreamRootKeys` of hex.pm and no terms. hex.pm's terms allow access through its
  published interfaces, and the repository is one.
- **The connection test** (R-UI-288, Q-HEX-26, Q-HEX-90) asks `names` with the settings the form holds, before the repository is saved.
  After the platform's stages, up to Format, come two of the format:

  | Stage | What it does | Facts | Fails with |
  |---|---|---|---|
  | Keys, `keys` | with root keys: `keys/intermediate` and `keys/signing` fetched and checked as R-HEX-016 checks them; with one public key nothing to fetch | `verifiedBy`, `notAfter` (the earlier end of the two lists) | `hex_key_missing`, `hex_key_list_absent`, `hex_key_list_expired`, `hex_key_list_unverified` |
  | Package list, `names` | the whole file held to its signature, its freshness, its contents and its repository | `packages`, `repositoryNamed`, `verifiedBy`, `currentUntil` (`not_stated` with one public key) | `hex_names_unverified`, `hex_names_not_current`, `hex_names_expired`, `hex_names_unreadable`, `hex_other_repository` |

  A key is named by what it is (`hexpm_root_keys`, `upstream_root_keys`, `upstream_public_key`), never by a hash (R-UI-283); a failed
  signature names the key it expected (`expectedKey`). The format's hints: `hex_web_page`, a web page with `2xx`, `404` or `410` (hex.pm's
  site instead of its repository); `hex_no_names`, a `404` or `410` of `names`: the URL is no Hex repository.
- **The catalogue** (R-CUR-007) searches the upstream's verified `names`, kept per replica for the catalogue's period (Q-HEX-91): a part of
  a package's name in any case, `-` read as `_`; the exact name first, then the names it begins, then the others. The text never leaves
  Quader. An upstream without `names` has no search, and the guide of R-CUR-029 stands in its place. A lookup reads
  `packages/<name>`.
- **The mirror** (R-REPO-050 to R-REPO-052, `discover.Lister`) lists by `listing`, the upstream's verified `names`, or by `names`, the
  include patterns without a wildcard (Q-HEX-92). It takes the names the scope admits page by page and goes on after the last name of the
  page before. A package's plan is the tarball of each release its `packages/<name>` lists, the newest first, a retired one too; a
  documentation is fetched when a person asks for it.
- **The shadowing check** (R-REPO-048) is the platform's: a first publish of a name a remote of the same virtual serves needs `manage`.

What a pass over all of hex.pm costs. hex.pm's `names` of 2026-12-21: 390,744 bytes gzipped, 683,215 decoded, 23,955 packages; its
`versions` names 190,140 releases [V-live].

| What | Cost |
|---|---|
| Memory of a page of 10,000 names | 7.1 MB allocated, about 1 MB kept, 16 ms [V]; the memory guard is charged 1.7 MB for the time of the read (Q-HEX-170) [derived; measured 1,743,367 bytes for a made file of 23,955 names, 432,647 bytes gzipped] |
| Requests to list the names | one for `names` and two for the key lists, then again once per 600 s the pass runs [derived] |
| Requests of the first pass | 23,955 `packages/<name>` and 190,140 tarballs [derived] |
| Requests of a later full pass | 23,955 `packages/<name>` and the tarballs of new releases [derived] |

hex.pm is a well-known upstream, so a mirror of it needs patterns with a literal start or a storage limit (R-REPO-052).

Acceptance criteria:

- Unit (`hex`): each hint; each stage's pass and failures; the search's order; the mirror's pages, its exact names and its plan.
- Integration (`hexremote`): the connection test's stages against the stub (a pass, a `404`, a bad signature); a mirror pass that discovers
  the stub's names and stores what its patterns admit; a search and a lookup.

## The virtual class

### R-HEX-019 · Virtual: one registry over the members
Priority: **P2** · Covers: PKG-HEX-017

Status: **Built** (2026-12-21, package HEX-10): [virtual.go](../../../internal/formats/hex/virtual.go) with the statement `HexWithheld` of
[hex.sql](../../../internal/meta/postgres/queries/hex.sql); unit `TestR_HEX_019_*` and
`TestR_REPO_065_WhatAProbeOfHexIsThroughAVirtualRepository` ([virtual_test.go](../../../internal/formats/hex/virtual_test.go)), kit check 35,
integration `TestR_HEX_019_And_R_HEX_020_OneRegistryOverALocalAndARemote`
([virtual_test.go](../../../test/integration/hexvirtual/virtual_test.go)).

```mermaid
flowchart LR
  c["Mix, rebar3"] -->|"packages/&lt;name&gt;"| p["the members of the name:<br/>claims, pins, patterns,<br/>the caller's read"]
  p --> l["a local: its releases"]
  p --> r["a remote: its upstream's Package,<br/>verified, less what its rules hold back"]
  l --> u["each version<br/>from its first member"]
  r --> u
  u -->|"signed with the virtual's key"| c
  c -->|"tarballs/, docs/"| w["the member that release comes from,<br/>and no other"]
```

- **`packages/<name>`** (Q-HEX-28): the union by version of the members the caller may read. A name a local member claims (R-REPO-023)
  comes from the claiming members alone. A remote contributes what its upstream lists, read and verified as its own reader does
  (R-HEX-016). The virtual renders the union at each request and signs it with its own key once per input
  ([Q-HEX-100](#q-hex-100--a-virtual-merges-in-the-formats-handlers-from-rows-at-each-request), R-HEX-006, R-HEX-012).
- **The member of a version** ([Q-HEX-101](#q-hex-101--the-member-of-a-version-is-the-one-the-resolution-of-its-tarball-picks)) is the first by R-REPO-019's tiers: a
  local, a remote that stores the tarball, a remote that lists it; within a tier by the virtual's order.

  | What stands in the way | Effect on the version |
  |---|---|
  | a delivery rule of the member (R-CUR-004) | the next member that has it serves it |
  | the malware gate found the member's tarball infected | nobody serves it |
  | the caller may not read the member | the member takes no part |
  | the caller may not read the package or an endpoint hides the version | the version is absent, not taken from another member |

- **A tarball and a documentation** come from that member and no other, so the tarball's outer checksum is the one the virtual's
  `Package` names, and a documentation is its release's: a release without one is `404` though another member has some. A stored file asks
  no upstream. `Quader-Resolved-From` names the member, but not on an endpoint with exposure rules (R-EP-018).
- **A remote that cannot be reached** or whose files fail their check is left out with what it stores still listed, and the answer
  carries `Cache-Status: quader; detail=partial` (R-REPO-020). A package or a release nobody else has then answers the failure, not `404`.
  A caller who may not fill a remote (R-AUTHZ-008) sees of it what it stores.
- **`names`, `versions`** and the package's information (R-HEX-015): the same choice over what the members hold, without a request upstream
  (Q-HEX-24, [Q-HEX-103](#q-hex-103--the-packages-information-of-a-virtual-is-of-what-its-members-hold)). The lists name a package beside a
  claimed prefix, which its own request serves ([Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)).
- Fields of a `Package` Quader does not know come from the first remote that contributes a release
  ([Q-HEX-102](#q-hex-102--the-unknown-fields-of-a-merged-package-are-the-first-contributing-remotes)). The advisories are Quader's own
  over the releases served (R-HEX-024).
- One client uses one virtual: its `hexpm` (R-HEX-022).

Acceptance criteria:

- Unit (`hex`): each row of the table above, a remote that fails, the lists and the information without a request upstream.
- Integration (`hexvirtual`): a local and a remote holding `1.0.0` of one name with other bytes: the virtual serves the local's; a
  version the remote alone holds is listed; a claimed name hides the remote's versions; the resource verifies with the virtual's key; a
  caller who may not read the local gets the remote's.

### R-HEX-020 · Virtual: publishes go to the deploy target
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package HEX-10): `writeTarget` of [virtual.go](../../../internal/formats/hex/virtual.go); unit `TestR_HEX_020_*`,
integration `hexvirtual`; the creation form's class **Virtual** with **Members** and **Deployment target**, render `new-hex-virtual`.

Every `POST`, `DELETE` and deploy of R-HEX-010, R-HEX-011, R-HEX-013 and R-HEX-014 to a virtual goes to its deploy target (R-REPO-021,
Q-HEX-29) and is decided there as a write to it is, the shadowing check of a name's first publish (R-REPO-048) included. Without one it
answers `405` `no_deploy_target` with a sentence that names the setting, **Deployment target** (`virtual.deployTarget`). The answer's `html_url`
names the target's version page, its `url` the address below the virtual the client asked at. A release a remote member alone has is `404`
to a retirement, a revert and a documentation: they act on the target.

Acceptance criteria:

- Integration (`hexvirtual`): a publish through the virtual lands in the target and is served by the virtual at once; a first publish of a
  name the remote serves is `403` without `manage`; a deploy by path, a documentation, a retirement and a revert act on the target.
- Unit (`hex`): every write without a deploy target is `405` with the setting's name.

## Clients and screens

### R-HEX-021 · The clients
Priority: **P2** · Covers: PKG-HEX-012

Status: **Built** (package HEX-13): the set `hex` runs Mix and rebar3 against Quader ([hex_test.go](../../../test/e2e/hex_test.go)).

- **Mix with the Hex client 2.8.0** on Elixir 1.20.5 and Erlang/OTP 29.2 (Q-HEX-30): `mix deps.get`, `mix deps.update`, `mix hex.outdated`,
  `mix hex.audit`, `mix hex.publish` (package and docs), `mix hex.retire`, `mix hex.publish --revert`, `mix hex.info`, `mix hex.docs fetch`.
  A Hex client older than 2.8.0 is not tested.
- **rebar3 3.28.1** for consuming (`rebar3 get-deps`, `rebar3 compile`, `rebar3 upgrade`); `rebar3 hex publish` of rebar3_hex 7.5.1 sends Mix's publish
  request [V-doc] and is not tested apart. rebar3 3.27.0 is not tested.
- **Gleam is not supported** (Q-HEX-30): it reads hex.pm's addresses and key from constants [V-doc].
- Not served (Q-HEX-20): `mix hex.owner`, `mix hex.package search`, `mix hex.user` and `mix hex.organization`, which ask hex.pm's accounts
  and its search: Quader has no route for them and refuses their requests (R-HEX-007).

Acceptance criteria:

- e2e (set `hex`, R-HEX-027).

### R-HEX-022 · Setup snippets and guide
Priority: **P2** · Covers: PKG-HEX-010, PKG-HEX-011, PKG-HEX-013

Status: **Built** (2026-12-22, package HEX-12): [setup.go](../../../internal/formats/hex/setup.go), the guide
[guide.go](../../../internal/formats/hex/guide.go) and [guide/](../../../internal/formats/hex/guide/), the key's text from the API
([setup_public_key.go](../../../internal/api/v1/setup_public_key.go), Q-HEX-122); unit `TestR_HEX_022_*`; renders `setup-hex-*`. The e2e
cases are HEX-13's; the set `hex` runs every line, `curl` included, since HEX-14.

The setup of a repository (R-UI-049) shows, for every class (Q-HEX-31, Q-HEX-32):

```shell
# Mix: the token for the repository, from a secret store or the CI's secrets; Hex keeps it nowhere
export HEX_REPOS_KEY="<token>"
# the repository's public key, once
curl -fsS -H "Authorization: $HEX_REPOS_KEY" -o quader-hex-all.pem https://quader.example.com/api/hex/acme/hex-all/public_key
mix hex.repo set hexpm --url https://quader.example.com/api/hex/acme/hex-all \
  --public-key quader-hex-all.pem --no-oauth-exchange
mix deps.get
```

```erlang
%% rebar3: ~/.config/rebar3/rebar.config; the token in HEX_REPOS_KEY as above
{rebar_packages_cdn, "https://quader.example.com/api/hex/acme/hex-all"}.
{hex, [{repos, [#{name => <<"hexpm">>,
                  repo_public_key => <<"-----BEGIN PUBLIC KEY-----\n…\n-----END PUBLIC KEY-----\n">>,
                  repo_root_keys => undefined,
                  oauth_exchange => false}]}]}.
```

```shell
# publishing from a local repository or a virtual with a deploy target; the token on a line of its own (Q-HEX-125)
export HEX_API_KEY="<token>"
HEX_API_URL=https://quader.example.com/api/hex/acme/hex-all/api mix hex.publish
```

- The key's text is the repository's primary key, written into the rebar3 snippet by the server (Q-HEX-122); without a primary key the
  snippet holds the placeholder. The fingerprint `mix hex.repo show hexpm` prints stands on the keys panel as a detail to compare (R-HEX-006).
- The install lines name the version: `{:<name>, "~> <version>"}` for Mix and `{<name>, "<version>"}` for rebar3, a remote's with a public
  package's name.
- `mix.exs` needs no change: `{:jason, "~> 1.4"}` resolves through Quader; a dependency with `repo:` or `organization:` names a repository
  the setup does not configure (Q-HEX-27).
- **`--no-oauth-exchange` is never left out** (Q-HEX-9): without it Mix sends the token to hex.pm's API [V-run]. The guide says so in one
  sentence and says that `mix hex.repo set hexpm --auth-key` would store the token in `~/.hex/hex.config` in plain text (H-4462).
- No snippet names `HEX_MIRROR`, `HEX_UNSAFE_REGISTRY` or `HEX_NO_VERIFY_REPO_ORIGIN` (Q-HEX-33).
- The guide (R-UI-049) for Mix and for rebar3; the manual's page `docs/manual/` for the format with the setup's shot.

Acceptance criteria:

- Unit (`hex`): each snippet per class with the repository's URL and key; no snippet holds a token's value.
- e2e (set `hex`): the cases run the snippets' commands as the page renders them.

### R-HEX-023 · The screens of a Hex repository
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-22): the creation form of each class (HEX-6, HEX-8, HEX-10), renders `new-hex-*`; package HEX-12: the
release's blocks ([hex-facts.ts](../../../web/src/app/views/packages/hex-facts.ts)), the README as wiki content
([view.go](../../../internal/formats/hex/view.go), Q-HEX-121), **Upload package** (R-HEX-011), the key file `public_key`; web unit tests,
`TestR_HEX_023_AReleasesPageShowsItsReadme`; renders `hex-*`, `package-hex`, `package-version-hex-*`, `repository-settings-hex`.

- **New Hex repository** offers local, remote and virtual (R-UI-067). The remote's plain path is the key, **Upstream URL**
  (`https://repo.hex.pm/` in the field; **hex.pm** as the one-click choice), **Authentication** at None and **Test connection** with its
  stages (R-HEX-018). The upstream's keys (`hex.upstreamRootKeys`, `hex.upstreamPublicKey`) and the repository name the upstream signs
  (`hex.upstreamRepositoryName`) stand behind the advanced settings, where the other formats keep an upstream's key; a test whose stage
  Keys failed for want of a key opens them at the public key (Q-HEX-123).
- A virtual's **Deployment target**, so named in the form, on its tab Members and in the manual
  ([api-and-ui.md](../api-and-ui.md#q-ui-2572--the-setting-is-the-deployment-target-in-every-text-a-reader-meets) Q-UI-2572).
- **The signing key** of every class stands in the repository's settings (R-UI-290) with its fingerprint in both forms as a detail and
  the rotation's warning (R-HEX-006).
- **A package's page** lists its releases newest first, a retired one marked with its reason and message, one retired upstream so
  marked; **a release's page** shows the README of `contents.tar.gz` when it has one (wiki content, Q-HEX-121), the description, **Licenses**, **Links**, **Build tools**,
  **Requirements** (with `optional` marked), **Elixir** when declared, **Documentation** with its download, **Download**, and the lines
  `{:<name>, "~> <version>"}` and `{<name>, "<version>"}`; the outer and inner checksums stand in the details with a copy action (R-UI-283).
- A local repository offers the upload of a `.tar` beside its `mix hex.publish` lines.

Acceptance criteria:

- Renders `hex-*` and `setup-hex-*` (both schemes, wide and narrow): the three creation flows, a package with three releases and a
  retired one, a release with README and twelve requirements, a remote's held release.

## Scanning, exposure, signatures and the Bastion

### R-HEX-024 · Advisories, dependencies, cleanup, quotas, malware; no runtime
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, packages HEX-11 and HEX-10) for every class: [advisories.go](../../../internal/formats/hex/advisories.go),
[dependencies.go](../../../internal/formats/hex/dependencies.go), [cleanup.go](../../../internal/formats/hex/cleanup.go),
[view.go](../../../internal/formats/hex/view.go), [facts.go](../../../internal/formatdata/hex/facts.go) and the source `EEF-` of
[source.go](../../../internal/vuln/advisory/source.go); unit `TestR_HEX_024_*`, kit, integration
`TestR_HEX_024_R_HEX_025_AdvisoriesFactsDependentsAndAnEndpoint` ([scan_test.go](../../../test/integration/hexlocal/scan_test.go)) and, over a remote,
`hexremote` ([remote_test.go](../../../test/integration/hexremote/remote_test.go)). Package HEX-12: the blocks of the release's page
([hex-facts.ts](../../../web/src/app/views/packages/hex-facts.ts)).

```mermaid
flowchart LR
  osv[("Quader's OSV data<br/>Hex/all.zip")] --> m["matched by name and version"]
  m --> f["findings, grade,<br/>the vulnerability block"]
  m --> g["one advisory per CVE<br/>EEF's and GitHub's records joined"]
  g --> p["packages/&lt;name&gt;: advisories,<br/>each release's advisory_indexes"]
  g --> v["versions: with_advisories"]
  p --> mix["mix deps.get warns,<br/>mix hex.audit fails"]
```

- **Advisories** (Q-HEX-34): the format's `VulnerabilityAdapter` matches OSV's `Hex` records by `affected[].package.name` and their
  `SEMVER` ranges and versions in R-HEX-003's order, a record's version without a patch read with zeros
  ([Q-HEX-81](#q-hex-81--a-records-version-without-its-patch-is-read-with-zeros)); an `affected` entry without a `package` is skipped [V-live].
  `Hex` is in `vulnerabilityEcosystems()` ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)), `repo.hex.pm` a public upstream
  (R-VULN-010). An `EEF-` record names the Erlang Ecosystem Foundation's CNA
  ([Q-HEX-82](#q-hex-82--an-eef--record-names-the-erlang-ecosystem-foundations-cna-cc-by-40)).
- **In the registry**: while the installation answers from its own data (R-VULN-017) and `Hex` is complete, `packages/<name>` carries
  `advisories` and each affected release's `advisory_indexes`, and `versions` each package's `with_advisories`, for every class. The records of
  one CVE are one advisory ([Q-HEX-83](#q-hex-83--the-records-of-one-cve-are-one-advisory-of-the-registry)); one that affects no release the
  caller sees is left out, and a name internal for the repository has none (R-VULN-010). Of a claimed name the versions copied from an upstream are named, the repository's own are withheld
  ([Q-VULN-41140](../vulnerability-scanning.md#q-vuln-41140--a-page-or-document-that-names-the-upstreams-copies-is-kept-per-set-of-them)).
  A remote copies none of hex.pm's; a virtual renders
  its own (H-4464). Mix shows them, and `mix hex.audit` fails on them [V-run]; the download policy and the vulnerability block decide what
  Quader serves (R-VULN-015).

  | Member | Value |
  |---|---|
  | `id`, `aliases` | the first record's identifier; every other identifier of the CVE's records |
  | `summary` | the record's; `Malicious code in <name>` for a malicious-package record without one, else the identifier |
  | `html_url` | `https://github.com/advisories/<GHSA>` when one of the identifiers is GitHub's, else `https://osv.dev/vulnerability/<id>` |
  | `api_url` | `https://api.osv.dev/v1/vulns/<id>`, as hex.pm writes it [V-live] |
  | `severity`, `cvss_score` | the record's level and score; none where the record has none |

- **Dependencies** (R-API-086): a release's requirements, `optional` ones as a kind of their own; `RangeHolds` answers for a candidate by the
  order alone, as Mix's solver does ([Q-HEX-80](#q-hex-80--a-range-is-read-by-the-order-alone-as-mixs-solver-reads-it)).
- **What a build runs** ([api-and-ui.md](../api-and-ui.md) R-UI-221): a release is compiled on the machine that uses it, by its build file
  (`mix.exs`, `rebar.config`, a Makefile). Its page says so with the build tools its metadata names.
- **The search** finds a release by its description (R-API-062, H-4650).
- **Cleanup**: `VersionLiner` gives major, minor and patch, one line per package, a pre-release in the numbers of its release; a rule removes a
  release with its documentation. Quotas count the tarball and the documentation.
- **Malware**: the tarball is scanned and gated as every stored file (R-MAL-013), the scanner unpacking `contents.tar.gz`; a held release
  answers `403` with R-HEX-008's body.
- **No runtime** (Q-HEX-35): `elixir` in `metadata.config` constrains the consumer's Elixir, as pub's SDK constraint does.

Acceptance criteria:

- Unit (`hex`): the adapter over the EEF's and GitHub's records of one CVE of `plug` (5.6 and 4.9 KB, as osv.dev serves them), an `affected`
  entry without a package skipped; the rendering of `advisories`, `advisory_indexes` and `with_advisories`; none while the data is off or not
  complete and none for an internal name; `RangeHolds` over `~> 1.4`, `>= 1.0.0 and < 2.0.0 or ~> 3.0`.
- Integration (`hexlocal`, the scanning's test source with `Hex` records): `advisories` of an affected release in a local with
  `matchPublicAdvisories: always`, the finding of the same version, the packages that depend on it, the search.
- Integration (`hexremote`): `advisories` and `with_advisories` of a release the remote holds, without a setting; the packages that depend on it.

### R-HEX-025 · Endpoint exposure and permissions by package
Priority: **P2** · Covers: PKG-HEX-018

Status: **Built** (2026-12-21, packages HEX-11 and HEX-10) for every class: [exposure.go](../../../internal/formats/hex/exposure.go),
[auth.go](../../../internal/formats/hex/auth.go); unit `TestR_HEX_025_ARemoteServesWhatTheRuleAndThePermissionAdmit`, kit, integration `TestR_HEX_024_R_HEX_025_AdvisoriesFactsDependentsAndAnEndpoint` (the endpoint)
and `TestR_HEX_006_To_R_HEX_012_ALocalRepository` (the permission); over a virtual, kit check 35 and integration `hexvirtual`.

- **Exposure** (R-EP-018, Q-HEX-37): `packages` globs over the name; `versions` globs over the version and `range`, a requirement of
  R-HEX-003 of at most 255 bytes, read by the order alone
  ([Q-HEX-80](#q-hex-80--a-range-is-read-by-the-order-alone-as-mixs-solver-reads-it)); `prereleases` alone decides on a version with a
  pre-release; no `distTags`. Filtered: every registry resource (a hidden
  release is absent, a package without a visible one `404`), every tarball and documentation and the API's package information.
- **Permissions by package**: a permission's name pattern (R-AUTHZ-006) applies to the package name in every route, so one pattern
  (`abc*`) hides a package from `names`, `versions`, `packages/<name>`, its tarballs and its documentation; the catalog's three folder
  patterns are not needed (PKG-HEX-018).

Acceptance criteria:

- Integration (`hexlocal`): an endpoint whose rule admits `~> 1.1` lists `1.1.0` and not `1.0.0`; a permission that excludes `abc*` hides
  `abc_x` from all five.

### R-HEX-026 · Signatures and the Bastion
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package HEX-6): the signature declaration ([signatures.go](../../../internal/formats/hex/signatures.go)) and the Bastion facts
([bastion.go](../../../internal/formats/hex/bastion.go)), kit. A tarball's route declares that Mix and rebar3 check it against the outer checksum, so a signed link of the object store may
serve it (R-STOR-071, Q-HEX-57; package HEX-14, kit check 20 and the set `hex`); documentation's route declares nothing.

- **Signatures** (R-SIG-022): a Hex package carries none; the registry is signed by the repository (R-HEX-006), which R-SIG-002's row
  states (made with this page). `Attests` "every tarball and documentation": Quader's receipt attestation of each (R-SIG-044's row).
- **The Bastion** (bastion.md) serves a Hex repository by its rules alone: tarballs and documentation are Downloads with
  `Content-Length` and a strong `ETag` of their SHA-256, a tarball immutable, documentation asked for again at each use (Q-HEX-61); `names`, `versions` and `packages/<name>` are documents with their `ETag` and
  `304`; `public_key` and `installs/hex-1.x.csv` are Computed; every `api/` route is `Volatile`, a publish refused `403 read_only` in the
  shape `erlang-term` without the body being read, so that Mix prints the sentence (Q-HEX-8120).

Acceptance criteria:

- Kit: the signature declaration and the Bastion facts.

## Tests

### R-HEX-027 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Status: **Built** (HEX-13 the e2e set `hex`; each package landed its own cases).

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | names, versions and requirements (Elixir's tables), the term reader and the term format, the registry's messages, signatures and key lists, the tarball and its checksums, the renderers, the merge, the snippets, the adapter, the Mix fingerprint; the kit's checks | strings and tarballs of a few hundred bytes built in the test; hex.pm's `packages/jason` (2,275 bytes) and `jason-1.4.4.tar` (26,112 bytes) as fixtures | about 6 |
| Integration `hexlocal` | R-HEX-002 to R-HEX-015, R-HEX-024, R-HEX-025 | tarballs of one module, under 6 KB, built in the test; four advisories of the scanning's test source | about 10 |
| Integration `hexremote` | R-HEX-016 to R-HEX-018 | the stub `test/hexstub`: three packages of one release each, signed with test root keys of its own and an RSA key | about 6 |
| Integration `hexvirtual` | R-HEX-019, R-HEX-020 | the stub with four releases, five tarballs beside them, about 5 KB each | about 10, most of it the installation's start |
| e2e `e2e (hex)` | three cases: one per client (R-HEX-021) and the signed link (R-STOR-071) | the client image; two packages of one module, a few hundred bytes each; the stub as upstream; one tarball of 5 KB for the link | the go test 51 and 79 s, the step 82 and 119 s, at a load average of 8 to 18 [V]; the leg about 9 runner-minutes [I] |

- **The e2e cases** (Q-HEX-38), in the client pod with the stack's CA in `HEX_CACERTS_PATH`, over the virtual repository (a local as
  deploy target and a remote of the stub, whose root keys the test reads from the stub, Q-HEX-130): (1) Mix: the setup's commands of
  R-HEX-022 as `client-setup` renders them, `curl`'s fetch of the key file included, `mix hex.publish package --yes` of `acme_hello` (depending on the stub's `tiny`) through
  the virtual; `mix hex.info` of both, the stub's release without a date (Q-HEX-111); a consumer's `mix deps.get` that brings both,
  writes both checksums into `mix.lock` and reads the installs file without a credential (Q-HEX-113); the same again with Hex's cache,
  answered `304` (Q-HEX-118); `mix hex.retire` of the release and `mix hex.audit` failing on it; the stub replaces `tiny`'s release,
  `mix deps.get` refuses the lock, and `mix deps.unlock tiny` with `mix deps.get` takes the new checksum (Q-HEX-108, H-4687);
  (2) rebar3 3.28.1 with the global configuration of R-HEX-022: `rebar3 get-deps` of a consumer of `acme_hello` writes both packages'
  hashes into `rebar.lock`, and a fetch from that lock with an empty cache checks them (Q-HEX-131); (3) the signed link of R-STOR-071
  (Q-HEX-57): a local's tarball through a `307` to the object store with Mix and with rebar3, then its object altered in the bucket and
  refused by both against the outer checksum.
- The set is `hex`; it runs on a push only when Hex's own files change (the word rule of `.github/scripts/e2e-legs.sh`, which matches no
  tracked file below `internal/` and `cmd/` today [V]), and in the nightly as `format-hex`. Its client image is `elixir:1.20.5-otp-29-slim`
  by digest with the Hex 2.8.0 archive built for Elixir 1.20 on OTP 29 (`builds.hex.pm`, held to its SHA-512 of `hex.csv`, Q-HEX-129) and
  the rebar3 3.28.1 escript (held to its SHA-256) and Debian's `curl` (pinned to its apt version) added (`test/e2e/hexclients`, the set `hex` of `.github/scripts/client-images.sh`, the pin `E2E_HEXCLIENTS_IMAGE`). Renovate moves the image's tag and digest only within
  OTP 29 (`allowedVersions` `/-otp-29-slim$/` in `renovate.json`), since the Hex archive's pins are for one OTP; another OTP is a hand
  edit together with them.
- **Not a test**: the client's oauth exchange without `--no-oauth-exchange`, `HEX_MIRROR` with Mix and rebar3, the update check's
  `404`, rebar3's refusal without an `ETag` and the anonymous package check before a publish were logged on 2026-12-20 [V-run]; the
  integration tier holds Quader's side of each with the requests as the clients send them.

## Changes to other pages

Made with this page: the preset's row in R-REPO-062's table and the sentence on its probe
([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row ([signatures.md](../signatures.md)); `Hex` in R-VULN-003's
list of ecosystems ([vulnerability-scanning.md](../vulnerability-scanning.md)); the page's rows in [spec/README.md](../README.md). Made by
the packages that build the format (the plan's checklist): R-REPO-080's text that a declaring format's remotes have keys, ADR-835 (HEX-1);
R-ARCH-003's tree, R-ARCH-005's route row, R-API-079's row and R-AUTH-033's row (HEX-6); R-MAL-016's row, R-SIG-044's row, R-STOR-071's
row (HEX-6); R-REPO-065's probe row, R-REPO-066's preset, R-REPO-079's row, R-OPS-049's row and R-CUR-029's guide (HEX-8); R-VULN-038's
list of formats without a runtime, the source `EEF-` of R-VULN-003, the public upstream of R-VULN-010, the formats R-EP-018 names and the rows
of R-API-086 and R-API-087 (HEX-11). Made by HEX-9: R-REPO-065's rows of the hints and R-REPO-024's stages, R-CUR-023's row,
Q-CUR-166's hint `hexNames`, R-OPS-049's mirror cell, R-ARCH-008's `ProbeRun` (Q-ARCH-1492). Made by HEX-REPLACE: R-REPO-011's settings a remote's documents
are checked with (Q-REPO-720 to Q-REPO-722), R-ARCH-008's `RemovedDocuments.Evidence` (Q-ARCH-1498, ADR-905), the event
`proxy.upstream_replaced` of R-OPS-016's table. Made by HEX-14: R-STOR-071's row and acceptance criteria
([storage.md](../storage.md)).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-HEX-006 | P2 | Organization repositories of hex.pm (Q-HEX-27): hex.pm authorizes them with a token the organization's key is traded for at hex.pm's API, which Quader cannot verify without an organization; a remote of `https://repo.hex.pm/repos/<org>/` is not offered, and `organization:` dependencies do not resolve through Quader. An organization's dependency policies (`policies/<name>`) are not served either. |

## Security notes

- **The client trusts Quader's key alone.** Every class signs what it serves with its own key (R-HEX-006); a remote verifies the
  upstream's signatures, freshness and origin before it stores anything (R-HEX-016) and holds every tarball to the verified outer
  checksum (R-HEX-017), so a client's check of Quader's signature and of the checksum in `mix.lock` covers the upstream's bytes too.
- **The token stays in Quader's hands.** The setup sends the token to Quader alone: `--no-oauth-exchange` keeps Mix from trading it at
  hex.pm (H-4450), `HEX_REPOS_KEY` keeps it out of `hex.config` (H-4462), and no snippet holds its value (R-HEX-022).
- **A key's private part is a sealed secret** of R-ARCH-021 and never leaves the custody; a remote's key is generated in the remote's
  creation like any other (Q-HEX-4). It is opened for one signature; the replica keeps the signed file, never the key (Q-HEX-119).
- **A version never changes** once published (Q-HEX-12); a revert moves it to the trash, where its version stays held.
- **Dependency confusion.** A virtual answers a name a local claims from the local alone (R-HEX-019, R-REPO-023), and the first publish of
  a name a remote serves is a `manage` holder's decision (R-REPO-048); the client asks Quader alone because Quader is its `hexpm`.
- **Untrusted input**: the tarball, `metadata.config` and the API's term bodies are read in bounds by readers that create no atom and run
  nothing (R-HEX-005, R-HEX-008).
- **No freshness of Quader's own files** (H-4463): a client configured with one key cannot tell an old signed file Quader served from a
  current one; TLS to Quader is what holds a replay out.
- **Anonymous callers are challenged** for what they may not read (`401`, never `404`), so a private repository's names stay hidden
  (R-HEX-007); only the empty `installs/hex-1.x.csv` answers every caller, before any repository is looked up, and it says nothing of any
  repository (Q-HEX-113).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-HEX-1 · A format of its own `hex` at `/api/hex/`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: files of shared packages named after a format start its e2e leg by the word rule of `e2e-legs.sh`
([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) [V]); the word `hex` matches no tracked file below `internal/` and `cmd/` today [V].

| Option | For | Against |
|---|---|---|
| (a) ID `hex`, directories `internal/formats/hex` and `internal/formatdata/hex` (chosen) | The repository's own name, which Mix, rebar3 and the specifications use; one format for every BEAM language | — |
| (b) `elixir` or `mix` | The best-known language and client | Erlang and Gleam packages are the same format; rebar3 is a client too |

**Choice:** (a). **Applied in the spec:** R-HEX-001, R-HEX-027.

### Q-HEX-2 · Every class serves a registry Quader renders and signs; a remote never passes hex.pm's files

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: hex.pm signs with root keys and a freshness header that expires after about 23 hours [V-live]; Mix 2.8.0 refuses a mirror of
hex.pm that does not serve hex.pm's key lists and header [V-run]. RPM and apk remotes pass the upstream's signed index unchanged
([formats/rpm.md](rpm.md) Q-RPM-18, [formats/alpine.md](alpine.md) Q-APK-7). A remote keeps serving and listing what it holds when the
upstream drops it or is gone ([Q-REPO-494](../repositories-and-proxy.md), the owner's rule).

| Option | For | Against |
|---|---|---|
| (a) Each class renders `Package`, `names` and `versions` from its rows and signs them with its own key (chosen) | A remote lists held versions as Q-REPO-494 asks; works when hex.pm is unreachable for longer than a freshness period; the virtual signs anyway; one trust setup for every class | Each remote needs a key (Q-HEX-4); the client's trust in hex.pm's keys is replaced by trust in Quader's |
| (b) A remote passes hex.pm's files, key lists and freshness header byte for byte | The client checks hex.pm's own signature | Every answer fails about a day after hex.pm becomes unreachable, the case a remote exists for; a dropped version disappears; a virtual cannot merge without re-signing anyway |

**Choice:** (a). **Applied in the spec:** R-HEX-006, R-HEX-012, R-HEX-016, R-HEX-019.

### Q-HEX-3 · A single RSA public key per repository, not root keys

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the specifications allow a repository either root keys (key lists, signing keys, a signed freshness header on every answer) or
one public key; Mix and rebar3 accept one key with `--public-key` and `repo_public_key` [V-doc, V-run]. The custody knows RSA keys with a
rotation model ([formats.go](../../../internal/formats/formats.go) `KeyKindRSA` [V]).

| Option | For | Against |
|---|---|---|
| (a) One RSA key, `signature` only (chosen) | The custody's kind `rsa` as it is; both clients accept it; nothing is signed per answer | A key change reconfigures every client; no freshness (H-4463) |
| (b) Root keys with ECDSA key lists and a freshness header | Key changes without reconfiguring clients; freshness | A new key kind, two lists to keep, a signature per answer; the client is set up with several root keys and a threshold |

**Choice:** (a). **Applied in the spec:** R-HEX-004, R-HEX-006.

### Q-HEX-4 · A remote of a format that declares it gets a signing key

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-REPO-080 gives keys to local and virtual repositories alone; the custody refuses a remote ([custody.go](../../../internal/repokeys/custody.go),
[format.go](../../../internal/repokeys/format.go) [V]). Q-HEX-2 needs a key for a remote.

| Option | For | Against |
|---|---|---|
| (a) `formats.SigningKeys.Remotes`: a declaring format's remotes get a key as locals do; the custody, the API and the screen honour it; ADR-835 (chosen) | One custody, one screen, one rotation for every class; other formats unchanged | A change of the platform (HEX-1, about 1.5 builder-days) |
| (b) The format keeps a remote's key in a setting of its own | No platform change | A private key outside the custody, its sealing and audit done twice |

**Choice:** (a). **Applied in the spec:** R-HEX-006 (HEX-1).

### Q-HEX-5 · Rotation `announce`; the clients switch at the promotion

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: a Hex client holds one key; `Signed.signature` holds one signature [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `announce`: the next key shown and served by the API beside the primary, resources signed by the primary until the promotion (chosen) | An administrator can hand the next key out before the switch | Clients still fail until they take the new key |
| (b) `co-sign` | — | One signature field: impossible |

**Choice:** (a). **Applied in the spec:** R-HEX-006.

### Q-HEX-6 · Every resource names the repository `hexpm`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the client compares `Package.repository` with the name it configured the repository under [V-doc]; `HEX_REPOS_KEY` applies to
`hexpm` alone [V-doc]; `mix.lock` records the repository's name [V-run]; one client can replace `hexpm` with one URL.

| Option | For | Against |
|---|---|---|
| (a) `hexpm` for every repository; the setup replaces the client's `hexpm` (chosen) | `mix.exs` unchanged; the token by `HEX_REPOS_KEY`; `mix.lock` the same as with hex.pm; every dependency through Quader | One Quader repository per client (a virtual joins the rest) |
| (b) The repository key; the client adds the repository by that name | Several Quader repositories side by side | Every dependency needs `repo:`; transitive dependencies name `hexpm`, which then goes to hex.pm itself; the token stored in `hex.config` |
| (c) A setting per repository, `hexpm` by default | Both | A setting nobody needs on the plain path; (b)'s gaps when used |

**Choice:** (a). **Applied in the spec:** R-HEX-002, R-HEX-004, R-HEX-022.

### Q-HEX-7 · A dependency's repository is not written

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: a `Dependency` without `repository` resolves in the repository of the package that names it [V-doc]; Mix writes
`repository: hexpm` into `metadata.config` for an ordinary dependency [V-run].

| Option | For | Against |
|---|---|---|
| (a) Never written: every dependency resolves in the same Quader repository (chosen) | The client stays in Quader; `hexpm` and the client's own name agree anyway | A dependency on an organization's package resolves by its name alone (Q-HEX-27) |
| (b) Written as the tarball names it | Faithful | `hexpm:<org>` sends the client to `<repo>/repos/<org>/`, which Quader does not serve |

**Choice:** (a). **Applied in the spec:** R-HEX-004.

### Q-HEX-8 · The token as Hex sends it: without a scheme, besides Bearer and Basic

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: Mix and rebar3 send `HEX_REPOS_KEY` and `HEX_API_KEY` as `Authorization: <key>` [V-run]; Cargo and RubyGems routes read that form
already (`AuthSchemeBare`, ADR-740 [V]).

| Option | For | Against |
|---|---|---|
| (a) The scheme `bare` on every route; `hex` in the Bastion's list (chosen) | The clients' own variables, no prefix to remember | — |
| (b) `Bearer` only; the setup writes `--auth-key "Bearer <token>"` | No new route declaration | The token stored in `hex.config`; `HEX_REPOS_KEY` and `HEX_API_KEY` unusable |

**Choice:** (a). **Applied in the spec:** R-HEX-007.

### Q-HEX-9 · No OAuth exchange is served; the setup turns it off

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: Mix trades the `hexpm` key at `<api_url>/oauth/token` unless `--no-oauth-exchange` is set; `api_url` is hex.pm's unless
`HEX_API_URL` names another [V-doc, V-run]. The body is an Erlang term.

| Option | For | Against |
|---|---|---|
| (a) `api/oauth/token` answers `404`; every snippet carries `--no-oauth-exchange` (chosen) | The token never travels to hex.pm by Quader's setup; no exchange to build | A setup without the flag fails, or sends the token to hex.pm when `HEX_API_URL` is not Quader's (H-4450) |
| (b) Quader answers the exchange and hands the token back | A client with `HEX_API_URL` at Quader works without the flag | A client without `HEX_API_URL` still sends the token to hex.pm; a token issued without a purpose |

**Choice:** (a). **Applied in the spec:** R-HEX-007, R-HEX-022.

### Q-HEX-10 · `public_key` follows the repository's read rule

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: `mix hex.repo add --fetch-public-key` reads `<url>/public_key` with `--auth-key` only, which would store the token [V-doc];
a private repository hides its existence from anonymous callers (R-AUTHZ-009).

| Option | For | Against |
|---|---|---|
| (a) The route answers who may read the repository; the setup fetches the key with the token by `curl` (chosen) | No existence leaks | Two commands in the setup |
| (b) Every caller reads it | `--fetch-public-key` works without a token | An anonymous caller learns that a private repository exists |

**Choice:** (a). **Applied in the spec:** R-HEX-006, R-HEX-022.

### Q-HEX-11 · Publishing with `mix hex.publish` is served

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the catalog's source supports only a file upload (PKG-HEX-012); the publish is one request with the tarball [V-run].

| Option | For | Against |
|---|---|---|
| (a) `POST api/packages/<name>/releases`, beside the upload by path and on the screen (chosen) | The client's own command, from CI too; one request | A term encoder for the answers (Q-HEX-13) |
| (b) The upload only | No API | Every publisher builds the tarball and uploads it by hand |

**Choice:** (a). **Applied in the spec:** R-HEX-010.

### Q-HEX-12 · A published version is never replaced; the same bytes answer `201`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: Cargo refuses a second publish of a version for every caller ([formats/cargo.md](cargo.md) R-CARGO-010); hex.pm allows
`--replace` within an hour [V-doc]; `mix.lock` records the outer checksum [V-run].

| Option | For | Against |
|---|---|---|
| (a) Never replaced; `replace=true` refused (chosen) | Every lock stays valid; a retry of the same publish succeeds | A broken release is fixed by a new version or a revert |
| (b) `replace=true` with `overwrite` | hex.pm's behaviour | Every lock of the version breaks |

**Choice:** (a). **Applied in the spec:** R-HEX-010.

### Q-HEX-13 · The API answers in the Erlang term format; request terms read within bounds

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the client decodes an answer only with `Content-Type: application/vnd.hex+erlang` [V-doc]; a JSON body is shown as the status's
phrase.

| Option | For | Against |
|---|---|---|
| (a) An encoder of maps, binaries, integers and lists, and a bounded decoder that creates no atom (chosen) | Mix prints Quader's sentences | A leaf of untrusted parsing |
| (b) JSON | No new encoding | Every refusal reads "Unprocessable entity" |

**Choice:** (a). **Applied in the spec:** R-HEX-008.

### Q-HEX-14 · `metadata.config` read by a bounded term reader, never evaluated

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: `metadata.config` is a file of Erlang terms ([package_tarball.md](https://github.com/hexpm/specifications/blob/main/package_tarball.md)).

| Option | For | Against |
|---|---|---|
| (a) A reader of the term syntax in Go within R-HEX-005's bounds (chosen) | Nothing is run; bounds are Quader's | A parser to keep |
| (b) An Erlang runtime | Exact | A runtime in the server for one file |

**Choice:** (a). **Applied in the spec:** R-HEX-005.

### Q-HEX-15 · Names by hex.pm's rule; versions by Elixir's `Version`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) hex.pm's name rule without its reserved names; Elixir's order and requirements (chosen) | What the clients and hex.pm accept; a package moves between hex.pm and Quader | — |
| (b) Plain SemVer 2.0 | Shared code | Elixir orders pre-releases and reads `~>` its own way |

**Choice:** (a). **Applied in the spec:** R-HEX-003. Refined in building HEX-3 (2026-12-21): a publish refuses hex.pm's reserved names
(Q-HEX-52); a route and a remote read its older names (Q-HEX-53).

### Q-HEX-16 · The registry rendered from rows per request, filtered per caller, with an `ETag`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the specifications ask a repository whose resources differ per user to set cache headers accordingly; rebar3 needs an `ETag` on
a tarball [V-doc, V-run].

| Option | For | Against |
|---|---|---|
| (a) Rendered per request from rows, `Cache-Control: private, no-cache`, a strong `ETag` and `304` (chosen) | Permissions apply to every resource; a `304` costs a rendering, not a transfer | A rendering per request; the signature once per input on a replica (Q-HEX-117) |
| (b) Stored files rebuilt at each change | Cheap reads | One file for every caller: a hidden package leaks |

**Choice:** (a). **Applied in the spec:** R-HEX-004, R-HEX-012.

### Q-HEX-17 · Documentation tarballs stored and served, not rendered

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: `mix hex.publish` publishes the documentation after the release [V-doc]; a refusal fails the command.

| Option | For | Against |
|---|---|---|
| (a) Stored beside the release, served for `mix hex.docs fetch` (chosen) | `mix hex.publish` works as written; docs offline | No hosted site |
| (b) Refused | Nothing to store | Every publisher must remember `mix hex.publish package` |

**Choice:** (a). **Applied in the spec:** R-HEX-013.

### Q-HEX-18 · Revert is a delete; retirement is the platform's yank with Hex's reason

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Revert to the trash with `delete`; retire through the `Yanker` with `deploy`, the reason and message in the format's row (chosen) | The platform's operations, audit and restore | — |
| (b) Not served | Less | `mix hex.retire` and `--revert` fail |

**Choice:** (a). **Applied in the spec:** R-HEX-014.

### Q-HEX-19 · `installs/hex-1.x.csv` answers an empty `200` to every caller

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: Mix reads it without a credential daily and prints an error for a failure [V-doc, V-run].

| Option | For | Against |
|---|---|---|
| (a) An empty `200` everywhere (chosen) | No error line; reveals nothing | No hint of a new Hex version |
| (b) `404` | Nothing to build | "Failed to check for new Hex version" daily |
| (c) A remote passes hex.pm's | Update hints | An anonymous route that depends on the repository |

**Choice:** (a), for every caller of every repository name since Q-HEX-113. **Applied in the spec:** R-HEX-009.

### Q-HEX-20 · Package information and the caller answered; owners, search, keys and organizations not

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: `mix hex.publish` without `--yes` reads the package anonymously and `users/me` [V-run]; `mix hex.info` reads the package [V-run].

| Option | For | Against |
|---|---|---|
| (a) `packages/<name>` and `users/me` answered (chosen) | The publish's prompt and `mix hex.info` work | The commands for owners, keys and organizations are refused |
| (b) Every route of hex.pm's API | Parity | Accounts and owners are Quader's members and tokens |

**Choice:** (a). **Applied in the spec:** R-HEX-002, R-HEX-015.

### Q-HEX-21 · A remote verifies hex.pm with its root keys, another upstream with its RSA key

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Root keys, key lists and freshness for hex.pm (carried by the preset); `hex.upstreamPublicKey` for another (chosen) | What the client itself checks; a stale or foreign file is never stored | Key lists to read and cache |
| (b) TLS only | Simple | A compromised CDN serves what it wants |

**Choice:** (a). **Applied in the spec:** R-HEX-016.

### Q-HEX-22 · A remote keeps its rows: held versions stay listed

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: Q-REPO-494, R-REPO-079.

| Option | For | Against |
|---|---|---|
| (a) Rows of the verified releases; a held release stays listed (chosen) | The owner's rule | — |
| (b) The upstream's latest resource re-signed as it is | Simpler | A dropped version vanishes |

**Choice:** (a). **Applied in the spec:** R-HEX-016.

### Q-HEX-23 · A remote's tarball held to the outer checksum before it is stored

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `ChecksumAlwaysVerified` with the verified outer checksum (chosen) | The checksum the client locks is the one Quader held | — |
| (b) The policy's choice | — | A tarball the signed registry does not name could be stored |

**Choice:** (a). **Applied in the spec:** R-HEX-017.

### Q-HEX-24 · A remote's `names` and `versions` list what it holds

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: neither client reads them in a resolution [V-run]; hex.pm's `names` is 390 KB gzipped [V-live].

| Option | For | Against |
|---|---|---|
| (a) Rendered from the held rows (chosen) | Cheap; names nothing the remote does not hold | A tool that walks `names` sees the cache; `packages/<name>` lists more |
| (b) The upstream's, re-signed | Complete | 1.8 MB decoded and signed per period, names the remote holds nothing of |

**Choice:** (a). **Applied in the spec:** R-HEX-016.

### Q-HEX-25 · The preset hex.pm, no extra host, no terms

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: hex.pm's terms allow access through its published interfaces [V-live]; tarballs and key lists are on `repo.hex.pm` [V-live].

| Option | For | Against |
|---|---|---|
| (a) `hex-pm` at `https://repo.hex.pm/`, default, with the root keys, without terms (chosen) | One click | — |
| (b) No preset | — | Every user types the URL and the keys |

**Choice:** (a). **Applied in the spec:** R-HEX-018.

### Q-HEX-26 · The connection test reads `names` and checks its signature

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `names` with its signature (chosen) | Every Hex repository serves it; proves the key | 390 KB for hex.pm, once per test |
| (b) `public_key` | Small | Optional in the specifications; proves no signature |

**Choice:** (a). **Applied in the spec:** R-HEX-018.

### Q-HEX-27 · Organization repositories of hex.pm deferred

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: Hex 2.8.0 authorizes an organization repository with a token traded at hex.pm's API (`mix hex.organization auth --key`),
and not with `HEX_REPOS_KEY` [V-doc]; verifying a remote of one needs an organization's key.

| Option | For | Against |
|---|---|---|
| (a) Deferred (chosen) | Nothing built that cannot be tested | `organization:` dependencies do not resolve through Quader |
| (b) A remote of `repos/<org>/` that trades the key | The catalog's PKG-HEX-006 | Unverified against hex.pm; a second credential flow |

**Choice:** (a). **Applied in the spec:** the Deferred table.

### Q-HEX-28 · Virtual: union by version, the first member wins a version, signed with the virtual's key

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Union by version in member order, claims respected (chosen) | R-REPO-019; a lock's version is found | — |
| (b) The first member that holds the name | Simple | A version only a later member holds is missing |

**Choice:** (a). **Applied in the spec:** R-HEX-019.

### Q-HEX-29 · Publishes through a virtual go to its deploy target

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) To the deploy target (chosen) | One URL for reading and publishing | — |
| (b) Refused | — | Two URLs in the setup |

**Choice:** (a). **Applied in the spec:** R-HEX-020.

### Q-HEX-30 · Clients: Mix with Hex 2.8.0 and rebar3 3.28.1; not Gleam

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the newest releases on 2026-12-20 [V-live]; Gleam has no repository setting [V-doc].

| Option | For | Against |
|---|---|---|
| (a) Mix and rebar3, the newest of each (chosen) | Both run against the stand-in [V-run] | Gleam's users are left out |
| (b) Mix only, as the catalog | One client | Erlang projects use rebar3 |

**Choice:** (a). **Applied in the spec:** R-HEX-021.

### Q-HEX-31 · The Mix setup: `mix hex.repo set hexpm`, the key file, `--no-oauth-exchange`, the token in `HEX_REPOS_KEY`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) As R-HEX-022 (chosen) | Run on 2026-12-20 [V-run]; the token kept nowhere by Hex | A variable to set in each shell and job |
| (b) `--auth-key <token>` | One command | The token in `hex.config` in plain text |

**Choice:** (a). **Applied in the spec:** R-HEX-022.

### Q-HEX-32 · rebar3's setup: the CDN setting and `hexpm`'s key in the global configuration

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: rebar3 forces `hexpm`'s URL to `rebar_packages_cdn` [V-doc]; the snippet ran [V-run]; rebar3 did not trade the key without
`oauth_exchange => false`, which the snippet keeps against a client that would.

| Option | For | Against |
|---|---|---|
| (a) `rebar_packages_cdn` and a `hexpm` entry with the key, in `~/.config/rebar3/rebar.config` (chosen) | Every project of the user; verified | The key's text in the file |
| (b) `HEX_MIRROR` | One variable | No signature checked at all (H-4454) |

**Choice:** (a). **Applied in the spec:** R-HEX-022.

### Q-HEX-33 · No `HEX_MIRROR` in any setup

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Never offered (chosen) | Mix refuses it, rebar3 turns verification off [V-run] | — |
| (b) Offered for rebar3 | Short | Unverified packages |

**Choice:** (a). **Applied in the spec:** R-HEX-022.

### Q-HEX-34 · Advisories in `packages/<name>` from Quader's OSV `Hex` data

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: OSV publishes `Hex` [V-live]; pub answers advisories from Quader's data ([formats/pub.md](pub.md) Q-PUB-26).

| Option | For | Against |
|---|---|---|
| (a) Quader's data for every class (chosen) | One source with the installation's report and gate; local packages covered | None when the installation does not import `Hex` (H-4464) |
| (b) hex.pm's passed through a remote | hex.pm's own view | Locals have none; two sources disagree |

**Choice:** (a). **Applied in the spec:** R-HEX-024.

### Q-HEX-35 · The format declares no runtime

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) None (chosen) | `elixir` is a constraint, not a shipped runtime, as pub (Q-PUB-28) and RubyGems decided | — |
| (b) Elixir's and Erlang/OTP's end of life | endoflife.date has both [V-live] | Says nothing of the package |

**Choice:** (a). **Applied in the spec:** R-HEX-024.

### Q-HEX-36 · No Bastion error shape of its own

Status: **Superseded on 2026-12-28 by [Q-HEX-8120](#q-hex-8120--a-bastion-answers-below-api-in-erlang-terms)**; decided by the development
agent on 2026-12-20.

| Option | For | Against |
|---|---|---|
| (a) The shape `text` (chosen) | No change of the Bastion's interface | Through a Bastion Mix prints the status alone |
| (b) A shape `hex` with a term body | Sentences through a Bastion | A term encoder in the Bastion for a read-only edge |

**Choice:** (a). **Applied in the spec:** R-HEX-026.

### Q-HEX-37 · Exposure by name, version and requirement

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `packages`, `versions` with `range` as an Elixir requirement, `prereleases` (chosen) | What other formats offer | — |

**Choice:** (a). **Applied in the spec:** R-HEX-025.

### Q-HEX-38 · The e2e set: one image with Mix and rebar3, two cases

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: `elixir:1.20.5-otp-29-slim` is 138.7 MB compressed and 334 MB unpacked on arm64 [V-live, V-run]; rebar3 3.28.1 is an escript of
872,698 bytes [V-live].

| Option | For | Against |
|---|---|---|
| (a) The Elixir image with the Hex archive and the rebar3 escript, one case per client (chosen) | One image pull; each client's own setup shown once | — |
| (b) Two images | — | A second pull for one case |

**Choice:** (a). **Applied in the spec:** R-HEX-027.

### Q-HEX-39 · The integration tiers use a stub of a Hex repository with test root keys

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `test/hexstub`: three packages, test root keys, key lists, freshness header, an RSA key, a switch that drops a release and one that changes a tarball (chosen) | Every check of R-HEX-016 without hex.pm | A stub to keep |
| (b) hex.pm | Real | A test that depends on the internet |

**Choice:** (a). **Applied in the spec:** R-HEX-027.

### Q-HEX-40 · `metadata.config` is read as hex_core's lexer reads it, not as Erlang's

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-2 — selected from the options below; it stands until
the owner objects. Built: [lex.go](../../../internal/formats/hex/erlterm/lex.go), [parse.go](../../../internal/formats/hex/erlterm/parse.go).

Context: Mix's Hex and rebar3 read `metadata.config` with hex_core's lexer `safe_erl_term` and `erl_parse:parse_term/1`, after decoding
the file as UTF-8 or else as Latin-1 [V-doc `hex_tarball.erl`, `safe_erl_term.xrl`]. That lexer knows no float, variable, comment or
character literal, reads `\x41` as `x41` and `\12` as `12`, and drops a backslash together with a space or control character after
it; Erlang's own `erl_scan` reads all of them otherwise.

| Option | For | Against |
|---|---|---|
| (a) hex_core's lexer and parser, held to hex_core 0.22.0's verdicts on every case (chosen) | Quader reads a file as every client reads it; a file Quader takes, a client takes, but for H-4522 | Its quirks are kept |
| (b) Erlang's `erl_scan` | The language's own rules | Takes files no client unpacks, and reads some escapes otherwise than the client |

**Choice:** (a). **Applied in the spec:** R-HEX-005.

### Q-HEX-41 · The term reader refuses a key twice, an integer outside int64 and a segment type other than `utf8`; atoms are text

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-2 — selected from the options below; it stands until
the owner objects. Built: [erlterm.go](../../../internal/formats/hex/erlterm/erlterm.go), [parse.go](../../../internal/formats/hex/erlterm/parse.go).

Context: hex_core takes the last value of a key written twice, in the file and in a map, reads integers of any size and every segment
type `erl_parse` knows, and takes only atoms its runtime already has [V-run 2026-12-21, `testdata/hex_core.txt`]. Hex's writer writes
binary keys once each, small integers, `/utf8` alone, and no atom but `true`, `false` and `undefined` [V-doc `hex_tarball.erl`].

| Option | For | Against |
|---|---|---|
| (a) Refuse a key twice, a key that is no binary, an integer outside int64 and a type other than `utf8`; read an atom as its text (chosen) | No two readings of one file between Quader and a client; no number without bound; what Quader cannot know, the client's atom table, does not decide | A file with an atom the client lacks is taken and fails at the client (H-4522) |
| (b) hex_core's readings | Exactly the client's verdict | The last of two keys decides what Quader shows and checks; integers without bound |

**Choice:** (a). **Applied in the spec:** R-HEX-005.

### Q-HEX-42 · The term decoder reads what Hex's clients write: tuples, charlists, Latin-1 atoms, atoms of 255 characters

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-2 — selected from the options below; it stands until
the owner objects. Built: [decode.go](../../../internal/formats/hex/etf/decode.go).

Context: R-HEX-008 named maps, lists, binaries, small integers, booleans and atoms of at most 255 bytes. `term_to_binary/1` writes a list
of bytes as a charlist (`STRING_EXT`), integers past 2^31 as big integers, an atom of 255 characters in up to 1,020 bytes, and before
OTP 26 every Latin-1 atom as `ATOM_EXT` [V-run, `etf/testdata/accepted.txt`].

| Option | For | Against |
|---|---|---|
| (a) Erlang's forms of the same terms: tuples, charlists, integers within int64, Latin-1 atoms, the atom bound in characters (chosen) | A body a client of an older OTP writes is read; one rule with Erlang's | A few more tags to read |
| (b) The named subset only | Smaller | A client's body refused for the form, not the term |

**Choice:** (a). **Applied in the spec:** R-HEX-008.

### Q-HEX-44 · Registry messages are read on `protowire`: unknown fields kept, a field twice refused

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-4 — selected from the options below; it stands until
the owner objects. Built: [wire.go](../../../internal/formats/hex/registry/wire.go), [messages.go](../../../internal/formats/hex/registry/messages.go).

Context: the messages are proto2 (hex_core 0.22.0's `proto/hex_pb_*.proto`, commit `e15d3a2e3ad6`); hex.pm added `published_at` and the
advisories to `Package` after clients that do not know them [V-doc]. The repository decodes protobuf without generated code
([profile_labels.go](../../../internal/support/profile_labels.go) [V]); `protowire` is in `go.mod` [V].

| Option | For | Against |
|---|---|---|
| (a) Hand-written readers on `protowire`: a field the reader does not know kept as its bytes and written after the known ones; a singular field twice, a wire type the field does not have, a group and a missing required field refused (chosen) | No `protoc` and no generated files in the build; nothing an upstream adds is lost; no file reads two ways | Unknown fields move behind the known ones when a message is written again |
| (b) Generated code with `protoc-gen-go` | Unknown fields kept by the runtime | A code generator and its pin in the build for five messages; proto2's last value of a field twice taken silently |
| (c) Hand-written readers that take the last of a field written twice, as protobuf does | Every file a generated parser reads | A file whose `name` or `repository` is written twice shows Quader one value and a check another |

Verified: hex.pm's `packages/jason`, `names` and `versions` are read and written again byte for byte [V-run 2026-12-21].

**Choice:** (a). **Applied in the spec:** R-HEX-004.

### Q-HEX-45 · Key lists checked as hex_core 0.22.0 checks them; the caller keeps them

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-4 — selected from the options below; it stands until
the owner objects. Built: [keylists.go](../../../internal/formats/hex/registry/keylists.go), [freshness.go](../../../internal/formats/hex/registry/freshness.go).

Context: the specifications' `registry-signing-keys.md` gives a client's checks as procedures; hex_core 0.22.0's `hex_registry.erl`
implements them as functions of the fetched files, the stored files, the root keys and the time (`update_key_lists/3`,
`unpack_key_lists/2`, `check_freshness/4`) [V-doc]. A leaf does no I/O and keeps no state (R-ARCH-002).

| Option | For | Against |
|---|---|---|
| (a) The same functions: fetched and stored files and the time given; the remote of HEX-8 fetches and stores (chosen) | One reading of the specification with the client's; each check testable at a fixed time | The caller must hand in its stored lists, or it has no rollback check; the remote keeps them in `hex_key_lists`, which neither the cache's cleanup nor a restore's purge empties |
| (b) A verifier that fetches and caches the lists itself | One call for the remote | I/O and state in a leaf; the stub and the tests would need a server |

Verified: hex.pm's lists and a repository hex_core signed pass the unit tests; hex_core passed the lists and files the leaf signed
[V-run 2026-12-21, [testdata](../../../internal/formats/hex/registry/testdata/README.md)].

**Choice:** (a). **Applied in the spec:** R-HEX-016.

### Q-HEX-46 · A registry file's bounds: 16 MiB, 16 signatures, 2,000,000 fields

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-4 — selected from the options below; it stands until
the owner objects. Built: [registry.go](../../../internal/formats/hex/registry/registry.go).

Context: a file is decompressed and its `Signed` decoded before any signature is checked. hex_core bounds the decompressed file at
16 MiB and a key list at 64 KiB, and counts `signatures` entries before it decodes them (more than 16: not signed) [V-doc]. A message of
tiny fields builds many values from few bytes. hex.pm's `versions`, its largest file, held 1,818,843 bytes and 250,196 fields of 23,944
packages on 2026-12-21 [V-live]. The bound counts the payload, its signature and the fields around them, so a resource Quader renders
stays 2 KiB below it: the longest key a repository takes signs 1,024 bytes.

| Option | For | Against |
|---|---|---|
| (a) hex_core's bounds and at most 2,000,000 fields per message, nested ones counted (chosen) | What a client accepts; the values a file builds are bounded, eight times hex.pm's largest | A repository eight times hex.pm's size is refused |
| (b) hex_core's bounds alone | The client's verdict exactly | 16 MiB of two-byte fields builds about eight million values |

**Choice:** (a). **Applied in the spec:** R-HEX-004. The bounds say what is refused; what a read charges the memory guard below them follows
the file ([Q-HEX-170](#q-hex-170--a-read-of-a-registry-file-charges-what-it-unpacks-to-and-what-is-decoded-of-it)).

### Q-HEX-47 · The leaf also writes a repository with root keys

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-4 — selected from the options below; it stands until
the owner objects. Built: [build.go](../../../internal/formats/hex/registry/build.go).

Context: Quader's repositories sign with one RSA key (Q-HEX-3). The stub of an upstream like hex.pm (Q-HEX-39) and the unit tests need
key lists, files signed by signing keys and freshness headers.

| Option | For | Against |
|---|---|---|
| (a) The builders in the leaf beside the verifier (chosen) | The prefixes, the key IDs and the header written once, where they are read; the stub imports them | Code the product does not call |
| (b) The builders in `test/hexstub` | Only the product's code in the leaf | A second implementation of the encoding that could agree with a wrong verifier |

**Choice:** (a). **Applied in the spec:** R-HEX-016, R-HEX-027.

### Q-HEX-50 · A release's version is hex.pm's: no build metadata, a pre-release of at most 64 bytes

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-3 — selected from the options below; it stands until
the owner objects. Built: [version.go](../../../internal/formats/hex/hexver/version.go) (`CheckRelease`).

Context: Elixir's `Version` reads build metadata and ignores it in the order, so `1.0.0+a` and `1.0.0+b` compare equal. Hex 2.8.0's
solver drops it (`to_constraint!/1` of a version sets `build: nil`) and hex.pm refuses it in a release with "build number not allowed",
and a pre-release over 64 bytes [V-doc `lib/hexpm/ecto/version.ex`]. None of hex.pm's 190,005 versions has build metadata [V-live
2026-12-21].

| Option | For | Against |
|---|---|---|
| (a) hex.pm's rule for a release (chosen) | Two releases a client cannot tell apart never exist; a package moves to hex.pm | A version Elixir reads is refused at a publish |
| (b) Every version Elixir reads, two that differ in build metadata ordered by bytes (the spec before) | Takes what Mix builds | The client resolves both to one version and fetches either |

**Choice:** (a). **Applied in the spec:** R-HEX-003.

### Q-HEX-51 · A requirement is what Hex's client reads: no `!=` and `!`, at most 255 bytes

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-3 — selected from the options below; it stands until
the owner objects. Built: [requirement.go](../../../internal/formats/hex/hexver/requirement.go) (`ParseRequirement`).

Context: Elixir 1.20.5 reads `!=` and `!` with a deprecation warning. Hex 2.8.0's requirement reader (hex_solver 0.3.2) knows neither,
and hex.pm refuses `!=` and a requirement over 255 bytes [V-doc]. The spec had named `!=` and 512 bytes.

| Option | For | Against |
|---|---|---|
| (a) Elixir's grammar without `!=` and `!`, at most 255 bytes (chosen) | Every requirement Quader takes, the client resolves and hex.pm takes | — |
| (b) Elixir's grammar whole, 512 bytes | One rule with Elixir | A package whose dependency the client cannot read |

**Choice:** (a). **Applied in the spec:** R-HEX-003, R-HEX-025.

### Q-HEX-52 · A publish refuses hex.pm's reserved names

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-3 — selected from the options below; it stands until
the owner objects; it changes Q-HEX-15's "without its reserved names". Built: [name.go](../../../internal/formats/hex/hexver/name.go)
(`CheckNewName`, `Reserved`).

Context: hex.pm refuses 107 names for a new package: Elixir's and Erlang/OTP's applications, the build tools, Windows device names and
names of its own site [V-doc `package.ex`]. A dependency named like an OTP or Elixir application clashes with that application in the
client's build; one named `con` or `lpt1` cannot be checked out on Windows.

| Option | For | Against |
|---|---|---|
| (a) hex.pm's list whole (chosen) | No package that breaks a client's build; a name Quader takes, hex.pm takes; one list kept as hex.pm keeps it | A private package cannot be named `www` or `docs` |
| (b) No reserved names (Q-HEX-15 before) | Any name of the rule | `logger` or `con` is taken and breaks the clients that depend on it |
| (c) The names that break a build only | Fewer refusals | A list of Quader's own to keep beside hex.pm's |

**Choice:** (a). **Applied in the spec:** R-HEX-003.

### Q-HEX-53 · A route and a remote read hex.pm's older names

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-3 — selected from the options below; it stands until
the owner objects. Built: [name.go](../../../internal/formats/hex/hexver/name.go) (`ValidLegacyName`).

Context: 17 of hex.pm's 23,947 names were published under an older rule and fail today's: upper-case letters (`addressBook`,
`kavaCosmosApiClient`, `yEnc`) and a `_` at the end (`wax_`, `t__`); 3 are reserved today (`elixirc`, `search`, `stats`) [V-live
2026-12-21].

| Option | For | Against |
|---|---|---|
| (a) A route and a remote read `[a-z][a-zA-Z0-9_]*` of 2 to 63 bytes; a publish the rule of Q-HEX-52 (chosen) | Every package of hex.pm reads through a remote; no new name of the older rule is made | Two rules |
| (b) Today's rule everywhere | One rule | 17 packages of hex.pm answer `404` through a remote |

**Choice:** (a). **Applied in the spec:** R-HEX-003.

### Q-HEX-54 · `contents.tar.gz` held to the client's extraction; `CHECKSUM` of either case

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-5 — selected from the options below; it stands until
the owner objects. Built: [contents.go](../../../internal/formats/hex/tarball/contents.go), [tarball.go](../../../internal/formats/hex/tarball/tarball.go).

Context: hex_core 0.22.0 (commit `e15d3a2e3ad6`) unpacks `contents.tar.gz` with its `hex_erl_tar`: it strips a leading `/`, refuses a
path or a symbolic link that leaves the directory (`unsafe_path`, `unsafe_symlink`), ignores a hard link and makes a device an empty
file; it bounds the declared bytes (128 MiB) and has no bound of entries or ratio. Its writer writes files, directories and symbolic
links. It decodes `CHECKSUM` with `binary:decode_hex/1`, which takes either case [V-doc `src/hex_tarball.erl`, `src/hex_erl_tar.erl`].

| Option | For | Against |
|---|---|---|
| (a) The client's path and link rules, a hard link and a device refused, 10,000 entries and 100:1 over the stream; `CHECKSUM` of either case (chosen) | What a client would refuse never lands; a bomb ends early; a tarball hex_core reads is not refused for its case | A hard link or a device the client takes is refused (H-4601) |
| (b) The client's rules alone | Every tarball the client unpacks is taken | No bound of entries or ratio; a device lands |
| (c) Upper-case `CHECKSUM` only, as the specification writes it | Strict | Refuses a tarball every client reads |

**Choice:** (a). **Applied in the spec:** R-HEX-005.

### Q-HEX-55 · The README is the root's `README`, Markdown first, cut at 64 KiB

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-5 — selected from the options below; it stands until
the owner objects. Built: [contents.go](../../../internal/formats/hex/tarball/contents.go) (`readmeRank`).

Context: Hex has no README field; Hex 2.8.0 packs `README*` and `readme*` of the root by default (`Hex.Package.default_files/0`, tag
`v2.8.0`, commit `a0e90d9519ae`, `lib/hex/package.ex` [V-doc]), and the release's page shows it (R-HEX-023). jason 1.4.4 packs
`README.md` of 5,244 bytes [V-live 2026-12-21].

| Option | For | Against |
|---|---|---|
| (a) A file at the root named `README`, case aside, alone or with an extension: `.md`, then `.markdown`, none, `.txt`, any other; the first of a rank; at most 64 KiB, cut on a character and marked (chosen) | Found in the walk the bounds already make; a page's size bounded | A README under a directory is not shown |
| (b) The README the files of `metadata.config` name | The package's own list | `files` names directories too; a second walk |

**Choice:** (a). **Applied in the spec:** R-HEX-005.

### Q-HEX-56 · The installs file follows the repository's read rule

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-6 — selected from the options below. **Superseded**
on 2026-12-21 by [Q-HEX-113](#q-hex-113--the-installs-file-is-the-routes-constant-answer), which chose (c): the file answers every caller
again, before the repository is looked up.

Context: Q-HEX-19 answers every caller of every repository, also of a key that does not exist. The dispatcher resolves the repository
before a route runs: an anonymous caller of a key that does not exist hears the challenge there, and a route that answered anonymous
callers of a private repository would tell the two apart.

| Option | For | Against |
|---|---|---|
| (a) The read rule of every route (chosen) | Tells nobody which private repositories exist; no change to the dispatcher | Mix's daily check fails on a repository an anonymous caller cannot read |
| (b) The route answers anonymous callers | No failed check on an existing repository | A `200` for a private key and a `401` for an absent one name the private repositories |
| (c) A dispatcher rule that answers the path before it resolves a repository | Q-HEX-19 as written, nothing revealed | A new contract field and a dispatcher path for one file |

**Choice:** (a), until (c) is worth a contract change; Q-HEX-113 takes (c). **Applied in the spec:** R-HEX-009.

### Q-HEX-57 · A tarball's route declares a client digest once Mix and rebar3 show the check

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-6 — selected from the options below; it stands until
the owner objects. Built: [routes.go](../../../internal/formats/hex/routes.go) `tarballClientDigest` (HEX-14).

Context: a route that declares that every client checks a digest may hand a download to a signed link of the object store (R-STOR-070).
Mix and rebar3 check a tarball against the outer checksum of the signed `packages/<name>` [V-doc]; whether both follow a redirect to
another origin, and keep the check there, was not read.

| Option | For | Against |
|---|---|---|
| (a) No declaration until a client's run shows the redirect and the check (chosen) | No download handed to a link a client might not check | Each tarball passes through the replica until then |
| (b) Declare it on the docs' word | Downloads off the replica | A declaration without evidence, which R-STOR-071 forbids |

**Choice:** (a). **Applied in the spec:** R-HEX-026, R-STOR-071's row. *Changed on 2026-12-22 by package HEX-14: the run shows both, so
`hex.tarball.get` declares; `hex.docs.get` does not, as documentation has no checksum in the registry.*

What the run showed [V-run, 2026-12-22]:

- **The redirect.** In the set `hex` (`TestR_HEX_021_R_STOR_071_MixAndRebar3CheckALink`), with the switch on and `minSize` 0, Mix with
  Hex 2.8.0 and rebar3 3.28.1, set up by the repository's snippets with an empty cache and no lock file, fetched a local's tarball
  through a `307` to a link of the object store; the links issued for `hex` rose with each fetch.
- **The check.** The tarball's object overwritten in the bucket with the same members and another outer checksum (the first header's time
  flipped): Mix stops with "Checksum mismatch against registry (outer)", rebar3 with `bad_registry_checksum` (its escript then crashes on
  the error's text, exit 127); the links issued rose again, so the bytes came from the link.
- **No credential at the link's origin.** The dev profile's object store accepts a link that also carries an `Authorization` header, so
  the set cannot show what a client sends there. A probe with both clients against two loopback servers, the first answering `307` to the
  second, showed both sending the repository key to the first and nothing to the second, for `packages/<name>` and the tarball alike.

**What it saves per tarball**: with the switch on (R-STOR-070; off by default) and a tarball of at least `minSize` (1 MiB by default), the
replica answers a `307` whose `Location` held 620 bytes in the set's run [V-run] in place of the tarball, and the tarball's bytes no longer cross
the replica twice (from the object store, to the edge) [I]. A tarball below `minSize` streams as before; most packages' tarballs are tens of
kilobytes (`jason-1.4.4.tar` 26,112 bytes), so with the default `minSize` the saving is for the large ones, and an administrator who
lowers `minSize` moves the small ones too.

### Q-HEX-58 · The API's reads are Volatile

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-6 — selected from the options below; it stands until
the owner objects. Built: [routes.go](../../../internal/formats/hex/routes.go).

Context: R-HEX-002's table called `api/packages/<name>` and `api/users/me` Computed; R-HEX-026 says every `api/` route is Volatile.

| Option | For | Against |
|---|---|---|
| (a) Volatile, as R-HEX-026 says (chosen) | They answer for the request and its caller, as every `api/` route; nothing caches them | — |
| (b) Computed | — | A Bastion would serve a caller's answer from its rules |

**Choice:** (a). **Applied in the spec:** R-HEX-002.

### Q-HEX-59 · A release the malware gate holds is one found infected and not released

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-6 — selected from the options below; it stands until
the owner objects. Built: the queries `HexListed` and `HexPackageReleases` of
[hex.sql](../../../internal/meta/postgres/queries/hex.sql).

Context: R-HEX-012 leaves out a release the gate holds. A scan that has not ended yet is no verdict; the gate decides that download when
it is asked (R-MAL-013).

| Option | For | Against |
|---|---|---|
| (a) Infected and not released (chosen) | A release appears as it is published; the tarball's download is the gate's | A client may resolve a release whose download the gate still holds |
| (b) Every release without a clean verdict | A client never resolves what it cannot fetch | A publish is invisible until its scan ends; the registry depends on the scanner |

**Choice:** (a). **Applied in the spec:** R-HEX-012.

### Q-HEX-60 · A publish checks `deploy` on the release once its body is read

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-6 — selected from the options below; it stands until
the owner objects. Built: [publish.go](../../../internal/formats/hex/publish.go).

Context: the release's name and version are in the tarball; a grant may name a package or a path. The dispatcher's coarse check runs
before the body is read (R-HEX-010).

| Option | For | Against |
|---|---|---|
| (a) The coarse check before the body, the full check on the release's name, version and path after it (chosen) | A grant by package or path decides on what is published | A caller with `deploy` on another package sends its body before the refusal |
| (b) The full check on the path's name before the body | No body sent for a refused name | The path's version is unknown; a path pattern cannot be judged |

**Choice:** (a). A deploy by path names the release in its path and is checked before its body. **Applied in the spec:** R-HEX-010.

### Q-HEX-61 · Documentation is replaced with `deploy` alone and asked for again at each use

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-7 — selected from the options below; it stands until
the owner objects. Built: [docs.go](../../../internal/formats/hex/docs.go).

Context: `mix hex.publish docs` sends the documentation of a published release again. The item store takes `delete` for a write over a
stored file; a tarball is immutable to every cache (Q-HEX-12).

| Option | For | Against |
|---|---|---|
| (a) A publish replaces exactly the documentation it found, with `deploy` (`Commit.MayReplace`); served with `private, no-cache` and its `ETag` (chosen) | A publisher's token corrects its documentation; two publishes at once cannot overwrite each other unseen (`409`) | A client asks again before it uses its copy: one `304` |
| (b) `delete` for a replacement | The store's rule as it is | A CI token with `deploy` could publish documentation once, and Mix's second run fails |
| (c) Documentation once, as the tarball | Immutable everywhere | Not what Mix and hex.pm do; a wrong page would need a new release |

**Choice:** (a). **Applied in the spec:** R-HEX-013, R-HEX-026.

### Q-HEX-62 · A retirement and the platform's yank are one state with one text

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-7 — selected from the options below; it stands until
the owner objects. Built: [retire.go](../../../internal/formats/hex/retire.go).

Context: Hex's retirement is a reason of five and a message of at most 140 characters; the platform's yank (R-API-085) is one text of at most
512 characters that the screen shows and edits. Both write the same release.

| Option | For | Against |
|---|---|---|
| (a) `other` is the message alone, any other reason `<reason>: <message>`, read back the same way; the row keeps the whole text, clients get 140 characters (chosen) | The screen shows why without a field of its own, and an edit there keeps or sets Hex's reason | A message of `other` that starts with `security: ` reads as the reason `security` once it is edited on the screen |
| (b) The screen's yank is always `other` | No text to parse | An edit of the message on the screen loses `security`, which `mix hex.audit` prints |
| (c) A reason field in the platform's yank | Exact | A field in the API and the dialog for one format |
| (d) Refuse a platform's reason over 140 characters | Nothing cut | The same dialog refuses what it takes for every other format |

**Choice:** (a). The screens say Mix's word, **Retired** and **Retire version**, and what Mix does with it, as Q-UI-2424 has it: a retired
release still installs, so the sentence of a yank would be wrong. Migration `00339` widens the column from 140 characters to 2,048 bytes, which holds 512 characters. **Applied in the spec:** R-HEX-014.

### Q-HEX-63 · A documentation's publish names the release's page in `Location`

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-7 — selected from the options below; it stands until
the owner objects. Built: [docs.go](../../../internal/formats/hex/docs.go).

Context: After `POST …/docs` Mix 2.8.0 prints "Docs will soon be available at" and, for an API that is not hex.pm's, the answer's
`location` header [V-doc `hex.publish.ex`].

| Option | For | Against |
|---|---|---|
| (a) The release's page in the web interface, the tarball's address where there is no web interface; `url` in the body is the tarball (chosen) | The user opens what the line names | `Location` names a page about the resource, not the resource |
| (b) The tarball's address | The resource itself | Mix sends its user to a file a browser downloads |

**Choice:** (a). **Applied in the spec:** R-HEX-013.

### Q-HEX-64 · One release's information is served too

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-7 — selected from the options below; it stands until
the owner objects. Built: [info.go](../../../internal/formats/hex/info.go).

Context: `mix hex.info <name> <version>` reads `GET api/packages/<name>/releases/<version>` [V-doc `hex.info.ex`], and every `url` a publish and
the package's information name is that address. The plan listed the package's read alone.

| Option | For | Against |
|---|---|---|
| (a) The route with what Mix prints, `retirement` always there and `nil` for none (chosen) | No `url` Quader hands out leads to a `404`; Mix, which reads a map without `retirement` as retired, prints it right | One route more |
| (b) Leave it out | The plan as it was | `mix hex.info acme_tiny 0.1.0` says there is no such release while `mix deps.get` fetches it |

**Choice:** (a). **Applied in the spec:** R-HEX-002, R-HEX-015.

### Q-HEX-65 · A retirement without a message is taken, and retiring twice sets the newer one

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-7 — selected from the options below; it stands until
the owner objects. Built: [retire.go](../../../internal/formats/hex/retire.go).

Context: hex.pm takes an empty message, refuses one or two characters and more than 140, and overwrites an earlier retirement [V-doc
`release_retirement.ex`]; Mix itself always sends `--message`.

| Option | For | Against |
|---|---|---|
| (a) hex.pm's rule; unretiring a release that is not retired answers `204` (chosen) | A script written for hex.pm works; a retry of the same call changes and records nothing | A release may be retired with no word of why |
| (b) A message always | Always a why | Refuses what hex.pm takes; the platform's yank has an optional reason too |

**Choice:** (a). A member the map holds besides is passed over. **Applied in the spec:** R-HEX-014.

### Q-HEX-66 · Documentation is read by who reads the package

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-7 — selected from the options below; it stands until
the owner objects. Built: [docs.go](../../../internal/formats/hex/docs.go).

Context: A repository may have a lower level for its wiki than for its artifacts (R-AUTHZ-034), a format's choice (`Facts.Wiki`). A wiki route
is a `Metadata` or `Computed` read; the documentation tarball is a stored file, served as a `Download`, also at `/files/`.

| Option | For | Against |
|---|---|---|
| (a) The tarball is a file of the release: read with the artifacts, `Wiki` stays unset (chosen) | One rule on every way to the file: `docs/`, `/files/`, the page's files, a copy, the Bastion | A Hex repository offers no wiki level of its own (H-4640) |
| (b) The tarball is wiki content | A repository can keep documentation from those who may install | Every way to a stored file would ask a second right; the format has no README on a page yet, the other half of the level |

**Choice:** (a). Package HEX-12 put the README on the page and gave the format its wiki level with it (Q-HEX-121). **Applied in the spec:** R-HEX-013, R-AUTHZ-034's row.

### Q-HEX-67 · Documentation follows its release and is never served without it

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-7 — selected from the options below; it stands until
the owner objects. Built: [hooks.go](../../../internal/formats/hex/hooks.go).

Context: The documentation is an item of its own in the trash can. Its release may be gone when somebody restores it alone.

| Option | For | Against |
|---|---|---|
| (a) A removal of the tarball takes the documentation into the same removal; a restore of documentation whose release the repository does not serve answers `409` (chosen) | A revert and a delete on the screen are one act and one restore; no file stands beside a release that is not there | Who wants the documentation alone back restores the release first |
| (b) The documentation stays when the tarball goes | Less to do | `docs/` serves documentation of a release the registry does not list, and the next publish of the version inherits it |

**Choice:** (a). The caller of a revert needs `delete` on both paths, asked whether or not there is documentation, so that the answer tells nothing of a file they cannot see. **Applied in the spec:** R-HEX-013, R-HEX-014.

### Q-HEX-68 · `users/me` names a caller as the platform does

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-7 — selected from the options below; it stands until
the owner objects. Built: [info.go](../../../internal/formats/hex/info.go).

Context: `mix hex.publish` prints the username and, without organizations, publishes for the caller [V-doc]. A service account and a CI identity
may have a user's name.

| Option | For | Against |
|---|---|---|
| (a) `sa:<name>` and `ci:<name>` beside a user's plain name, as R-AUTH-033 writes them; the address of the account the token belongs to, `nil` where Quader knows none (chosen) | The caller sees which identity publishes; nobody's address but their own is answered | — |
| (b) The plain name for all | Shorter | A service account `alice` looks like the user |
| (c) No address | Nothing personal in the answer | A client that prints it shows an empty line; the caller asks about themselves |

**Choice:** (a). **Applied in the spec:** R-HEX-015.

### Q-HEX-70 · The freshness stands as a line before the stored package

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-8 — selected from the options below; it stands until
the owner objects. Built: `AcceptResponse` of [remote.go](../../../internal/formats/hex/remote.go), `splitFreshness` of
[verify.go](../../../internal/formats/hex/verify.go).

Context: a package is checked with its `x-hex-freshness` header, and the engine's `PrepareFill` sees the bytes alone (R-HEX-016).

| Option | For | Against |
|---|---|---|
| (a) `AcceptResponse` writes the header as one line before the file (chosen) | The check runs before anything is stored; the contract stays as it is | The stored document is not the upstream's file byte for byte; no client gets it |
| (b) The headers handed to `PrepareFill` | The file stays as it came | A change of the contract for one format |
| (c) The check in `AcceptResponse` | No line | It would read the whole file there, past the engine's bounds |

**Choice:** (a). **Applied in the spec:** R-HEX-016.

### Q-HEX-71 · A package and the key lists are fresh for 600 s, and no request is conditional

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-8 — selected from the options below; it stands until
the owner objects. Built: `remoteMetadataTTL`, `remoteNotFoundTTL` of [remote.go](../../../internal/formats/hex/remote.go).

Context: hex.pm names `max-age=3600` and a freshness of about 23 hours for a package [V-live 2026-12-21]. A `304` carries no file to
check the header's hash of.

| Option | For | Against |
|---|---|---|
| (a) 600 s for a package, the key lists and an absence; the validators dropped, so each period reads the file whole (chosen) | A new release is seen within 10 minutes; every stored copy was checked with its own freshness | About 2 KB per package and period; a key the upstream changed answers `502` for up to 10 minutes |
| (b) An hour, as hex.pm's header says | Fewer requests | A release published an hour ago is missing |
| (c) Conditional requests | Fewer bytes | A copy renewed without a freshness that was checked |
| (d) The lists read again at once when a package's signature fails | No wait after a key change | Every wrongly signed file costs two more requests of the upstream |

**Choice:** (a); the metadata period of a remote is a setting. **Applied in the spec:** R-HEX-016.

### Q-HEX-72 · A remote needs a key; the root keys win over the public key; the threshold is two, or one for a single key

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-8 — selected from the options below; it stands until
the owner objects. Built: [settings.go](../../../internal/formats/hex/settings.go),
[validate_hex.go](../../../internal/repository/validate_hex.go), `RootKeysOf` of [keylists.go](../../../internal/formats/hex/registry/keylists.go).

Context: `hex.upstreamRootKeys` and `hex.upstreamPublicKey` are two ways to trust an upstream; the preset fills the first.

| Option | For | Against |
|---|---|---|
| (a) One of the two required; the root keys used where both are set; a threshold of `min(2, n)`; hex.pm's lowest list version for hex.pm's keys alone (chosen) | No remote reads unsigned files; the stronger check wins; an own repository with one root key works | A second root key raises the threshold without a setting that says so |
| (b) A setting for the threshold and the lowest version | Every upstream's rule | Two fields only an author of a Hex repository understands |
| (c) No key: the files taken unchecked | Works with every upstream | An unsigned registry under Quader's signature |

**Choice:** (a). **Applied in the spec:** R-HEX-016.

### Q-HEX-73 · A tarball the upstream published is read as the client reads it, not as a publish

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-8 — selected from the options below; it stands until
the owner objects. Built: `ReadPublished` of [tarball.go](../../../internal/formats/hex/tarball/tarball.go).

Context: the publish's reader refused 11 of the 85 tarballs of H-4601's measurement: eight name no `name` in `metadata.config`, two hold
`optional` as `nil`, one a requirement as a text. Mix installs all of them.

| Option | For | Against |
|---|---|---|
| (a) The bounds, the checksums and the paths as at a publish; the metadata's members read where they have the shape and left out else; `name` and `version` held to the release where they are written (chosen) | Every tarball of the sample is read; what decides is the verified registry | A release's page may show less of an old tarball |
| (b) The publish's rules | One reader | An eighth of old releases answers `502` |
| (c) The metadata not read | Nothing to refuse | No description, license or README of a remote's release |

**Choice:** (a). **Applied in the spec:** R-HEX-017.

### Q-HEX-74 · The upstream's replacement of a held release wins; the held tarball goes

Status: **Decided by the owner on 2026-12-21**: "Option C", the third of the options he was shown (leave it; leave it and show it; take
the new file by itself). It replaces option (a), which the development agent had chosen in building package HEX-8. Built:
[Q-HEX-108](#q-hex-108--a-replacement-is-taken-in-the-fill-of-the-package-through-the-item-store).

Context: hex.pm lets a publisher replace a release within an hour; the remote may hold the first tarball by then.

| Option | For | Against |
|---|---|---|
| (a) The row of a held release takes the upstream's retirement, publication time and unknown fields, never its checksums or dependencies | A `mix.lock` written against the first file stays valid | The remote serves a file the upstream no longer has |
| (b) The upstream's row wins and the tarball is dropped (chosen) | The upstream's state; a new lock file matches | A lock file written against the first file no longer matches: Mix refuses the new tarball until the lock is updated |
| (c) The upstream's checksums over the held tarball | — | Every client refuses the tarball |

**Choice:** (b). What it costs: a `mix.lock` that names the first checksum fails on the next `mix deps.get`; `proxy.upstream_replaced`
explains it to an administrator (Q-HEX-112). **Applied in the spec:** R-HEX-016, R-HEX-017.

### Q-HEX-75 · One code `hex_upstream_unverified` for every failed check, with a sentence per check

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-8 — selected from the options below; it stands until
the owner objects. Built: `CodeHexUpstreamUnverified` of [codes.go](../../../internal/errs/codes.go), [verify.go](../../../internal/formats/hex/verify.go).

Context: a signature, a freshness, a name, a repository or a key list may fail; R-UI-299 wants the reason in one sentence.

| Option | For | Against |
|---|---|---|
| (a) One code of the class integrity; the sentence names the file, the check and what helps (chosen) | One thing to look up; the reason stands where it is read | A script cannot tell the checks apart |
| (b) A code per check | Told apart by a script | Seven codes whose remedy is the same: the key, a cache, the clock |

**Choice:** (a). **Applied in the spec:** R-HEX-016.

### Q-HEX-76 · A release Quader cannot list is left out, the package is not refused

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-8 — selected from the options below; it stands until
the owner objects. Built: `upstreamRelease` of [verify.go](../../../internal/formats/hex/verify.go).

Context: a verified package may hold a release with a version Elixir does not read, a checksum that is no SHA-256 or a dependency whose
name or texts are none.

| Option | For | Against |
|---|---|---|
| (a) That release left out of the rows (chosen) | One odd release does not take the package's others | It is missing without a word |
| (b) The package refused | Nothing missing silently | A package unusable for one old release |

**Choice:** (a). **Applied in the spec:** R-HEX-016.

### Q-HEX-80 · A range is read by the order alone, as Mix's solver reads it

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-11 — selected from the options below; it stands until
the owner objects. Built: [exposure.go](../../../internal/formats/hex/exposure.go),
[dependencies.go](../../../internal/formats/hex/dependencies.go); unit `TestR_HEX_024_*`, kit.

Context: Elixir's `Version.match?` with Hex's `allow_pre: false` says `~> 1.0` admits no `1.1.0-rc.1`. The solver of Hex 2.8.0 takes one where
no release fits. An endpoint's `range` read the first way hides the version the client resolves to, and its `deps.get` fails. Measured with
Mix 1.20.5, Hex 2.8.0 and OTP 29.2 against signed static repositories, 2026-12-21 [V-run]:

| Requirement | Releases offered | Mix takes |
|---|---|---|
| `~> 1.0` | `1.0.0`, `1.1.0-rc.1` | `1.0.0` |
| `~> 1.0` | `1.1.0-rc.1` | `1.1.0-rc.1` |
| `~> 1.0`, and `~> 1.1` of a dependency | `1.0.0`, `1.1.0-rc.1`, `1.2.0-rc.1` | `1.2.0-rc.1` |
| `>= 1.0.0` | `1.1.0-rc.1` | `1.1.0-rc.1` |
| `~> 1.1` | `1.0.0`, `1.1.0-rc.1` | none: it sorts before `1.1.0` |
| `~> 1.1-rc` | the same | `1.1.0-rc.1` |
| `~> 1.0` | `2.0.0-rc.1` | none |
| `< 2.0.0` | `2.0.0-rc.1` | `2.0.0-rc.1` |
| `~> 1.1.0-rc.1` | `1.1.0-rc.1`, `1.1.0` | `1.1.0` |
| `>= 1.0.0 and < 2.0.0` | `2.0.0-rc.1` | `2.0.0-rc.1` |

| Option | For | Against |
|---|---|---|
| (a) By the order alone, `Match(v, true)`; the rule's `prereleases` decides whether an endpoint exposes a pre-release (chosen) | Agrees with all ten; one switch, whose name says what it does; the same reading for "who depends on this version" | `< 2.0.0` covers `2.0.0-rc.1`, which a reader may not expect; Mix does the same |
| (b) Elixir's `allow_pre: false` | What `Version.match?` prints | A pre-release is hidden though the rule exposes pre-releases, and the client that resolves to it fails |
| (c) By the order where no release fits, else releases alone | The solver's result | An exposure would change with every publish, and one package's rule cannot know another's requirement |

**Choice:** (a). `Match(v, false)` stays in the leaf as Elixir's reading. **Applied in the spec:** R-HEX-024, R-HEX-025.

### Q-HEX-81 · A record's version without its patch is read with zeros

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-11 — selected from the options below; it stands until
the owner objects. Built: `AdvisoryVersion` of [advisories.go](../../../internal/formats/hex/advisories.go); unit `TestR_HEX_024_*`.

Context: One of the 556 records of `Hex/all.zip` (`GHSA-h3gh-978r-747w`, 2026-12-21) has the events `3.0` and `5.0`, which Elixir does not read.

| Option | For | Against |
|---|---|---|
| (a) `3.0` is `3.0.0` (chosen) | The record is matched as OSV's own order reads it | A string no release can have is accepted in a record, never in a publish |
| (b) The version is refused | Elixir's rule everywhere | The range has no readable end: the record matches nothing, or everything |

**Choice:** (a). **Applied in the spec:** R-HEX-024.

### Q-HEX-82 · An `EEF-` record names the Erlang Ecosystem Foundation's CNA, CC-BY 4.0

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-11 — selected from the options below; it stands until
the owner objects. Built: [source.go](../../../internal/vuln/advisory/source.go); unit `TestR_VULN_003_SourceOf`.

Context: 430 of the 556 records are the foundation's (`EEF-CVE-…`). osv.dev's list of its data sources and cna.erlef.org both state CC-BY 4.0
[V-live 2026-12-21].

| Option | For | Against |
|---|---|---|
| (a) `Erlang Ecosystem Foundation CNA`, CC-BY 4.0, linked at osv.dev by the identifier (chosen) | The licence's attribution; a link that works for every record | — |
| (b) `osv.dev`, as every other prefix | No entry | The licence asks for the author's name |
| (c) Linked at cna.erlef.org | The author's own page | One more form of address to keep for the same text |

**Choice:** (a). **Applied in the spec:** R-VULN-003, R-HEX-024.

### Q-HEX-83 · The records of one CVE are one advisory of the registry

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-11 — selected from the options below; it stands until
the owner objects. Built: `groupAdvisories` of [advisories.go](../../../internal/formats/hex/advisories.go); unit `TestR_HEX_024_*`.

Context: The foundation and GitHub both publish a record of most CVEs. hex.pm lists both; Quader's report counts one finding per canonical
identifier (R-VULN-006).

| Option | For | Against |
|---|---|---|
| (a) One advisory per canonical identifier: the record published under it first, the other identifiers its aliases, a release affected when any of its records says so (chosen) | The same number as Quader's report; Mix prints the CVE once with every alias, by which `ignore_advisories` matches [V-doc] | Differs from hex.pm's count |
| (b) One per record | hex.pm's own form | Two entries for one hole; Mix folds them by their aliases itself |

**Choice:** (a). Mix 1.20.5 with Hex 2.8.0 reads the result: `mix deps.get` prints
`plug 1.15.3 VULNERABLE! GHSA-468c-vq7p-gh64 (HIGH)` with both aliases, and `mix hex.audit` ends with 1 [V-run]. **Applied in the spec:** R-HEX-024.

### Q-HEX-90 · The connection test has two stages of its own, the keys and the package list

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-9 — selected from the options below; it stands until
the owner objects. Built: [probe_hint.go](../../../internal/formats/hex/probe_hint.go); unit
`TestR_HEX_018_TheConnectionTestChecksNamesWithTheKeysOfTheForm`.

Context: `names` is verified with a key of the settings, or with a signing key the upstream's two key lists name (Q-HEX-21). R-UI-288
wants each stage of a connection on its own, with its request and answer.

| Option | For | Against |
|---|---|---|
| (a) Two stages: `keys` reads the upstream's key lists, `names` checks the file as a fill does (chosen) | An upstream without key lists, a key list out of date and a wrong key read as different things; each failure shows its own request | With one public key the stage `keys` has nothing to ask |
| (b) The platform's stage Signature (Q-REPO-659) | No new stage | It is handed the settings but no way to fetch the key lists, and one stage would say four things |
| (c) One stage `names` | One line on the screen | A `404` of a key list would stand under the package list |

**Choice:** (a). The test holds no list of an earlier fetch, so a key list or a package list older than one the remote read before is
refused by the remote's fetch, not by the test. **Applied in the spec:** R-HEX-018.

### Q-HEX-91 · The search runs in Quader over the upstream's `names`, kept for the catalogue's period

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-9 — selected from the options below; it stands until
the owner objects. Built: `Search` of [catalogue.go](../../../internal/formats/hex/catalogue.go); unit
`TestR_HEX_018_TheSearchReadsTheUpstreamsVerifiedNames`.

Context: a Hex repository has no search. hex.pm's is its website's API on another host. `names` is signed and lists every package; the
first text of R-HEX-018 held it an hour.

| Option | For | Against |
|---|---|---|
| (a) `names`, verified, kept as names and times for `proxy.catalogue.cache_ttl` (300 s), then asked with its `ETag` (chosen) | Every Hex repository; no word typed leaves Quader; one period for every format; hex.pm's 23,955 names keep as 814 KiB [V] | Names only, no description |
| (b) hex.pm's API | Descriptions and downloads | Another host, only for hex.pm, and it learns what is searched |
| (c) `names` held an hour | Fewer requests | A period of its own beside the platform's setting; the conditional request costs no body |
| (d) The copy a mirror stored | No request | Nothing renews it once the remote is no mirror |

**Choice:** (a). The catalogue does not read the freshness header, so the search checks the signature and the repository and not the
freshness (H-4657). A stored key list or package whose signature no longer verifies is read anew from the upstream once. **Applied in the
spec:** R-HEX-018.

### Q-HEX-92 · A mirror lists by the upstream's `names`, stored as every registry file, and stores tarballs only

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-9 — selected from the options below; it stands until
the owner objects. Built: [mirror.go](../../../internal/formats/hex/mirror.go); unit
`TestR_HEX_018_AMirrorListsTheUpstreamsVerifiedNames`, `TestR_HEX_018_AMirrorsPlanIsAPackagesTarballs`.

Context: the first text of R-HEX-018 named the discovery method `names`. The contract calls the upstream's own list `listing`; `names`
is the operator's list of exact names. A page of a pass holds at most 10,000 names, so a pass over hex.pm needs the list three times.

| Option | For | Against |
|---|---|---|
| (a) Methods `listing` and `names`; the upstream's file read through the remote, which stores it, once per attempt and after its period of 600 s (chosen) | One request for all pages; a pass cut anywhere goes on after the last name; no state of its own | The file is verified again for each page: 16 ms for hex.pm [V] |
| (b) The list asked for every page | Nothing stored | A request of 390 KB per page |
| (c) `versions` instead, which names every release | One request less per package | It names no checksum, so `packages/<name>` is read anyway |

**Choice:** (a). A documentation is not planned: a Package does not say which release has one, so a pass would ask for each and get `404`
for many. A retired release is planned, as Mix still installs it. **Applied in the spec:** R-HEX-018.

### Q-HEX-100 · A virtual merges in the format's handlers, from rows at each request

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-10 — selected from the options below; it stands until the owner objects.

Context: the core can merge a path itself (`Strategy` with `Merge`, R-REPO-020) and caches the merged document by the members' revisions;
CRAN's, Conda's and deb's virtuals merge in their own handlers. A remote's reader fetches two key lists before the `Package` (R-HEX-016).

| Option | For | Against |
|---|---|---|
| (a) The handlers merge the members' rows per request (chosen) | The remote's own reader with every check of it; a verdict, a retirement and a permission hold at once; the tarball's handler asks the same choice, so the checksum and the bytes agree | A request reads each member's rows of the name; no merged document is cached |
| (b) The core merges encoded `Package`s | The merged document is cached | The core fetches one document per member and no key lists; permissions and exposure cut the merged document again, which is signed per input either way (Q-HEX-117) |

**Choice:** (a). **Applied in the spec:** R-HEX-019.

### Q-HEX-101 · The member of a version is the one the resolution of its tarball picks

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-10 — selected from the options below; it stands until the owner objects.

Context: Q-HEX-28 says "the first member that holds a version". The raw path `/files/<p>/<virtual>/tarballs/…` is resolved by the core in
R-REPO-019's tiers. A `mix.lock` names one checksum, so every path must give one member's bytes.

| Option | For | Against |
|---|---|---|
| (a) The tiers local, stored in a remote, listed by a remote, each in member order; rules before the choice, the caller's permission on the package after it (chosen) | `packages/<name>`, the tarball and the raw path agree; a permission or an exposure rule never lets another member's bytes in for a version | The order of two remotes does not decide alone ([H-4662](#h-4662--a-version-two-remotes-hold-with-other-bytes-may-change-its-member)) |
| (b) Member order alone | One rule to explain | A remote placed first wins over the local's release; the raw path serves other bytes than the checksum names |

**Choice:** (a). **Applied in the spec:** R-HEX-019, H-4662.

### Q-HEX-102 · The unknown fields of a merged `Package` are the first contributing remote's

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-10 — selected from the options below; it stands until the owner objects.

Context: a remote passes a `Package`'s fields Quader does not know (Q-HEX-44). A release's unknown fields travel with the release. The
package's own could come from several remotes, and protobuf reads a repeated singular field as its last value.

| Option | For | Against |
|---|---|---|
| (a) The first remote in the resolution order that contributes a served release (chosen) | One upstream's statement, whole | A second upstream's is dropped |
| (b) Every remote's, one after the other | Nothing is dropped | Two values of one field contradict each other |
| (c) None | Simple | A field a newer client needs is lost through a virtual alone |

**Choice:** (a). **Applied in the spec:** R-HEX-019.

### Q-HEX-103 · The package's information of a virtual is of what its members hold

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-10 — selected from the options below; it stands until the owner objects.

Context: `mix hex.info` and `mix hex.publish` read `api/packages/<name>`; the publish takes a `404` as a package that does not exist yet. A
remote answers it of the releases it holds, whose metadata its tarballs brought (R-HEX-015).

| Option | For | Against |
|---|---|---|
| (a) Of the releases the members hold, no request upstream, a member's rule told as `404` (chosen) | As each member answers it; a publish through the virtual waits for no upstream; every release shown has its metadata | A package a remote only lists is `404` to `mix hex.info` until its first download |
| (b) Of what the upstreams list too | The same releases as `packages/<name>` | Releases without description, licenses and links; a publish hears an upstream's failure |

**Choice:** (a). **Applied in the spec:** R-HEX-015, R-HEX-019.

### Q-HEX-108 · A replacement is taken in the fill of the package, through the item store

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-REPLACE — selected from the options below; it stands
until the owner objects. Built: `replaceHeld` of [remote.go](../../../internal/formats/hex/remote.go), `HexHeldReplaced` of
[hex_remote.sql](../../../internal/meta/postgres/queries/hex_remote.sql), `FillEvent.DropFiles` of the contract.

Context: Q-HEX-74 wants the upstream's row and the end of the held file at one moment, and a fetch of the old file that runs meanwhile must
not bring it back.

| Option | For | Against |
|---|---|---|
| (a) In the transaction that stores the verified `Package`: under the package's lock, the held tarball removed through the item store as the system, then the upstream's rows written (chosen) | No moment lists a checksum the served tarball lacks; the storage hook takes version, documentation and dependencies as for every removal; a tarball's fill of the old file finds the new checksum and is refused | The fill of a `Package` removes files |
| (b) The row marked, the tarball removed by a task later | The fill writes rows only | Between the two the `Package` lists a checksum the tarball does not have |
| (c) The tarball kept until a client asks for it | Nothing removed unasked | The same gap, and a removal on a read |

**Choice:** (a). The removal is for good, as every removal of a remote's file (a remote's cache has no trash can). **Applied in the spec:**
R-HEX-016, R-HEX-017.

### Q-HEX-109 · Documentation goes with its replaced release; replaced alone, it is not followed

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-REPLACE — selected from the options below; it stands
until the owner objects. Built: the cascade of `OnItemsRemoved` of [hooks.go](../../../internal/formats/hex/hooks.go).

Context: hex.pm replaces a release's documentation on its own at any time (Q-HEX-61). The verified `Package` names no checksum of it.

| Option | For | Against |
|---|---|---|
| (a) It goes with the replaced tarball; documentation replaced alone stays as fetched (chosen) | Follows what the signed `Package` proves; no extra request | A newer documentation of the same release is not seen (H-4669) |
| (b) Asked for again each metadata period | Follows hex.pm | A request per read of a release's documentation, and nothing signed to compare |

**Choice:** (a). **Applied in the spec:** R-HEX-017.

### Q-HEX-110 · A change of the keys drops what they checked, in the update; a fill checked with the old ones is refused

Status: **Decided by the owner on 2026-12-21**: "Neuer Schlüssel verwirft die alten Listen sofort", of: leave it; the new key drops the
lists at once; also bound a stale list by its signed freshness. How it is built was decided by the development agent in building package
HEX-REPLACE. Built: the descriptor's `UpstreamEvidence` and `sameKeys` of [remote.go](../../../internal/formats/hex/remote.go),
[upstream_evidence.go](../../../internal/app/upstream_evidence.go). A release that changes the preset's keys drops the lists in
`quader migrate` alike (integration `upstream`, `TestR_REPO_067_Reconcile`).

Context: a package and the key lists are kept 600 s and served stale while the upstream fails (H-4645 before). A new key in the settings
left them served.

| Option | For | Against |
|---|---|---|
| (a) The platform drops every stored document of the remote and the format's rows of them, the key lists included, in the update's transaction; a fill re-reads the keys before it stores and refuses a file checked with others (chosen) | Nothing checked with the old key is served again, not even stale; one mechanism for every format that declares it (Q-REPO-720) | Every package is read anew once |
| (b) The stored documents marked expired | Fewer statements | A failing upstream serves them stale |
| (c) Each served document checked again with the new key | No drop | Hex's stored files are rows, not signed files; a check per read |

**Choice:** (a). The held tarballs stay: each is held to a checksum, and the newly checked `Package` decides whether it still fits
(Q-HEX-74). **Applied in the spec:** R-HEX-016.

### Q-HEX-111 · A release without a publication time answers `inserted_at` as `nil`

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-REPLACE — selected from the options below; it stands
until the owner objects. Built: `timeOrNil` of [info.go](../../../internal/formats/hex/info.go); unit
`TestR_HEX_015_AReleaseWithoutAPublicationTimeHasNoDate`.

Context: a `Package` may name no publication time; the row keeps Unix time 0 for it, and the API answered 1970. Mix's `hex.info`
prints `nil` as no date (`format_release_date(nil)` and `print_release_published_at(nil)` of the client's `Mix.Tasks.Hex.Info` [V]).

| Option | For | Against |
|---|---|---|
| (a) `nil` (chosen) | Mix prints nothing; the key stays where a client expects it | — |
| (b) The key left out | The same for Mix | A client that reads the map by key finds none |
| (c) The time of the fetch | A date | A date that is not the publication's |

**Choice:** (a). **Applied in the spec:** R-HEX-015.

### Q-HEX-112 · The replacement has an event of its own, `proxy.upstream_replaced`

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-REPLACE — selected from the options below; it stands
until the owner objects. Built: `EventProxyUpstreamReplaced` of [events_proxy.go](../../../internal/audit/events_proxy.go),
`RecordReplaced` of [remote.go](../../../internal/formatdata/hex/remote.go).

Context: an administrator must be able to explain a `mix.lock` that no longer matches. `proxy.upstream_digest_changed` says that the
upstream changed a cached file's digest and that Quader kept its copy (R-REPO-041).

| Option | For | Against |
|---|---|---|
| (a) An event of its own: path, package, version, the held and the announced SHA-256, written in the fill's transaction (chosen) | Says that Quader took the new file and removed its own; commits with the removal | One more event type |
| (b) `proxy.upstream_digest_changed` | No new type | Says the opposite of what happened |

**Choice:** (a). The version's page shows no events; the event stands in the audit log, beside `artifact.deleted` of the old file.
**Applied in the spec:** R-HEX-017.

### Q-HEX-113 · The installs file is the route's constant answer

Status: **Decided by the development agent** on 2026-12-21 in building package ANON-ROUTE — selected from the options below; it stands
until the owner objects. It supersedes Q-HEX-56. Built: the route `hex.installs.get` of [routes.go](../../../internal/formats/hex/routes.go)
declares `Constant` ([architecture.md](../architecture.md) Q-ARCH-1500,
[ADR-907](../../decisions.md#adr-907--a-format-route-may-declare-a-constant-answer-given-before-the-repository-is-looked-up)). Tests: kit
`TestR_HEX_001_Conformance`, integration `TestR_HEX_006_To_R_HEX_012_ALocalRepository` ([repository_test.go](../../../test/integration/hexlocal/repository_test.go)).

Context: Mix reads `installs/hex-1.x.csv` without a credential once a day and prints "Failed to check for new Hex version" for a failure
[V-doc] `update_checker.ex`. Under Q-HEX-56 every Mix of a private or an internal repository printed it daily. The file is empty for every
repository: it names nothing of one.

| Option | For | Against |
|---|---|---|
| (a) The route declares a constant answer: the empty `text/csv` before the repository is looked up, no credential read (chosen) | No failed check; every name gets the same bytes, so nothing is revealed; no handler runs | A route the core answers; the Bastion learns it in the handshake (R-BAS-019) |
| (b) The read rule (Q-HEX-56) | Nothing to build | The daily line on every repository an anonymous caller cannot read |
| (c) The route answers anonymous callers after the lookup | No failed check on an existing repository | A `200` for a private name and a `404` or `401` for a missing one name the private repositories |

**Choice:** (a). The answer keeps its type and its `ETag` (the SHA-256 of the empty body). **Applied in the spec:** R-HEX-002's table,
R-HEX-007, R-HEX-009, the security notes.

### Q-HEX-117 · A signed resource's input is its payload, its key and its build

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-CACHE — selected from the options below; it stands
until the owner objects. Built: `writeSigned` and `signedInput` of [render.go](../../../internal/formats/hex/render.go).

Context: every read of `names`, `versions` and `packages/<name>` signed with the 4,096-bit key (16 ms of a read of 3 releases in process,
measured 2026-12-21). The bytes depend on the rows the caller may read, the advisories, the key and the encoding alone; an entry kept
for another view, or after a change, must never be served.

| Option | For | Against |
|---|---|---|
| (a) The SHA-256 of the rendered payload, the key's PEM, the render version and the toolchain (chosen) | The payload is everything the client verifies: any change of a row, an advisory, a permission, an exposure rule or a member is another input without an event to miss; two views are two inputs; a view another reader also has shares its file | The payload is rendered and hashed at every read (microseconds for a package; 16 MiB at most) |
| (b) A revision of the rows, raised by each event, with the caller's view beside it | No rendering before the lookup | Every event of R-HEX-012's table, the advisories and the virtual's members must raise it; one missed is a stale signed file; the view has no small key |
| (c) The rows hashed before they are rendered | No marshalling | A second canonical form of the rows beside the payload's, to be kept in step by hand |

**Choice:** (a). An unretirement or a revert that brings back an earlier payload finds its file again. A virtual whose member fails
(R-HEX-019) has an input of its own; the member's return is another. **Applied in the spec:** R-HEX-012.

### Q-HEX-118 · The `ETag` of a registry resource is its input's digest

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-CACHE — selected from the options below; it stands
until the owner objects. Built: `writeSigned` of [render.go](../../../internal/formats/hex/render.go); unit
`TestR_HEX_012_AResourceIsSignedOncePerInput`.

Context: Mix and rebar3 ask again with `If-None-Match` (R-HEX-004). The `ETag` was the SHA-256 of the signed bytes, so a `304` had to sign
to know them, on a replica that did not keep them.

| Option | For | Against |
|---|---|---|
| (a) The input's digest (chosen) | A `304` signs nothing on any replica; one input has one set of bytes (Q-HEX-117), so the `ETag` stays strong | A new toolchain or render version is a new `ETag` for every resource: each client reads each resource once more |
| (b) The SHA-256 of the signed bytes | The bytes name themselves | A `304` signs whenever the replica has no file of the input |

**Choice:** (a). **Applied in the spec:** R-HEX-004, R-HEX-012.

### Q-HEX-119 · The signed files are kept in each replica's rendition cache

Status: **Decided by the development agent** on 2026-12-21 in building package HEX-CACHE — selected from the options below; it stands
until the owner objects. Built: `RenditionCache.Load` of `writeSigned` ([render.go](../../../internal/formats/hex/render.go)),
[renditions.go](../../../internal/formathost/renditions.go).

Context: the platform has a per-replica rendition cache: weighted by `cache.rendition_bytes` (256 MiB, shared by every format), least
recently used first out, a document above an eighth of the budget not kept, an hour at most per entry, one render per key in flight
(R-ARCH-012, Q-ARCH-1360). [architecture.md](../architecture.md) Q-ARCH-16 keeps every rendered document in process: nothing a client is
served is read from Valkey.

| Option | For | Against |
|---|---|---|
| (a) The replica's rendition cache, the input as the key (chosen) | One bound for every format's documents, already in the chart's memory check; concurrent first reads sign once; nothing to share, as every replica gives one input the same bytes | Each replica signs each input once; an eviction signs again |
| (b) A table shared by the replicas (Valkey is excluded by Q-ARCH-16) | One signature per input in the installation | A query per read and a write per new input on the system of record; rows to clean up |
| (c) A cache of the format's own | A bound of Hex's own | A second budget beside `cache.rendition_bytes`, outside the chart's memory check |

**Choice:** (a). The signing key is opened for one signature, as before (R-HEX-006); the cache holds the file. **Applied in the spec:**
R-HEX-012, H-4675.

### Q-HEX-121 · A release's README is wiki content; its documentation tarball stays a file

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-12 — selected from the options below; it stands until
the owner objects. Built: [format.go](../../../internal/formats/hex/format.go) (`Wiki`), [view.go](../../../internal/formats/hex/view.go).

Context: R-AUTHZ-034 lets a format declare wiki content, which a repository may show at a lower level than its artifacts. Hex has two
candidates: the README the publish read from `contents.tar.gz` (Q-HEX-55), and the documentation tarball, a stored file (Q-HEX-66).

| Option | For | Against |
|---|---|---|
| (a) The README is wiki content, the documentation tarball a file (chosen) | The format gets a wiki level as Cargo, npm and VS Code extensions have it; the core drops the README and `hasReadme` for a caller without the wiki's right; every way to a stored file keeps one rule | The documentation is read with the artifacts (H-4640) |
| (b) Both are wiki content | One level for every text of a release | Every way to a stored file (`docs/`, `/files/`, a copy, the Bastion) would ask a second right (Q-HEX-66) |
| (c) No wiki content: the README is a fact | Nothing to decide per caller | A repository has no wiki level at all, H-4640 stays whole |

**Choice:** (a). **Applied in the spec:** R-HEX-001, R-HEX-023, R-AUTHZ-034's row, H-4640.

### Q-HEX-122 · rebar3's snippet holds the primary key, written by the server

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-12 — selected from the options below; it stands until
the owner objects. Built: [setup_public_key.go](../../../internal/api/v1/setup_public_key.go), `formats.SetupData.PublicKey`
([architecture.md](../architecture.md) Q-ARCH-1504).

Context: rebar3 reads the repository's key as the text of `repo_public_key` in `rebar.config`; it fetches no key file. The setup's
templates see `SetupData` and no custody.

| Option | For | Against |
|---|---|---|
| (a) The API reads the primary key from the custody and hands it to the template, for a format whose templates name `.PublicKey` (chosen) | The snippet is complete as copied; the guide gets the same; one read where a template asks for it | A field of the format contract (ADR-911) |
| (b) The web fills a placeholder from the keys API | No contract change | Every client of the setup answer (the CLI, the Bastion's page) would need the same code; a reader without the keys' right gets no key |
| (c) A shell line appends the fetched key to the file | No key in the snippet | A second run appends a second `{hex, …}`, and rebar3 takes the first, the old key |

**Choice:** (a). **Applied in the spec:** R-HEX-022.

### Q-HEX-123 · The upstream's keys stand behind the advanced settings

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-12 — selected from the options below; it stands until
the owner objects. Built: `SETTING_OF_REASON` of [upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts).

Context: R-HEX-023 asked for the public key under the URL when the URL is not hex.pm's. RPM, apk and Debian keep an upstream's key in the
advanced settings and open them when a test's stage asks for the key. The preset fills hex.pm's root keys on its own.

| Option | For | Against |
|---|---|---|
| (a) Behind the advanced settings, opened at the field by a test whose stage Keys failed for want of a key (chosen) | The plain path stays the URL and the test; the same place as every other format's upstream key | One more click for an upstream other than hex.pm |
| (b) Under the URL when it is not hex.pm's | Asked where it is needed | A field that comes and goes with the URL; a second place for a key among the formats |

**Choice:** (a). **Applied in the spec:** R-HEX-023.

### Q-HEX-124 · The API names the fingerprint Mix prints

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-12 — selected from the options below; it stands until
the owner objects. Built: `SigningKey.sshFingerprint` ([signing_keys.go](../../../internal/api/v1/signing_keys.go)),
[rsa.go](../../../internal/repokeys/rsa.go).

Context: `mix hex.repo show hexpm` prints OpenSSH's fingerprint of the key (`SHA256:` and the unpadded Base64 of the SHA-256 of its SSH
encoding); the custody's fingerprint is the SHA-256 of the DER encoding in hex digits.

| Option | For | Against |
|---|---|---|
| (a) A field `sshFingerprint` of every key of the kind `rsa`, shown for Hex as a detail (chosen) | Computed once where the key is read; the panel compares it with Mix's output | apk's keys carry it unused |
| (b) Computed in the browser | No API field | An SSH encoder and a hash of the key in the web, for one format |

**Choice:** (a). **Applied in the spec:** R-HEX-006.

### Q-HEX-125 · The publish exports `HEX_API_KEY` on a line of its own

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-12 — selected from the options below; it stands until
the owner objects. Built: [setup.go](../../../internal/formats/hex/setup.go).

Context: the API drops a snippet's line that holds the token for a reader who asked for no credential, as a repository's page does
beside **Upload package**.

| Option | For | Against |
|---|---|---|
| (a) `export HEX_API_KEY=…` on its own line, then `HEX_API_URL=… mix hex.publish` (chosen) | The command stays where the token's line goes; the token is no argument a process list shows | Two lines |
| (b) One line with both variables | One line | Without a credential nothing is left of it |

**Choice:** (a). **Applied in the spec:** R-HEX-022.

### Q-HEX-126 · The screen's upload reads the release from `metadata.config`

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-12 — selected from the options below; it stands until
the owner objects. Built: [hex-api.ts](../../../web/src/app/api/hex-api.ts).

Context: a deploy by path names the release and is checked before its body (Q-HEX-60); the server does not name a tarball's path after a
wrong one.

| Option | For | Against |
|---|---|---|
| (a) The screen reads `name` and `version` of the tarball's `metadata.config` and puts it at `tarballs/<name>-<version>.tar`; the file's own name where it cannot (chosen) | One request; the server still reads and checks everything | A tar walk in the browser |
| (b) The file's name alone | No reading | A renamed tarball is refused |

**Choice:** (a). **Applied in the spec:** R-HEX-011.

### Q-HEX-129 · The client image takes the Hex archive built for its OTP from `installs/hex.csv`

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-13 — selected from the options below; it stands until
the owner objects. Built: `E2E_HEXCLIENTS_HEX_*` of [versions.env](../../../tools/versions.env),
[Dockerfile](../../../test/e2e/hexclients/Dockerfile).

Context: `builds.hex.pm` lists the Hex archives twice: `installs/hex-1.x.csv` by Elixir version alone (2.8.0's newest row is built for
Elixir 1.16.0) and `installs/hex.csv` by Elixir version and OTP (2.8.0 for Elixir 1.20.0 on OTP 27, 28 and 29) [V-live, 2026-12-22]. Mix
1.20 installs from the second, `installs/<elixir>/hex-<v>-otp-<otp>.ez` [V-run: the strings of `Mix.Tasks.Local.Hex`]. OTP 29 refuses
to load the modules of the 1.16.0 build ("please re-compile this module with an Erlang/OTP 29 compiler"), and `mix hex.repo` is then
unknown [V-run].

| Option | For | Against |
|---|---|---|
| (a) The OTP 29 build of `hex.csv`, its SHA-512 pinned (chosen) | The archive `mix local.hex` of this Elixir takes; loads on OTP 29 | A third pin (`E2E_HEXCLIENTS_HEX_OTP`) |
| (b) The newest row of `hex-1.x.csv` | One pin fewer | Does not load on OTP 29 [V-run] |
| (c) `mix local.hex --force` in the build | No archive pin | What it installs moves with `builds.hex.pm`; not held to a digest |

**Choice:** (a). The build runs `mix help hex.repo` and fails if a module does not load. **Applied in the spec:** R-HEX-027.

### Q-HEX-130 · The e2e stub gives out its root keys and replaces its release through a control API

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-13 — selected from the options below; it stands until
the owner objects. Built: [control.go](../../../test/hexstub/control.go), [e2e.go](../../../test/hexstub/e2e.go).

Context: the stub [test/hexstub](../../../test/hexstub) makes its root keys at start; a remote checks the upstream's key list with root
keys it is given (`hex.upstreamRootKeys`, R-HEX-016). A replaced release (Q-HEX-108) reaches a client only after the remote reads the
package again (its metadata period, 600 s by default). The RPM stub has a control API under `/-/stub/` behind a token of a Secret
([rpmstub](../../../test/rpmstub)).

| Option | For | Against |
|---|---|---|
| (a) A control API of the stub: `GET /-/stub/root-keys`, `POST /-/stub/replace`, `POST /-/stub/reset`, behind the token of the Secret `quader-hexstub`; the set's remote reads again after a second (chosen) | Keys stay made at start, never in the tree; the replacement in a second; a rerun starts from the first build | The test reaches the stub through a port-forward |
| (b) Fixed test root keys in the tree | No control route | A private key in the repository; a replacement still needs a switch |
| (c) No replacement in the set | Fewer steps | What Mix does with a replaced release stays a claim, though it costs about 6 s [V] |

**Choice:** (a). The stub's release `tiny` 0.1.0 names no publication time, so `mix hex.info` shows how Quader serves one (Q-HEX-111).
**Applied in the spec:** R-HEX-027.

### Q-HEX-131 · rebar3's case fetches with `rebar3 get-deps` the package Mix published

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-13 — selected from the options below; it stands until
the owner objects. Built: the second case of [hex_test.go](../../../test/e2e/hex_test.go).

Context: what rebar3 does with Quader's answers is reading the registry, checking its signature, fetching the tarballs and checking both
checksums against `rebar.lock`; compiling is its own work. `acme_hello` and the stub's `tiny` are Mix projects; rebar3 compiles them only
with a Mix plugin.

| Option | For | Against |
|---|---|---|
| (a) `rebar3 get-deps` of a consumer of `acme_hello`, then again from the lock with an empty cache (chosen) | Every request and check of rebar3; no plugin; both packages of case 1 | No compile |
| (b) `rebar3 compile` of an Erlang package published in case 1's set-up | The plan's text | A second publish only for rebar3; compiling shows nothing of Quader |

**Choice:** (a). **Applied in the spec:** R-HEX-021, R-HEX-027.

### Q-HEX-132 · The set writes the setup's lines itself until the snippets exist

Status: **Decided by the development agent** on 2026-12-22 in building package HEX-13 — selected from the options below; it stands until
the owner objects. Built until both landed with chain 74; since then `mix`, `api` and `rebar3` of `hexEnv`
([hex_test.go](../../../test/e2e/hex_test.go)) read the snippets of `client-setup`; since HEX-14 the key file too, by the snippet's `curl`.

Context: R-HEX-022's snippets (HEX-12) are built beside HEX-13. The sets of other formats run the lines that `client-setup` renders.

| Option | For | Against |
|---|---|---|
| (a) The test writes R-HEX-022's lines: the key file, `mix hex.repo set hexpm --url … --public-key … --no-oauth-exchange`, `HEX_API_URL`, rebar3's global configuration (chosen) | The set does not wait for HEX-12 | A wrong snippet is not found by the set |
| (b) Wait for HEX-12 | The set runs the snippets | HEX-13 lands later |

**Choice:** (a). **Applied in the spec:** R-HEX-027.

### Q-HEX-170 · A read of a registry file charges what it unpacks to and what is decoded of it

Status: **Decided by the development agent on 2026-12-24** (package SRL-HEXMEM-1, SR-200) — selected from the options below; it stands
until the owner objects.

**Built:** `Limits.Charge`, `gunzip` and `budget` of [registry.go](../../../internal/formats/hex/registry/registry.go), `readMeter` and
`chargedRead` of [verify.go](../../../internal/formats/hex/verify.go).

Context: the guard was charged by a file's compressed size, at most 64 times it. A small file may unpack to 16 MiB (Q-HEX-46) before a
signature is checked, and an ordinary file was charged far more than it takes.

| Option | For | Against |
|---|---|---|
| (a) The reader charges what it holds: the file, the room its unpacked bytes grow into before it grows, and 96 bytes and the copied texts per field of a message that is decoded whole; an entry handed on one by one charges nothing (chosen) | Right for a small and for a large file; a refusal ends the unpacking | The leaf is handed a function that charges |
| (b) A flat charge at the bounds | One line | Well over 100 MiB for every package of 2 KB: parallel reads would wait or answer `503` for nothing |

Measured once on 2026-12-24 with made packages, the charge against the heap the decoded value keeps. At 64 bytes per field 1,100 releases of
three fields were charged 212,430 bytes and kept 230,384; at 96 no shape of 850 to 20,000 releases kept more than its charge.

| 10,000 releases | Kept | Charged at 96 bytes |
|---|---|---|
| The least a release holds | 1,597,664 | 2,890,194 |
| Both checksums, a time, two dependencies | 4,482,984 | 14,739,084 |
| Five empty dependencies | 10,563,096 | 17,290,194 |

**Choice:** (a). The charge is taken in steps of 256 KiB, so a package of a few KB is one step. The key lists (64 KiB) are read without a
charge of their own.

**Applied in the spec:** R-HEX-016, Q-HEX-46, the figures of R-HEX-018.

### Q-HEX-600 · `metadata.config` may take 1 MiB, its list of files most of it

Status: **Decided by the development agent** on 2026-12-25 — selected from the options below; it stands until the owner objects.

Context: `metadata.config` was read up to 128 KiB. It lists every file of the package, so an icon package needs more: `phosphor_icons` 2.1.0
and `lucide_icons` 2.4.13 could neither be published nor fetched through a remote. hex_core 0.22.0 writes and reads at most 1 MiB
(`MAX_METADATA_SIZE` of its `hex_tarball.erl`) [V-doc].

Measured once on 2026-12-25: 66 packages of hex.pm, chosen for their many files, all of them read since [V-run].

| Package | `metadata.config` | Of it the list of files | Files |
|---|---|---|---|
| `phosphor_icons` 2.1.0 | 408,495 bytes | 408,109 | 9,079 |
| `ex_fontawesome` 0.7.2 | 167,767 | 166,804 | 2,132 |
| `lucide_icons` 2.4.13 | 163,564 | 162,477 | 2,538 |
| `google_api_ai_platform` 0.27.0 | 122,920 | 122,168 | 1,139 |
| The most of any package beside its list of files | 4,114 | — | — |

| Option | For | Against |
|---|---|---|
| (a) 1 MiB for the file, 128 KiB for what is not its list of files (chosen) | 2.5 times the largest found, and no client reads more; what a release keeps in the database stays as small as it was, for Quader reads the list of files and does not store it | Two bounds for one member |
| (b) 1 MiB for the whole | One bound | A release might keep eight times as much, and every list of a package's releases reads it |
| (c) 512 KiB | Less to read | 1.3 times the largest found; a package Hex takes would still be refused |

**Choice:** (a). The reader takes the terms' tokens one by one. Before, it held all of them, which at 1 MiB came to 143 MiB for a file
made for it. The largest live heap of a read, measured with files made to cost the most:

| | At its bound |
|---|---|
| Before, 128 KiB | 19 MiB |
| Now, 1 MiB | 24 MiB |
| Now, 1 MiB of a list of files as Hex writes it | 6.5 MiB, of which 1.8 MiB stay until the release is stored |

The dependencies are compared through a map, so their number does not multiply the work.

**Applied in the spec:** R-HEX-005.

### Q-HEX-8120 · A Bastion answers below `api/` in Erlang terms

Status: **Decided by the development agent on 2026-12-28** (package GAP-57) — selected from the options below; it stands until the owner
objects. It replaces [Q-HEX-36](#q-hex-36--no-bastion-error-shape-of-its-own).

Context: Mix prints the `message` of an Erlang term and of any other body the status alone. So a publish through a Bastion ended with
"Forbidden" and without the reason.

| Option | For | Against |
|---|---|---|
| (a) The shape `text` as before | Nothing to build | The person who publishes does not learn that the address is read-only |
| (b) A shape `erlang-term`: the term below `<repository>/api/`, the text line elsewhere (chosen) | A Bastion and the main installation answer alike on every path | Interface version 37; an encoder of one flat map in the core |
| (c) The term on every path | One form | A failed read of the registry or a tarball would show curl and a log a binary body |

**Choice:** (b). The term holds `message` and `status`, as the main installation's does, and no code: Mix reads none. The main installation's
own refusal of a write that reaches it through a Bastion was one line of text and is a term too.

**Applied in the spec:** R-HEX-001, R-HEX-008, R-HEX-026, [bastion.md](../bastion.md) R-BAS-095. Code:
[erlangterm.go](../../../internal/errs/erlangterm.go), [shape.go](../../../internal/bastion/engine/shape.go).

### Q-HEX-23620 · An `app` is one word, and a remote leaves another one out

Status: **Decided by the development agent** on 2027-01-02 (package SRF-HEXAPPNAME-1) — selected from the options below; it stands until
the owner objects.

Context: the `app` of a release names its OTP application, and Mix's snippet of a package (R-HEX-015) writes it into a line for `mix.exs`
and one for `rebar.config`. `mix new` of Elixir 1.20.5 makes names of `[a-z][a-z0-9_]*` of any length, one letter and a `_` at the end
included; `mix compile` builds an application of any atom, `MyApp` and `my-app` too; an application `rebar3 new` makes compiles only
under a name Erlang reads without quotes [V-run]. Which names hex.pm admits is not known [NV].

| Option | For | Against |
|---|---|---|
| (a) The rule of a package's name | One rule | Refuses `a` and `MyApp`, which Mix builds |
| (b) One word: a letter, then letters, digits, `_`, `-`, `.`, `@`, at most 255 bytes, an atom's length (chosen) | Every name a tool makes; in a line it stands alone or between quotes | A rule of its own beside the package's |
| (c) Any atom | Nothing to refuse | A snippet would need an escape for two languages |

**Choice:** (b). A publish answers `422`; a remote keeps the release and leaves the `app` out, since an upstream's other releases must
stay installable. `configs` writes an `app` by this rule only, in quotes where it is no plain atom.

**Applied in the spec:** R-HEX-003, R-HEX-005, R-HEX-015, R-HEX-016. Code: `ValidApp` and `PlainApp` of
[name.go](../../../internal/formats/hex/hexver/name.go), `Metadata.Check` of
[metadata.go](../../../internal/formats/hex/tarball/metadata.go), `configs` of [info.go](../../../internal/formats/hex/info.go).

## What this does not cover

### H-4687 · `mix deps.update` does not take a replaced release

Component: R-HEX-016, R-HEX-017 (Q-HEX-74, Q-HEX-108). Subject: a user whose `mix.lock` names a release a remote's upstream replaced.
**Live** at every replacement: `mix deps.get` and `mix deps.update <name>` both stop with "Registry checksum mismatch against lock", as
Hex 2.8.0 checks the release it resolves against the lock file before it writes the new one [V-run, `verify_resolved` of
`remote_converger.ex`]. `mix deps.unlock <name>` and then `mix deps.get` take the new release [V-run]. Quader cannot change it; the manual
says so.

### H-4450 · A Mix setup without `--no-oauth-exchange` sends the token to hex.pm

Component: the client's setup. Subject: a user's Quader token. **Live** whenever a user configures `hexpm` with Quader's URL by hand and
omits the flag: Mix posts `HEX_REPOS_KEY` to `https://hex.pm/api/oauth/token` before its first request [V-doc, V-run]. Quader cannot see
or stop it; its snippets always carry the flag and the guide says why (R-HEX-022).

### H-4454 · `HEX_MIRROR` is no way to Quader

Component: R-HEX-022. Subject: a user who sets it anyway. **Dormant** for Mix, which refuses [V-run]; **live** for rebar3, which then checks
no signature [V-run].

### H-4459 · Publishing with a Workload Identity is not served

Component: R-HEX-010. Subject: CI that publishes with GitHub's OIDC token (`GET /oidc/audience`, the jwt-bearer exchange). **Live**: such a
job needs `HEX_API_KEY`.

### H-4462 · A token passed with `--auth-key` is stored in plain text

Component: the client's configuration. Subject: a user who stores the token with `mix hex.repo set hexpm --auth-key`. **Live** when a user
chooses it; the setup uses `HEX_REPOS_KEY`.

### H-4463 · Quader's files carry no freshness

Component: R-HEX-006. Subject: a client between whom and Quader something replays an older signed file. **Dormant** while TLS reaches
Quader; single-key mode has no freshness header.

### H-4464 · No advisories without the installation's `Hex` data

Component: R-HEX-024. Subject: an installation whose OSV source is off or narrowed without `Hex`. **Live** there: the client sees no
advisory, although hex.pm publishes them. The release's page and the project's report say why (`ecosystem_not_imported`, or that the data is
not there yet); the registry has no field for a reason, so Mix prints nothing.

### H-4522 · A `metadata.config` with an atom the client does not know is taken

Component: R-HEX-005 (Q-HEX-41). Subject: a tarball made by hand. **Dormant**: Hex's writer writes no atom but `true`, `false` and
`undefined`; a file with another atom that the client's runtime lacks is taken by Quader, and the client fails to unpack it.

### H-4532 · A registry key of a family other than ECDSA is skipped

Component: R-HEX-016 (Q-HEX-45). Subject: a remote of hex.pm. **Dormant**: every key of hex.pm's lists is ECDSA P-384 [V-live
2026-12-21], and the specifications name no other family. A list that adds keys of a stronger family is verified with its ECDSA keys,
as a client released before the family is (registry-signing-keys.md, "Algorithm families"), until the leaf implements it.

### H-4601 · A tarball with a hard link or a device is refused, which the client unpacks

Component: R-HEX-005, R-HEX-017. Subject: a tarball through a remote. **Live, no case known**: Quader refuses a hard link and a device in
`contents.tar.gz` (Q-HEX-54), hex_core ignores the first and makes the second an empty file, so a release with one answers `502`
`upstream_package_mismatch` through a remote. Hex's writer writes neither. Measured on 2026-12-21 over 85 tarballs of hex.pm (the newest
release of the 60 most downloaded packages, the oldest of 25 of the first 100): 2,555 entries, none a hard link, a device or a symbolic
link. No case in 85 leaves a share of up to about 3.5 % unseen (derived, the rule of three).

### H-4675 · The first read of an input signs on each replica

Component: R-HEX-012 (Q-HEX-117 to Q-HEX-119). Subject: a caller who may read the repository. **Live**: a resource is signed at the first
read of its input on a replica, again once the rendition cache evicted it (least recently used, `cache.rendition_bytes` shared with every
format) or after its hour. A reader who reads every package of a repository through every replica makes one signature per package and
replica; one who may publish or retire makes one per change and replica. A `304` never signs. The limits of R-LIM-036 bound the reads.
What would end it: signing at the write and keeping the file with the rows, when a measurement shows the cost.

### H-4640 · A release's documentation follows the artifacts' level, not the wiki's

Component: the facts' `Wiki` (R-HEX-013, Q-HEX-66, Q-HEX-121). Subject: a release's documentation tarball. **Live** for every repository:
the wiki level keeps a release's README from a caller who may install, the documentation tarball not; whoever may install a package may
read its documentation. The README inside the tarball is read with the tarball too (H-880). What would end it: a documentation route that
asks the wiki's right, when an owner asks for documentation kept from who may install.

### H-4645 · A package served stale during an outage is not checked against a key the upstream revoked since

Component: R-HEX-016 (Q-HEX-110). Subject: a remote whose settings did not change. **Live**: while the upstream does not answer, a stale
package is served for `remote.cache.maxStaleSeconds`, past the freshness it was checked with; a key the upstream revoked meanwhile is not
known until its key lists are read again. A change of the settings' keys ends it at once.

### H-4669 · Documentation hex.pm replaces alone is not followed

Component: R-HEX-017 (Q-HEX-109). Subject: a remote that holds a release's documentation. **Live, rare**: a publisher may replace it at
any time (Q-HEX-61), and the signed `Package` names no checksum of it, so the remote serves the first copy until the release is replaced
or the documentation is deleted. What would end it: a request for the documentation once per metadata period with its `ETag`, when a
measurement shows the cost.

### H-4650 · The search by description reads the releases without an index

Component: the search (R-HEX-024, R-API-062). Subject: a search of Hex repositories by a text. **Live**: the statement reads the description of
every live release of the repositories the caller searches, bounded by them; a repository of tens of thousands of releases reads that many
rows per search. What makes it end: a column of the description with an index, when a measurement shows the cost.

### H-4657 · A search may show a package list past its freshness

Component: R-HEX-018 (Q-HEX-91). Subject: the search on the tab **Upstream** of a remote with root keys. **Live, rare**: the catalogue is
not handed the header `x-hex-freshness`, so a cache between Quader and the upstream that serves an old, signed `names` is not noticed by
the search. Only names and dates are shown; what is fetched is checked for its freshness (R-HEX-016).

### H-4658 · The connection test does not notice an older key list or package list

Component: R-HEX-018 (Q-HEX-90). Subject: a remote that read the upstream before. **Live, rare**: the test passes with a signed and
unexpired key list whose version is below the one the remote holds; the remote's next fetch refuses it (R-HEX-016).

### H-4662 · A version two remotes hold with other bytes may change its member

Component: R-HEX-019 (Q-HEX-101). Subject: a virtual over two remotes whose upstreams published one version of one name with different
tarballs. **Live, rare**: while neither remote stores the version, the first in the order serves it; once the second stores it (a client
asked that remote directly), the second does. A `mix.lock` written before then names a checksum the virtual no longer serves, and Mix
refuses the tarball. Two remotes of the same upstream have the same bytes, and a local's release always wins. A delivery rule on one of
the remotes, or a pin of the name to one member (R-REPO-023), makes the choice permanent.
