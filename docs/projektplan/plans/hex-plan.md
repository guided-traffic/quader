# Hex · Elixir, Erlang and Gleam packages in the local, remote and virtual class

> **State (2026-12-20):** specified, nothing built, no package in work; planned by the owner's order of 2026-12-20 ("CRAN,
> Editor-Erweiterungen und Hex so einplanen"), built after Conan, after the open security gaps of the following week, and after CRAN and
> the editor extensions. Specified in this change: [formats/hex.md](../../spec/formats/hex.md) (R-HEX-001 to R-HEX-027, Q-HEX-1 to
> Q-HEX-39, H-4450 to H-4465) and on the owning pages the preset's row of R-REPO-062 with the sentence on its probe
> ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)), R-SIG-002's row ([signatures.md](../../spec/signatures.md)) and
> `Hex` in R-VULN-003's list of ecosystems ([vulnerability-scanning.md](../../spec/vulnerability-scanning.md)). Thirteen packages; one
> changes the platform (HEX-1: a remote of a format that declares it gets a signing key, ADR-835, the format contract's version raised).
> One question for the owner. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-20 against `main` at `d489f5349`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in the source of the Hex client 2.8.0 for Mix (hexpm/hex, the tag `v2.8.0`), hex_core 0.22.0 which it vendors,
rebar3 3.28.1 (the tag `3.28.1`, `apps/rebar/src`), rebar3_hex 7.5.1, Gleam 1.19.2, and the Hex specifications at commit `714275f357d5`;
**[V-live]** one request to `repo.hex.pm`, `builds.hex.pm`, OSV's `Hex/all.zip` or endoflife.date, or one read of hex.pm's server source
(`hexpm/hexpm` at `288b29d6f772`) or terms, on 2026-12-20; **[V-run]** Mix 1.20.5 with Hex 2.8.0 on Erlang/OTP 29.2 in
`elixir:1.20.5-otp-29-slim` (`sha256:26c1b699eeb46518c8782681d42d60464002f4f8edc103ae01c5321c1cf28831`, arm64) and rebar3 3.28.1 (the
escript of 872,698 bytes, SHA-256 `e4946e09…`) in `erlang:29.2-slim` (`sha256:bef861ec135904f9e0e3db5544764ae70e2b537c0ca2eb6cab24f19365497288`),
run on 2026-12-20 against a stand-in that answered as the spec says and logged every request with its headers; **[I]** computed or
inferred. Builder-days and the seconds of tests to come are estimates [I].

## Hex in one flow

A `mix deps.get` through a virtual repository over a local and a remote of hex.pm, and a `mix hex.publish` through the same repository:

```mermaid
flowchart TB
  S["export HEX_REPOS_KEY=&lt;token&gt;<br/>curl … /api/hex/acme/hex-all/public_key -o quader-hex-all.pem<br/>mix hex.repo set hexpm --url …/api/hex/acme/hex-all --public-key quader-hex-all.pem --no-oauth-exchange"] --> G
  G["mix deps.get: GET packages/jason<br/>Authorization: &lt;token&gt; without a scheme (HEX-6)"] --> CL{"a claim of the name<br/>in the local member?"}
  CL -- "yes" --> LL["the local's rows (HEX-6)"]
  CL -- "no" --> UN["union by version,<br/>the first member that holds a version wins it (HEX-10)"]
  UN --> LL & RL["the remote's rows of hex.pm's verified Package,<br/>held releases kept (HEX-8)"]
  RL --> RF{"rows older than<br/>the metadata period?"}
  RF -- "yes" --> UP["repo.hex.pm/packages/jason: signatures through the root keys,<br/>keys/intermediate and keys/signing, x-hex-freshness,<br/>name and repository checked (HEX-4, HEX-8)"]
  RF -- "no" --> R
  UP --> R
  LL --> R["Package rendered from rows, repository hexpm,<br/>gzip(Signed) signed with the virtual's RSA key (HEX-1, HEX-4)"]
  R --> T["GET tarballs/jason-1.4.4.tar → ETag, outer checksum<br/>in mix.lock (HEX-5, HEX-6)"]
  T --> TF{"remote: held?"}
  TF -- "no" --> TU["fetched for a listed release, held to the verified<br/>outer checksum before it is stored (HEX-8)"]
  TF -- "yes" --> OK["the stored tarball"]
  TU --> OK
  P["HEX_API_URL=…/api/hex/acme/hex-all/api HEX_API_KEY=$HEX_REPOS_KEY mix hex.publish --yes"] --> PR["POST api/packages/acme_hello/releases?replace=false<br/>application/octet-stream, the token without a scheme"]
  PR --> PD["to the deploy target: the tarball read in bounds, checksums,<br/>a version never replaced; 201 in the Erlang term format (HEX-2, HEX-6, HEX-10)"]
```

## The platform, today and what Hex needs

| Topic | Today [V] | What Hex needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| Signing keys of a remote | the custody gives keys to a local and a virtual repository alone: `repoRef.keyed()` ([format.go](../../../internal/repokeys/format.go)), `OnCreated` and `lookup` ([custody.go](../../../internal/repokeys/custody.go)); the keys panel only for a repository that is no remote (`keysFormat` of [repository-detail.ts](../../../web/src/app/features/repositories/repository-detail.ts)); `formats.SigningKeys` has `Kind` and `Rotation` ([formats.go](../../../internal/formats/formats.go), [contract.txt](../../../internal/formats/testdata/contract.txt)) | the client holds one key for `hexpm` and checks every registry resource with it [V-doc, V-run]; a remote serves resources it renders, so it signs them with a key of its own | `SigningKeys.Remotes`: the custody, `FormatSigningKeys` of the API and the panel honour it; the contract's version raised with `contract.txt`; ADR-835; R-REPO-080's text | R-HEX-006, Q-HEX-4 (HEX-1) |
| The RSA key | the kind `rsa`: generated with 4,096 bits, imported as PEM of 2,048 to 8,192 bits, the public part a PEM `SubjectPublicKeyInfo` ([rsa.go](../../../internal/repokeys/rsa.go)); `Signers` hands the format the opened secret, the format signs ([custody.go](../../../internal/repokeys/custody.go)) | RSA PKCS#1 v1.5 over the SHA-512 of the payload [V-doc]; `--public-key` takes a PEM `SubjectPublicKeyInfo` [V-run] | none: the leaf `hex/registry` signs with the secret `Signers` returns | R-HEX-006 (HEX-4, HEX-6) |
| `public_key` | `PublicBlock` serves the primary and the next key in one block ([custody.go](../../../internal/repokeys/custody.go)) | one key, the primary: `Signed` holds one signature [V-doc] | none: HEX-6 serves the primary of `List` | R-HEX-006, Q-HEX-10 (HEX-6) |
| The token without a scheme | `AuthSchemeBare` on a route ([route.go](../../../internal/formats/route.go)); the stage reads `Authorization: <token>` as `bare_token` and an empty header as anonymous ([stage.go](../../../internal/auth/stage.go) `credentialHeader`); the Bastion reads it for `bareTokenFormats()`, `cargo` and `rubygems` ([credential.go](../../../internal/bastion/engine/credential.go)) | Mix and rebar3 send `HEX_REPOS_KEY` and Mix sends `HEX_API_KEY` verbatim, an empty `Authorization:` when it is unset [V-run] | the routes declare `AuthSchemeBare`; `hex` in `bareTokenFormats()` | R-HEX-007, Q-HEX-8 (HEX-6) |
| Protocol Buffers | `google.golang.org/protobuf` v1.36.12 in [go.mod](../../../go.mod); `protowire` read and written by hand in [profile_labels.go](../../../internal/support/profile_labels.go); no generated code, no `protoc` in the build | the five messages of registry v2, unknown fields kept [V-doc] | a leaf `hex/registry` on `protowire`; no new dependency | R-HEX-004 (HEX-4) |
| The Erlang term format | no reader or writer of it in the tree (the word Erlang stands under `internal/` only in a legal text's test) | the API's bodies `application/vnd.hex+erlang` [V-run]; `metadata.config` as Erlang terms in text [V-doc, V-run] | leaves `hex/etf` (the binary format) and `hex/erlterm` (the text form), bounded, no atom created | R-HEX-005, R-HEX-008, Q-HEX-13, Q-HEX-14 (HEX-2) |
| Versions and requirements | readers of npm's, PEP 440's, Ansible's, Cargo's, Composer's, pub's and Conan's versions | Elixir's `Version` and requirements (`~>`, `==`, `and`, `or`) [V-doc] | a leaf `hex/hexver` | R-HEX-003, Q-HEX-15 (HEX-3) |
| Rows and rendering | side tables in `internal/formatdata`, documents rendered from rows (R-ARCH-012), a migration per format | releases with their checksums, requirements, retirement and publication time; documentation tarballs | a migration `<n>_hex.sql`, the next free number when HEX-6 lands | R-HEX-012, Q-HEX-16 (HEX-6) |
| Deploy, retirement, lines and ranges | `RawDeployer` ([rawdeploy.go](../../../internal/formats/rawdeploy.go)), `Yanker` with a reason of up to 512 bytes ([yank.go](../../../internal/formats/yank.go)), `VersionLiner` ([cleanup.go](../../../internal/formats/cleanup.go)), `DependencyRanges` ([dependencies.go](../../../internal/formats/dependencies.go)), `VulnerabilityData` ([vulnerability.go](../../../internal/formats/vulnerability.go)) | a tarball by its path; a retirement with one of five reasons and a message of 3 to 140 characters [V-live: hex.pm's `release_retirement.ex`] | none | R-HEX-011, R-HEX-014, R-HEX-024, Q-HEX-18 (HEX-6, HEX-7, HEX-11) |
| The ETag of a download | a stored item is served with the strong ETag of its content address (R-STOR-012; [content.go](../../../internal/api/edge/content.go)); a remote's streamed fill with `streamedETag` ([artifact.go](../../../internal/proxy/artifact.go)); a download redirected to the object store (R-STOR-072) answers `307` without one | rebar3 3.28.1 refuses a tarball's `200` without an `ETag` (`rebar_pkg_resource.erl`) [V-doc, V-run]; Mix sends `If-None-Match` and takes `304` [V-run] | none; whether rebar3 follows the redirect and takes the object store's `ETag` is not checked [I] | R-HEX-005 (HEX-6, HEX-13) |
| A remote's documents | `PrepareFill`, `OnFill`, `Rewrite` of [remote.go](../../../internal/formats/remote.go); held versions listed from rows (Q-REPO-494) | `packages/<name>` verified, stored as rows, rendered anew and signed with the remote's key | none | R-HEX-016, Q-HEX-2, Q-HEX-22 (HEX-8) |
| A remote's tarball | the digest announced before the fill, `ChecksumAlwaysVerified` ([catalog.go](../../../internal/formats/catalog/catalog.go)) | the outer checksum, the SHA-256 of the tarball, in the verified `Package` [V-doc] and in `mix.lock` [V-run] | none | R-HEX-017, Q-HEX-23 (HEX-8) |
| The virtual | `VirtualAdapter` with `FirstMatch` and `Merge`, `MemberDocument` ([virtual.go](../../../internal/formats/virtual.go)) | a union by version, rendered and signed with the virtual's key | none | R-HEX-019, Q-HEX-28 (HEX-10) |
| The connection test | stages and the format's `ProbeHinter` ([remote.go](../../../internal/formats/remote.go)) | `names` and its signature | none | R-HEX-018, Q-HEX-26 (HEX-9) |
| Advisories | `vulnerabilityEcosystems()` lists thirteen ecosystems, not `Hex` ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)) | OSV's `Hex`: 553 records in 1,509,436 bytes, 427 of them EEF's [V-live] | `Hex` in the list | R-HEX-024, Q-HEX-34 (HEX-11) |
| Error bodies and the Bastion | six shapes, `problem`, `npm`, `text`, `distribution`, `galaxy`, `pub` ([bastion.go](../../../internal/formats/catalog/bastion.go)) | Mix prints the `message` of an Erlang term body and else the status [V-run] | none: the shape `text`; Mix prints the status through a Bastion (H-4456) | R-HEX-026, Q-HEX-36 (HEX-6) |
| The e2e leg's paths | the word rule `^(internal\|cmd)/(.*[/_.])?<format>([/_.]\|$)` in `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); `hex` matches no tracked file below `internal/` and `cmd/` | a list that matches Hex's files alone | none: the word rule | R-HEX-027 (HEX-13) |
| The client in CI | client images by set in [client-images.sh](../../../.github/scripts/client-images.sh), pinned by digest in [versions.env](../../../tools/versions.env) (`E2E_CARGOCLIENTS_IMAGE` and the others) | Mix with the Hex archive 2.8.0 and the rebar3 3.28.1 escript [V-run] | the set `hex`, the pin `E2E_HEXCLIENTS_IMAGE`, the archive's SHA-512 (from `builds.hex.pm/installs/hex-1.x.csv` [V-live]) and the escript's SHA-256 | R-HEX-027, Q-HEX-38 (HEX-13) |

`ContractVersion` is 28 ([formats.go](../../../internal/formats/formats.go) [V]); HEX-1 raises it once, with `contract.txt`, for the field
`SigningKeys.Remotes`. Every other hook the format uses exists.

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-20 | Verdict |
|---|---|---|
| FULL.md's row "Hex (Elixir)", four ⚪ | — | specified as one unit, all requirements P2 |
| Catalog PKG-HEX-007: a key pair generated outside and added to a key store before the repository is created; no key on a remote | the custody generates a key in the creation's transaction and imports one later (R-REPO-080 [V]); a remote that renders its answers needs one | the custody's key for every class (Q-HEX-3, Q-HEX-4) |
| Catalog PKG-HEX-010 and 011: a local added as `hex-local` with `repo:` per dependency, `--auth-key "Bearer …"` | a transitive dependency names `hexpm` and would go to hex.pm; `--auth-key` is stored in `hex.config` in plain text; Hex sends the key without a scheme [V-doc, V-run] | `hexpm` replaced for every class, the token in `HEX_REPOS_KEY` (Q-HEX-6, Q-HEX-8, Q-HEX-31) |
| Catalog PKG-HEX-012: Mix only, `mix hex.publish` not supported, Hex 2.1.1 or later | `mix hex.publish` takes `HEX_API_URL` and posts the tarball [V-run]; rebar3 reads a self-hosted repository [V-run] | publish served (Q-HEX-11); Mix with Hex 2.8.0 and rebar3 3.28.1 (Q-HEX-30) |
| Catalog PKG-HEX-013: the OAuth exchange breaks remotes; what it requests unspecified | Mix posts `api/oauth/token` to its API URL, hex.pm's by default, unless `--no-oauth-exchange` [V-run] | no exchange served, the flag in every setup (Q-HEX-9, H-4450) |
| Catalog PKG-HEX-005: current Elixir requests `installs/hex.csv` | Mix 1.20.5 requests `installs/hex-1.x.csv` without a credential [V-run] | an empty `200` to every caller (Q-HEX-19) |
| Catalog PKG-HEX-014: deploy by `PUT` to a files path | the platform's raw deploy reads the tarball like a publish [V] | deploy and publish write the same rows (R-HEX-011) |
| Catalog PKG-HEX-016: the default upstream unspecified; remotes broke on unknown fields | hex.pm answers as a Hex repository with root keys and freshness [V-live] | the preset `hex-pm`, unknown fields kept, root keys verified (Q-HEX-21, Q-HEX-25) |
| Catalog PKG-HEX-017: the merge of a package over several members unspecified | — | union by version, the first member wins (Q-HEX-28) |
| Catalog PKG-HEX-018: a rule per folder (`installs/`, `tarballs/`, `packages/`) | the platform's patterns name a package (R-AUTHZ-005 [V]) | patterns by package name (R-HEX-025, Q-HEX-37) |
| Catalog PKG-HEX-006: organization packages through a remote of hex.pm | an organization's repository needs a token traded at hex.pm's API and the organization's key [V-doc] | deferred (Q-HEX-27, H-4452); the question below |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| HEX-1 | The platform: `formats.SigningKeys.Remotes`; the custody's `keyed()`, `lookup` and `OnCreated` give a declaring format's remote a key at its creation and refuse the others' as today; `FormatSigningKeys.remotes` in the API; the keys panel for such a remote; the contract's version and `contract.txt`; ADR-835; R-REPO-080's text, R-ARCH-008's descriptor row | R-HEX-006 (the remote's key) | `internal/formats/formats.go`, `internal/formats/testdata/contract.txt`, `internal/repokeys/{format,custody}.go`, `internal/repokeys/remote_test.go`, `internal/app/wire_repokeys.go`, `api/openapi.yaml`, `internal/api/v1/{openapi.yaml,repositories_api.go,gen/api.gen.go}`, `web/src/app/features/repositories/repository-detail.ts` and its spec, `docs/decisions.md`, `docs/spec/repositories-and-proxy.md`, `docs/spec/architecture.md` | unit (`formats`, `repokeys`): a remote of a declaring test format gets its key, one of another format is still `not_applicable`; web unit: the panel for such a remote; about 0.5 s | 1.5 | — |
| HEX-2 | The leaves of the term formats: `hex/etf` (the binary format's terms Hex uses: maps, binaries, lists, tuples, integers, atoms as text; bounds of depth, count and size; no atom created) and `hex/erlterm` (the text form of `metadata.config`: tuples, lists, binaries, strings, atoms, integers, within bounds, never evaluated) | R-HEX-008 (the encoder and decoder), R-HEX-005 (the term reader) | `internal/formats/hex/{etf,erlterm}/`, `internal/archtest/layers.go` | unit: the bodies Mix sent and the stand-in answered on 2026-12-20 as tables, `metadata.config` of `jason-1.4.4.tar` (fixture), nesting and size bombs of declared size; about 0.5 s | 2 | — |
| HEX-3 | The leaf `hex/hexver`: names by hex.pm's rule (2 to 63 bytes, `[a-z][a-z0-9_]*`, not ending in `_`), Elixir's `Version` (parse, order, pre-release, build) and requirements (`~>`, the comparisons, `and`, `or`) | R-HEX-003 | `internal/formats/hex/hexver/`, `internal/archtest/layers.go` | unit: Elixir's own cases of `Version` ported as tables, hex.pm's reserved and rejected names; about 0.3 s | 1.5 | — |
| HEX-4 | The leaf `hex/registry`: the messages `Signed`, `Names`, `Versions`, `Package` (with `Release`, `Dependency`, `RetirementStatus`, advisories) on `protowire` with unknown fields kept; gzip within bounds; signing and verifying with one RSA key; the root keys, the key lists, their threshold and versions, `x-hex-freshness` | R-HEX-004 (the encoding), R-HEX-016 (the verification) | `internal/formats/hex/registry/`, `internal/archtest/layers.go` | unit: hex.pm's `packages/jason` (2,275 bytes, fixture) decoded and re-encoded, a round trip with an unknown field, test root keys of the test (a threshold met and missed, a key list's version below the lowest, an expired freshness); about 1 s | 2.5 | — |
| HEX-5 | The leaf `hex/tarball`: the outer tar (`VERSION`, `CHECKSUM`, `metadata.config`, `contents.tar.gz`), the inner and outer checksums, `metadata.config` through `hex/erlterm`, the README of `contents.tar.gz`, bounds of members and sizes | R-HEX-005 | `internal/formats/hex/tarball/`, `internal/archtest/layers.go` | unit: `jason-1.4.4.tar` (26,112 bytes, fixture), tarballs of a few hundred bytes built in the test, a member outside the four, a ratio bomb of declared size; about 0.5 s | 1.5 | HEX-2 |
| HEX-6 | The format with the class local: the descriptor with every fact known before a remote exists, every route declared (docs, retirement, revert and the package's information answering `404` or `405` until HEX-7), the token without a scheme and `hex` in the Bastion's list, `public_key` from the primary, errors in the Erlang term format, `installs/hex-1.x.csv`, the publish, the deploy, the registry rendered from rows per caller with its ETag, the store and its migration, the Bastion's facts; R-ARCH-003's tree, R-ARCH-005's row, R-API-079's and R-AUTH-033's rows, R-MAL-016's, R-SIG-044's and R-STOR-071's rows; the format in the API's enums; `hex` and its local's form in the render selection; `docs/developer/hex.md` | R-HEX-001, R-HEX-002, R-HEX-004, R-HEX-006 (the use), R-HEX-007 to R-HEX-012, R-HEX-026 (the Bastion) | `internal/formats/hex/{format,routes,auth,errors,installs,publish,deploy,render,download,store,paths,bastion,docs,retire,revert,info}.go` (the last four as stubs), `internal/formatdata/hex/store.go`, `internal/meta/postgres/migrations/<n>_hex.sql`, `internal/meta/postgres/queries/hex.sql`, `internal/bastion/engine/credential.go`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `api/openapi.yaml`, `internal/api/v1/{openapi.yaml,gen/api.gen.go}`, `web/e2e/renders/selection.ts`, `test/integration/hexlocal/`, `docs/spec/{architecture,api-and-ui,identity-and-authentication,malware-scanning,signatures,storage}.md`, `docs/developer/hex.md` | kit `TestR_HEX_001_Conformance`; integration `hexlocal` (a publish as Mix sends it and each refusal, the same bytes again, a deploy, the registry verified with `public_key` and not with another repository's, the anonymous challenge, `304`, the installs file), tarballs of one module under 6 KB; about 6 s | 4.5 | HEX-1, HEX-2, HEX-3, HEX-4, HEX-5 |
| HEX-7 | Documentation tarballs (publish, serve, delete), retirement and its reversal through `Yanker` with Hex's reason and message, the revert as a delete into the trash can, `api/packages/<name>` and `api/users/me`, copy and move | R-HEX-013, R-HEX-014, R-HEX-015 | `internal/formats/hex/{docs,retire,revert,info}.go` (filled), `test/integration/hexlocal/{docs,retire}_test.go` | unit: the answers' terms, 0.2 s; integration `hexlocal` (a docs publish and fetch, a retirement in the next `Package`, a revert, `mix hex.info`'s map), about 2 s | 2 | HEX-6 |
| HEX-8 | The remote: the classes remote and virtual and every descriptor field they need (the preset `hex-pm` with hex.pm's root keys, `hex.upstreamPublicKey`, `hex.upstreamRepositoryName`, the connection test's probe path, `ChecksumAlwaysVerified`, the probe of R-REPO-065: a `HEAD` of a tarball), `packages/<name>` verified and stored as rows, held releases, tarballs held to the outer checksum, documentation fetched; the stub `test/hexstub` with test root keys; R-REPO-065's and R-OPS-049's rows | R-HEX-016, R-HEX-017, R-HEX-001 (the classes) | `internal/formats/hex/{format,remote,verify,fill,preset}.go`, `internal/formatdata/hex/remote.go`, `test/hexstub/` on `test/stubkit`, `test/integration/hexremote/`, `docs/spec/repositories-and-proxy.md`, `docs/spec/operations-and-observability.md` | unit: the rendering of hex.pm's shape, 0.3 s; integration `hexremote` (a package read once per period, each bad signature, freshness, name and repository a `502` that stores nothing, a held release, a tarball fetched once, a changed one refused, a `HEAD` that stores the tarball in the background), packages of one release; about 5 s | 3.5 | HEX-6 |
| HEX-9 | The preset's repository in the project `upstream` (R-REPO-066), the connection test's stage of `names` and its hint, the catalogue's `Lookup`, `Search` and `VersionProbe`, the mirror's names | R-HEX-018 | `internal/formats/hex/{hint,catalogue,mirror}.go`, `test/integration/hexremote/catalogue_test.go`, `docs/spec/repositories-and-proxy.md` | unit: the hint, 0.2 s; kit: probe and catalogue; integration `hexremote` (a pass, a `404`, a bad signature; the mirror's three names), about 1 s | 2 | HEX-8 |
| HEX-10 | The virtual: the union by version after claims, `names` and `versions` merged, the tarball from the member that won its version, every publish, deploy, retirement and revert to the deploy target | R-HEX-019, R-HEX-020 | `internal/formats/hex/virtual.go`, `test/integration/hexvirtual/` | unit: the merge over fakes, 0.2 s; integration `hexvirtual`, the stub and a local, about 4 s | 2 | HEX-6, HEX-8 |
| HEX-11 | Advisories from Quader's OSV `Hex` data in `packages/<name>` and the version page, `DependencyRanges`, `VersionLiner` and cleanup, quotas, `Exposure()` by name, version and requirement, permissions by package name, no runtime; `Hex` in `vulnerabilityEcosystems()`; R-VULN-038's list, R-EP-018's formats | R-HEX-024, R-HEX-025, R-HEX-026 (signatures) | `internal/formats/hex/{advisories,view,dependencies,cleanup,exposure}.go`, `internal/formatdata/hex/facts.go`, `internal/config/vulnerabilities.go`, `internal/formats/all/runtimes_test.go`, `test/integration/hexlocal/exposure_test.go`, `docs/spec/vulnerability-scanning.md`, `docs/spec/endpoints.md` | unit: an advisory of OSV's shape (EEF's record of `plug`, fixture of a few KB), the ranges and lines of the kit; about 1 s; integration `hexlocal` (an endpoint with a requirement), about 1 s | 2.5 | HEX-6 |
| HEX-12 | The screens and the setup: the snippets for Mix and rebar3 per class, the guide with its CI lines, the client in the web's list, the creation flows with the preset, the package and release pages' blocks, the renders and the manual's shot | R-HEX-022, R-HEX-023 | `internal/formats/hex/setup.go`, `internal/formats/hex/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/features/guides/guide-titles.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the release blocks), `web/e2e/renders/` (the `hex-*` screens), `docs/manual/` | unit (`hex`): every snippet, no token's value, 0.2 s; web unit under 1 s; renders `hex-*` and `setup-hex-*`, about 10 tests | 2 | HEX-9, HEX-11 |
| HEX-13 | The e2e set `hex`: the client image (`test/e2e/hexclients`: `elixir:1.20.5-otp-29-slim` by digest, the Hex archive held to its SHA-512, the rebar3 escript held to its SHA-256), the stub in the cluster, the two cases, the leg's word in `FORMATS` and `format_paths`, `workflow_job_owner`, `pin_owner`, `e2e-hex`, the nightly's `format-hex`, the lanes' minutes, test-cost.md's section | R-HEX-021, R-HEX-027 | `test/e2e/hex_test.go`, `test/e2e/hexclients/`, `deploy/dev/{hexstub,hex-clients}.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `docs/developer/test-cost.md` | e2e, two cases, two packages of one module; the step about 60 s, the leg about 9 runner-minutes | 2 | HEX-9, HEX-10 |

Hex: 29.5 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | HEX-4 (0 to 2.5), HEX-6 (3.5 to 8), HEX-8 (8 to 11.5), HEX-10 (11.5 to 13.5) |
| 2 | HEX-2 (0 to 2), HEX-5 (2 to 3.5), HEX-7 (8 to 10), HEX-9 (11.5 to 13.5) |
| 3 | HEX-1 (0 to 1.5), HEX-3 (1.5 to 3), HEX-11 (8 to 10.5), HEX-12 (13.5 to 15.5) |
| 4 | HEX-13 (13.5 to 15.5) |

The longest chain is HEX-2 → HEX-5 → HEX-6 → HEX-8 → HEX-10 → HEX-13, about 15.5 days. HEX-1 to HEX-4 are leaves or platform changes of
their own and run side by side; the four leaves each add one line to `internal/archtest/layers.go` at their landing, in the order they
land, the one file they share (a one-line rebase, as Conan's leaves did). HEX-6 declares every route and writes `format.go` with the
local's facts and the stubs of `docs.go`, `retire.go`, `revert.go` and `info.go`; HEX-7 fills those four and changes no other file of
HEX-6's; only HEX-8 changes `format.go` again (the classes remote and virtual, the preset, the probe path). HEX-7, HEX-8 and HEX-11 start
together at day 8 and touch different files; HEX-7 and HEX-11 add cases to `hexlocal` in test files of their own. HEX-9 and HEX-10 run
side by side in files of their own; HEX-12 and HEX-13 too (`web/e2e/renders/selection.ts` is HEX-6's and HEX-12's, not HEX-13's). The
word `hex` of the leg's list starts with HEX-6's first files (`internal/formats/hex/`, `<n>_hex.sql`), so HEX-13 adds no pattern that
matches no file.

**What each package must not assume:**

- **HEX-1** must not assume that a remote's key is ever served or used by a format other than Hex: no other format declares `Remotes`,
  and every existing refusal and screen stays as it is for them.
- **HEX-2** must not create an atom from a client's term (the binary format's atoms are read as text) and must not evaluate
  `metadata.config`; a term outside the bounds is a refusal, never a partial read.
- **HEX-3** must not take SemVer's or npm's order: Elixir compares pre-releases by its own rule and has no `^`, `x` or `*`.
- **HEX-4** must not drop an unknown field of a message it reads from an upstream, and must not trust a resource whose freshness, key
  list version or threshold it could not check; a resource's `repository` is checked by the caller (HEX-8), not by the leaf.
- **HEX-5** must not assume the outer tar's member order, and must not rebuild a tarball: the outer checksum is the SHA-256 of the bytes
  as received.
- **HEX-6** must not serve `PublicBlock`, which holds the next key beside the primary; must not answer `404` to an anonymous caller for
  what it may not read (`401`, R-HEX-007); must not write a dependency's `repository` (Q-HEX-7); must not replace a published version
  (Q-HEX-12). Its migration holds every column HEX-7, HEX-8 and HEX-11 need; no later package adds a migration.
- **HEX-7** must not treat a revert as a yank: it is a delete into the trash can, where the version stays held.
- **HEX-8** must not forward the client's credential upstream, must not pass hex.pm's signed bytes to a client, and must not store
  anything of a resource before every check passed; hex.pm's advisories are not copied.
- **HEX-9** must not list more than the upstream's verified `names`, and the connection test must not pass on an unsigned `names`.
- **HEX-10** must not take a tarball from a member other than the one whose version the virtual's `Package` lists.
- **HEX-11** must not assume an installation has the `Hex` data: without it a package has no advisories and says why (H-4464).
- **HEX-12** must not offer a setup without `--no-oauth-exchange`, with `--auth-key`, or with `HEX_MIRROR`, and no hash names anything on
  a screen (R-UI-283).
- **HEX-13** must not test what the integration tier holds (the classes, the merges, the checks, the refusals); its cases run the
  clients' own reading of Quader.

**Shared files to schedule** with the other formats in work (the CRAN and editor-extension plans of the same day touch the same): the
migration number (`<n>_hex.sql`, the next free one at landing); `internal/tools/coverage/coverage_test.go` (the counts this change sets:
2,030 requirements, 432 P2; 1,057 catalog entries listed); R-REPO-062's table (this change), R-REPO-065's probe row (HEX-8) and R-REPO-066's
repositories (HEX-9); `internal/formats/formats.go`, `contract.txt` and `ContractVersion` (HEX-1; a format that lands between raises it
again); `internal/bastion/engine/credential.go`'s `bareTokenFormats()` (HEX-6); `internal/config/vulnerabilities.go` (HEX-11);
`.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `release.yml`, `performance.yml` and `lanes_test.go`'s
`nightlyMinutes` (HEX-13); `web/e2e/renders/selection.ts`'s `FORMATS` and screens (HEX-6, HEX-12).

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-HEX-027). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]) and Cargo's column of the same table, the format of the nearest shape [V]; Hex's numbers are estimates [I]
that the packages replace by measured ones in §17's table.

| Tier | Hex [I] | Mean of §17 [V] | Cargo [V] | What every push gains [I] |
|---|---:|---:|---:|---|
| Unit, package seconds | about 6 (the leaves 3, the platform 0.5, the format 2.5) | 88 | 13.8 | about 1 s of the unit job's wall time |
| Kit | about 0.5 | 0.5 | 0.45 | under 1 s |
| Integration, package seconds | about 20: `hexlocal` 10, `hexremote` 6, `hexvirtual` 4 | 200 | 26 | about 20 s over the shards the areas go into |
| e2e leg, minutes | about 9: the step about 60 s, the image's build and load and `make dev-up` the rest | 18 | 9 [I] | 0 on a push that does not change Hex's own files; about 9 runner-minutes on one that does |
| Client image | `elixir:1.20.5-otp-29-slim` with the Hex archive and the rebar3 escript: about 335 MB unpacked [V-run: the image 334,000,594 bytes on arm64, the escript 872,698] | — | — | 0 on other pushes: only Hex's leg loads it |
| Renders, tests / runner-minutes | about 10 / 2 | 76 / 13 | – | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 110,000 (one pair) | 111,186 | – | — |
| Nightly set, minutes | about 9 (`format-hex`) | 18 | 9 [I] | 0 |

- **What each e2e case shows that no cheaper tier does**: the clients' own reading of Quader: Mix's `mix hex.repo set` with the key file
  and `--no-oauth-exchange`, the token it sends without a scheme from `HEX_REPOS_KEY`, its check of Quader's signature, `mix.lock`'s
  two checksums, `mix hex.publish` through the virtual to its deploy target with `HEX_API_URL`, `mix hex.retire` and `mix hex.audit`
  failing on it; rebar3's global configuration, its demand of an `ETag` and `rebar.lock`'s hashes. The classes, the merges, the checks,
  the bounds and the refusals are the integration areas', with the requests as Mix and rebar3 send them (logged on 2026-12-20 [V-run]).
- **No size.** Payloads are packages of one module, tarballs under 6 KB built at test time, and two fixtures from hex.pm (2,275 and
  26,112 bytes); the bounds (the term reader's depth and size, the tarball's members, the gzip ratio) are unit cases of declared sizes, not
  data.
- **The nightly's lane**: `format-hex` joins the lane of the nightly that ends first when HEX-13 lands, about 9 minutes [I].

**With 25 formats.** Hex adds constants and nothing per other format: three integration areas of about 20 s, about 6 unit seconds, one leg
of about 9 runner-minutes that only Hex's own paths start, one client image only that leg loads, and about 9 minutes in a lane of the
nightly. Under the structure §4.4 measured (every push starting every format's leg) a mean format cost about 28.6 runner-minutes per push
and 25 formats 939 [V]; under the owner's rule of 2026-11-20 a push of shared code runs npm's leg alone, so Hex adds 0 to such a push and
about 9 to its own. HEX-1 changes shared code once: its push runs the tiers below and npm's leg, as any platform change.

## Screens

By the owner's "simple by default" (R-UI-067): **New Hex repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (`https://repo.hex.pm/` in the field; **hex.pm** as the one-click choice), **Authentication** at None and **Test
connection** with its stages, which read `names` and name the key that verified it. The upstream's public key is asked only when the URL
is not hex.pm's; the repository name the upstream signs stays behind the advanced settings. The virtual's plain path is the key,
**Members** and **Deploy target**. Access is the members and the visibility; periods, mirror and the signing key's rotation stay in the
details. Every class shows its **Signing key** in the settings with the fingerprint in the custody's and in Mix's form as a detail. A
package's page lists its releases newest first, a retired one with its reason and message, a held one marked; a release's page shows the
README, the description, **Licenses**, **Links**, **Build tools**, **Requirements** (optional ones marked), **Documentation**,
**Download** and the lines for `mix.exs` and `rebar.config`; the outer and inner checksums stand in the details with a copy action
(R-UI-283). A local offers the upload of a `.tar` beside its `mix hex.publish` lines. Rendered before landing in both schemes, wide and
narrow, with a package of three releases and a retired one, a release with a README and twelve requirements, a remote's held release and
the three creation flows (hard rule 11).

## Questions for the owner

1. **Organization repositories of hex.pm (PKG-HEX-006).** A remote of `https://repo.hex.pm/repos/<org>/` needs an organization's key,
   traded at hex.pm's API for a short-lived token, and the organization's packages carry `organization:` in `mix.exs`; nothing of it can be
   tested without a paid hex.pm organization, and no user is known to need one. Options: (a) keep it deferred until a user asks or an
   organization's key is at hand (H-4452); (b) plan it now as a package of its own after HEX-10 (about 2.5 builder-days [I]), built and
   tested against the stub alone. **Recommendation: (a)**: the public repository and Quader's own local repositories cover private
   packages without hex.pm's organizations, and a package that only a stub has ever seen would be the one part of the format no client
   has run against.

Decided and standing until the owner objects, nearest to a question: the one platform change, a remote of a declaring format with a
signing key (Q-HEX-4, HEX-1), because a remote renders what it serves; and the setup that always turns Mix's OAuth exchange off, without
which Mix would send the token to hex.pm (Q-HEX-9, H-4450).
