# Cargo · crates in the local, remote and virtual class

> **State (2026-12-17):** specified, nothing built, no package in work. Specified in this change:
> [formats/cargo.md](../../spec/formats/cargo.md) (R-CARGO-001 to R-CARGO-027, Q-CARGO-1 to Q-CARGO-28, H-4060 to H-4066) and on the
> owning pages the preset's row of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)) and R-SIG-002's row
> ([signatures.md](../../spec/signatures.md)). Ten packages, one of them a change of the platform (CARGO-1, the bare token). No question
> for the owner is open. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-17 against `main` at `9c2924ad3`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in the source of Cargo 0.101.0 (the tag `rust-1.100.0` of rust-lang/cargo) or in the Cargo Book of that tag;
**[V-live]** one request to the upstream named, on 2026-12-17; **[V-run]** cargo 1.100.1 in `rust:1.100.1-slim-trixie` run on 2026-12-17
against a stand-in registry that logged every request; **[I]** computed or inferred. Builder-days and the seconds of tests to come are
estimates [I].

## Cargo in one flow

A `cargo build` through a virtual repository over a local and a remote of crates.io, and a publish and a yank through the same registry:

```mermaid
flowchart TB
  S["~/.cargo/config.toml: [registries.quader] index = sparse+…/api/cargo/acme/cargo-all/<br/>credential-provider = cargo:token; [source.crates-io] replace-with = quader<br/>cargo login --registry quader (the bare token on stdin)"] --> CJ["GET config.json: 401, then with the token (CARGO-1, CARGO-3)<br/>dl = …/crates/{crate}/{crate}-{version}.crate, api = …, auth-required"]
  CJ --> IX["GET ac/me/acme_core on the virtual"]
  IX --> CL{"a claim of the canonical name<br/>in the local member?"}
  CL -- "yes" --> LL["the local's lines only (CARGO-3)"]
  CL -- "no" --> MG["union of the members' lines,<br/>the first member wins a version (CARGO-8)"]
  MG --> LL & RL["the remote's lines, fresh 600 s, held lines appended (CARGO-5)"]
  LL & RL --> DL["GET crates/&lt;name&gt;/&lt;name&gt;-&lt;version&gt;.crate from the member whose line was served"]
  DL --> CK{"remote: SHA-256 = the line's cksum?"}
  CK -- "no" --> X["502, nothing stored (CARGO-5)"]
  CK -- "yes" --> OK["stored; Cargo checks the same cksum and writes Cargo.lock"]
  P["cargo publish --registry quader"] --> PUT["PUT api/v1/crates/new on the virtual: the frame, the JSON, the .crate"]
  PUT --> DT["the deploy target: name, version, manifest, a version once, the line (CARGO-3, CARGO-8)"]
  Y["cargo yank --registry quader"] --> YK["DELETE api/v1/crates/&lt;name&gt;/&lt;version&gt;/yank: the Yanker on the target (CARGO-3, CARGO-8)"]
```

## The platform, today and what Cargo needs

| Topic | Today [V] | What Cargo needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| The token without a scheme | `credentialHeader` reads `Bearer`, `Basic`, and `Token` on Galaxy's routes; a header without a scheme is `MethodNone`, refused `unsupported_scheme` ([stage.go](../../../internal/auth/stage.go)); the Bastion reads the same three ([credential.go](../../../internal/bastion/engine/credential.go)); `Route.TokenScheme` is Galaxy's flag ([route.go](../../../internal/formats/route.go)) | `Authorization: <token>`, which Cargo sends verbatim [V-doc, V-run] | the route's flag names its scheme (Galaxy's `Token`, Cargo's bare token), as Q-ANS-4 foresaw; the stage and the Bastion read a bare well-formed token on a declaring route; method `cargo_token`; an ADR and `contract.txt` | R-CARGO-009, Q-CARGO-5 (CARGO-1) |
| Index paths and the web API in one tree | `Route.Match` overrides a template for a grammar it cannot state ([route.go](../../../internal/formats/route.go)) | `1/<n>`, `2/<n>`, `3/<c>/<n>`, `<ab>/<cd>/<n>`, `crates/…`, `api/v1/…`, `config.json`, `me` | none | R-CARGO-002 (CARGO-3) |
| A body of two framed parts | an `Upload` route reads its body through the host's spool | the 32-bit lengths, the JSON, the `.crate` | none: a parser in the format's leaf | R-CARGO-010 (CARGO-2, CARGO-3) |
| The `.crate` | `NewTarGz` reads gzip tar within R-ARCH-028's bounds ([tar.go](../../../internal/formats/untrusted/tar.go)); `.crate` is `application/gzip` ([content_types.go](../../../internal/items/content_types.go)) | entries below `<name>-<version>/`, `Cargo.toml` | none | R-CARGO-007 (CARGO-2) |
| TOML | `github.com/BurntSushi/toml` indirect at `v1.4.1-0.20240526193622-a339e1f7089c` through tooling ([go.mod](../../../go.mod)); its newest release is v1.6.0 [V-live] | `Cargo.toml`'s `[package]` | a direct requirement at v1.6.0, one version for the tooling too | Q-CARGO-9 (CARGO-2) |
| Cargo's version requirements | Masterminds/semver v3.5.0 for Helm, whose constraints read `1.2.3` as `=` [I] | caret by default, Cargo's pre-release rule | a leaf `formats/cargo/semver` in [layers.go](../../../internal/archtest/layers.go) | R-CARGO-005, Q-CARGO-7 (CARGO-2) |
| Yank | `Yanker` with `MaxYankReason` 512, naming Cargo as its next implementer ([yank.go](../../../internal/formats/yank.go)); PyPI's over the platform's operation | Cargo's `DELETE …/yank` and `PUT …/unyank` | none | R-CARGO-012 (CARGO-3) |
| The upstream's `config.json` | `Discoverer` resolves a discovery document before every other request of a fetch ([remote.go](../../../internal/formats/remote.go)) | `dl` and `api` of the upstream | none | R-CARGO-015 (CARGO-5) |
| The checksum of a remote's `.crate` | `BeforeArtifact` announces `Digests`; `ChecksumAlwaysVerified` exists for npm ([catalog.go](../../../internal/formats/catalog/catalog.go)) | the line's `cksum` held whatever the policy | none | R-CARGO-017 (CARGO-5) |
| Errors and the challenge | the shape `galaxy` writes `errors[]` with `detail` ([shape.go](../../../internal/bastion/engine/shape.go)); a format's `WriteError` renders the chain's refusals and may keep a fixed challenge (`challenged`, [errors.go](../../../internal/api/dispatch/errors.go)) | `errors[].detail`, `Cargo login_url` | none | R-CARGO-008, Q-CARGO-11 (CARGO-3) |
| A raw `Authorization` to an upstream | a custom sensitive `Authorization` header with `authMode` none ([validate_headers.go](../../../internal/repository/validate_headers.go)) | a sparse registry that wants a bare token | none | R-CARGO-015 (CARGO-5) |
| Advisories | `vulnerabilityEcosystems()` is `npm`, `NuGet`, `Debian`, `PyPI`, `Go`, `Maven`; `public_upstreams` defaults to npm, nuget, deb, go and maven ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)) | OSV's `crates.io` [V-live] | `crates.io` in the list, `cargo` in the default | R-CARGO-024 (CARGO-7) |
| The e2e leg's paths | the word rule `^(internal\|cmd)/(.*[/_.])?<format>([/_.]\|$)` in `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); `cargo` matches no tracked file below `internal/` and `cmd/` | a list that matches Cargo's files alone | none: the word rule | R-CARGO-027, Q-CARGO-1 (CARGO-10) |
| The client in CI | the runner has no Rust; client images by set in [client-images.sh](../../../.github/scripts/client-images.sh), pins in [versions.env](../../../tools/versions.env) (PyPI's `python:3.15-slim-trixie`, Maven's `eclipse-temurin:21-jdk-noble`) | `cargo` and `rustc` [V-run] | the set `cargo`, the pin `E2E_CARGOCLIENTS_IMAGE` | R-CARGO-027, Q-CARGO-28 (CARGO-10) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-17 | Verdict |
|---|---|---|
| FULL.md block D: "Cargo (Rust)", no phase of its own | — | specified as one unit of block D, all requirements P2 |
| Catalog PKG-CARGO-001: no virtual repository, as it "would have to rewrite" the dependencies' registries and so the checksum | a line's `registry` of none is the registry the line was read from, a crates.io dependency names crates.io's index, `cksum` covers the `.crate` alone [V-doc]; one registry that also replaces crates-io resolves and builds both [V-run] | a virtual repository that rewrites nothing (Q-CARGO-20) |
| Catalog PKG-CARGO-003: a sparse-index switch per repository and a git index to migrate from | Cargo stores the index URL in `Cargo.lock`; the Book advises against both protocols [V-doc] | sparse only, no switch (Q-CARGO-2) |
| Catalog PKG-CARGO-004: `[registry] default` and `global-credential-providers`; tokens "as is, Base64 `user:password`, `Bearer`, `Basic`" | a per-registry `credential-provider` suffices [V-run]; Cargo sends the stored value verbatim [V-doc] | per-registry provider; a bare Quader token, `Bearer` and `Basic` (Q-CARGO-5, Q-CARGO-21) |
| Catalog PKG-CARGO-005: a switch "allow anonymous download and search" | `auth-required` decides whether Cargo sends a token on reads [V-doc] | `auth-required` follows the visibility (Q-CARGO-4) |
| Catalog PKG-CARGO-007: a deploy by path | the line is Cargo's publish JSON; a manifest's normalization would have to be repeated [V-doc] | deferred (Q-CARGO-8) |
| Catalog PKG-CARGO-010 and 011: an upstream URL and a registry URL | the upstream's `config.json` names `dl` and `api` [V-live] | one URL, `config.json` the discovery document (Q-CARGO-15) |
| Catalog PKG-CARGO-012: a recalculation operation | the index is rendered from rows (R-ARCH-012) | none: R-REPO-016 answers `405` (R-CARGO-006) |
| Catalog PKG-CARGO-002: absent crates `404`, `410` or `451` | only `404` is an absence to Cargo's sparse reader [V-doc] | `404` only (R-CARGO-006) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| CARGO-1 | The platform: the route's flag names its scheme (Galaxy's `Token` renamed into it, Cargo's bare token), `EndpointRules`' predicate, the stage's bare token with the method `cargo_token`, the Bastion's reading of it on `/api/cargo/…` keyed apart; the ADR, `contract.txt`; R-AUTH-001's paragraph and client row, R-ARCH-008's field, R-BAS-019's credential | R-CARGO-009 (the stage and the Bastion) | `internal/formats/route.go`, `internal/formats/testdata/contract.txt`, `internal/auth/{stage,auth}.go`, `internal/api/dispatch/dispatcher.go`, `internal/app/wire_identity.go`, `internal/httpserver/caller/principal.go`, `internal/bastion/engine/credential.go`, `internal/formats/ansible/routes.go` (the rename), `docs/decisions.md` (the ADR), `docs/spec/identity-and-authentication.md`, `docs/spec/architecture.md`, `docs/spec/bastion.md` | unit (`auth`, `bastion/engine`): the split by route, syntax before lookup, 0.3 s | 1.5 | — |
| CARGO-2 | The leaves: names (rules, canonical, index path), versions and requirements, the publish frame and JSON, the line and its translation, the `.crate` reader and `Cargo.toml`; BurntSushi/toml direct at v1.6.0 | R-CARGO-004, R-CARGO-005, R-CARGO-007 (the read), R-CARGO-010 (the frame and the line) | `internal/formats/cargo/{names,semver,index,crate}/`, `internal/archtest/layers.go` (the leaves), `go.mod`, `go.sum` | unit: strings, frames and `.crate` files of a few hundred bytes built in the test, the Book's requirement tables; about 2 s | 2.5 | — |
| CARGO-3 | The format with the class local: descriptor and every catalog fact, routes with their `Match` (all of them), `config.json`, index files with `ETag` and `304`, downloads, the publish and its checks, a version once, the name's spelling, yank and unyank through the `Yanker`, search of a local, owners and `/me`, errors in the shape `galaxy` with both challenges, the routes' bare-token flag, the store and its migration (lines, tombstones, yanks), every list through one `filter.go`, the Bastion facts; R-ARCH-003's tree, R-ARCH-005's and R-API-079's rows; `docs/developer/cargo.md` | R-CARGO-001 to R-CARGO-012, R-CARGO-014 (local) | `internal/formats/cargo/{format,routes,config,index,publish,yank,search,owners,store,hooks,handlers_local,filter,errors,bastion}.go`, `internal/formatdata/cargo/store.go`, `internal/meta/postgres/migrations/<n>_cargo.sql`, `internal/meta/postgres/queries/cargo.sql`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `test/integration/cargolocal/`, `docs/spec/architecture.md`, `docs/spec/api-and-ui.md`, `docs/developer/cargo.md` | kit `TestR_CARGO_001_Conformance`; integration `cargolocal` (routes, `config.json`, the three credentials, publish and its refusals, repeats, yank, search, owners, `/me`, `304`), bodies of 300 to 900 bytes, about 5 s | 4 | CARGO-1, CARGO-2 |
| CARGO-4 | The delete with its cascade and the restore, the tombstone's check, copy and move, no signatures and the receipt attestation, the signed link's route fact; R-MAL-016's, R-SIG-044's, R-SIG-063's and R-STOR-071's rows | R-CARGO-011 (the tombstone), R-CARGO-013, R-CARGO-026 (the signatures) | `internal/formats/cargo/{delete,copy,signatures}.go`, `test/integration/cargolocal/delete_test.go`, `docs/spec/malware-scanning.md`, `docs/spec/signatures.md`, `docs/spec/storage.md` | kit: signatures; integration `cargolocal` (delete, restore, a tombstone, a copy), about 1 s | 1 | CARGO-3 |
| CARGO-5 | The remote: the upstream's `config.json` as discovery, index files as documents with their periods, held lines, the `.crate`'s address from `dl`, the line's `cksum` announced, `404` and `502`, a remote's yank recorded, the search passed through, the classes remote and virtual and every descriptor field they need (the preset and its `extraHosts`, the probe path); the counting stub with `dl` on a second host | R-CARGO-014 (remote), R-CARGO-015 to R-CARGO-017 | `internal/formats/cargo/{remote,discovery,format}.go`, `internal/formatdata/cargo/remote.go`, `internal/app/wire_cargo_remote.go`, `internal/backup/fixup/cargo.go`, `test/cargostub/` on `test/stubkit`, `test/integration/cargoremote/` | unit: the `dl` expansion, the held lines, 0.3 s; integration `cargoremote` (two reads one request, a `.crate` once, a mismatch, `404` remembered, `500`, held, a yank upstream, a rule, `ignore` refused, search), crates of one file, about 4 s | 3 | CARGO-3 |
| CARGO-6 | The preset's repository in the project `upstream`, the connection test's probe and hint, the probe, the catalogue's `Lookup`, `Search` and `VersionProbe`, the shadowing check over an index file, the mirror's `names`; R-REPO-065's, R-REPO-066's and R-OPS-049's rows | R-CARGO-018 | `internal/formats/cargo/{catalogue,hint,mirror}.go`, `test/integration/cargoremote/catalogue_test.go`, `docs/spec/repositories-and-proxy.md`, `docs/spec/operations-and-observability.md` | unit: the hint, 0.2 s; kit: probe and catalogue; integration `cargoremote` (a mirror pass, the shadowing check), about 1 s | 1.5 | CARGO-5 |
| CARGO-7 | The view data (crate facts, dependencies by kind, features, README, yank), the extractor of dependencies, `DependencyRanges`, `VersionLiner`, the advisory adapter, `crates.io` in the ecosystems and `public_upstreams`' default, the runtimes row, `Exposure()` and the list filter | R-CARGO-024, R-CARGO-025 | `internal/formats/cargo/{view,dependencies,cleanup,vulnerability,exposure}.go`, `internal/formats/cargo/filter.go` (extended), `internal/formatdata/cargo/facts.go`, `internal/formats/all/runtimes_test.go`, `internal/config/vulnerabilities.go`, `docs/spec/vulnerability-scanning.md`, `docs/spec/endpoints.md` | unit (`cargo`, `formatdata/cargo`): the range, the kit's ranges and lines, the extractor, about 1 s; integration `cargolocal` (an endpoint with a range), about 1 s | 2 | CARGO-3 |
| CARGO-8 | The virtual: merged index files after claims, the first member wins a version and a spelling, the `.crate` from the member whose line was served, the merged search, publish and yank to the deploy target, the restricted caller | R-CARGO-014 (virtual), R-CARGO-019, R-CARGO-020 | `internal/formats/cargo/virtual.go`, `test/integration/cargovirtual/` | unit: the merge over fakes, 0.2 s; integration `cargovirtual`, the stub and two locals, about 4 s | 2 | CARGO-4, CARGO-5 |
| CARGO-9 | The screens and the setup: the snippets of `cargo` for three classes and a public repository, the guide with its CI lines and providers, `guide-titles.ts`, the clients in the web's list, the creation flows with the preset, the version page's blocks, the `cargo publish` line where an upload would be, the renders and the manual's shot | R-CARGO-022, R-CARGO-023 | `internal/formats/cargo/setup.go`, `internal/formats/cargo/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/features/guides/guide-titles.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the crate blocks), `docs/manual/` | unit (`cargo`): every snippet, 0.2 s; web unit under 1 s; renders `cargo-*` and `setup-cargo-*`, about 10 tests | 2 | CARGO-6, CARGO-7 |
| CARGO-10 | The e2e set `cargo`: the client image (`test/e2e/cargoclients`, the pin), the stub in the cluster, the two cases, the leg's word in `FORMATS` and `format_paths`, `workflow_job_owner`, `pin_owner`, `e2e-cargo`, the nightly's `format-cargo`, the lanes' minutes, the screens' format list, test-cost.md's section | R-CARGO-021, R-CARGO-027 | `test/e2e/cargo_test.go`, `test/e2e/cargoclients/`, `deploy/dev/{cargostub,cargo-clients}.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `web/e2e/renders/selection.ts`, `docs/developer/test-cost.md` | e2e, two cases, two crates of one line; the step about 60 s, the leg about 8 runner-minutes | 2 | CARGO-8, CARGO-6 |

Cargo: 21.5 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | CARGO-2 (0 to 2.5), CARGO-3 (2.5 to 6.5), CARGO-4 (6.5 to 7.5), CARGO-8 (9.5 to 11.5) |
| 2 | CARGO-1 (0 to 1.5), CARGO-5 (6.5 to 9.5), CARGO-6 (9.5 to 11) |
| 3 | CARGO-7 (6.5 to 8.5), CARGO-9 (11 to 13) |
| 4 | CARGO-10 (11.5 to 13.5) |

The longest chain is CARGO-2 → CARGO-3 → CARGO-5 → CARGO-8 → CARGO-10, about 13.5 days. CARGO-1 and CARGO-2 share no file. CARGO-4,
CARGO-5 and CARGO-7 run side by side in files of their own: CARGO-3 declares every route (yank, search, owners and `/me` included) and
writes every catalog fact known before a remote exists (`Ecosystem`, `PropertyPrefix`), so only CARGO-5 changes `format.go` (the classes
remote and virtual, the preset, the probe path), and the remote's reads need no handler of their own (the engine serves `Metadata`,
`Download` and `Volatile` through the remote adapter); every list passes `filter.go`, which CARGO-3 writes with the name rules and CARGO-7
extends with the exposure view, so CARGO-5 and CARGO-8 call it and do not change it. CARGO-5 and CARGO-6 add cases to `cargoremote` in test
files of their own. The word `cargo` of the leg's list starts with CARGO-3's first shared file (`<n>_cargo.sql`), so CARGO-10 adds no
pattern that matches no file.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-CARGO-027). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]); Cargo's numbers are estimates [I] that the packages replace by measured ones in §17's table.

| Tier | Cargo [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 5 (the leaves 2, the format and the platform 3) | 88 | about 1 s of the unit job's wall time |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 15: `cargolocal` 6, `cargoremote` 5, `cargovirtual` 4 | 200 | about 15 s over the shards the areas go into |
| e2e leg, minutes | about 8: the step about 60 s, the image's pull and load and `make dev-up` the rest, as PyPI's leg with a client image of the same size (§36: 7.2 min, 323 MB [V]) | 18 | 0 on a push that does not change Cargo's own files; about 8 runner-minutes on one that does |
| Client image | `rust:1.100.1-slim-trixie` by digest: 329,308,755 bytes compressed for amd64 [V-live], 838 MB unpacked [V-run] | — | 0 on other pushes: only Cargo's leg loads it |
| Renders, tests / runner-minutes | about 10 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 8 (`format-cargo`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: Cargo's own reading of Quader: the bare token it sends, `config.json`'s `401`
  before the token and `auth-required` after it, the publish frame it writes and its wait for the index, the lines and `cksum` it checks
  and records in `Cargo.lock`, the replacement of crates-io by the virtual repository, `{"ok":true}` it asserts of a yank, the locked build
  of a yanked version; and what it prints of Quader's `401`. The classes, the merge, the names, the requirements, the bounds and the
  refusals are the integration areas', with the requests as Cargo sends them (logged on 2026-12-17 [V-run]).
- **No size.** Payloads are crates of one source line and `.crate` files of a few hundred bytes built at test time; the bounds (2 MiB of
  JSON, 10,000 entries, 1 MiB of `Cargo.toml`) are unit cases of declared sizes and counts, not data.

**With 25 formats.** Cargo adds constants and nothing per other format: three integration areas of about 15 s, about 5 unit seconds, one
leg of about 8 runner-minutes that only Cargo's own paths start, one client image only that leg pulls, and about 8 minutes in a lane of the
nightly. Under the structure §4.4 measured (every push starting every format's leg) a mean format cost about 28.5 runner-minutes per push
and 25 formats 939 [V]; under the owner's rule of 2026-11-20 a push of shared code runs npm's leg alone, so Cargo adds 0 to such a push and
about 8 to its own. Thirteen more formats of this shape add about 105 nightly minutes, about 35 per lane over three lanes [I].

## Screens

By the owner's "simple by default" (R-UI-067): **New Cargo repository** offers local, remote and virtual. The remote's plain path is the
key, **Upstream URL** (`https://index.crates.io/` in the field; **crates.io** as the one-click choice), **Authentication** at None and
**Test connection** with its stages, whose hint tells a web site and a git index from a sparse index. The virtual's is the key, **Members**
and **Deploy target**. Access is the members and the visibility, which also decides `auth-required`; no Cargo switch of its own. A
version's page shows **Crate**, **Dependencies** by kind, **Features**, the README first and **Download**, the marks of a yanked and a held
version; the `cksum` stands in the details (R-UI-283). Where another format offers an upload, a Cargo repository shows its `cargo publish`
line. Rendered before landing in both schemes, wide and narrow, with a version of README, twelve dependencies of three kinds and five
features, a yanked version and the three creation flows (hard rule 11).

## Questions for the owner

None. The nearest to one is the bare token (Q-CARGO-5), a change of the platform's credential reading; it follows Q-ANS-4's own path for a
second scheme, is scoped to Cargo's routes and costs about 1.5 builder-days, so the development agent decided it. The virtual repository the
catalogue ruled out (Q-CARGO-20) rests on Cargo's source and a run, and adds no egress or credential.
