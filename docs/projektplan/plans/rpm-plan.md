# RPM · YUM/DNF repositories in the local, remote and virtual class

> **State (2026-12-17):** planned, nothing built. The owner chose the next formats on 2026-12-17: "Ja, RPM, Alpine, Conda, Cargo passt
> mir. Schreib den Plan dafür." Specified in this change: [formats/rpm.md](../../spec/formats/rpm.md) (R-RPM-001 to R-RPM-032, Q-RPM-1
> to Q-RPM-35, H-4000 to H-4009); on the owning pages the shared signing keys and index builds ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)
> R-REPO-080, R-REPO-081; [api-and-ui.md](../../spec/api-and-ui.md) R-API-089, R-API-090, R-UI-290, R-UI-291), the six presets' rows of
> R-REPO-062 and RPM's rows of R-SIG-002 and R-SIG-063 ([signatures.md](../../spec/signatures.md)). Twelve packages, two of them the
> platform's, which Debian moves onto and Alpine builds on. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-17 against `main` at `05885d426`. Marks: **[V]** read in this repository's code;
**[V-run]** seen in a container of the client's official image on 2026-12-17 (dnf 4.7.0, 4.14.0 and 4.20.0, dnf5 5.4.6, zypper 1.14.102,
against repositories built with `createrepo_c` 1.2.6 and signed with this repository's `internal/openpgp`); **[V-live]** one request to
the upstream named, on 2026-12-17; **[V-doc]** read in rpm 6.1's `rpmtag.h`; **[I]** computed or inferred. Builder-days and the seconds
of tests to come are estimates [I].

## RPM in one flow

A `dnf install` through a virtual repository over a local and a remote of Rocky Linux, and a publish through the same URL:

```mermaid
flowchart TB
  S["setup: curl signing-key.asc once<br/>.repo (mode 600): baseurl, username, password,<br/>repo_gpgcheck=1, gpgkey=file://…"] --> R["GET …/rpm-all/10/BaseOS/x86_64/os/repodata/repomd.xml"]
  R --> V["the virtual's last generation of that root (RPM-8)"]
  V --> ASC["GET repomd.xml.asc: one signature,<br/>the virtual's primary key (RPM-1, RPM-5)"]
  ASC --> P["GET repodata/&lt;sha256&gt;-primary.xml.zst<br/>kept for rpm.metadata_keep"]
  P --> PK["GET members/&lt;member&gt;/…/hello.rpm"]
  PK --> LM["local member: the stored file"]
  PK --> RM["remote member: fill, held to primary's SHA-256 (RPM-6)"]
  U["curl -T hello.rpm …/rpm-all/el10/x86_64/"] --> DT["deploy target: header read, depth, once (RPM-3, RPM-4)"]
  DT --> J["rpm-index job, coalesced (RPM-2, RPM-5):<br/>frames concatenated, signed, published in one transaction"]
  J --> V
  RM -. "changed repomd.xml, signature checked<br/>with rpm.upstreamKeys (RPM-6)" .-> PARSE["rpm-remote-parse: rows of primary"]
  PARSE --> J
```

## The platform, today and what RPM needs

| Topic | Today [V] | What RPM needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| Signing keys per repository | Debian's custody: `deb_signing_keys` ([00061_deb_signing_keys.sql](../../../internal/meta/postgres/migrations/00061_deb_signing_keys.sql)), the store ([store_keys.go](../../../internal/formats/deb/store_keys.go), [keys.go](../../../internal/formatdata/deb/keys.go), [keys_store.go](../../../internal/formatdata/deb/keys_store.go), [keys_journal.go](../../../internal/formatdata/deb/keys_journal.go), [reseal.go](../../../internal/formatdata/deb/reseal.go)), the API ([deb_keys.go](../../../internal/api/v1/deb_keys.go)), the panel ([deb-signing-keys.ts](../../../web/src/app/features/repositories/deb-signing-keys.ts)); Debian-specific are only the repository lookup, the format check, the error code and the sequence a change raises. Terraform's keys sign versions and live in `tf_signing_keys` | the same custody with another rotation model (no co-signing, Q-RPM-8), for local and virtual | one custody `internal/repokeys`, the table `repo_signing_keys` with `kind`, a key-kind interface and a rotation model per format, one API and one panel; Debian moved onto it; Terraform stays | R-REPO-080, R-API-089, R-UI-290, Q-RPM-12 (RPM-1) |
| Index builds | Debian's job and rows ([build.go](../../../internal/formatdata/deb/build.go)), its time and retention rules (`PickDate`, `Retain` in [retention.go](../../../internal/formats/deb/index/retention.go)), its state API ([deb_index.go](../../../internal/api/v1/deb_index.go)) and panel ([deb-index-state.ts](../../../web/src/app/features/repositories/deb-index-state.ts)); the job queue's coalescing, the publication port ([publish.go](../../../internal/items/publish.go)) and the reindex ([reindex.go](../../../internal/api/v1/reindex.go)) are generic | the same frame for roots | the time and retention rules into a shared leaf, the state API and panel shared, the metric by format; each format keeps its job and rendering | R-REPO-081, R-API-090, R-UI-291, Q-RPM-13 (RPM-2) |
| OpenPGP | `internal/openpgp`: `Generate` (Ed25519, algorithm 22), `GenerateRSA`, `ParseSecret`, `DetachSign` (every key's signature in one block) | one detached signature by one key, which every client verified [V-run] | none: `DetachSign` with the primary key alone | R-RPM-006 (RPM-5) |
| Several OSV ecosystems in one format | a format names one ecosystem (`VulnerabilityAdapter.Ecosystem`, [vulnerability.go](../../../internal/formats/vulnerability.go)); `vulnEcosystems` maps it to formats and gives Debian its keys ([wire_vuln_eval.go](../../../internal/app/wire_vuln_eval.go)); a repository carries one ecosystem ([repository.go](../../../internal/repository/repository.go)) | `Rocky Linux` and `AlmaLinux`, chosen per remote by its upstream's host | an optional interface: a format's ecosystems and the ecosystem of a repository; the evaluation's keys per ecosystem; a contract addition (ADR, `testdata/contract.txt`) | R-RPM-027, Q-RPM-32 (RPM-9) |
| Descriptor | `Descriptor` has no fact for signing keys ([formats.go](../../../internal/formats/formats.go)); Debian registers its own create hook | the custody's create hook for every declaring format | `Descriptor.SigningKeys{Kind, Rotation}`, a contract addition (ADR) | R-REPO-080 (RPM-1) |
| The connection test | CT-1 built the stages ([conntest.go](../../../internal/outbound/conntest.go)); CT-2 puts the upstream tests on them, each format's probe (`probePath`) and `ProbeHinter` as the format's stage ([connection-test-plan.md](connection-test-plan.md)) | a stage that reads `repomd.xml` and its signature | none beyond the format's probe and hint | R-RPM-018 (RPM-7, after CT-2) |
| The e2e leg | each format's list in `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); the word `rpm` matches no tracked file below `internal/` and `cmd/` today; client images built once per change ([client-images.sh](../../../.github/scripts/client-images.sh)), pinned in [versions.env](../../../tools/versions.env) | a leg `e2e (rpm)` with three client images | the word rule and `test/e2e/rpmclients`, as the APT clients | R-RPM-032 (RPM-12) |
| Untrusted input | `internal/formats/untrusted` and the kit's bounds (R-ARCH-028) | an RPM header, an upstream `repomd.xml` and `primary`, an attached file | none: declared bounds and a fuzz target in the format | R-RPM-003, R-RPM-016 (RPM-3) |

**What Alpine takes from RPM-1 and RPM-2** (named, not designed here): a key kind `rsa` (abuild's RSA keys, public block a PEM key under
a file name the key carries, the column `key_name`, fingerprint the SHA-256 of the block, no binding time), its own rotation model, its
own index unit (branch and repository directory) in the shared state, and its signing of `APKINDEX.tar.gz` in its own build. RPM-1 makes
the kind an interface with `openpgp` as its one implementation and the column's check per kind, so Alpine adds a kind and a check, and
changes no custody code.

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-17 | Verdict |
|---|---|---|
| FULL.md: RPM ⚪ in every column | nothing of RPM in the code [V] | specified now; the row's first column turns 🟡 with this plan |
| Catalog PKG-RPM-001: clients YUM 4.18.2, DNF 4.19.2 | RHEL 8 ships dnf 4.7, RHEL 9 dnf 4.14, RHEL 10 dnf 4.20, Fedora dnf5 5.4; `yum` is a link to dnf [V-run] | the clients of every supported release, pinned in e2e (Q-RPM-28) |
| Catalog PKG-RPM-005: file lists off by default, costly | entries rendered once per upload make them free at build time; clients fetch them only on demand [V-run] | always written, no setting (Q-RPM-5) |
| Catalog PKG-RPM-009, 010, 011: instance-wide switches for weak dependencies and SHA-1 | every supported client reads weak dependencies and SHA-256 [V-run] | no switches; PKG-RPM-011 not offered (Q-RPM-5) |
| Catalog PKG-RPM-012: the key at `<baseurl>/repomd.xml.key` | zypper reads `repodata/repomd.xml.key` [V-run]; dnf5 sends no credentials to a `gpgkey` URL [V-run] | the key at `repodata/repomd.xml.key` and `signing-key.asc`, fetched once into a file (Q-RPM-10, Q-RPM-29) |
| Catalog PKG-RPM-013: Debian's rotation for RPM | dnf 4.20 and dnf5 refuse a co-signed `.asc` [V-run] | announce, then promote (Q-RPM-9) |
| Catalog PKG-RPM-013, 015: a virtual's signing unspecified | Debian's virtual signs with its own key [V] | the same (Q-RPM-27) |
| Catalog PKG-RPM-015: no advisories through a virtual | Rocky Linux and AlmaLinux publish `updateinfo` [V-live] | merged, with groups and modules (Q-RPM-26) |
| Catalog PKG-RPM-017, 018: credentials in `baseurl` and `gpgkey` URLs | dnf sends `username`/`password` of the section [V-run]; zypper reads `credentials.d` [V-run] | no token in a URL (Q-RPM-29, Q-RPM-30) |
| Catalog PKG-RPM-007, 008: group and module files in `repodata/` | `repodata/` is generated in Quader | at fixed names below the root, with advisories (Q-RPM-16) |
| Catalog PKG-RPM-014: a remote names the folder that contains `repodata/` | one remote of a distribution's top serves every release and repository [V-live: every probe] | the top of a tree; a root works too (Q-RPM-23) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| RPM-1 | The shared signing keys: `internal/repokeys` (custody, states, sealing, journal and replay, re-seal walk, the create hook for every declaring format, the kind interface with `openpgp`, the rotation models `co-sign` and `announce`); the migration that turns `deb_signing_keys` into `repo_signing_keys` with `format` and `kind` (the next free number); `Descriptor.SigningKeys` with its ADR and `testdata/contract.txt`; the API `…/signing-keys` and its OpenAPI; the audit events `repository.signing_key.*`; the panel `repository-signing-keys.ts` from Debian's; Debian moved onto all of it (its routes, events, panel and `debkeys` area removed, R-DEB-015 to R-DEB-018 pointing at the shared ones) | R-REPO-080, R-API-089, R-UI-290; R-RPM-007, R-RPM-008 (the model) | `internal/repokeys/` (new), `internal/formatdata/deb/keys*.go`, `reseal.go`, `internal/formats/deb/store_keys.go`, `internal/api/v1/deb_keys.go` → `signing_keys.go`, `api/openapi.yaml`, `internal/formats/formats.go`, `testdata/contract.txt`, `internal/audit/`, a migration, `internal/app/wire_formats.go`, `web/src/app/features/repositories/deb-signing-keys.ts` → `repository-signing-keys.ts`, `docs/spec/formats/debian.md`, `docs/developer/deb.md` | unit `internal/repokeys`, both models over a fake kind, about 2 s; integration area `repokeys` (Debian's `debkeys` cases moved, no growth), about the same seconds as `debkeys` today; web unit 1 s; renders of the panel for Debian, two pairs | 4 | — |
| RPM-2 | The shared index builds: `PickDate` and `Retain` into a leaf `internal/formats/indexbuild`; the state API `GET …/index` with `waitFor` and its OpenAPI; the panel `repository-index-state.ts` from Debian's; the metrics `quader_index_delay_seconds{format}` and `quader_index_builds_total{format,outcome}`; Debian moved onto them (`…/deb/index` and its panel removed, R-DEB-014 pointing at R-API-090) | R-REPO-081, R-API-090, R-UI-291 | `internal/formats/indexbuild/` (new), `internal/formats/deb/index/retention.go`, `internal/formatdata/deb/build.go`, `internal/api/v1/deb_index.go` → `index_state.go`, `api/openapi.yaml`, `internal/formatdata/deb/build.go` and `internal/app/wire_deb_index.go` (the metrics), `web/src/app/features/repositories/deb-index-state.ts` → `repository-index-state.ts`, `docs/spec/formats/debian.md`, `docs/developer/deb.md` | unit leaf, milliseconds; Debian's state cases unchanged against the shared route; web unit 1 s | 2.5 | RPM-1 (the same OpenAPI file and Debian's docs, so the same builder after it) |
| RPM-3 | The leaves: `rpmfile` (the bounded reader of R-RPM-003 with a fuzz target), `rpmver` (`rpmvercmp`, `<EVR>`, the name grammar), `repodata` (the entries of `primary`, `filelists` and `other` per package as zstd frames, `repomd.xml`, the streaming and bounded reader of an upstream's `repomd.xml` and `primary`, the merge of R-RPM-019 and R-RPM-020), `rpmtest` (a writer of minimal packages for tests); two fixture packages built by `rpmbuild` and `createrepo_c`'s goldens, with the script that rebuilds them in a container | R-RPM-003, R-RPM-004, R-RPM-005 (rendering) | `internal/formats/rpm/rpmfile/`, `rpmver/`, `repodata/`, `rpmtest/`, `internal/formats/rpm/testdata/` | unit about 3 s with the fuzz seeds; fixtures about 14 KB, goldens about 6 KB | 4 | — |
| RPM-4 | The format and the class local: the descriptor of every class (so no later package touches `format.go`), routes and request classification, `PUT` with depth, once and `<NEVRA>` checks, the rows (`rpm_packages` with the frames, `rpm_roots`), the data port and its purger, delete and trash, `signing-key.asc` and `repomd.xml.key`, the declaration of keys (RPM-1's hook), errors and the `401`, the Bastion facts, `all.go`, the kit and `TestR_RPM_001_Conformance`, the integration area `rpmlocal` | R-RPM-001, R-RPM-002, R-RPM-007, R-RPM-009, R-RPM-010, R-RPM-013, R-RPM-014, R-RPM-024, R-RPM-028, R-RPM-031 | `internal/formats/rpm/` (format, routes, handlers, errors, settings schema), `internal/formatdata/rpm/`, a migration, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `api/openapi.yaml` (the format's enums), `test/integration/rpmlocal/` | unit and kit about 2 s; integration `rpmlocal` about 5 s, `rpmtest` packages of a few hundred bytes | 3 | RPM-1, RPM-3 |
| RPM-5 | The index build of a local: the job `rpm-index` on RPM-2's frame, frames concatenated per root, the signature by the primary key, publication, retention, the depth change, the attached group, module and advisory files, the reindex, the `changeSeq` of an upload, `rpm.*` configuration | R-RPM-005, R-RPM-006, R-RPM-008 (the format's use), R-RPM-011, R-RPM-012 | `internal/formatdata/rpm/build*.go`, `internal/formats/rpm/build/`, `internal/config/` (the `rpm` block), `test/integration/rpmlocal/` | integration `rpmlocal` about 7 s more: fifty tiny packages in parallel, a stopped build, a rotation | 3 | RPM-2, RPM-4 |
| RPM-6 | The remote: the pass-through of a tree, periods, the snapshot of `repomd.xml` and its `.asc`, the check with `rpm.upstreamKeys`, the digests of metadata files, the job `rpm-remote-parse` and its rows `rpm_remote_packages`, the fill held to the rows, the catalogue, the shadowing lookup; the counting stub `test/rpmstub` with a signed tree of three tiny packages; the integration area `rpmremote` | R-RPM-014 (remote), R-RPM-015, R-RPM-016, R-RPM-017 | `internal/formats/rpm/remote*.go`, `internal/formatdata/rpm/remote*.go`, a migration, `test/rpmstub/`, `test/integration/rpmremote/` | integration `rpmremote` about 8 s; the stub's tree a few KB | 3.5 | RPM-3, RPM-4 |
| RPM-7 | The presets with their keys and probes, the well-known repositories they declare, `ProbeHinter`, the format's stage of the connection test, the Bastion's words, the upstream project's screen entries | R-RPM-018 | `internal/formats/rpm/presets.go`, `internal/formats/rpm/keys/` (the distributions' armoured keys), `web/src/app/core/upstream-project.ts`, the Bastion's words | unit: presets, probes and `TestR_REPO_065_…`, 0.2 s; integration `rpmremote`: the connection test against the stub, 1 s | 1.5 | RPM-6; CT-2 for the stage |
| RPM-8 | The virtual: roots from local members and `rpm.paths`, the build that merges `primary`, `filelists`, `other`, `updateinfo`, `group` and `modules`, member paths, claims, its own key, the periodic refresh, the deploy target; the integration area `rpmvirtual` | R-RPM-014 (virtual), R-RPM-019 to R-RPM-022 | `internal/formats/rpm/virtual*.go`, `internal/formatdata/rpm/virtual*.go`, `test/integration/rpmvirtual/` | integration `rpmvirtual` about 6 s | 4 | RPM-5, RPM-6 |
| RPM-9 | Advisories and the view data: the platform's per-repository ecosystem and several ecosystems per format (an optional interface, its ADR and `testdata/contract.txt`), RPM's adapter with `<major>/<name>` keys, `public_upstreams`, the import of `Rocky Linux` and `AlmaLinux` after reading the license of Rocky Linux's records, `VersionLiner`, `DependencyRanges`, `Exposure`, cleanup and quotas; R-VULN-003's and R-VULN-009's rows, R-EP-018's formats, R-OPS-049's row | R-RPM-027, R-RPM-028, R-RPM-029 | `internal/formats/vulnerability.go`, `internal/app/wire_vuln_eval.go`, `internal/vuln/evaluate/`, `internal/repository/`, `internal/config/vulnerabilities.go`, `internal/formats/rpm/vuln.go`, `exposure.go`, `view.go`, `docs/spec/vulnerability-scanning.md` | unit about 1 s; integration (`vuln` area) one remote of the stub declared as `dl.rockylinux.org`, about 2 s | 3 | RPM-4 (rows), RPM-6 (remote rows) |
| RPM-10 | Package signatures: the extractor of the signature header's OpenPGP signatures, `Detect` and `Gate`, the declaration, R-SIG-044's row, a fixture signed with a test key | R-RPM-030 | `internal/formats/rpm/signatures.go`, `internal/formats/rpm/testdata/`, `docs/spec/signatures.md` | unit 0.5 s; integration `rpmlocal` one gated download, 1 s | 2 | RPM-3, RPM-4 |
| RPM-11 | Screens and setup: the three creation flows, the repository's roots, the package and version pages, the upload with the depth, the setup snippets for dnf and zypper and the guide, the panels of RPM-1 and RPM-2 in the repository's details, the renders | R-RPM-025, R-RPM-026 | `internal/formats/rpm/setup.go`, `guide/`, `web/src/app/features/repositories/` (per-format lists), `web/src/app/views/packages/`, the locale files, `web/e2e/renders/` | unit: the snippets' goldens, 0.1 s; web unit about 2 s; renders about 12 pairs | 3 | RPM-5, RPM-7, RPM-8 (the virtual's form) |
| RPM-12 | The e2e set `rpm`: `test/e2e/rpmclients` (AlmaLinux 10, Fedora, openSUSE Leap 16, each pinned by digest, nothing installed at build time), the four cases, the leg in `e2e-legs.sh`, `release.yml`, `performance.yml` (`format-rpm`), `client-images.sh`, `deploy/dev/e2e.sh`, the tests of `internal/tools/ciworkflows`, the developer page and test-cost.md §17's column | R-RPM-023, R-RPM-024, R-RPM-032 | `test/e2e/rpm_*_test.go`, `test/e2e/rpmclients/`, `tools/versions.env`, `.github/scripts/e2e-legs.sh`, `.github/scripts/client-images.sh`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `deploy/dev/e2e.sh`, `internal/tools/ciworkflows/`, `docs/developer/rpm.md`, `docs/developer/test-cost.md` | e2e: the step about 90 s, the leg about 10 runner-minutes | 2 | RPM-8, RPM-11 (the snippets the cases follow) |

RPM: 35.5 builder-days [I], of which RPM-1 and RPM-2, the platform's, 6.5. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | RPM-1 (0 to 4), RPM-2 (4 to 6.5), RPM-9 (7 to 10), RPM-10 (10 to 12) |
| 2 | RPM-3 (0 to 4), RPM-4 (4 to 7), RPM-5 (7 to 10), RPM-8 (10.5 to 14.5) |
| 3 | RPM-6 (7 to 10.5), RPM-7 (10.5 to 12), RPM-12 (15.5 to 17.5) |
| 4 | RPM-11 (12 to 15.5) |

The longest chain is RPM-3 → RPM-4 → RPM-5 → RPM-8 → RPM-11 → RPM-12, about 17.5 days; RPM-1 runs beside RPM-3 and is done when RPM-4
needs its hook. RPM-1 and RPM-2 share `api/openapi.yaml` and Debian's files, so one builder takes them in turn. RPM-4 writes the
descriptor of every class, so RPM-6, RPM-8 and RPM-9 touch no `format.go`; RPM-5 and RPM-6 add cases to `rpmlocal` and `rpmremote` in
test files of their own. RPM-9 changes the vulnerability platform, which no other RPM package touches. RPM-7's stage of the connection test
needs CT-2; without it RPM-7 lands the presets and the hint, and the stage follows CT-2.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-RPM-032). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]); RPM's numbers are estimates [I] that the packages replace by measured ones in §17's RPM column.

| Tier | RPM [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 8 (the leaves 3, the format 3, `repokeys` 2) | 88 | about 2 s of the unit job's wall time |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 27: `rpmlocal` 12, `rpmremote` 9, `rpmvirtual` 6; `repokeys` takes `debkeys`' cases and adds none | 200 | about 27 s over the shards the areas go into |
| e2e leg, minutes | about 10: the step about 90 s (four client runs of 10 to 25 s), `make dev-up` and the image load the rest | 18 | 0 on a push that does not change RPM's own files; about 10 runner-minutes on one that does |
| Client images | three official images (AlmaLinux 10, Fedora, Leap 16), each about 70 to 200 MB [I], built once per change of their inputs and cached | — | 0 while the inputs do not change |
| Renders, tests / runner-minutes | about 12 / 2 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 10 (`format-rpm`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: dnf 4.20's rpm-sequoia reading Quader's single signature and its key file;
  its preemptive credentials from the `.repo` file and what it prints of the `401`; dnf5's own transport and configuration (credentials,
  `skip_if_unavailable`); zypper's challenge, its `credentials.d` and its key beside the metadata. The classes, the merge, the depth,
  the rotation, the bounds and the digests are the integration areas', with requests as the clients send them.
- **No size.** Packages are a few hundred bytes from `rpmtest` or about 7 KB from `rpmbuild`; "fifty" in the parallel case is fifty tiny
  ones; the 100,000-package cost of R-RPM-012 is computed, and measured once by RPM-5 as a measurement, not a test.

**With 25 formats.** RPM adds constants and nothing per other format: three integration areas of about 27 s, about 8 unit seconds, one
leg of about 10 runner-minutes that only RPM's own paths start, and about 10 minutes in a lane of the nightly. Under the structure §4.4
measured (every push starting every format's leg) a mean format cost about 28.5 runner-minutes per push and 25 formats 939 [V]; under the
owner's rule of 2026-11-20 a push of shared code runs npm's leg alone, so RPM adds 0 to such a push and about 10 to its own. RPM-1 and
RPM-2 make Debian's leg start on a change of `internal/repokeys` or `internal/formats/indexbuild` only through its explicit list, which
RPM-1 and RPM-2 extend; with Alpine those two paths start three legs, still a constant per format that uses them.

## Screens

By the owner's "simple by default" (R-UI-067): **New RPM repository** offers local, remote and virtual. The local's plain path is its
key; the folder depth stands in the advanced settings with `0` in the field. The remote's is its key, **Upstream URL** with six one-click
choices (Rocky Linux in the field), **Authentication** at None and **Test connection**, whose last stage reads `repomd.xml` and checks
its signature; the upstream keys come with the preset and stand in the details. The virtual's is its key, **Members**, **Deploy target**
and, once a remote member is chosen, **Paths of remote members**. The repository shows its roots; **Signing keys** and **Index** stand in
its details, the shared panels of RPM-1 and RPM-2. A version is named by its `<EVR>`, its files listed per architecture; the SHA-256 and a
key's fingerprint are details (R-UI-283). Rendered before landing in both schemes, wide and narrow, with two roots, a package of three
architectures and a source package, a virtual over a local and a remote, and a key announced for rotation (hard rule 11).

## Shared files other format plans may touch

| File or area | RPM's package | Who else is likely to touch it |
|---|---|---|
| `internal/repokeys`, `repo_signing_keys`, `…/signing-keys`, `repository-signing-keys.ts` | RPM-1 creates them | Alpine (the kind `rsa`); Debian (moved) |
| `internal/formats/indexbuild`, `…/index`, `repository-index-state.ts`, `quader_index_*` | RPM-2 creates them | Alpine; Conda if its `repodata.json` is built by a job [I] |
| `internal/formats/formats.go` (`Descriptor.SigningKeys`), `testdata/contract.txt`, an ADR | RPM-1 | every format plan that adds a contract fact |
| `internal/formats/vulnerability.go`, `internal/app/wire_vuln_eval.go`, `internal/repository/` (ecosystem per repository) | RPM-9 | Alpine (`Alpine` of OSV), Conda and Cargo (`crates.io`) only through the default ecosystems list |
| `.github/scripts/e2e-legs.sh`, `client-images.sh`, `tools/versions.env`, `release.yml`, `performance.yml`, `deploy/dev/e2e.sh`, `internal/tools/ciworkflows/` (`e2eFormats`, `nightlyMinutes`), `web/e2e/renders/selection.ts` | RPM-12, RPM-11 | every new format's e2e package |
| R-REPO-062's table, `internal/wellknown` (the preset ids), `upstream-project.ts` | RPM-7 | every format with presets |
| `docs/spec/signatures.md` (R-SIG-002, R-SIG-044, R-SIG-063), `docs/spec/vulnerability-scanning.md` (R-VULN-003, R-VULN-009, `public_upstreams`) | this change, RPM-9, RPM-10 | every format plan |
| `internal/tools/coverage/coverage_test.go` (the pinned counts) | this change | every planner's change of the same day |

## Questions for the owner

None open. The choices the owner may want to see first, each decided and standing until he objects: the setup's `gpgcheck=0` for local and
virtual repositories, which rests the packages' integrity on Quader's signed metadata ([Q-RPM-29](../../spec/formats/rpm.md#q-rpm-29--the-setup-keeps-the-key-in-a-file-and-the-token-in-a-mode-600-repo-gpgcheck0-for-local-and-virtual));
the rotation without co-signing, which makes clients that keep the key in a file fetch it again before a promotion
([Q-RPM-9](../../spec/formats/rpm.md#q-rpm-9--the-rotation-announces-the-next-key-in-the-key-file-and-then-promotes-it)); and Debian's key and
index routes moving to shared ones ([Q-RPM-12](../../spec/formats/rpm.md#q-rpm-12--debians-key-custody-becomes-the-platforms-not-a-copy-per-format)).
