# pub · Dart and Flutter packages in the local, remote and virtual class

> **State (2026-12-19):** specified; PUB-1 built (lands with chain 45), PUB-3 in work. Specified in this change:
> [formats/pub.md](../../spec/formats/pub.md) (R-PUB-001 to R-PUB-027, Q-PUB-1 to Q-PUB-33, H-4320 to H-4326) and on the owning pages
> the preset's row of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)), R-SIG-002's row
> ([signatures.md](../../spec/signatures.md)) and the ecosystem `Pub` in R-VULN-003
> ([vulnerability-scanning.md](../../spec/vulnerability-scanning.md)). Eleven packages, one of them a change of the platform (PUB-1, a
> sixth error shape of the Bastion's own answers); the format contract's version does not change. No question for the owner is open. A
> package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-19 against `main` at `f5ad9cc8e`, for the owner's order of the same day (the second of three
new formats, after every other task, at low priority). Marks: **[V]** read in this repository's code or a test's record; **[V-doc]**
read in the source of pub at the revision the Dart SDK 3.14.4 pins (`eca8f8ada939be70f0be3189db31e421dd0be7fd`, its
`doc/repository-spec-v2.md` and `lib/src/`), of pub_semver 2.2.0 and yaml 3.1.3 (the versions that revision locks) or of
`flutter_tools` 3.50.3; **[V-live]** one request to the upstream named, on 2026-12-19; **[V-run]** `dart pub` 3.14.4 in the official image
`dart:3.14.4` (`linux/arm64`) run on 2026-12-19 against a stand-in repository that logged every request; **[I]** computed or inferred.
Builder-days and the seconds of tests to come are estimates [I].

## pub in one flow

A `dart pub get` through a virtual repository over a local and a remote of pub.dev, and a `dart pub publish` through the same repository:

```mermaid
flowchart TB
  S["export PUB_HOSTED_URL=…/api/pub/acme/pub-all<br/>dart pub token add …/api/pub/acme/pub-all (PUB-10)"] --> L["GET api/packages/&lt;name&gt;<br/>Accept: application/vnd.pub.v2+json, Bearer, If-None-Match"]
  L --> CL{"a claim of the name<br/>in the local member?"}
  CL -- "yes" --> LL["the local's listing, rendered from rows (PUB-4)"]
  CL -- "no" --> MG["union by version, the first member wins a version (PUB-9)"]
  MG --> LL & RL["the remote's listing of pub.dev, fresh 120 s, archive_url rewritten,<br/>held versions appended (PUB-6)"]
  LL & RL --> ADV{"advisories in Quader's data<br/>for the name? (PUB-8)"}
  ADV -- "yes" --> AU["advisoriesUpdated in the listing;<br/>GET …/advisories answered from OSV's Pub"]
  ADV -- "no" --> AR
  AU --> AR["GET packages/&lt;name&gt;/versions/&lt;v&gt;.tar.gz below the hosted URL, with the token"]
  AR --> CK{"remote: SHA-256 = archive_sha256?"}
  CK -- "no" --> X["502, nothing stored (PUB-6)"]
  CK -- "yes" --> OK["stored; the client checks the same SHA-256 and writes it to pubspec.lock;<br/>a signed link of another origin gets no token"]
  P["dart pub publish (publish_to: …/pub-all)"] --> N["GET api/packages/versions/new → {url, fields: {}} (PUB-5)"]
  N --> U["POST api/packages/versions/upload: spool, read the pubspec, check, commit to the deploy target;<br/>a refusal as XML, which the client prints"]
  U --> F["204 Location: …/versions/finalize/&lt;name&gt;/&lt;v&gt; → GET → {success: {message}}"]
```

## The platform, today and what pub needs

| Topic | Today [V] | What pub needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| The Bastion's own answers | five error shapes, `problem`, `npm`, `text`, `distribution`, `galaxy` ([shape.go](../../../internal/bastion/engine/shape.go), [wire.go](../../../internal/bastion/iface/wire.go), [bastion.go](../../../internal/formats/catalog/bastion.go)); a `401` takes `Basic realm="quader"` on a package family ([credential.go](../../../internal/bastion/engine/credential.go) `challenge`); `iface.InterfaceVersion` 30 ([version.go](../../../internal/bastion/iface/version.go)) | the client prints a reason only from `WWW-Authenticate: Bearer realm="pub", message="…"` on `401` and `403`, and reads `{"error": "<text>"}` as an invalid answer [V-doc, V-run] | a sixth shape `pub`: `{"error": {"code", "message"}}` and the challenge on `401` and `403`; the interface version 31; an ADR (ADR-792) | R-PUB-023, Q-PUB-11 (PUB-1) |
| Errors at the main installation | a format's `WriteError` renders its refusals and sets its own headers, the challenge included ([errors.go](../../../internal/formats/cargo/errors.go) of Cargo) | JSON with the challenge; XML at the upload; `406` for another API version | none | R-PUB-005, Q-PUB-10 (PUB-4) |
| The token | every route reads `Authorization: Bearer` (R-AUTH-001); Quader's tokens are `qdr_pat_`, `qdr_sat_`, `qdr_cit_` and Base62 | the client sends `Bearer` below the hosted URL; its alphabet `^[a-zA-Z0-9._~+/=-]+$` [V-doc] | none | R-PUB-006 (PUB-4) |
| YAML of a hostile client | `go.yaml.in/yaml/v3 v3.0.6` ([go.mod](../../../go.mod)); RubyGems' bounded node walk ([yaml.go](../../../internal/formats/rubygems/gemfile/yaml.go)); `untrusted` has no YAML | `pubspec.yaml` as the JSON pub.dev writes, by yaml 3.1.3's scalar rules | none: a node walk in the format's leaf | R-PUB-004, Q-PUB-7 (PUB-3) |
| The archive | `untrusted.NewTarGz` within R-ARCH-028's bounds ([tar.go](../../../internal/formats/untrusted/tar.go)) | `pubspec.yaml`, README, CHANGELOG, the license file; the client's path rules | none | R-PUB-004 (PUB-3) |
| A remote's archive named by a document | `DocumentNamedArtifacts`: the URL map's row is the archive's address, the engine fills the document first ([remote.go](../../../internal/formats/remote.go)); the host checked against the upstream and `extraHosts` when the archive is fetched ([Q-REPO-99](../../spec/repositories-and-proxy.md#q-repo-99--the-gone-package-gate-and-the-url-map)) | each version's `archive_url` from the listing; pub.dev's are `api/archives/…` [V-live] | none | R-PUB-014, Q-PUB-17 (PUB-6) |
| The checksum of a remote's archive | `BeforeArtifact` announces `Digests`; `ChecksumAlwaysVerified` exists for npm, Cargo and RubyGems | `archive_sha256` held whatever the policy | none | R-PUB-016, Q-PUB-19 (PUB-6) |
| Retraction and discontinuation | `Yanker` with `YankChange{Package, Version, Yank}` ([yank.go](../../../internal/formats/yank.go)); `Deprecator` with the subject `package` and an alternate package ([deprecation.go](../../../internal/formats/deprecation.go)) | `retracted` per version, `isDiscontinued` and `replacedBy` per package | none | R-PUB-012, Q-PUB-12, Q-PUB-13 (PUB-5) |
| Advisories | `VulnerabilityData` with `State`, `ForNames`, `InternalNames`, `LocalByDefault` ([vulnerability.go](../../../internal/formats/vulnerability.go)); `vulnerabilityEcosystems()` lacks `Pub`, `public_upstreams` has no `pub` entry ([vulnerabilities.go](../../../internal/config/vulnerabilities.go)) | OSV's `Pub` [V-live] served at `api/packages/<name>/advisories`, `advisoriesUpdated` in the listing | `Pub` in the list, `pub: [pub.dev, pub.dartlang.org]` in the default | R-PUB-020, R-PUB-021, Q-PUB-26 (PUB-8) |
| The upstream test | stages through Format, a format's `ProbeHinter` and `ProbeNamer` (R-REPO-024, R-UI-288); a `404` fails the stage `probe_not_found` | a pub repository has no root document | none: the probe `api/packages/meta` | R-PUB-017, Q-PUB-22 (PUB-7) |
| A mirror | `discover.Lister` with the method `names` always offered ([discover.go](../../../internal/mirror/discover/discover.go)) | the specification lists no names | none: `names` alone | R-PUB-017, Q-PUB-24 (PUB-7) |
| The e2e leg's paths | the word rule of `format_paths` in [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); with `.` before it, `pub` takes 23 `.pub` key files of apk and OpenPGP test data; with `/` or `_` before it, no file [V] | a list that matches pub's files alone | the word rule without `.` before the word | R-PUB-027, Q-PUB-1 (PUB-11) |
| The client in CI | client images by set in [client-images.sh](../../../.github/scripts/client-images.sh), pins in [versions.env](../../../tools/versions.env) (Cargo's `rust:1.100.1-slim-trixie`, 338 MB compressed) | `dart pub` [V-run] | the set `pub`, the pin `E2E_PUBCLIENTS_IMAGE` | R-PUB-027, Q-PUB-32 (PUB-11) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-19 | Verdict |
|---|---|---|
| FULL.md's row "Dart / Flutter pub", four ⚪ | — | specified as one unit, all requirements P2 |
| Catalog PKG-PUB-002: the hosted URL "normalized without a trailing slash" | the client normalizes it **with** a last slash and joins `api/packages/…` to it [V-doc] | `<repo>` ends with `/`; both forms work in the setup (R-PUB-002) |
| Catalog PKG-PUB-006 and its note: "a version must not become visible before the finalize request succeeds" | the specification only allows the server to consider a publish incomplete until then [V-doc]; the client prints only an XML error of the upload [V-run] | the upload commits, the finalize confirms (Q-PUB-8, H-4323) |
| Catalog PKG-PUB-007: publishing with an attestation | the client of the SDK 3.14.4 sends none [V-doc] | deferred (Q-PUB-31) |
| Catalog PKG-PUB-008: advisories, Later | OSV has the ecosystem `Pub` [V-live]; the client asks them only when the listing names `advisoriesUpdated` [V-doc] | specified, answered from Quader's data (Q-PUB-26) |
| Catalog PKG-PUB-013 and PKG-PUB-014: an archive outside the layout "stored but never indexed"; an index document per package | a listing is one package's rows; an archive's pubspec names its identity | rendered per request; a deploy only at the layout's path (Q-PUB-14, Q-PUB-15) |
| Catalog PKG-PUB-015: "SemVer 2.0 versions" | pub_semver orders build metadata, which SemVer 2.0 ignores [V-doc] | pub's order (Q-PUB-6) |
| Catalog PKG-PUB-016: a recalculation | the listings are rendered from rows | none: R-REPO-016 answers `405` (R-PUB-007) |
| Catalog PKG-PUB-017: "`archive_sha256` must be passed through unchanged"; the default upstream open | pub.dev's listings name it for every version [V-live] | passed through and enforced; pub.dev the preset (Q-PUB-19, Q-PUB-21) |
| Catalog PKG-PUB-018: the merge open | R-REPO-019 | the first member wins a version (Q-PUB-25) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| PUB-1 | The platform: the Bastion's sixth error shape `pub` (the JSON body, the `Bearer realm="pub"` challenge with the detail on `401` and `403`), `iface.InterfaceVersion` 31, the catalog's list of shapes; the ADR (ADR-792); R-BAS-095's shape table and R-BAS-058's shapes | R-PUB-023 (the shape) | `internal/bastion/iface/{wire,version}.go`, `internal/bastion/engine/shape.go`, `internal/bastion/engine/shape_test.go`, `internal/formats/catalog/bastion.go`, `docs/decisions.md` (the ADR), `docs/spec/bastion.md` | unit (`bastion/engine`, `bastion/iface`, `formats/catalog`): the shape for `401`, `403 read_only`, `429`, `503`, the escaping of a quote in the detail, 0.3 s | 1 | — |
| PUB-2 | The leaves `names` (the client's rule, the reserved words of pub 3.14.4, the bound, the spelling ignoring case) and `pubver` (pub_semver 2.2.0: parse, equality, order with build metadata, constraints with `^` and the pre-release rule at a bound, `Version.primary`) | R-PUB-003 | `internal/formats/pub/{names,pubver}/`, their tests with tables from pub_semver's own tests, `internal/archtest/layers.go` (the leaves) | unit: the tables, about 1 s | 1.5 | — |
| PUB-3 | The leaves `pubspec` (the bounded node walk, yaml 3.1.3's scalar rules, the JSON) and `archive` (the tar.gz through `untrusted`, the path rules of the client's extraction, `pubspec.yaml`, README, CHANGELOG and the license file kept, 100 MiB) | R-PUB-004 | `internal/formats/pub/{pubspec,archive}/`, their `testdata` (archives made by `dart pub publish --to-archive` 3.14.4, under 20 KB in all), `internal/archtest/layers.go` (the leaves) | unit: the hostile YAML and tar cases, the testdata byte for byte as JSON, about 1.5 s | 2 | — |
| PUB-4 | The format with the class local: the descriptor with every catalog fact (the classes remote and virtual, the preset, the probe path, the Bastion facts with the shape `pub`), every route with its kind, the listing rendered from rows with `ETag` and `304`, the per-version document, the archive route with `ClientDigest.Checks`, the errors (JSON, the challenge, the upload's XML, `406`), the store and its migration (packages, versions with the pubspec JSON, discontinuation, tombstones), every list through one `filter.go`; R-ARCH-003's tree, R-ARCH-005's and R-API-079's rows, R-REPO-016's formats; `docs/developer/pub.md` | R-PUB-001, R-PUB-002, R-PUB-005 to R-PUB-008 | `internal/formats/pub/{format,routes,listing,version,archive_route,errors,store,hooks,handlers_local,filter,bastion}.go`, `internal/formatdata/pub/store.go`, `internal/meta/postgres/migrations/<n>_pub.sql`, `internal/meta/postgres/queries/pub.sql`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `api/openapi.yaml` (the format's enums), `test/integration/publocal/`, `docs/spec/architecture.md`, `docs/spec/api-and-ui.md`, `docs/spec/repositories-and-proxy.md` (R-REPO-016 only), `docs/developer/pub.md` | kit `TestR_PUB_001_Conformance`; integration `publocal` (the routes, the listing byte for byte, `304`, the three credentials, `401` and `403` with the challenge, `406`), archives of 1 KB, about 7 s | 3 | PUB-1, PUB-2, PUB-3 |
| PUB-5 | Publishing (`versions/new`, the upload with the spool, the checks, the commit and the XML refusals, the finalize), a version once and the tombstone, deploy by path and the screen's upload, retraction through the `Yanker`, discontinuation through the `Deprecator`, delete with restore, copy and move; the receipt attestation and the signed link's route fact; R-MAL-016's, R-SIG-044's and R-STOR-071's rows | R-PUB-009 to R-PUB-013, R-PUB-023 (the signatures) | `internal/formats/pub/{publish,deploy,yank,discontinue,delete,copy}.go`, `test/integration/publocal/{publish,delete}_test.go`, `docs/spec/malware-scanning.md`, `docs/spec/signatures.md`, `docs/spec/storage.md` | integration `publocal` (the three requests as `dart pub publish` sends them, every refusal, repeats, deploy, retract, discontinue, delete, restore, copy), archives of 1 KB, about 6 s | 2.5 | PUB-4 |
| PUB-6 | The remote: the listing as a document with the API's `Accept`, `DocumentNamedArtifacts` for the archives, the listing's SHA-256 in `BeforeArtifact`, `ChecksumAlwaysVerified`, the served listing rewritten (addresses, `latest`, held versions, the upstream's `advisoriesUpdated` dropped), the periods, `FillInspector` for the README; the counting stub; R-REPO-079's row | R-PUB-014 to R-PUB-016 | `internal/formats/pub/{remote,rewrite,held,fill}.go`, `internal/formatdata/pub/remote.go`, `internal/app/wire_pub_remote.go`, `internal/backup/fixup/pub.go`, `test/pubstub/` on `test/stubkit`, `test/integration/pubremote/`, `docs/spec/repositories-and-proxy.md` (R-REPO-079 only) | unit: the rewrite, 0.2 s; integration `pubremote` (two reads one request, an archive on the stub's second host, a mismatch, an absence, held versions, a `304` refresh), archives of 1 KB and listings of 2 KB, about 5 s | 3 | PUB-4 |
| PUB-7 | The preset `pub-dev` and its repository in the project `upstream`, the connection test's stage Format and the hint, the probe, the catalogue's `Lookup`, `Search` and `VersionProbe`, the shadowing check, the mirror's `names`; R-REPO-065's, R-REPO-066's and R-OPS-049's rows | R-PUB-017 | `internal/formats/pub/{presets,catalogue,probe_hint,mirror}.go`, `test/integration/pubremote/catalogue_test.go`, `docs/spec/repositories-and-proxy.md` (R-REPO-065, R-REPO-066), `docs/spec/operations-and-observability.md` | unit: the hint and the stage, 0.2 s; kit: probe and catalogue; integration `pubremote` (a mirror pass, a search, the shadowing check, the connection test against the stub), about 1.5 s | 1.5 | PUB-6 |
| PUB-8 | The advisories (`advisoriesUpdated`, the route for every class, internal names withheld, the versions joined), the advisory adapter, `Pub` in the ecosystems and `public_upstreams`' default, the view data (pubspec facts, README, CHANGELOG, license, dependencies of four kinds), `DependencyRanges`, `VersionLiner`, the runtimes row (none), `Exposure()` and the list filter | R-PUB-020 to R-PUB-022 | `internal/formats/pub/{advisories,vulnerability,view,dependencies,cleanup,exposure}.go`, `internal/formats/pub/filter.go` (extended), `internal/formatdata/pub/facts.go`, `internal/formats/all/runtimes_test.go`, `internal/config/vulnerabilities.go`, `docs/spec/vulnerability-scanning.md`, `docs/spec/endpoints.md` | unit (`pub`): the rendering, the range in pub's order, the kit's ranges and lines, the extractor, about 1 s; integration `publocal` (advisories from the scanning's test source of two records, a claimed name, the data off, an endpoint with a range), about 2 s | 2.5 | PUB-4 |
| PUB-9 | The virtual: the union by version after claims and pins, the archive from the member that won, discontinuation from the first holder, the partial merge, the virtual's own advisories, the combined `ETag`; publish, retract and discontinue to the deploy target | R-PUB-018, R-PUB-019 | `internal/formats/pub/{virtual,merge}.go`, `test/integration/pubvirtual/` | unit: the merge over fakes, 0.2 s; integration `pubvirtual` (the stub and a local: the union, a claim, a failing member, a publish through the virtual, an endpoint's range), about 4 s | 2 | PUB-5, PUB-6, PUB-8 |
| PUB-10 | The screens and the setup: the snippets of `PUB_HOSTED_URL`, `dart pub token add`, the `hosted:` forms, `--env-var`, `publish_to`, for three classes and a public repository, the guide, `guide-titles.ts`, the clients in the web's list, the creation flows with the preset, the package's and the version's pages, the archive upload, the renders and the manual's shot | R-PUB-025, R-PUB-026 | `internal/formats/pub/setup.go`, `internal/formats/pub/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/features/guides/guide-titles.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the pub blocks), `docs/manual/` | unit (`pub`): every snippet, 0.2 s; web unit under 1 s; renders `pub-*` and `setup-pub-*`, about 10 tests | 2 | PUB-7, PUB-8 |
| PUB-11 | The e2e set `pub`: the client image (`test/e2e/pubclients`, the pin by digest), the stub in the cluster, the three cases, the leg's word in `FORMATS` and `format_paths` (no `.` before the word), `workflow_job_owner`, `pin_owner`, `e2e-pub`, the nightly's `format-pub`, the lanes' minutes, the screens' format list, test-cost.md's section | R-PUB-024, R-PUB-027 | `test/e2e/pub_test.go`, `test/e2e/pubclients/`, `deploy/dev/{pubstub,pub-clients}.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `web/e2e/renders/selection.ts`, `docs/developer/test-cost.md` | e2e, three cases, archives of one line under 2 KB; the step about 70 s, the leg about 9 runner-minutes | 2 | PUB-9, PUB-7 |

pub: 23 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | PUB-2 (0 to 1.5), PUB-4 (2 to 5), PUB-5 (5 to 7.5), PUB-9 (8 to 10) |
| 2 | PUB-3 (0 to 2), PUB-6 (5 to 8), PUB-7 (8 to 9.5) |
| 3 | PUB-1 (0 to 1), PUB-8 (5 to 7.5), PUB-10 (9.5 to 11.5) |
| 4 | PUB-11 (10 to 12) |

The longest chain is PUB-3 → PUB-4 → PUB-6 → PUB-9 → PUB-11, about 12 days. PUB-1, PUB-2 and PUB-3 share no file: the Bastion's shape and
the catalog's list of shapes, and the format's two pairs of leaves (both add their leaves to `internal/archtest/layers.go`, PUB-2 at day 1.5
and PUB-3 at day 2, one line each; the second rebases). PUB-5, PUB-6 and PUB-8 run side by side in files of their own: PUB-4 declares every
route and writes every catalog fact (the classes remote and virtual, the preset, the probe path), so none of the three changes `format.go`
or `routes.go`; the remote's reads need no handler of their own (the engine serves `Metadata` and `Download` through the remote adapter);
every list passes `filter.go`, which PUB-4 writes with the name rules and PUB-8 extends with the exposure view, so PUB-6 and PUB-9 call it
and do not change it. The listing's renderer of PUB-4 takes the advisory time as an input that PUB-8 fills and the remote's rewrite of
PUB-6 calls; neither changes `listing.go`. Of the shared pages, PUB-5 alone touches `signatures.md`, `malware-scanning.md` and
`storage.md`; PUB-6 and PUB-7 touch different sections of `repositories-and-proxy.md` one after the other; PUB-8 alone
`vulnerability-scanning.md` and `endpoints.md`. The one migration (`<n>_pub.sql`, the next free number when PUB-4 lands; `00317` is the last
today [V]) is PUB-4's: the tombstones and the discontinuation are columns of its tables, and the remote's URL map and held rows are the
engine's. The word `pub` of the leg's list starts with PUB-4's first shared file (`<n>_pub.sql`, `wire_pub_remote.go` later), so PUB-11
adds no pattern that matches no file.

**What each package must not assume.** PUB-1 is generic: it names no format in the engine, and its test is the shape alone. PUB-6's stub
serves listings of a few versions on two hosts and drops a version on command; no test reads pub.dev. PUB-8's advisories come from the
scanning's test source with two `Pub` records, never from OSV. The bounds of PUB-3 are unit cases of declared sizes; pub.dev's largest
listings are a measurement for the format's test-cost section, taken once by hand, never a test.

**The shared files to schedule.** `internal/tools/coverage/coverage_test.go`'s counts change with this specification only (the requirements
are planned, the catalog entries listed); no package changes them, but a package that changes a requirement's priority would.
R-REPO-062's preset row is written in this change; PUB-7 builds it. `e2e-legs.sh`, the nightly's lanes (`format-pub` appended to the lane
that ends first when it lands, by Q-ARCH-545's rule) and `lanes_test.go`'s minutes are PUB-11's. `iface.InterfaceVersion` 31 is PUB-1's;
another change of the Bastion's interface that lands first takes 31 and PUB-1 the next. `ContractVersion` stays 28: no package changes the
format contract.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-PUB-027). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]) and Cargo's measured column of the same table and its leg in §54 [V], the format closest in shape and in
the size of its client image; the numbers for pub are estimates [I] that the packages replace by measured ones in §17's table.

| Tier | pub [I] | Cargo, measured [V] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---:|---|
| Unit, package seconds | about 6 (the leaves 2.5, the format 3, the Bastion's shape 0.3) | 13.8 | 88 | about 1 s of the unit job's wall time |
| Kit | 0.5 | 0.45 | 0.5 | under 1 s |
| Integration, package seconds | about 25: `publocal` 15, `pubremote` 6.5, `pubvirtual` 4 | 26 | 200 | about 25 s over the shards the areas go into |
| e2e leg, minutes | about 9: the step about 70 s (three cases; the link case one attempt by `PUB_MAX_HTTP_RETRIES=1`, not seven in 29 s [V-run]), `make dev-up` and the image's load the rest | 9 [I] (§54: the step 58 s, `make dev-up` 4 min 42 s [V]) | 18 | 0 on a push that does not change pub's own files; about 9 runner-minutes on one that does |
| Client image | `dart:3.14.4` by digest: 345,954,416 bytes compressed for amd64 [V-live], 974,896,649 unpacked on arm64 [V-run] | 338 MB compressed, 877 MB unpacked | — | 0 on other pushes: only pub's leg loads it |
| Renders, tests / runner-minutes | about 10 / 2 | – | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 110,000 (one pair) | – | 111,186 | — |
| Nightly set, minutes | about 9 (`format-pub`) | 9 [I] | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: the client's own reading of Quader: the token it stores and sends below the
  hosted URL and deletes on `401`, the sentence it prints of the challenge, the "Message from server" of the finalize, the `sha256` it
  writes to `pubspec.lock` and holds with `--enforce-lockfile`, the retracted version it keeps for a lock and avoids for a new resolution,
  and its own refusal of a link's altered bytes. The classes, the merge, the advisories, the names, the versions, the bounds and every
  refusal of a publish are the integration areas', with the requests as `dart pub` sends them (logged on 2026-12-19 [V-run]).
- **No size.** Payloads are packages of one line of Dart (archives under 2 KB), stub listings of a few versions; the bounds (100 MiB of an
  archive, 256 KiB of a pubspec, 100,000 nodes, 64 aliases) are unit cases of declared sizes and counts, not data.

**With 25 formats.** pub adds constants and nothing per other format: three integration areas of about 25 s, about 6 unit seconds, one
leg of about 9 runner-minutes that only pub's own paths start, one client image of 346 MB only that leg pulls, and about 9 minutes in a lane
of the nightly (the lane that ends first when it lands: lanes 2 and 3 end at about 199 and 206 minutes, lane 1 at 260 [V, §56], and RubyGems'
set will add about 8 to one of the first two, so the lane stays below lane 1). PUB-1 changes shared code: a push of it runs the tiers below and npm's leg (the
owner's rule of 2026-11-20), about 0.3 unit seconds more and no leg of its own. Under the structure §4.4 measured (every push starting every
format's leg) a mean format cost about 28.5 runner-minutes per push and 25 formats 939 [V]; under the owner's rule of 2026-11-20 pub adds 0
to a push of shared code and about 9 to its own. The client image is the largest cost: it is pulled only on a miss of the image cache of
the set `pub`, never by another leg; a smaller image (the SDK's archive on a slim base) would trade its pull for a build that the pin's
digest no longer describes, and is not proposed.

## Screens

By the owner's "simple by default" (R-UI-067): **New Dart and Flutter (pub) repository** offers local, remote and virtual. The remote's plain path
is the key, **Upstream URL** (`https://pub.dev/` in the field; **pub.dev** as the one-click choice), **Authentication** at None and **Test
connection** with its stages, the last of them a real listing of `meta` with its archive's host (R-UI-288). The virtual's is the key,
**Members** and **Deploy target**. Access is the members and the visibility; no pub switch of its own (the advisories follow the
installation's scanning). A package's page lists its versions newest first with the marks of a retracted and a held version and of a
discontinued package with its replacement; a version's page shows the README first, **Requires** (Dart SDK, Flutter), **Dependencies**
with `dev_dependencies` apart, the links of the pubspec, the CHANGELOG and the license, **Download**, and the `dart pub add` and
`flutter pub add` lines; the SHA-256 stands in the details (R-UI-283). A local repository offers the upload of an archive beside its
`dart pub publish` lines. Rendered before landing in both schemes, wide and narrow, with a package of three versions and a retracted one, a
discontinued package, a version with README and twelve dependencies of three kinds, and the three creation flows (hard rule 11).

## Questions for the owner

None. The nearest to one is the preset's terms (Q-PUB-21): pub.dev's footer links the Google APIs Terms of Service, whose section 5e limits
cached copies of "content returned from the APIs" to the cache header unless the content's owner permits more; the packages carry the
licenses their authors chose, and Flutter's own documentation lists and invites mirrors of pub.dev, so the preset has no terms dialog,
decided by the development agent; it stands until the owner objects. The second is PUB-1, a change of the Bastion's interface for one
format: without it a pub client behind a Bastion prints "Invalid server response" for a refused publish and no reason for any `403`; it
costs one builder-day and raises the interface version, which the pre-alpha rule allows.
