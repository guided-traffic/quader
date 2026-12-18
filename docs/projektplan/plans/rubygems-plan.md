# RubyGems · gems in the local, remote and virtual class

> **State (2026-12-18):** specified, nothing built, no package in work. Specified in this change:
> [formats/rubygems.md](../../spec/formats/rubygems.md) (R-GEMS-001 to R-GEMS-028, Q-GEMS-1 to Q-GEMS-33, H-4230 to H-4238) and on the
> owning pages the preset's row of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)) and R-SIG-002's row
> ([signatures.md](../../spec/signatures.md)). Eleven packages, two of them changes of the platform (GEMS-1, the bare token's method;
> GEMS-2, a remote document refreshed by its appended tail). No question for the owner is open. A package that lands is deleted here in
> the same commit.

Written by the development agent on 2026-12-18 against `main` at `8433f3b44`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in the source of RubyGems and Bundler 4.0.20 as the image `ruby:4.0.10-slim-trixie` ships them, or in RubyGems'
Compact Index API guide; **[V-live]** one request to the upstream named, on 2026-12-18; **[V-run]** `gem` and `bundle` 4.0.20 in
`ruby:4.0.10-slim-trixie` run on 2026-12-18 against a stand-in gem server that logged every request; **[I]** computed or inferred.
Builder-days and the seconds of tests to come are estimates [I].

## RubyGems in one flow

A `bundle install` and a `gem install` through a virtual repository over a local and a remote of rubygems.org, and a push and a yank
through the same repository:

```mermaid
flowchart TB
  S["Gemfile: source …/api/rubygems/acme/gems-all/<br/>bundle config set --global quader.example.com token:&lt;token&gt; (GEMS-10)"] --> V["GET versions (Range: bytes=&lt;size-1&gt;-, If-None-Match)"]
  V --> B{"virtual: the job's build exists? (GEMS-9)"}
  B -- "no" --> W["wait up to 8 s, then 503 (H-4231)"]
  B -- "yes" --> T["206: the appended lines; Bundler checks Repr-Digest"]
  T --> I["GET info/&lt;name&gt; for each name whose MD5 changed"]
  I --> M{"the first member that holds the name,<br/>after claims and pins (GEMS-9)"}
  M -- "local" --> LI["info rendered from rows (GEMS-4)"]
  M -- "remote" --> RI["info of index.rubygems.org, fresh 60 s,<br/>held lines appended (GEMS-6)"]
  LI & RI --> G["GET gems/&lt;full&gt;.gem from the same member"]
  G --> CK{"remote: SHA-256 = the line's checksum?"}
  CK -- "no" --> X["502, nothing stored (GEMS-6)"]
  CK -- "yes" --> OK["stored; Bundler checks the same checksum and writes CHECKSUMS in Gemfile.lock"]
  GI["gem install --source https://token:&lt;token&gt;@…/gems-all/"] --> H["HEAD versions, GET info/&lt;name&gt;"]
  H --> RZ["GET quick/Marshal.4.8/&lt;full&gt;.gemspec.rz:<br/>written by the Go Marshal writer (GEMS-3, GEMS-4)"]
  RZ --> G
  P["GEM_HOST_API_KEY=&lt;token&gt; gem push x.gem --host …/gems-all"] --> PU["POST api/v1/gems, Authorization: &lt;token&gt; bare (GEMS-1)"]
  PU --> DT["the deploy target: the .gem read as a YAML node tree, a file once (GEMS-3, GEMS-4)"]
  Y["gem yank x -v 1.0.0 --host …"] --> YK["DELETE api/v1/gems/yank: the Yanker; the version leaves the index (GEMS-4)"]
```

## The platform, today and what RubyGems needs

| Topic | Today [V] | What RubyGems needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| The token without a scheme | `AuthSchemeBare` on a route makes the stage read `Authorization: <token>` with the method `cargo_token` ([stage.go](../../../internal/auth/stage.go) `credentialHeader`, [auth.go](../../../internal/auth/auth.go), [principal.go](../../../internal/httpserver/caller/principal.go)); the Bastion reads it on `/api/cargo/…` alone ([credential.go](../../../internal/bastion/engine/credential.go)); ADR-693 | `gem push` and `gem yank` send the key verbatim [V-run] | the routes declare `AuthSchemeBare` (no change); the method renamed `bare_token`; the Bastion's path list gains `/api/rubygems/`; an ADR | R-GEMS-008, Q-GEMS-10 (GEMS-1) |
| A 25 MB document that only grows | a stored document is renewed by a conditional `GET` or a `Revalidator` that can only renew or refetch ([remote.go](../../../internal/formats/remote.go) `Revalidator`, [revalidate.go](../../../internal/proxy/revalidate.go)) | `versions` refreshed by `Range: bytes=<size-1>-`, the tail appended, checked against `Repr-Digest` [V-doc: Bundler's own updater] | an optional interface of the remote adapter naming append-only documents; the engine's tail refresh with its fallbacks; the contract's version and `contract.txt`; an ADR | R-GEMS-016, Q-GEMS-18 (GEMS-2) |
| Ranges and digests of stored documents | R-STOR-012: `Range`, `206` and `Repr-Digest` for stored blobs; `ServeRoute` leaves ranges to handlers ([serve.go](../../../internal/formats/serve.go)) | the remote's stored `versions` and the virtual's build served with `Range` | none | R-GEMS-002 (GEMS-6, GEMS-9) |
| An index too large to render per request | Conda's job of the queue `index` builds a virtual's classic index, fingerprinted, the old build served, a first request waiting ([formats/conda.md](../../spec/formats/conda.md) R-CONDA-018, `internal/formats/conda/build.go`) | `versions` and the specs files of a virtual and of a filtered remote | none: the same job pattern with its own kind | R-GEMS-020, Q-GEMS-24 (GEMS-9) |
| A name-filtered caller | `PathInfo.NameFiltered` (Q-AUTHZ-456), used by Conda, Cargo, Helm and Ansible | the build filtered while sent | none | R-GEMS-020 (GEMS-9) |
| YAML of a hostile client | `go.yaml.in/yaml/v3 v3.0.6` direct, `gopkg.in/yaml.v3 v3.0.1` indirect ([go.mod](../../../go.mod)); `untrusted` has tar, gzip, JSON, msgpack, zip, xz, zstd, XML and no YAML | `metadata.gz`'s specification with Ruby tags | none: the node API of the pinned library in the format's leaf | R-GEMS-004, Q-GEMS-5 (GEMS-3) |
| Ruby Marshal | nothing | the `.rz` and the specs files | a writer in the format's leaf | R-GEMS-006, Q-GEMS-4 (GEMS-3) |
| The `.gem` | `NewTar` reads tar within R-ARCH-028's bounds ([untrusted](../../../internal/formats/untrusted)) | `metadata.gz`, `data.tar.gz`, `checksums.yaml.gz`, `*.sig` | none | R-GEMS-004 (GEMS-3) |
| Yank | `Yanker` with `YankChange{Package, Version, Yank}` ([yank.go](../../../internal/formats/yank.go)), PyPI's and Cargo's | `DELETE api/v1/gems/yank`; the version leaves the index | none: the format renders a yanked version out | R-GEMS-012, Q-GEMS-14 (GEMS-4) |
| An upstream's `403` for a missing file | `RefusalReader.ReadRefusal` may answer `Missing` ([remote.go](../../../internal/formats/remote.go)) | rubygems.org's store answers `403` for an absent `.gem` [V-live] | none | R-GEMS-015 (GEMS-6) |
| The checksum of a remote's `.gem` | `BeforeArtifact` announces `Digests`; `ChecksumAlwaysVerified` exists for npm and Cargo | the info line's `checksum` held whatever the policy | none | R-GEMS-017 (GEMS-6) |
| Errors | the Bastion's shape `text` writes one line ([wire.go](../../../internal/bastion/iface/wire.go)); a format's `WriteError` renders refusals | one sentence `text/plain` that `gem` prints | none | R-GEMS-007 (GEMS-4) |
| Signatures | schemes `sigstore-bundle`, `nuget-cms`, `openpgp`, `public-key` and others; a CA anchor's leaf must carry `codeSigning` (Q-SIG-117) | a `.gem`'s X.509 `.sig` entries; the push's Sigstore bundles | a scheme `gem-x509` in `internal/signatures/scheme/`; the bundles through the existing scheme | R-GEMS-027, Q-GEMS-27 (GEMS-5) |
| Advisories | `vulnerabilityEcosystems()` lacks `RubyGems`; `public_upstreams` has no `rubygems` entry ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)) | OSV's `RubyGems` [V-live] | `RubyGems` in the list, `rubygems: [rubygems.org, index.rubygems.org]` in the default | R-GEMS-025 (GEMS-8) |
| The e2e leg's paths | the word rule of `format_paths` in [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); `rubygems` matches no tracked file below `internal/`, `cmd/`, `test/`, `deploy/` [V] | a list that matches RubyGems' files alone | none: the word rule | R-GEMS-028, Q-GEMS-1 (GEMS-11) |
| The client in CI | client images by set in [client-images.sh](../../../.github/scripts/client-images.sh), pins in [versions.env](../../../tools/versions.env) (Cargo's `rust:1.100.1-slim-trixie`) | `gem` and `bundle` [V-run] | the set `rubygems`, the pin `E2E_RUBYGEMSCLIENTS_IMAGE` | R-GEMS-028, Q-GEMS-33 (GEMS-11) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-18 | Verdict |
|---|---|---|
| FULL.md block D: "RubyGems", no phase of its own | — | specified as one unit of block D, all requirements P2 |
| Catalog PKG-GEMS-001: a system-wide switch that seeds `rubygems-update` into new local repositories, default on | the catalogue itself says it has no client impact | not offered (Q-GEMS-31) |
| Catalog PKG-GEMS-004: `GET api/v1/api_key.yaml` returns a credentials file | rubygems.org retired it (the catalogue's own note); `gem signin` posts `Basic` to `api/v1/api_key` [V-doc]; Quader has no password for a client | `403` naming the token page (Q-GEMS-13) |
| Catalog PKG-GEMS-007: a gem outside `gems/` is "stored but invisible" | a `.gem` describes itself | deploy by path only to `gems/<full>.gem`, with the push's checks (Q-GEMS-15) |
| Catalog PKG-GEMS-010: search "used by `gem search --remote`" | `gem search -r` reads `latest_specs.4.8.gz` [V-run] | the specs files serve it; the JSON search deferred (Q-GEMS-32) |
| Catalog PKG-GEMS-011 and 016: the dependency API's deprecation is why a virtual has no priority resolution | rubygems.org answers `404` "The dependency API has gone away" [V-live]; the compact index carries no order, the virtual picks a member per name | no dependency API; a virtual serves each name from its first member (Q-GEMS-23) |
| Catalog PKG-GEMS-013 and 014: index maintenance in the background and two reindex operations | a local's indexes are rendered from rows; a virtual's built by a job | no operation; R-REPO-016 answers `405` (R-GEMS-006) |
| Catalog PKG-GEMS-015: the compact index behind a system-wide switch, its protocol details "unspecified" | both clients read it first, with `Range`, `Repr-Digest` and `ETag` [V-doc, V-run] | always on, format version 2, every class (Q-GEMS-2) |
| Catalog PKG-GEMS-017: a remote of rubygems.org "may have to" read `index.rubygems.org` | both clients do so for the host `rubygems.org` [V-doc] | the format maps it (Q-GEMS-17) |
| Catalog PKG-GEMS-018: a companion client with a wrapper | — | none (Q-GEMS-31) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| GEMS-1 | The platform: the method `cargo_token` renamed `bare_token` (stage, caller, grants, Bastion, metrics label), the Bastion's bare token read on the paths of every format whose routes declare it (`/api/cargo/…`, `/api/rubygems/…`); the ADR (ADR-740); R-AUTH-001's paragraph and row, R-OPS' metrics and log fields, the tokens page, R-BAS-019's credential | R-GEMS-008 (the method and the Bastion) | `internal/auth/{auth,stage}.go`, `internal/auth/cargo_token_test.go` (renamed `bare_token_test.go`), `internal/httpserver/caller/principal.go`, `internal/formathost/grants.go`, `internal/bastion/engine/credential.go`, `internal/bastion/engine/baretoken_test.go`, `docs/decisions.md` (the ADR), `docs/spec/identity-and-authentication.md`, `docs/spec/operations-and-observability.md`, `docs/spec/architecture.md`, `docs/security/tokens-and-credentials.md`, `docs/developer/identity.md` | unit (`auth`, `bastion/engine`, `formathost`): the existing cases under the new name, a path of a second format, 0.3 s | 1 | — |
| GEMS-2 | The platform: append-only remote documents: an optional interface of the remote adapter that names them, the engine's refresh by `Range: bytes=<size-1>-` with `If-None-Match`, the overlap byte, the `Repr-Digest`/`Digest` check of the result, the fallbacks to a whole `GET` (`200`, `416`, a mismatch, no digest), the stored result as a new version of the document; the contract's version and `contract.txt`; the ADR (ADR-741); R-ARCH-008's interface row, R-REPO-024's refresh paragraph | R-GEMS-016 (the tail refresh) | `internal/formats/remote.go`, `internal/formats/testdata/contract.txt`, `internal/formats/formats.go` (`ContractVersion`), `internal/proxy/{revalidate,metadata}.go`, `internal/proxy/append.go` (new), `internal/proxy/append_test.go`, `docs/decisions.md` (the ADR), `docs/spec/architecture.md`, `docs/spec/repositories-and-proxy.md` | unit (`proxy`): `304`, an append, a mismatch, a `200`, a `416`, no digest, a truncated stored file, against a fake upstream of a few KB; 0.5 s | 2 | — |
| GEMS-3 | The leaves: names, `gemver` (versions, platforms, requirements), `gemfile` (the `.gem` tar, `metadata.gz` as a YAML node tree with its bounds, `checksums.yaml.gz`, `.sig` entries collected), `marshal` (the Marshal 4.8 writer of the closed set, the `.rz` and the specs tuples), `index` (the compact index's lines written and read) | R-GEMS-003, R-GEMS-004, R-GEMS-006 (the writer) | `internal/formats/rubygems/{names,gemver,gemfile,marshal,index}/`, their `testdata` (gems made by `gem build` 4.0.20 and their `.rz` and specs files made by Ruby's `Marshal.dump`, under 40 KB in all), `internal/archtest/layers.go` (the leaves) | unit: RubyGems' version, requirement and platform tables, the gems and `.rz` files of `testdata` byte for byte, the hostile YAML cases; about 3 s | 3.5 | — |
| GEMS-4 | The format with the class local: descriptor with every catalog fact (the classes remote and virtual, the preset, the probe path included), every route with its `AuthScheme`, the compact index and the specs files rendered from rows, the `.rz` rendered, push (raw and multipart, the attestations parsed and handed to the signatures port), a file once and the tombstone, the name's spelling, deploy by path and the screen's upload, yank and unyank through the `Yanker`, signin and owners, errors as one line, the store and its migration (gems, files, kept specification, info MD5, tombstones), every list through one `filter.go`, the Bastion facts; R-ARCH-003's tree, R-ARCH-005's and R-API-079's rows, R-REPO-016's formats; `docs/developer/rubygems.md` | R-GEMS-001, R-GEMS-002, R-GEMS-005 to R-GEMS-012, R-GEMS-014 | `internal/formats/rubygems/{format,routes,versions,info,specs,spec,push,yank,signin,deploy,store,hooks,handlers_local,filter,errors,bastion}.go`, `internal/formatdata/rubygems/store.go`, `internal/meta/postgres/migrations/<n>_rubygems.sql`, `internal/meta/postgres/queries/rubygems.sql`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `test/integration/rubygemslocal/`, `docs/spec/architecture.md`, `docs/spec/api-and-ui.md`, `docs/spec/repositories-and-proxy.md` (R-REPO-016 only), `docs/developer/rubygems.md` | kit `TestR_GEMS_001_Conformance`; integration `rubygemslocal` (routes, the three documents byte for byte, the specs files, `.rz`, the three credentials, push raw and multipart and every refusal, repeats, deploy, yank, signin, owners, `304`), gems of 4 KB, about 8 s | 4.5 | GEMS-1, GEMS-3 |
| GEMS-5 | Delete with its cascade and restore, the tombstone's check, copy and move; the signatures: the scheme `gem-x509` (read, check, the declaration, R-SIG-005's row), the push's bundles as `provenance`; the receipt attestation and the signed link's route fact; R-MAL-016's, R-SIG-044's, R-SIG-063's and R-STOR-071's rows | R-GEMS-013, R-GEMS-027 | `internal/formats/rubygems/{delete,copy,signatures}.go`, `internal/signatures/scheme/gemx509/`, `test/integration/rubygemslocal/delete_test.go`, `test/integration/rubygemslocal/signatures_test.go`, `docs/spec/malware-scanning.md`, `docs/spec/signatures.md`, `docs/spec/storage.md` | unit (`gemx509`): gems signed by the test with RSA 3072 and P-384, one by `gem build` in `testdata`, every refusal, 0.3 s; kit: signatures; integration `rubygemslocal` (delete, restore, a tombstone, a copy, a signed gem under a public-key anchor), about 2 s | 2.5 | GEMS-4 |
| GEMS-6 | The remote: the host map to `index.rubygems.org`, `versions` as an append-only document, `info` and `names` as documents with their periods, held lines in `info`, `.rz` immutable, the specs files as documents, the `.gem`'s `403` read as absent, the line's `checksum` announced, `502`; the counting stub; R-REPO-079's row | R-GEMS-015 to R-GEMS-017 | `internal/formats/rubygems/{remote,refusal,held}.go`, `internal/formatdata/rubygems/remote.go`, `internal/app/wire_rubygems_remote.go`, `internal/backup/fixup/rubygems.go`, `test/rubygemsstub/` on `test/stubkit`, `test/integration/rubygemsremote/`, `docs/spec/repositories-and-proxy.md` (R-REPO-079 only) | unit: the host map, the held lines, the refusal, 0.3 s; integration `rubygemsremote` (two reads one request, a tail refresh, a rewrite, a `.gem` once, a mismatch, a `403` absence, held lines, a rule), gems of 4 KB and a `versions` of 2 KB, about 5 s | 3.5 | GEMS-2, GEMS-4 |
| GEMS-7 | The preset's repository in the project `upstream`, the connection test's stages and hint, the probe, the catalogue's `Lookup`, `Search` and `VersionProbe`, the shadowing check over `info`, the mirror's `names`; R-REPO-065's, R-REPO-066's and R-OPS-049's rows | R-GEMS-018 | `internal/formats/rubygems/{catalogue,hint,mirror,conntest}.go`, `test/integration/rubygemsremote/catalogue_test.go`, `docs/spec/repositories-and-proxy.md` (R-REPO-065, R-REPO-066), `docs/spec/operations-and-observability.md` | unit: the hint, the stages, 0.2 s; kit: probe and catalogue; integration `rubygemsremote` (a mirror pass, the shadowing check, the connection test against the stub), about 1.5 s | 1.5 | GEMS-6 |
| GEMS-8 | The view data (specification facts, dependencies by type, platforms, metadata links, yank), the extractor of dependencies, `DependencyRanges`, `VersionLiner`, the advisory adapter, `RubyGems` in the ecosystems and `public_upstreams`' default, the runtimes row, `Exposure()` and the list filter | R-GEMS-025, R-GEMS-026 | `internal/formats/rubygems/{view,dependencies,cleanup,vulnerability,exposure}.go`, `internal/formats/rubygems/filter.go` (extended), `internal/formatdata/rubygems/facts.go`, `internal/formats/all/runtimes_test.go`, `internal/config/vulnerabilities.go`, `docs/spec/vulnerability-scanning.md`, `docs/spec/endpoints.md` | unit (`rubygems`, `formatdata/rubygems`): the range, the kit's ranges and lines, the extractor, about 1 s; integration `rubygemslocal` (an endpoint with a range), about 1 s | 2 | GEMS-4 |
| GEMS-9 | The virtual and the built index: each name whole from its first member, `info`, `.rz` and `.gem` from that member, the job `rubygems-index` (queue `index`, its interval, the append, the month's rewrite, the members' tails), the stored build with `Range` and digests, the first request's wait and `503`, the filtered caller, the same build for a remote with rules or exposure; push and yank to the deploy target; the job's row in architecture.md | R-GEMS-019 to R-GEMS-021 | `internal/formats/rubygems/{virtual,build,handlers_built}.go`, `internal/formats/rubygems/build_test.go`, `test/integration/rubygemsvirtual/`, `docs/spec/architecture.md` (the job kind only) | unit: the append of a run over fakes, the MD5 rule, 0.3 s; integration `rubygemsvirtual` (the stub and two locals: the first build, a push appended, a Bundler-shaped range, a claim, a filtered caller, push and yank through the virtual), about 6 s | 3.5 | GEMS-5, GEMS-6, GEMS-8 |
| GEMS-10 | The screens and the setup: the snippets of Bundler and `gem` for three classes and a public repository, the mirror form, the push lines, the guide with its CI lines and `allowed_push_host`, `guide-titles.ts`, the clients in the web's list, the creation flows with the preset, the gem's and the version's pages, the `.gem` upload, the renders and the manual's shot | R-GEMS-023, R-GEMS-024 | `internal/formats/rubygems/setup.go`, `internal/formats/rubygems/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/features/guides/guide-titles.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the gem blocks), `docs/manual/` | unit (`rubygems`): every snippet, the host key, 0.2 s; web unit under 1 s; renders `rubygems-*` and `setup-rubygems-*`, about 10 tests | 2 | GEMS-7, GEMS-8 |
| GEMS-11 | The e2e set `rubygems`: the client image (`test/e2e/rubygemsclients`, the pin by digest), the stub in the cluster, the two cases, the leg's word in `FORMATS` and `format_paths`, `workflow_job_owner`, `pin_owner`, `e2e-rubygems`, the nightly's `format-rubygems`, the lanes' minutes, the screens' format list, test-cost.md's section | R-GEMS-022, R-GEMS-028 | `test/e2e/rubygems_test.go`, `test/e2e/rubygemsclients/`, `deploy/dev/{rubygemsstub,rubygems-clients}.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `web/e2e/renders/selection.ts`, `docs/developer/test-cost.md` | e2e, two cases, gems of one line under 4 KB; the step about 60 s, the leg about 8 runner-minutes | 2 | GEMS-9, GEMS-7 |

RubyGems: 28 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | GEMS-3 (0 to 3.5), GEMS-4 (3.5 to 8), GEMS-5 (8 to 10.5), GEMS-9 (11.5 to 15) |
| 2 | GEMS-1 (0 to 1), GEMS-2 (1 to 3), GEMS-6 (8 to 11.5), GEMS-7 (11.5 to 13) |
| 3 | GEMS-8 (8 to 10), GEMS-10 (13 to 15) |
| 4 | GEMS-11 (15 to 17) |

The longest chain is GEMS-3 → GEMS-4 → GEMS-6 → GEMS-9 → GEMS-11, about 17 days. GEMS-1, GEMS-2 and GEMS-3 share no file: the auth and
Bastion files, the engine's refresh and the contract, and the format's leaves. GEMS-5, GEMS-6 and GEMS-8 run side by side in files of
their own: GEMS-4 declares every route and writes every catalog fact (the classes remote and virtual, the preset, the probe path), so none
of the three changes `format.go` or `routes.go`; the remote's reads need no handler of their own (the engine serves `Metadata`,
`Immutable` and `Download` through the remote adapter); every list passes `filter.go`, which GEMS-4 writes with the name rules and GEMS-8
extends with the exposure view, so GEMS-6 and GEMS-9 call it and do not change it. Of the shared pages, GEMS-5 alone touches
`signatures.md`, `malware-scanning.md` and `storage.md`; GEMS-6 and GEMS-7 touch different sections of `repositories-and-proxy.md` one
after the other; GEMS-9 and GEMS-10 overlap in time and touch no page in common (GEMS-9 only architecture.md's job kind, GEMS-10 no spec
page). The word `rubygems` of the leg's list starts with GEMS-4's first shared file (`<n>_rubygems.sql`), so GEMS-11 adds no pattern that
matches no file.

**What each package must not assume.** GEMS-2 is generic: it names no format, and its test is a fake upstream's file of a few KB, not
rubygems.org's. GEMS-6's stub serves a `versions` of a few lines that it appends to and rewrites on command; no test reads rubygems.org.
GEMS-9's build is tested with members of a few names; the 25 MB of rubygems.org is a measurement for the format's test-cost section,
taken once by hand, never a test.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-GEMS-028). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]) and Cargo's measured column of the same table and its leg in §54 [V], the format closest in shape; the
numbers for RubyGems are estimates [I] that the packages replace by measured ones in §17's table.

| Tier | RubyGems [I] | Cargo, measured [V] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---:|---|
| Unit, package seconds | about 15 (the leaves 6, the format 6, the platform's two packages 3) | 13.8 | 88 | about 2 s of the unit job's wall time |
| Kit | 0.5 | 0.45 | 0.5 | under 1 s |
| Integration, package seconds | about 25: `rubygemslocal` 12, `rubygemsremote` 7, `rubygemsvirtual` 6 | 26 | 200 | about 25 s over the shards the areas go into |
| e2e leg, minutes | about 8: the step about 60 s, `make dev-up` and the image's load the rest; the image is a quarter of Cargo's | 9 [I] (§54: the step 58 s, `make dev-up` 4 min 42 s [V]) | 18 | 0 on a push that does not change RubyGems' own files; about 8 runner-minutes on one that does |
| Client image | `ruby:4.0.10-slim-trixie` by digest: 80,865,948 bytes compressed for amd64 [V-live], 199,577,124 unpacked on arm64 [V-run] | 338 MB compressed, 877 MB unpacked | — | 0 on other pushes: only RubyGems' leg loads it |
| Renders, tests / runner-minutes | about 10 / 2 | – | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 110,000 (one pair) | – | 111,186 | — |
| Nightly set, minutes | about 8 (`format-rubygems`) | 9 [I] | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: the clients' own reading of Quader: the bare key `gem push` sends and the line it
  prints, Bundler's `Range` and digest check of `versions`, the MD5s it compares, the `CHECKSUMS` it writes and the absence of the token
  in `Gemfile.lock`, `gem install`'s load of the Go-written `.rz` with `Gem::SafeMarshal`, the yank as Bundler sees it with a lock, and what
  both print of Quader's `401`. The classes, the merge, the build's appends, the names, the requirements, the bounds and the refusals are
  the integration areas', with the requests as `gem` and Bundler send them (logged on 2026-12-18 [V-run]).
- **No size.** Payloads are gems of one line of Ruby (4 KB as `gem build` writes them, three tar entries of 4,096 bytes [V-run]), stub
  documents of a few lines; the bounds (1 MiB of `metadata.gz`, 64 aliases, 16 entries) are unit cases of declared sizes and counts, not
  data. rubygems.org's 25 MB `versions` is read by no test.

**With 25 formats.** RubyGems adds constants and nothing per other format: three integration areas of about 25 s, about 15 unit seconds,
one leg of about 8 runner-minutes that only RubyGems' own paths start, one client image of 81 MB only that leg pulls, and about 8 minutes
in a lane of the nightly. GEMS-1 and GEMS-2 change shared code: a push of either runs the tiers below and npm's leg (the owner's rule of 2026-11-20), about 0.8
unit seconds more and no leg of their own. Under the structure §4.4 measured (every push starting every format's leg) a mean format cost
about 28.5 runner-minutes per push and 25 formats 939 [V]; under the owner's rule of 2026-11-20 RubyGems adds 0 to a push of shared code
and about 8 to its own.

## Screens

By the owner's "simple by default" (R-UI-067): **New RubyGems repository** offers local, remote and virtual. The remote's plain path is
the key, **Upstream URL** (`https://rubygems.org/` in the field; **rubygems.org** as the one-click choice), **Authentication** at None and
**Test connection** with its stages, the last of them a real `info` request checked against its MD5 (R-UI-288). The virtual's is the key,
**Members** and **Deploy target**. Access is the members and the visibility; no RubyGems switch of its own. A gem's page lists its
versions newest first with their platforms; a version's page shows the summary, **Requires Ruby**, **Dependencies** by type, the platform
files with **Download**, the metadata links, the marks of a yanked and a held version, and the lines to install it; the SHA-256 and a
certificate's fingerprint stand in the details (R-UI-283). A local repository offers the upload of a `.gem` beside its `gem push` line.
Rendered before landing in both schemes, wide and narrow, with a gem of three versions and two platforms, a version of twelve dependencies,
a yanked version and the three creation flows (hard rule 11).

## Questions for the owner

None. The nearest to one is GEMS-2, a change of the remote engine for documents an upstream only appends to: without it a remote of
rubygems.org would fetch 25 MB per refresh, or show new gems an hour late; it follows what Bundler itself does, is generic and costs about
two builder-days, so the development agent decided it (Q-GEMS-18). The rename of `cargo_token` (GEMS-1, Q-GEMS-10) is a breaking change of a
metrics label and a log value, which the pre-alpha rule allows.
