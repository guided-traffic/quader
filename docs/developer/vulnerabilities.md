# Vulnerability scanning: contracts

Status: the vulnerability scanning of beta phase 6 (M4b) is built and integrated: the contracts below (the shared types and packages, the ports, the format contract's addition, the
schema, the configuration, the capability, the errors, the audit events, the metrics, the OpenAPI document) are implemented by the seven work packages A to G (the sections
[A](#a--advisory-data-r-vuln-003-to-r-vuln-008-the-sync-half-of-r-vuln-024-r-vuln-026-and-r-vuln-027) to [G](#g--operations)), the UI binds the API, and the integration tier runs the whole
flow with no fake behind a port ([test/integration/vulnflow](../../test/integration/vulnflow)). The end-to-end tier is built too ([H](#h--end-to-end-r-vuln-029)):
the browser journeys and the client runs (`npm audit`, `pnpm audit`, `yarn npm audit`, `dotnet restore`) in the set `vuln`, the drain of a
node during a full sync, the failure suite and the restore drill in the set `vuln-long`, and the performance scenarios of R-VULN-028 in the
nightly job `vuln-perf` ([performance.yml](../../.github/workflows/performance.yml)). The package formats with the vulnerability adapter
and their ecosystems are in [format-capabilities.md](format-capabilities.md#vulnerabilities); three have a section below
([Debian: keys instead of names](#debian-keys-instead-of-names-q-deb-149), [RPM: an ecosystem per repository](#rpm-an-ecosystem-per-repository-adr-714),
[apk: the branch in the key](#apk-the-branch-in-the-key-q-apk-65)), Composer, pub, CRAN and Hex one in their pages ([composer.md](composer.md#the-advisories),
[pub.md](pub.md#advisories-the-view-data-dependencies-and-exposure), [cran.md](cran.md#what-screens-and-scanners-know), [hex.md](hex.md#what-screens-scanners-and-endpoints-know)); the repositories of every other format
show `not_covered`, and generic repositories are never evaluated (R-VULN-001). Container images are scanned by what they hold, in the pods of the unit `vuln-scanner-grype` (or `vuln-scanner-trivy` where the
installation chose Trivy, [Grype, the default tool](#grype-the-default-tool-r-vuln-057-r-vuln-058))
([Container images](#container-images-r-vuln-033-to-r-vuln-037-r-vuln-041-to-r-vuln-043-r-vuln-048-r-vuln-049), R-VULN-033 to
R-VULN-037, R-VULN-041 to R-VULN-046, R-VULN-048, R-VULN-049), and a version's grade with its count of fixable findings is built
([R-VULN-038 to R-VULN-040](#the-grade-of-a-version-r-vuln-038-r-vuln-039)).
The specification is [spec/vulnerability-scanning.md](../spec/vulnerability-scanning.md) (R-VULN-030 is P1 and not built; R-VULN-031 and R-VULN-032 are built), the
roadmap entry [M4b](../coverage/roadmap.md#m4b--vulnerability-scanning), the beta plan's phase 6. The decisions
behind the contracts are [Q-VULN-23 to Q-VULN-27](../spec/vulnerability-scanning.md#q-vuln-23--the-package-layout-of-the-scanning-and-the-leaf-move-of-the-untrusted-content-limits)
and [ADR-150](../decisions.md#adr-150--the-format-contract-gains-the-optional-vulnerability-adapter).

The page was the contract between the eight work packages that built the scanning in parallel, each in a git worktree of its own, and is now their record, in the shape of
[ci-federation.md](ci-federation.md).

## What has to be in your head

- **Quader matches identities, not bytes.** A stored version is a row (repository, ecosystem, normalized name, normalized version); a finding says that
  one canonical advisory affects it; no blob is read (R-VULN-001). Advisory data is the OSV archive of each served ecosystem mirrored into PostgreSQL;
  findings are rows too, and changes of either are re-evaluated by jobs that read their work from tables, not from job arguments (Q-VULN-18).
- **Leaves below, a vocabulary root, machinery above.** The pure parts are leaves with no I/O (`advisory`, `match`, `osv`, `metrics`; and
  `internal/formats/untrusted`, moved to the leaf layer). [internal/vuln](../../internal/vuln) is the shared domain vocabulary (statuses, the
  repository member, the policy and the verdict, the ports, the job names) and imports no other domain package, so that `internal/repository` can decode
  its member and every work package can import it; its ports speak ids, keys and names, never a `repository.Repository` or an `items` type (Q-VULN-23).
- **The format contract grows by one optional interface** ([ADR-150](../decisions.md#adr-150--the-format-contract-gains-the-optional-vulnerability-adapter)):
  `formats.VulnerabilityAdapter` (npm and NuGet implement it, work package B), found by `CapabilitiesOf`; and one Host service, `Host.Vulnerabilities()`,
  through which a format's audit route reads the scanning's data. The scanning's domain never imports the contract: `match.Adapter` has the same method set
  and the adapter is taken by structural typing.
- **The block check is one query.** A download keeps the one-query budget: the verdict is read in the item lookup with the repository's policy as
  parameters, and applied by `vuln.Verdict` (R-VULN-015). Everything else that is per request answers from a per-replica copy (`States`) or the claim index.
- **PostgreSQL decides, a cache accelerates.** The advisory tables are transient in backups, the findings are data (R-VULN-026). Until the first complete
  import of an ecosystem no evaluation resolves a finding (R-VULN-011), so a restore keeps its blocks.
- **Every file has one owner.** The tables below name it. A change to a file in the last section is a contract change: say so in the review.
- **No attribution, no vendor names** in anything the work packages write; the decider of design questions is "the development agent".

## The contracts

### Packages and layers

| Package | Layer | Owner | Content |
|---|---|---|---|
| [internal/vuln/advisory](../../internal/vuln/advisory) | leaf | contract | `Advisory`, `Affected`, `Range`, `Event` (JSON as OSV writes it), `Severity` with `Rank` (critical 5, high 4, medium 3, low 2, none 1, unknown 0), `Kind`, `SeveritySource`, `CVSS`, `DataState`; `SourceOf(id)` (R-VULN-003), `URLOf` (the advisory URL rule of R-VULN-017, used by the NuGet page too), `NPMAuditID` and `NPMAuditIDs` (Q-VULN-17: the first 53 bits of SHA-256 of `npm:<id>`, a collision takes `npm:<id>:1`) |
| [internal/vuln/match](../../internal/vuln/match) | leaf | contract (`match.go`), B (`affects.go`) | `Adapter` (the method set of `formats.VulnerabilityAdapter`), `Result`, `MatcherVersion`; `Affects(a, entry, version)`: the OSV algorithm over the format's order, a listed version included (`listed.go`, Q-VULN-2530); `Prepare` and `PrepareAll` for many versions of one name |
| `internal/vuln/osv` | leaf | A | OSV record decode, validation and normalization (R-VULN-006), aliases and the canonical identifier, severity with `github.com/pandatix/go-cvss` (R-VULN-007), the KEV catalog decode (R-VULN-008); imports `advisory`, `match`, `formats/untrusted`, `errs` |
| [internal/vuln/metrics](../../internal/vuln/metrics) | leaf | contract | the names, label values and collectors of R-VULN-024 (`New`), the five gauge descriptors (`GaugeDescs`) |
| [internal/formats/untrusted](../../internal/formats/untrusted) | leaf | as before | moved from the edge layer to the leaf layer; it imports only `errs` (Q-VULN-23) |
| [internal/vuln](../../internal/vuln) | domain | contract | `Status` and `CheckTransition`, `DismissalReason`, `ResolvedReason`, `Change`, `BlockReason`, `Evaluation`, `Trigger`; `Settings` (the repository member), `Policy`, `PolicyFor`, `BlockRow`, `Block`, `Verdict`; the ports `States`, `Evaluator`, `Advisories`; the job kinds, tasks and `SyncArgs` ([jobs.go](../../internal/vuln/jobs.go)); the cache names and `DataChange` ([coordination.go](../../internal/vuln/coordination.go)) |
| [internal/vuln/store](../../internal/vuln/store) | domain | all, one file each | three kinds of content. The sqlc wrappers of the `vuln_*` tables, one file per query file ([sync.go](../../internal/vuln/store/sync.go), [evaluate.go](../../internal/vuln/store/evaluate.go), [enforce.go](../../internal/vuln/store/enforce.go), [audits.go](../../internal/vuln/store/audits.go), [api.go](../../internal/vuln/store/api.go), [ops.go](../../internal/vuln/store/ops.go); [convention](#queries)). The page cache of the NuGet vulnerability page, `Pages` over the registered cache `vuln_nuget_page` ([audits_pages.go](../../internal/vuln/store/audits_pages.go)). The database gauge source of R-VULN-024 ([gauges.go](../../internal/vuln/store/gauges.go)). It is a domain package, not a repository of tables only |
| `internal/vuln/sync` | domain | A | the sync jobs online and offline, KEV, the runtimes' end-of-life data (`eol.go`), the source state, the guards, the checkpoint, `States` |
| `internal/vuln/runtimeeol` | leaf | W-43 | the verdict on the runtimes package versions declare and the reader of the end-of-life data (R-VULN-038, R-VULN-056); imports `formats/npm/semver`, `formats/ansible/version`, `formats/untrusted`, `hashicorp/go-version` |
| `internal/vuln/evaluate` | domain | B | the commit-hook and remote-miss evaluation, `vuln-evaluate`, `vuln-rescan`, the lifecycle, claimed-name matches, the retention task |
| `internal/vuln/triage`, `internal/vuln/report` | domain | E | status changes and their events; the list, detail, summary, trend, export, advisory and sources queries, narrowed by permission |

The architecture test ([layers.go](../../internal/archtest/layers.go)) holds the layers; [imports.go](../../internal/archtest/imports.go) lets a format package import
`internal/vuln/advisory` and `internal/vuln/match` and no other package of the scanning.

### Ports

Declared in [internal/vuln/ports.go](../../internal/vuln/ports.go); the composition root wires them ([wire_vuln.go](../../internal/app/wire_vuln.go)); a nil port is a
replica that has not wired the scanning, and every consumer reads it that way.

| Port | Implemented by | Consumed by | Contract |
|---|---|---|---|
| `States` | A (`sync/states.go`) | the Host, C (the block check), D, G | `State(ecosystem) DataState{Complete, Stale, SyncedAt, Epoch}` from the per-replica cache `vuln_source_state` (area `vuln_data`, safety TTL 60 s); no query per call; an unknown ecosystem is the zero value (not complete) |
| `Evaluator` | B (`evaluate`) | the item store's commit hook, C (remote miss) | `OnVersionCommitted(ctx, tx, CommittedVersion{RepoID, Format, ItemID, Trigger})` in the commit transaction after the format's `OnCommit` linked the item to its version (the version is the item's `items.version_id`); `VersionsRemoving(ctx, tx, versionIDs) (after, error)` before the format's `OnItemsRemoved`, `after` behind it; `EvaluateMiss(ctx, Miss{RepoKey, Format, Name, Version, Path}) (Block, error)` before a fetch, reading the repository's snapshot itself; `Path` is empty for the upstream catalogue |
| `Advisories` | D (`store.Audits`) | the Host, hence the formats | `ForNames` (one query, non-withdrawn), `All` (the NuGet page) |
| `InternalNames` | B (`evaluate.AuditRule`, a `ClaimRule` with the copies) | the Host, hence the formats | `InternalNames(ctx, format, repo, names)` (the claims rule of R-VULN-010 for an audit through `repo`, from the claim index and the snapshot), `ReachKey` (the ids of the holders that audit reaches, for the NuGet page's key), `HeldCopies` (the versions copied from an upstream that the local repositories serving the names hold, in the order of serving; the Host keeps those the caller reads and calls it `UpstreamVersions`, Q-VULN-41130). Wired also while the scanning is off: NuGet's mode `upstream` asks it |

The seam of the commit hook is `items.Hooks`: B writes a decorator (`evaluate.Hooks(inner, evaluator)`) and enables it in `vulnArea.hooks`, which `wireFormats` already calls.
The seam of the repository's settings change is `repository.Hooks.OnUpdated(ctx, tx, caller, before, after)`: `after.VulnerabilitySettings()` and `before.VulnerabilitySettings()`
(with `Settings.RescanInputsDiffer`) and the upstream URL tell B whether to enqueue a `vuln-rescan` in the same transaction (R-VULN-002).

### The download policy

`repository.Repository` carries the member and the ecosystem from the replica's snapshot: `VulnerabilitySettings()` (defaults for an absent member),
`VulnerabilityEcosystem()` ("" for a virtual repository or a format without the adapter), `VulnerabilityPolicy(installationEnabled, enforcement) vuln.Policy`.
`Policy.QueryEnforce()` and `QueryBlockMalicious()` are the `$3` and `$4` of the lateral join of R-VULN-015 (the join runs while the repository is scanned, also in the mode
`report`, so that the would-be block can be counted); `vuln.Verdict(policy, BlockRow, DataState)` decides: a blocking row, else `missing_data` when `onMissingData` is `block` and the
ecosystem is not complete, else nothing; `Block.Refused()` is false in the mode `report`. `Block.Code()` is the problem code (`vulnerability_blocked` or `vulnerability_data_missing`).
A `missing_data` block carries what it is missing, `Block.Missing` ([missing.go](../../internal/vuln/missing.go) `vuln.MissingCause`, Q-VULN-272):
`advisory_data` for a package, `image_database` for an image while the data state of `OCI` is not complete; the image gate replaces it by
`vuln.ImageMissingCause(databaseImported, failed, judged)`, the state of the manifest's scan row, with the row's code in `Block.ScanError`.
`enforce.missingText` words each cause with what the client does next (the table of R-VULN-016), `record` writes `missingData` and
`scanError` into the audit event, and the version report sets the API's `missingData` from the same cause. The version report names it for
every version that is not checked, blocked or not (`report.notChecked`, Q-VULN-273): a package waiting for its data `advisory_data`, an image
the cause `imageMissing` reads from its scan rows; it is the cause of a block. What every screen says of a version that is not checked
is the grade's `state` (R-VULN-039, Q-VULN-274), one derivation in [report/check.go](../../internal/vuln/report/check.go): `coverOf`
decides the repository's cause from facts `coverage` reads (the format, the installation's switch and import list, the repository's
switch, the scope, the data), and `imageCheck` the state of an image's scan per manifest from the rows of `VulnImageGradeScans` and `VulnImageManifests`
(`detected`, `created_at`, `started_at`, `error_code`, `judged`, and the `kind` of a tag's own manifest). While no database is in use the base is `no_database`, and
`imageCheck` still reads the rows: a failure says its class, a call that runs `scanning`, another artifact `not_an_image`, and only what
waits for the database stays `no_database` (Q-VULN-298). Every platform scanned and none with a package (`packages` of the rows) is
`no_packages`, and `gradeIn` gives no letter, unless the OS is past its end of life, which is `checked` and C (Q-VULN-78630). Whether a scanner is connected is
`Options.Scanners`, the App's `scannerPresence` ([scanner_presence.go](../../internal/app/scanner_presence.go)), asked through
`presenceOnce` at most once per answer and only for a waiting image. The job marks a batch with `Images.Started` before its calls, and
every record of a result clears the mark. The screens say the state with `checkWord` and `checkSentence`
([grade-words.ts](../../web/src/app/shared/vulnerability/grade-words.ts)). A new state is one constant in
[check.go](../../internal/vuln/check.go), its rule in `coverOf` or `imageCheck`, its value in `VulnerabilityCheckState` of the API, and
its word and sentence. The summary's coverage counts a repository of images waiting for that database as `pendingDatabase`, apart
from `pendingData`, and a repository that is not covered once more by its state, in `notCoveredReasons` (Q-VULN-343; `Coverage.add` in
[summary.go](../../internal/vuln/report/summary.go)): a new reason of not covered also joins `notCoveredRank` there and
`notCoveredReasonText` of [report-summary.ts](../../web/src/app/features/vulnerabilities/report-summary.ts).
`Policy.BlockReasonOf(kind, status)` is the same rule for the API's `blocked` and `blockReason`, so the report and the download agree.

### Format contract

[internal/formats/vulnerability.go](../../internal/formats/vulnerability.go): `VulnerabilityAdapter` (R-VULN-009 verbatim), `VulnerabilityData` (`State`, `ForNames`, `All`,
`InternalNames`, `UpstreamVersions`, `CountAudit`, `Enabled`, `LocalByDefault`, `PageKey`, `Page`) and `NoVulnerabilityData()`. The matcher is not on the interface: a format imports the leaf
`internal/vuln/match` and calls `match.Affects` (Q-VULN-73). `Capabilities.Vulnerability` is filled by `CapabilitiesOf`; `formats.Register` derives `catalog.Entry.Ecosystem` from it. A format whose
packages belong to one of several ecosystems adds `RepositoryEcosystems` (`Ecosystems()`, `RepositoryEcosystem(class, upstreamURL, document)`,
ADR-714): `Register` copies both into `Entry.Ecosystems` and `Entry.RepositoryEcosystem`, and `Entry.EcosystemOf(class, url, document)` is what the
repository snapshot stores as a repository's ecosystem.
`Host.Vulnerabilities()` is implemented by [formathost/vulnerability.go](../../internal/formathost/vulnerability.go) over `formathost.VulnPorts{Enabled, States, Advisories, Names, Audit, LocalDefault, Pages}`
(nil-safe: not complete, and `503 vulnerability_data_unavailable` for a read) and by the conformance kit's in-memory host (`HostOptions.Vulnerabilities`). `Enabled` is set by the
composition root from `vulnerabilities.enabled`, never derived from which ports are wired. `proxy.Request.Version` and `proxy.Request.Addressed` are filled in
[formathost/remote.go](../../internal/formathost/remote.go).

The frozen contract's surface file [internal/formats/testdata/contract.txt](../../internal/formats/testdata/contract.txt) records, besides `formats` and `catalog`, the types of the two leaves the
contract speaks in: `internal/vuln/advisory` (types, fields, methods and constants) and `internal/vuln/match` (types, fields, methods; not its functions or `MatcherVersion`). A field added to
`advisory.Advisory` or `match.Result` therefore fails `TestR_ARCH_025` like a change of the contract, and is an ADR-150 amendment. Regenerate with
`go test ./internal/formats -run TestR_ARCH_025 -update-contract` after the ADR and the spec block of R-ARCH-008 are updated.

### Debian: keys instead of names (Q-DEB-149)

Debian's advisories name a source package in a release (`Debian:12`, `openssl`); a stored version is a binary package listed in suites. The
two meet in a key, `<codename>/<source>`, spelled by one leaf, [internal/formats/deb/advisorykey](../../internal/formats/deb/advisorykey/advisorykey.go)
(`SuiteRelease`, `Source`, `Keys`, `SplitKey`), so the advisory side and the stored side cannot drift apart ([Q-DEB-149](../spec/formats/debian.md#q-deb-149--a-suite-stands-for-the-release-its-codename-names-and-a-package-is-matched-by-its-source-in-that-release)).

| Where | What |
|---|---|
| [match.go](../../internal/vuln/match/match.go) `QualifiedAdapter`, [record.go](../../internal/vuln/osv/record.go) `Decode` | The optional adapter method `AdvisoryQualifiedName(qualifier, name)`; the decoder stores an entry of `Debian:12` under `bookworm/<source>` and leaves out a release the table does not know ([ADR-338](../decisions.md#adr-338--the-format-contract-gains-the-optional-qualifiedadapter-of-an-ecosystem-whose-advisories-name-a-release)) |
| [deb/vuln.go](../../internal/formats/deb/vuln.go) | The format's adapter: a plain `Debian` entry is refused, versions in dpkg's order (`version.Compare`) |
| [evaluate/keys.go](../../internal/vuln/evaluate/keys.go) `Keys`, `DebianKeys` | `Ecosystem.Keys`, set in [wire_vuln_eval.go](../../internal/app/wire_vuln_eval.go) for the ecosystems whose advisories name a package in a release (Debian, Alpine, Rocky Linux, AlmaLinux, openSUSE). With it `evaluateNames` reads the advisories of the versions' keys and matches each version under its keys (`matchKeys`), `namesOf` turns the keys a changed advisory names into stored names (`Stored`), the remote miss reads the upstream's index row (`Miss`); the claimed-name matches are skipped (R-VULN-010) and the commit hook reads by keys, not `AffectedForItem` |
| [store/debian.go](../../internal/vuln/store/debian.go), [vuln_debian.sql](../../internal/meta/postgres/queries/vuln_debian.sql) | The raw facts, one statement each: a version's live files with their `Source:` field and suites (`VulnDebVersionFacts`), the binaries of source packages (`VulnDebStoredNames`, index `deb_binaries_source`), a miss's index rows (`VulnDebMissFacts`), the suites of a grade's holders (`VulnDebHolderFacts`) |
| [report/release.go](../../internal/vuln/report/release.go) | `unreleased` and `releaseCoverage`: a Debian holder none of whose suites stands for a release says `no_release` (`vuln.CheckNoRelease`), not `checked` or `no_advisory_data` |
| [formatdata/deb/remote_parse.go](../../internal/formatdata/deb/remote_parse.go) `enqueueVulnRescan` | A parse that recorded coordinates of cached files queues `vuln-rescan` of the repository (coalesced), so a file whose suite became known after its fill is matched; the upstream index row keeps `Source:` (`deb_remote_entries.source`, migration 00227) |

Tests: `TestR_VULN_009_Debian…` of [advisorykey_test.go](../../internal/formats/deb/advisorykey/advisorykey_test.go) and
[deb/vuln_test.go](../../internal/formats/deb/vuln_test.go), `TestR_VULN_009_AnEntryOfAReleaseIsKeyedByTheAdapter` (osv),
`TestR_VULN_039_ADebianVersionWithoutAReleaseSaysSo` (report), all milliseconds; one integration test in the area `deblocal`,
`TestR_VULN_009_ADebianPackageIsMatchedByItsSourcePackageInTheReleaseOfItsSuite` (three package files of about 1 KiB, a few seconds), and
the sync's acceptance in `vulnsync`, which stores the stub's Debian record under its key. The other `vulnsync` tests sync `npm` and `NuGet`
only (`syncedEcosystems` of [env_test.go](../../test/integration/vulnsync/env_test.go)), so a new ecosystem adds no archive to them.

### RPM: an ecosystem per repository (ADR-714)

RPM's advisories come from three OSV ecosystems, `Rocky Linux`, `AlmaLinux` and `openSUSE`, and which one a repository's packages belong to
depends on its setting `rpm.distribution`, else on its upstream
([Q-RPM-85340](../spec/formats/rpm.md#q-rpm-85340--a-setting-names-the-distribution-of-an-rpm-repository), [Q-VULN-386](../spec/vulnerability-scanning.md#q-vuln-386--a-format-names-several-ecosystems-and-each-repository-is-matched-in-the-one-of-its-upstream)).

```mermaid
flowchart LR
  F["rpm.Format<br/>RepositoryEcosystems"] -->|"Ecosystems()"| W["wire_vuln_eval.go<br/>one evaluate.Ecosystem each"]
  F -->|"RepositoryEcosystem(class, url, document)"| S["repository snapshot<br/>VulnerabilityEcosystem()"]
  S --> E["evaluate: ecosystemFor(row)"]
  W --> E
```

| Where | What |
|---|---|
| [formats/vulnerability.go](../../internal/formats/vulnerability.go), [catalog.go](../../internal/formats/catalog/catalog.go) | `RepositoryEcosystems`; `Entry.Ecosystems`, `Entry.RepositoryEcosystem`, `Entry.EcosystemOf` ("" for a virtual, for a format without the adapter, and for a repository its format puts in none) |
| [rpm/vuln.go](../../internal/formats/rpm/vuln.go), [rpm/advisorykey](../../internal/formats/rpm/advisorykey/advisorykey.go) | The adapter; `EcosystemOf`: a repository is what `rpm.distribution` names, else a remote of `dl.rockylinux.org` is `Rocky Linux`, of `repo.almalinux.org` `AlmaLinux`, of openSUSE's download hosts `openSUSE`, anything else none; an entry of `Rocky Linux:9` is stored under `9/<name>`, a stored `<EVR>` is keyed by the major release its release names (`Major`: `.el9_4` is 9, a module build's `.module+el8…` and `.module_el8…` are 8); an openSUSE package is keyed by the release its path names (`Leap 15.6/<name>`), without its epoch. `AdapterOf` gives Rocky Linux an adapter of its own, whose order reads a record's one-digit epoch as the package's two-digit one (`AlignEpoch`, [Q-RPM-100050](../spec/formats/rpm.md#q-rpm-100050--a-rocky-linux-records-one-digit-epoch-is-read-as-the-packages-two-digit-one)); the evaluation takes it, the import the format's. Rocky Linux's and AlmaLinux's adapters are a `match.ExactFix`: a build a record names as fixed is not affected by that record's other entries (`fixedBy` of [engine.go](../../internal/vuln/evaluate/engine.go), [Q-RPM-100060](../spec/formats/rpm.md#q-rpm-100060--a-module-build-is-compared-with-every-record-of-its-name-and-a-build-a-record-names-as-fixed-is-fixed-by-it)) |
| [vuln/settings.go](../../internal/vuln/settings.go) `InNamed` | A repository whose settings name its ecosystem: `auto` acts as `always` |
| [match.go](../../internal/vuln/match/match.go) `BinariesAdapter`, [record.go](../../internal/vuln/osv/record.go) `binaryEntries` | openSUSE's entries name a source package and list its binaries: the import stores one entry per binary, repeats removed before the bound of a record's entries ([ADR-922](../decisions.md#adr-922--the-format-contract-gains-the-binaries-an-advisorys-entry-lists)) |
| [match.go](../../internal/vuln/match/match.go) `NoticeAdapter`, [record.go](../../internal/vuln/osv/record.go) `isNotice` | A record the adapter calls a notice is stored without entries: AlmaLinux's `ALBA-` and `ALEA-` that name no CVE ([Q-RPM-100120](../spec/formats/rpm.md#q-rpm-100120--an-almalinux-bug-fix-or-enhancement-record-counts-only-when-it-names-a-cve)) |
| [evaluate/engine.go](../../internal/vuln/evaluate/engine.go) `ecosystemFor`, `perRepository` | A format's ecosystems by name; `Ecosystem.Repositories` says which repositories one of them matches (nil: all). A rescan of a per-repository format resolves the repository's findings of its other ecosystems first (`resolveRepo`, `VulnResolveRepoFindingsOutside`, Q-VULN-387) |
| [evaluate/keys_rpm.go](../../internal/vuln/evaluate/keys_rpm.go) `RPMKeys`, `OpenSUSEKeys` | Versions keyed by `advisorykey.KeyOf`, openSUSE's by `KeyIn` with the paths of their files (`VulnRPMVersionFacts`); the miss reads the `<EVR>` with its epoch from the row of the asked path in `rpm_remote_packages` (`VulnRPMMissAt` of [vuln_rpm.sql](../../internal/meta/postgres/queries/vuln_rpm.sql); without a path `VulnRPMMissVersions`), else from the file name (Q-RPM-83, Q-RPM-9830) |
| [report/release.go](../../internal/vuln/report/release.go) `rpmReleases`, `rpmUnreleased` | `no_release` of an RPM or a repository that names no release the complete data has an entry of, from [store/rpm.go](../../internal/vuln/store/rpm.go) `RPMHolderFiles` and `RPMRepositoryPlaces` and one question per ecosystem (`ReleasesWithEntries`, Q-RPM-13860) |
| [wire_vuln_eval.go](../../internal/app/wire_vuln_eval.go), [wire_vuln_sync.go](../../internal/app/wire_vuln_sync.go) | One `evaluate.Ecosystem` per name of `Ecosystems()` with its `Keys` and `Repositories`; the sync maps every name to the format's adapter |

Tests: `TestR_RPM_027_*` of [rpm/vuln_test.go](../../internal/formats/rpm/vuln_test.go) against four real records, three of them trimmed (milliseconds),
`TestR_VULN_009_AFormatOfSeveralEcosystemsMatchesEachRepositoryInTheOneOfItsUpstream` (evaluate) and
`TestR_VULN_009_RPMIsScannedInTheEcosystemOfEachRepository` (app); in `vulnfindings`
`TestR_VULN_009_AnRPMRemoteOfRockyLinuxIsMatchedAgainstItsMajorRelease` and
`TestR_VULN_009_AnRPMRemoteOfOpenSUSEIsMatchedInTheReleaseOfItsPaths` (rows inserted directly, 1 s and 3 s), and the stub's three records
in the sync's acceptance.

### apk: the branch in the key (Q-APK-65)

Alpine's advisories are one ecosystem, `Alpine`, whose entries name a source package in a branch (`Alpine:v3.25`, `proftpd`); the key is
`<branch>/<origin>`, spelled by one leaf, [formats/apk/advisorykey](../../internal/formats/apk/advisorykey/advisorykey.go) (`BranchOf`,
`KeyOf`, `Released`, `EcosystemOfUpstream`), as Debian's ([R-APK-023](../spec/formats/alpine.md#r-apk-023--advisories-from-osvs-alpine)).

| Where | What |
|---|---|
| [apk/vuln.go](../../internal/formats/apk/vuln.go) | The adapter, `QualifiedAdapter`, and `RepositoryEcosystems` only so that a remote of `openwrt.org` is in none |
| [evaluate/keys_apk.go](../../internal/vuln/evaluate/keys_apk.go) `AlpineKeys` | A version's live files keyed by the branch of the remote's upstream URL's path and the file's directory, and the file's origin; `Stored` reads the packages of an origin; the miss reads the upstream index's rows, and is `Provisional` where the row of the asked directory names no origin (Q-APK-11880) |
| [store/apk.go](../../internal/vuln/store/apk.go), [vuln_apk.sql](../../internal/meta/postgres/queries/vuln_apk.sql) | One statement each: a version's files (`VulnApkVersionFacts`), the packages of origins (`VulnApkStoredNames`, index `apk_packages_origin`), a miss's index rows with their origin (`VulnApkMissFacts`, `apk_remote_entries.origin` of migration 00307), the directories of a grade's holders and of repositories (`VulnApkHolderFacts`, `VulnApkRepositoryDirs`) |
| [report/release.go](../../internal/vuln/report/release.go) | `no_release` of an apk version or repository whose directories name no branch the complete data has an entry of, beside Debian's: `apkBranches` asks [store/api.go](../../internal/vuln/store/api.go) `ReleasesWithEntries` for the branches the directories name, one index probe each (Q-APK-11840); while the data is not complete the form decides |

Tests: `TestR_APK_023_…` and `TestR_VULN_009_ApkRangesAreEvaluatedInApksOrder` of [apk/vuln_test.go](../../internal/formats/apk/vuln_test.go) and
[advisorykey_test.go](../../internal/formats/apk/advisorykey/advisorykey_test.go) against one trimmed real record (milliseconds),
`TestR_VULN_009_ApkIsScannedInAlpineButARemoteOfOpenWrt` (app); integration `TestR_APK_023_APackageIsMatchedByItsOriginInTheBranchOfItsPath`
(`apklocal`, four packages of about 575 bytes, about 1 s) and `TestR_VULN_015_AnApkRemoteMissIsMatchedByTheOriginAndBranchOfItsIndexRow`
(`vulnfindings`, rows inserted directly, about 2 s); the stub's record in the sync's acceptance.

### Schema

| File | What |
|---|---|
| [00035_vulnerabilities.sql](../../internal/meta/postgres/migrations/00035_vulnerabilities.sql) | the eight tables exactly as the spec page has them (`vuln_source_state`, `vuln_advisory`, `vuln_affected`, `vuln_pending_evaluation`, `vuln_kev`, `vuln_claimed_match`, `vuln_finding`, `vuln_finding_event`), plus `vuln_advisory.cwe_ids` and the quoted column `"references"` (Q-VULN-24), and the epoch row of `vuln_data` |
| [00036_vulnerabilities_packages_name.sql](../../internal/meta/postgres/migrations/00036_vulnerabilities_packages_name.sql) | `CREATE INDEX CONCURRENTLY packages_name ON packages (name)`, a step of its own (R-HA-018, Q-VULN-24) |
| [00038_vulnerability_sync_fixes.sql](../../internal/meta/postgres/migrations/00038_vulnerability_sync_fixes.sql) | the sync's fixes (Q-VULN-62, Q-VULN-63): the table `vuln_sync_touched`, the nullable `vuln_advisory.own_*` columns (a record's own severity) and `vuln_source_state.adapter_version`; all additive |
| [tables_vuln.go](../../internal/meta/postgres/tables_vuln.go) | export classes (`vuln_finding` and `vuln_finding_event` data, the other six transient; `vuln_sync_touched` of the sync is transient too, in tables_vuln_sync.go) and the revision column `vuln_finding.revision`; the package `meta/postgres` is linked by every binary, so [cmd/quader/registry.go](../../cmd/quader/registry.go) needs no line |

Tested by [TestVulnMigration](../../test/integration/postgres/vuln_test.go) (classes, steps, the seeded area, the constraints, the cascade).

#### Queries

One sqlc file per work package in [internal/meta/postgres/queries](../../internal/meta/postgres/queries), so that no two packages edit one file:
`vuln_sync.sql` (A), `vuln_evaluate.sql` (B), `vuln_enforce.sql` (C), `vuln_audits.sql` (D), `vuln_api.sql` (E: triage and report), `vuln_ops.sql` (G). The wrappers are
`internal/vuln/store/<package>.go`. Plain Go types only (no `pgtype`): COALESCE nullable columns. Run `make generate` and commit the generated `q/vuln_*.sql.go`.
The change to `GetLiveItem` of [files.sql](../../internal/meta/postgres/queries/files.sql) (the lateral join) is C's, a contract change of a shared file.

### API

Every operation of R-VULN-011, R-VULN-020 and R-VULN-021 is in [api/openapi.yaml](../../api/openapi.yaml) (tag `vulnerabilities`, between `# >>> M4b vulnerabilities` markers in the tags, the
paths, the responses and the schemas), with its `x-quader-permission` (R-VULN-019, Q-VULN-27): the reads of findings, summary, trend and export are
`authenticated: true` and narrowed per finding in SQL by the handler; the package views and the advisory are `public: true`, pass the anonymous gate first
(`vulnPublicReport`) and are narrowed by the same read scope, and for the anonymous subject `report.Caller.Anonymous` narrows every statement to the open
statuses and answers the public state of a check (`Scope.forCaller`, `publicVersion`, `publicGrade`; Q-VULN-280, Q-VULN-281); the status changes need `vulnerabilities:triage` (and `read` on the finding, checked in the handler, `404` otherwise); the sources need
`settings:read`; the claimed-name matches `repositories:read-config`; the rescan is `manage` on the repository. The repository document has the member `vulnerabilities`
(`VulnerabilitySettings`), `GET /system/info` the block `vulnerabilityData` (`VulnerabilityDataFacts`, not required), and `TaskRunRequest` documents `acceptShrink`.

| Operation | Path | Package |
|---|---|---|
| `listVulnerabilityFindings`, `exportVulnerabilityFindings` | `GET /vulnerabilities/findings`, `…/findings/export` | E |
| `getVulnerabilityFinding`, `updateVulnerabilityFinding` (merge patch, `If-Match`), `setVulnerabilityFindingsStatus` | `…/findings/{id}`, `POST …/findings/set-status` | E |
| `getVulnerabilityAdvisory` | `GET /vulnerabilities/advisories/{ecosystem}/{id}` | E |
| `getVulnerabilitySummary`, `getVulnerabilityTrend` | `GET /vulnerabilities/summary`, `…/trend` | E |
| `listVulnerabilitySources`, `listClaimedNameMatches` | `GET /vulnerabilities/sources`, `…/claimed-name-matches` | E |
| `getVulnerabilityDatabase` | `GET /vulnerabilities/database`, public: today's database of the image scanning (R-VULN-052), `Service.TodaysDatabase` over `VulnImageDBGet` | E |
| `getPackageVersionVulnerabilities`, `getPackageVulnerabilities` | `GET /packages/{packageId}/versions/{version}/vulnerabilities`, `…/{packageId}/vulnerabilities` | E |
| `rescanRepositoryVulnerabilities` | `POST /projects/{projectKey}/repositories/{repoKey}/vulnerabilities/rescan` (`202` with the job, `409`) | E (the job: B) |
| `vulnerabilityData` of `getSystemInfo` | `Facts` of [handlers.go](../../internal/api/v1/handlers.go) | G |

The generated interface is implemented by the `vulnerabilities*_api.go` files of [internal/api/v1](../../internal/api/v1) (they replaced the 503 stubs of Q-VULN-25); a replica that has not wired the scanning still answers 503 (`VulnServices` zero). The filters of the list are the document's query parameters, the sorts its `sort` enum; the permission narrowing in SQL is E's design.

### The grade of a version (R-VULN-038, R-VULN-039)

A version is shown as a grade, S to E or N/A, as the owner's cogpit grades an image. The server decides it and the UI words it
([Q-VULN-157](../spec/vulnerability-scanning.md#q-vuln-157--the-server-grades-and-the-clients-phrase-the-grade)).

| Where | What |
|---|---|
| [grade.go](../../internal/vuln/report/grade.go) | `GradeOf(counts, endOfLife, evaluated)`, `EndOfLife` (`os` from an image's manifests, `runtime` from the verdict on what a package declares), the thresholds `GradeAMaxLow` (10) and `GradeDMaxCritical` (5), `Rank` (the order of R-VULN-038), `tally` (the open findings of a version in a repository by severity and the fixable ones among them, R-VULN-040), `gradeIn` (a version in one repository: N/A, without counts and fixable, unless `evaluated`; an image's end of life, OS and oldest scan from its manifests, a package's runtime verdict and data `syncedAt`), `worst` (several repositories, Q-VULN-155), `grades` (the core: holders, counts, scans, the evaluation per repository and name), which reads through `eachGrade` in parts of `gradePart` (1,000) holders, in their order, with the state of the data, the evaluations and the scanners' presence kept across the parts (`grading`), and `LatestGrades` (a page of the packages list, by `PackageListKey`) |
| [versions.go](../../internal/vuln/report/versions.go) | `Version` sets `RepositoryVersion.Grade` per repository from `versionCounts` (the counts, not the listed findings, which stop at 1,000 per repository); an anonymous caller's through `versionVia` and the cache, `VersionNow` never through it (a badge's read, and a request marked with `caller.WithKeptAnswer`, whose answer the Bastions' catalogue keeps); `Package` answers `VersionGrades` through `grades` |
| [anonymous_cache.go](../../internal/vuln/report/anonymous_cache.go) | The cache `vuln_anonymous_version_report` (Q-VULN-302): `anonymousKey` (the snapshot's revision, the version, the holders with `w` for one read whole), `load` (a key not kept is computed once for every concurrent caller, under `cache.Cache.Load`'s fill rule), `weighVersions` (the byte estimate of the 32 MiB bound), 10 s (`AnonymousVersionsTTL`); `Snapshot` reads the revision before the repositories |
| `queries/vuln_api.sql` | `VulnGradeHolders` (the readable repositories that hold `(name, version)` pairs, from `package_version_listing`, so a remote OCI tag counts) and `VulnGradeCounts` (open findings per repository, version and severity, and `fixable`, the ones with `fix_available`, Q-VULN-160); both take the pairs as two parallel arrays and the scope predicate of the other statements |
| `queries/vuln_image.sql` | `VulnImageGradeCounts` (a tag counts its manifest's and its index's children's findings, and the fixable ones among them) and `VulnImageGradeScans` (the manifests of many tags with state, OS and `os_eosl`, and the database and the analyser's version of each scan, R-VULN-051); they replaced `VulnImageTagCounts`, as the two above replaced `VulnPackageCounts` and `VulnPackageListCounts`. `VulnImageScanned` records `tool_version` (the analyser's version the detection's answer stated, `Detection.Analyser`) and `db_built_at` (the source row's watermark of the scan's digest, read in the statement, Q-VULN-292; migration 00154) |
| [vulnerabilities_views_api.go](../../internal/api/v1/vulnerabilities_views_api.go), [packages_api.go](../../internal/api/v1/packages_api.go) | `toGrade` maps `report.VersionGrade` to `VulnerabilityGrade`; `addVulnerabilityGrades` adds `vulnerabilityGrade` to a page of `GET /packages` with `include=vulnerabilities`, and leaves it out for an anonymous caller or on any failure |
| [web/src/app/shared/vulnerability/](../../web/src/app/shared/vulnerability/) | The shield, `<quader-grade>`, the severity bar and the card ([ui-style-guide.md](ui-style-guide.md#vulnerability-grade)); `grade-words.ts` words and orders a grade; `grade-details.ts` is the card of a grade's details (R-VULN-051), which `<quader-grade>` and the card open on hover, focus and tap, with today's database from `VulnerabilityDatabaseStore` ([core/vulnerability-database.ts](../../web/src/app/core/vulnerability-database.ts), R-VULN-052) |

**The order of the reads is written into the statements** ([Q-VULN-94670](../spec/vulnerability-scanning.md#q-vuln-94670--the-grades-of-a-package-are-read-1000-versions-at-a-time-each-tag-by-its-whole-key)).
The planner knows the average image of a table, not the one with thousands of tags, so a join by repository and name may read every tag of the
name per tag asked. `VulnImageGradeScans`, `VulnImageGradeCounts` and `VulnChartRuntimeNeeds` therefore take each step as
`CROSS JOIN LATERAL (… OFFSET 0)`, which PostgreSQL does not reorder: the tag's version by package and version, or a remote's entry by
`(repo_id, path, variant)`; the index's references by `(repo_id, name, manifest)`; each child by its digest. What to keep in mind when you
change them:

- The rules of the view `oci_remote_tags` (which tags of a remote count, R-OCI-036) stand in the three as checks per entry. A change of the view
  changes them too; `TestR_VULN_039_TheGradesOfAnImageReadItsTagsOnce` compares the three with the view.
- No join between two CTEs: both are estimated small. Whether a tag has a platform image is `bool_or(child) OVER (…)`, one sort.
- `images` holds a manifest once per tag and a finding names one manifest, so `count(*)` counts each finding once.
- `VulnGradeHolders` reads the listing in the same form per pair, over the view itself.

Tests: `TestR_VULN_038_*`, `TestR_VULN_039_*` in [grade_test.go](../../internal/vuln/report/grade_test.go) (every boundary, the order, an
image's end of life and OS); `TestR_VULN_020_R_VULN_039_PackageViews` in `test/integration/vulnapi` (the three operations with a
covered and a not-covered repository); `TestR_VULN_038_AnImageAtTheEndOfLifeOfItsOSGradesCAtBest` and the grade D of
`TestR_VULN_034_*` in `test/integration/vulnimage`; the UI's `grade-words.spec.ts` and `grade-components.spec.ts`. The waker of
`vuln-grade`: `TestR_UI_094_AWriteWakesTheGradeJobOncePerCommitAndReplica` and `TestR_UI_094_ACommitWithinTheDelayIsOwedAWakeAtItsEnd` of
[wire_vuln_grades_test.go](../../internal/app/wire_vuln_grades_test.go) (unit: one wake-up per committed transaction, none after a rollback,
one enqueue per replica within 5 s and one owed at their end, a retry after a failed enqueue).

### The end of life of a runtime (R-VULN-038, R-VULN-056)

A package version that cannot run on any supported release of the runtime it declares grades C at best, as an image on an OS at its end
of life ([Q-VULN-304](../spec/vulnerability-scanning.md#q-vuln-304--a-package-is-capped-when-it-cannot-run-on-any-supported-release-of-its-runtime)).
Three parts: the release lines of the source `eol`, what each version declares, and the verdict at read time.

```mermaid
flowchart LR
  E["endoflife.date<br/>/api/v1/products/full<br/>(or eol/products-full.json)"] -->|vuln-sync-eol| L[("runtime_eol_line")]
  X["publish, fill, describe"] -->|"extractor of the format"| N[("package_runtimes")]
  F["task describe (Fill)"] --> N
  L --> V["runtimeeol.Judge<br/>(the server's day)"]
  N --> V
  V --> G["VersionGrade.EndOfLife,<br/>Runtimes"]
  L -->|"ended set changed"| D[("package_grade_due")]
```

| Where | What |
|---|---|
| [internal/vuln/runtimeeol](../../internal/vuln/runtimeeol) | A leaf. `products()`, the table of the runtimes (`nodejs` node-semver loose, `dotnet` and `dotnetfx` target frameworks, `ansible-core` and `python` PEP 440, `kubernetes` a chart's `kubeVersion` in node-semver loose with the commas as spaces, `eclipse-temurin` (Java) a line's number as a target, `terraform` and `opentofu` a module's `required_version` in hashicorp/go-version, `ruby` a gem's `required_ruby_version` in RubyGems' requirement grammar, `php` a Composer version's `require.php` as Composer reads it, `debian` and `ubuntu` a suite by its codename) with the rule by which a declaration admits a line; `Judge` (a need is `supported`, `end_of_life` or `unknown`; a range wholly below its product's oldest line is `end_of_life` without a day, by each reader's ceiling (`goVersionCeiling` here, `Range.Below` of node-semver, `Below` of the two PEP 440 readers, of RubyGems' requirement and of Composer's constraint), Q-VULN-378; a line `Ended` without a day is not supported, Q-VULN-379; a version is at its end of life when every need is), `SuiteVerdict` and `SuiteCodename` (the release a Debian suite names, Q-VULN-340), `DotNetNeed` and `IsDotNetStandard` (which runtime a NuGet target needs), `Decode` (the document within its fixed bounds, the kept products only, each line with its codename) |
| [internal/formats/ansible/version/specifier.go](../../internal/formats/ansible/version/specifier.go) | `ParseSpecifier`, `Specifier.Contains`, `Specifier.Below` (its ceiling): a PEP 440 specifier set over release segments |
| [internal/packages/runtimes](../../internal/packages/runtimes) | `Need`, `Put` (marks a version read by `Reader`, then replaces its rows), `Fill` (the task describe's entry over each format's `Source`, which writes only a version whose mark it claims), `ProductsOf` and `Formats` (the formats that declare a runtime in `package_runtimes`), `FactProductsOf` (OCI: a chart's `kubeVersion`, read at every answer from its facts) |
| `Runtimes` and `RuntimeSource` of [formatdata/npm](../../internal/formatdata/npm/runtimes.go), [formatdata/nuget](../../internal/formatdata/nuget/runtimes.go), [formatdata/ansible](../../internal/formatdata/ansible/dependencies.go) | The extractors, called beside `dependents.Put` where the version's facts are written |
| [sync/eol.go](../../internal/vuln/sync/eol.go) | `RunEOL`, the job `vuln-sync-eol`: `If-None-Match` or the mirror file (neither while the stored lines lack a kept product, `RuntimeEOLStoredProducts`), `Decode`, `runtime_eol_line` replaced in one transaction, and `markEnded` on every run (the mode `off` too): the digest of the lines with whether each has ended today against `vuln_source_state.ended_digest`; a difference marks the packages of `RuntimeFormats` (npm, NuGet) due and wakes `vuln-grade` |
| [report/runtimes.go](../../internal/vuln/report/runtimes.go) | `judgements`: the needs of the holders (`VulnRuntimeNeeds`; for OCI `VulnChartRuntimeNeeds`, a chart's `kubeVersion` through the tag's manifest digest, a remote's tags included) and, when there are some, the lines of their products (`RuntimeEOLLines`), two statements per answer, judged with `s.now()` |
| `debIndex.State` of [app/wire_deb_api.go](../../internal/app/wire_deb_api.go) | The index state's `release` per suite: the lines of `debian` and `ubuntu` read once per answer when a suite's name can be a codename, `runtimeeol.SuiteVerdict` with the server's day |
| [00209_runtime_end_of_life.sql](../../internal/meta/postgres/migrations/00209_runtime_end_of_life.sql), [00218_runtime_eol_codename.sql](../../internal/meta/postgres/migrations/00218_runtime_eol_codename.sql), [00288_runtime_eol_ended.sql](../../internal/meta/postgres/migrations/00288_runtime_eol_ended.sql) | `runtime_eol_line` (with its `codename` since 00218, `ended` since 00288), `vuln_source_state.ended_digest`, `package_runtimes`, `package_runtime_reads`, the statement trigger that makes a package due when its versions' runtimes change |

A format added later whose versions declare a runtime: an extractor and its `RuntimeSource` in `internal/formatdata/<id>` with one unit
case, `Put` beside `dependents.Put`, its entry in `runtimeSources()` of `startRemoteDescribe`'s file (held by `TestR_VULN_038_EveryFormatThatDeclaresRuntimesHasItsSource`), its row in `runtimes.declarations` and in
`TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed` ([formats/all](../../internal/formats/all/runtimes_test.go)); a runtime
the table does not know adds its row to `runtimeeol.products` and one case of `TestR_VULN_038_TheVerdictOnARuntime`.

Tests: `internal/vuln/runtimeeol` (the verdict table, a module's two needs, a day that passes, the NuGet targets, the document's bounds; milliseconds, a 6 KB
cut of the real document), the three extractors' cases, `TestR_VULN_038_APackageAtItsRuntimesEndOfLifeGradesCAtBest` (report),
`TestR_VULN_056_*` in `test/integration/vulnsync` (import, `304`, a day that passes, the mirror), and
`TestR_VULN_038_ARuntimeAtItsEndOfLifeCapsTheGrade` in `test/integration/vulnapi` (three npm publishes).

### The exploit probability (R-VULN-030)

An operator option, off by default (Q-VULN-21). The scores stay in a table of their own and are read when a finding is listed
([Q-VULN-372](../spec/vulnerability-scanning.md#q-vuln-372--epss-scores-are-stored-per-cve-and-read-when-a-finding-is-listed)).

```mermaid
flowchart LR
  F["epss_scores-current.csv.gz<br/>(or epss/… of the mirror)"] -->|"vuln-sync-epss<br/>DecodeEPSS"| E[("vuln_epss<br/>vuln_epss_file")]
  E -->|"lateral ep / es:<br/>max over the alias group's CVEs<br/>and upstream CVEs"| Q["VulnFindingsList,<br/>VulnFindingsCount"]
  Q --> A["list, detail, export<br/>+ epssSource"]
```

| Where | What |
|---|---|
| [osv/epss.go](../../internal/vuln/osv/epss.go) | `DecodeEPSS`: gzip or plain CSV, the comment with the model and the day, the header, rows of 1/100,000 (`EPSSScale`) within the fixed bounds; `EPSSSource` and `EPSSAttribution`, here and not in the frozen `advisory` package |
| [sync/epss.go](../../internal/vuln/sync/epss.go) | `RunEPSS`, the job `vuln-sync-epss`: `If-None-Match` or the mirror file, the tables replaced in one transaction; with the source off `clearEPSS` |
| [vuln_api.sql](../../internal/meta/postgres/queries/vuln_api.sql) | `VulnFindingsList`: the lateral `ep` (the filter and the sort, only when one asks for it, `epss_rows`) and `es` (the page's rows, `epss_on`); the branches `epss` of the keyset, whose key `epss_k` puts a malicious finding above every score (Q-VULN-375) |
| [report/epss.go](../../internal/vuln/report/epss.go) | `EPSSOn`, `EPSS`: the source with its attribution, model and day |
| [vulnerabilities_api.go](../../internal/api/v1/vulnerabilities_api.go) | `epssFrom` (400 while off), `withEPSS`, `toEPSSSource`, `findingListPage`; the detail skips the `304` while the source is on |

Tests: `TestR_VULN_030_DecodeEPSS` (milliseconds), `TestR_VULN_030_TheFilterAndTheSortByTheScore` (`internal/api/v1`), `TestR_VULN_030_*`
in `test/integration/vulnsync` (the stub's file of a few hundred bytes: import, `304`, a refused file, the source off, the mirror) and in
`test/integration/vulnapi` (the alias maximum, the filter, both sorts, the export, a replica with the source off, a record's upstream CVE).

### The stored grade and the sort by grade (Q-UI-373)

The package list sorts by grade on the server over the whole list. A grade is computed per request, so the sort reads a stored one:
each package row keeps the rank of its newest version's grade in its repository, and the version it is of (migration 00194).

```mermaid
flowchart LR
  W["write of a finding, an image scan,<br/>a version (statement triggers)"] --> D[("package_grade_due<br/>(repository, name)")]
  I["vuln-evaluate after an import,<br/>vuln-rescan"] -->|"every package of the<br/>scanned formats"| D
  K["commit, removal, finding write<br/>(gradeWaker, at most every 5 s;<br/>a write within them at their end)"] -->|wake| J["vuln-grade"]
  D --> J
  J -->|"NewestOf + eachGrade,<br/>500 pairs a round"| P[("packages.grade_rank,<br/>grade_version")]
  P --> L["GET /packages?sort=-grade"]
```

| Where | What |
|---|---|
| [00194_package_grades.sql](../../internal/meta/postgres/migrations/00194_package_grades.sql) | `packages.grade_rank`, `grade_version`; `package_grade_due` (no unique key: a writer never waits for another); the statement triggers of `vuln_finding` (status, severity), `vuln_image_scan` (state, `os_eosl`) and `package_versions` |
| [stored.go](../../internal/vuln/report/stored.go) | `RunGrades`, the job: reads the pairs in id order, the newest version of each row (`view.NewestOf` over `view.SystemScope`), its grade in its repository (`eachGrade`, the core `grades` folds), and writes rank and version and deletes the pairs in one transaction (`store.StoreGrades`); with the scanning off it stores no grade |
| [wire_vuln_grades.go](../../internal/app/wire_vuln_grades.go) | `gradeWaker` (after the commit, at most once per replica every 5 s; a commit within the 5 s is owed one wake at their end, since the job that waits may have read before it, Q-ARCH-1391), `gradeHooks` (commit and removal), `gradesFollow` (the evaluation's and the triage's writes of findings), the kind `vuln-grade` (queue `default`, coalesce; wakes itself while pairs are left), `markDue` after every `vuln-evaluate` and `vuln-rescan` |
| `queries/package_view.sql` | `PackageViewList` with `sort=grade`: `grade_key` is the worst stored rank of a holder whose `grade_version` is the package's latest visible version, else the key that sorts it last in the order's direction; the cursor carries it. The latest passes over a build cache and a commit tag (Q-OCI-357) |
| [catalogue/grade.go](../../internal/bastion/catalogue/grade.go) | The Bastion's copy of `Rank` over the summary's `vulnerabilityGrade`; `TestR_UI_094_TheBastionRanksAGradeAsTheMainInstallation` holds the two equal |

A version the caller may not read never orders a row: its rank counts only where its version is the latest one the caller sees. A row
whose newest version changed sorts last until the job ran, seconds later. Measured once on 2026-12-03 on the integration stack with
100,000 npm packages of one version each, 1,000 of them with findings, a page of 50: `sort=name` 0.05 s, `updatedAt` 0.20 s, `grade` and
`-grade` 0.34 s; the job graded the 101,000 pairs in 9 to 66 s on the first run (every row written, the machine shared with other
builds) and in 4.1 to 4.9 s when every package was due again and nothing changed; marking every package due took 0.15 s.

Tests: `TestR_UI_094_SortingByGradeCoversTheWholeList` in `test/integration/vulnapi` (1,004 packages, the worst past the first 1,000 by
name, across pages; a narrowed reader; a package not graded yet; a finding of an import moves its package after `vuln-evaluate` ran);
`TestR_UI_094_TheBastionSortsByGradeOverTheWholeIndex` in `internal/bastion/catalogue`.

### Configuration, coordination, audit, metrics, errors

| Where | What |
|---|---|
| [config/vulnerabilities.go](../../internal/config/vulnerabilities.go) | the section `vulnerabilities` exactly as R-VULN-025 with its defaults and `doc` tags, `EffectiveEcosystems()`, `VulnerabilityEcosystems()` (the fixed list `npm`, `NuGet`; A reads the format registry through the catalog when it can, and then deletes the list); refusals: `max_shrink` outside 0 to 1, an ecosystem without an adapter, `mode: repository` without `repository`, a base URL that is not https (the key is named), `epss` other than `off`. The four tasks are in the default of `maintenance.tasks` ([maintenance.go](../../internal/config/maintenance.go)), and [vuln.TaskDefaults](../../internal/vuln/jobs.go) holds the same schedules (a test holds them equal). The three sync kinds are on the queue `vuln` (`vuln.QueueVuln`, one slot, `jobs.workers.vuln`), `vuln-evaluate` and `vuln-rescan` on `default`, `vuln-findings-retention` on `maintenance` (Q-ARCH-296) |
| [cluster/areas.go](../../internal/cluster/areas.go) | the change area `vuln_data` (owner R-VULN-027, payload `vuln.DataChange{ecosystem, epoch}`, version 1); the caches `vuln_source_state` (A, safety TTL 60 s) and `vuln_nuget_page` (D) are registered by their owners, their names are `vuln.CacheSourceState` and `vuln.CacheNuGetPage` |
| [app/wire_vuln.go](../../internal/app/wire_vuln.go) and its parts | the step `wireVuln` (area `vuln`, every role, listed after `ci`); see [Composition root](#composition-root) |
| [audit/events_vuln.go](../../internal/audit/events_vuln.go) | the six events of R-VULN-024 with schemas (`vulnerability.finding.status_changed`, `.reopened`, `vulnerability.download_blocked`, `.claimed_name_match`, `.source.failed`, `.source.imported`) and `vulnerability.advisory.kind_changed` of Q-VULN-61; the two finding events carry the journal flag with an optional entry, written when a change sets a block, and the feed of [bastionmain/feed.go](../../internal/bastionmain/feed.go) maps that entry to a `content` entry (Q-VULN-48, R-BAS-015) |
| [errs/codes.go](../../internal/errs/codes.go) | `>>> M4b vulnerabilities`: `vulnerability_blocked`, `vulnerability_data_missing`, `vulnerability_data_unavailable`, `finding_not_confirmed`, `finding_resolved`, `status_not_settable`, `export_too_large`, `vulnerability_weakening_refused` (Q-VULN-69), and the codes of a failed sync run `archive_too_large`, `archive_digest_mismatch`, `archive_limit`, `too_many_invalid_records`, `shrink_refused`, `mirror_repository_invalid`, and of a run that ended before its sync `sync_lease_lost`, `sync_panicked`, `sync_cancelled`, `sync_interrupted` (Q-VULN-80) (`egress_denied` and the upstream codes exist) |
| [authz](../../internal/authz/authz.go) | the capability `vulnerabilities:triage` for `admin`, `auditor` and `security-admin`, a system scope item ([vulnerabilities_triage_test.go](../../internal/authz/vulnerabilities_triage_test.go) pins the role sets; Q-VULN-27) |
| [observability/labels.go](../../internal/observability/labels.go), [vuln/metrics](../../internal/vuln/metrics/metrics.go) | the allowed labels gain `ecosystem` and `severity`; the twelve families of R-VULN-024 are defined once, the counters by `metrics.New`, the five gauges read from PostgreSQL by `GaugeDescs` (registered by G as a database gauge source, aggregated with max) |

## Composition root

[wire_vuln.go](../../internal/app/wire_vuln.go) is the area: `vulnArea` (the ports, the metrics, the enforcer), `wireVuln`, `vulnArea.hooks`, `registerVulnJobs`. The parts are files of their own:
[wire_vuln_sync.go](../../internal/app/wire_vuln_sync.go) (the sync service, the adapters, the kinds `vuln-sync-*`), [wire_vuln_eval.go](../../internal/app/wire_vuln_eval.go) (the evaluation and its kinds),
[wire_vuln_audits.go](../../internal/app/wire_vuln_audits.go) (the `Advisories` port, the page cache, `hostPorts`), [wire_vuln_api.go](../../internal/app/wire_vuln_api.go) (the API services).

The order in `wireVuln` is the dependency order, and it is what makes `Options.Vuln` (`VulnOverride`, tests only) work:

1. the metrics;
2. the data state: on a role that runs jobs (`Subsystems.JobLoops`: `worker`, `all`) the sync service, whose `States()` is the state; on a `web` replica only `vsync.NewStates`, the reader, because a web replica
   never runs a sync (R-ARCH-001). `App.VulnStates()` returns it on every role; `App.VulnSync()` is nil on a `web` replica;
3. the override of the state, **before** anything takes it, so that the evaluation and the enforcer see the replacement;
4. the evaluation over the state, then the override of the evaluator;
5. the client audits (`Advisories`, `Pages`, `localAudits`);
6. the database gauges;
7. the enforcer over the ports above.

`vulnArea.enabled` is `vulnerabilities.enabled`; `hostPorts` hands it to the Host as `VulnPorts.Enabled`.

**The data state** ([sync/states.go](../../internal/vuln/sync/states.go)). `States.State(ecosystem)` answers from the registered cache `vuln_source_state` (area `vuln_data`, safety TTL 60 s). A miss starts one refill per
ecosystem that every concurrent caller joins (single flight); a caller waits at most 250 ms when the replica already holds a state, then answers with the last state while the refill goes on; a failed read is not
retried within one second. The last state is a row of the per-replica state table of R-ARCH-032 (Q-VULN-72, H-501). The enforcement reads it only when it decides
([enforce.go](../../internal/vuln/enforce/enforce.go) `verdict`): `onMissingData: block` and no blocking finding.

## Work packages

| Package | Builds | Files it owns |
|---|---|---|
| **S** test advisory source | the HTTPS double of R-VULN-029: fixture archives, change files, single records, the KEV catalog, the runtimes' end-of-life data (`EOLPath`, `SetEOL`), `ETag`, `304`, a `Range` switch and the faults | `test/osvstub/**`, `deploy/dev/osvstub.yaml`, the switch in `deploy/dev/e2e.sh` |
| **A** advisory data | R-VULN-003 to R-VULN-008, the validation of R-VULN-025 against the registry; `States` | `internal/vuln/osv/**`, `internal/vuln/sync/**`, `internal/vuln/store/sync.go`, `queries/vuln_sync.sql`, `wire_vuln_sync.go`, the manual page of the sources |
| **B** matching and findings | R-VULN-009 to R-VULN-014: the adapters, the corpus, the evaluation, the lifecycle, claimed-name matches, the retention; the `Evaluator` | `internal/vuln/match/affects.go` and its tests and `testdata`, `internal/vuln/evaluate/**`, `internal/vuln/store/evaluate.go`, `queries/vuln_evaluate.sql`, `internal/formats/npm/vuln.go`, `internal/formats/nuget/vuln.go`, the `WP-B` blocks of `wire_vuln.go`, the repository hook for the rescan |
| **C** enforcement | R-VULN-015, R-VULN-016: the lateral join, `items.Live` with `VulnBlock`, the verdict in `formathost` and `files`, the refusal in the formats' shapes, the remote miss | `queries/vuln_enforce.sql`, `GetLiveItem` of `queries/files.sql`, `internal/items` (the lookup), `internal/files` and `internal/formathost` (the verdict after `ServeCheck`), the refusal renderers of `internal/formats/npm/errors.go` and `internal/formats/nuget/errors.go`, `internal/proxy` and its caller (the miss), `wireFiles` and `wireProxyEngine` (they take `vulnArea`) |
| **D** client audits | R-VULN-017, R-VULN-018: npm's `local` audit mode, NuGet's `VulnerabilityInfo` page and the cache `vuln_nuget_page`; the `Advisories` port | `queries/vuln_audits.sql`, `internal/vuln/store/audits.go`, `internal/formats/npm/handlers_audit.go`, the NuGet vulnerability handlers and documents, the `WP-D` block of `wire_vuln.go` |
| **E** API and triage | R-VULN-013, R-VULN-019 to R-VULN-021 | `internal/vuln/triage/**`, `internal/vuln/report/**`, `queries/vuln_api.sql`, `internal/vuln/store/api.go`, `internal/api/v1/vuln_api.go` (replaces the stubs), the journal flag of the two finding events |
| **F** UI | R-VULN-022, R-VULN-023 | `web/**` (the section, the package tab, the repository form) |
| **G** operations | R-VULN-024, R-VULN-026 to R-VULN-028, the chart and the security pages | `queries/vuln_ops.sql`, the gauges and the `vulnerabilityData` facts, `deploy/helm/**` (the alerts, the spool check), `docs/security/` pages, the manual pages of operations |
| **H** end-to-end | R-VULN-029's integration and e2e tiers | `test/integration/vuln/**`, `test/e2e/**` (the scanning's tests) |

Order: S, A and B in parallel first (B tests against fixtures until A's data exists), then C and D (both need B's adapters), E after B, F after E's document (it already has the types), G
throughout, H last. A and B meet at `advisory`, `match` and the tables; C at the policy and `Verdict`; D at `Advisories`; E at `report` over C's `blocked` rule (`Policy.BlockReasonOf`).

### Per-package sections

Each work package adds its section here, in the shape of [ci-federation.md](ci-federation.md): Files, what the others rely on, contract changes, tests. Numbers it may use: Q-VULN 28 to 29 (S), 30 to 34 (A), 35 to 39 (B), 40 to 43 (C),
44 to 47 (D), 48 to 51 (E), 52 to 54 (F), 55 to 58 (G), 59 to 60 (H), 72 to 73 (the contract, the enforcement path and the wiring of the fix wave); H-numbers 477 to 479 (A), 480 to 482 (B), 483 to 485 (C), 486 to 487 (D), 488 to 489 (E), 490 (F), 491 to 493 (G), 494 (H), 501 (the data state).

### A · Advisory data (R-VULN-003 to R-VULN-008, the sync half of R-VULN-024, R-VULN-026 and R-VULN-027)

Files: [internal/vuln/osv](../../internal/vuln/osv) (record decode, validation, severity, the KEV catalog), [internal/vuln/sync](../../internal/vuln/sync) (the three sync jobs online and
offline, the guards, the checkpoint, `States`), [internal/vuln/store/sync.go](../../internal/vuln/store/sync.go) over [queries/vuln_sync.sql](../../internal/meta/postgres/queries/vuln_sync.sql),
[internal/app/wire_vuln_sync.go](../../internal/app/wire_vuln_sync.go). The sync takes the adapters of the registered formats, as production does; the tests of [test/integration/vulnsync](../../test/integration/vulnsync)
run with them and with no worker on the default queue, so that the jobs of the evaluation stay queued and the tests see what the sync leaves for it.

The decisions are [Q-VULN-30 to Q-VULN-34](../spec/vulnerability-scanning.md#q-vuln-30--a-full-sync-validates-before-it-writes-in-two-passes) and
[Q-VULN-61 to Q-VULN-63](../spec/vulnerability-scanning.md#q-vuln-61--a-withdrawn-record-never-leads-an-alias-group-and-a-change-of-a-groups-kind-is-an-audit-event), the gaps
[H-309, H-40, H-495 and H-496](../security/vulnerability-scanning.md#what-this-does-not-cover), the operator's page is [the manual](../manual/security/vulnerability-sources.md).

How a run is built, in the order the code runs it:

| Step | Where | What holds |
|---|---|---|
| Recover | [archive.go](../../internal/vuln/sync/archive.go) `recoverTouched`, called by `syncOne` | Names left in `vuln_sync_touched` by a run that did not end are recomputed first; on a `complete` ecosystem the epoch is raised and `vuln-evaluate` enqueued (Q-VULN-62) |
| Choose full or incremental | [run.go](../../internal/vuln/sync/run.go) `syncOne`, `adapterStale` | A stale `adapter_version` (below `match.AdapterVersion`) forces a full run with no `If-None-Match`, no digest skip and, in mode `repository`, no skip by the item's digest (Q-VULN-63); raise the constant in [match/adapter_version.go](../../internal/vuln/match/adapter_version.go) when an adapter changes what it stores, and every constant when the decoder does |
| Batches | `batchEnds`, `writeChunk`, `fetchApply` | At most `BatchSize` records and `BatchBytes` of record bytes; the cut is a function of the archive's metadata, so a checkpoint's index means the same batch after a resume. `commitBatch` writes records, the queue and the touched names in one transaction |
| Bounds of one entry | [archive.go](../../internal/vuln/sync/archive.go) `scanArchive`, `readRecord`, `streamEntry`; [osv/stream.go](../../internal/vuln/osv/stream.go) `DecodeStream`; [formats/untrusted/zip.go](../../internal/formats/untrusted/zip.go) `ZipReader.CheckEntry` | Every `.json` entry is counted in `records`, then `CheckEntry` judges its declared size (`osv.MaxStream`, 256 MiB) and ratio (2048:1, above what deflate reaches, so inert for real data and a stop for a lying header) before a byte is inflated. An entry up to `max_record_size` is read whole; one above it goes through `DecodeStream`, which holds the names, the ranges and up to `max_record_size` of the listed versions (`Record.LeftOut` counts the rest), at most `maxStreamed` (4 GiB declared) of them in a pass (Q-VULN-16500). A crossed bound rejects the entry (counted in `rejected`, logged, scan goes on); a refusal of the reader, the archive total and a damaged entry end the run (`archiveError`, `archive_limit`). A rejected entry named `<id>.json` (`entryID`: valid id, no `/`, validation rejects included) is kept in `scanResult.kept`, and `scanResult.gone` leaves its stored row alone (Q-VULN-116, Q-VULN-117) |
| Incremental guards | [records.go](../../internal/vuln/sync/records.go) | The fetched body's `id` must be the requested one; a record older than the stored one, or the same one written by the current adapter version, is skipped (`fetchedNotNewer`); a body above `max_record_size` is read on as a stream by `fetchLarge`, one at a time and with a time of its own; a rest that does not arrive rejects the record and not the run. `fetchStream` requests 8 at a time and `fetchApply` decodes each body as it arrives; the bytes of bodies that wait are counted by `byteGate` (`BatchBytes`); the bound is soft for a body without a declared length, which is counted only after it is read, so up to `FetchParallel` × (`max_record_size` + 1) bytes can be above it |
| Changed limit, older adapter rows | [archive.go](../../internal/vuln/sync/archive.go) `limitChanged`, `reportOlderAdapter`; migration 00053 | `vuln_source_state.record_limit` and `full_rejected` keep the limit and the rejected count of the last full sync; `limitChanged` skips the `ETag`/digest shortcuts and the incremental run when the configured limit differs and that sync rejected records, or left versions out of one. `vuln_advisory.adapter_version` is the version that wrote the row; the digest skip needs it to be current, and a full sync logs the rows of an older adapter that it kept (Q-VULN-122) |
| Rejection metrics | [service.go](../../internal/vuln/sync/service.go) `zeroRejected`; [metrics](../../internal/vuln/metrics/metrics.go) | `result="rejected"` (the bounds of one entry, and a record applied without some of its versions), `result="invalid"` (validation) and `result="rejected_malicious"` (`MAL-` records of either cause) of `quader_vuln_sync_records_total`, created at 0 for every configured ecosystem when the service is built (`New`) and added to by `rejectLog.finish`, which every full and incremental path defers; the alerts of [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl) read them |
| Transport errors | [fetch.go](../../internal/vuln/sync/fetch.go) `redacted` | A request's error is reduced to scheme and host before it reaches a problem or a job (Q-VULN-123) |
| Rejection log | [reject.go](../../internal/vuln/sync/reject.go) `rejectLog` | One `WARN` per rejected record (source, ecosystem, entry, id, size, limit, key or the rule), the first 100 per run and ecosystem, then one count line; a record applied without some of its versions has a message of its own, and one `INFO` line counts the records read as a stream; names are cut at 80 bytes and escaped (Q-VULN-119). Both paths share it: `scanArchive` for a full run, `incremental` for the change file (unparsable rows and invalid ids included) |
| Checkpoint identity | [archive.go](../../internal/vuln/sync/archive.go) `checkpoint.resumes` | A checkpoint is resumed only with the same ecosystem, ETag, `Cut` (`cutDigest`: the SHA-256 over the identifiers and digests of the records that passed the first pass and the batch ends) and `AdapterVersion` and at least one batch; the batches are cut from the records that pass the bounds, so any difference that moves a batch is another cut |
| Problem details | [archive.go](../../internal/vuln/sync/archive.go) `archiveError`, `invalidDetail`, `shrinkDetail`; [fetch.go](../../internal/vuln/sync/fetch.go) `archiveTooLarge` | `last_error.detail` names the measured value, the limit and the key (or "fixed"), and the entry; names are `%q`-quoted (Q-VULN-121) |
| Groups | [group.go](../../internal/vuln/sync/group.go) `finishGroups`, `recomputeGroups`, `writeGroup` | Names are read page by page from the table; one transaction per chunk writes the canonical identifiers (`canonicalOfRows`: never a withdrawn record while another exists), each record's decided severity from the `own_*` values of the group, the queue, and the audit event of a kind change (`recordKindChange`, not on the first import) |
| End | [finish.go](../../internal/vuln/sync/finish.go) | The final transaction saves the state with the adapter version and clears the ecosystem's touched names |

**Tests of the bounds of one entry.** Unit: [formats/untrusted/zip_entry_test.go](../../internal/formats/untrusted/zip_entry_test.go) (`CheckEntry` and `ReadEntry` agree, the declared-size cap, the overflow-safe ratio), [sync/archive_test.go](../../internal/vuln/sync/archive_test.go) (in-memory archives: size and ratio rejections, the name-derived identifier, a damaged entry, the log cap of 100, the problem details, the checkpoint identity), [sync/large_test.go](../../internal/vuln/sync/large_test.go) and [sync/records_test.go](../../internal/vuln/sync/records_test.go) (a record above the size, in the archive and fetched), [osv/stream_test.go](../../internal/vuln/osv/stream_test.go) (what a stream keeps, against `Decode` of the same record). Integration: [record_bounds_test.go](../../test/integration/vulnsync/record_bounds_test.go) builds the archive of the owner's job with `osvstub.Stub.Pad` (`MAL-2026-1234` at 1,148,610 bytes, two records at 560,000, 200 ordinary ones): applied under `max_record_size=1MiB` as under the default of 8 MiB; `Stub.Change` and `Stub.ListVersions` make the record that is rejected and the one that loses versions; the ratio case, the incremental case and the problem details of a truncated, an invalid and a shrinking archive.

**A statement timeout in the sync.** The job's `error` and the log carry `database_timeout: ... canceling statement due to statement timeout ... [statement: <sqlc query name>]` (the pool's tracer, [stmttag.go](../../internal/meta/postgres/stmttag.go)); the problem a client sees does not. To reproduce a failure of the nightly performance run (F-57) start a throwaway PostgreSQL of the image pinned as `INTEGRATION_POSTGRES_IMAGE` in [tools/versions.env](../../tools/versions.env) with the settings of [compose.yaml](../../test/integration/compose.yaml) and `-c log_min_duration_statement=200 -c shared_preload_libraries=auto_explain -c auto_explain.log_min_duration=500 -c auto_explain.log_analyze=on -c auto_explain.log_buffers=on`, point `QUADER_TEST_PG_DSN` of a copy of `.dev/integration/env` at it and run `TestR_VULN_028_PerformanceRun` (V-1 alone: `-run 'TestR_VULN_028_PerformanceRun/V-1'`). The database of the run is new, so no ANALYZE has seen it; `autovacuum=off` keeps it so, and `pg_stat_activity` names a statement that does not end. The CPU limit of the container did not matter (V-1 took 51 s with one CPU and 57 s with four): the test process is the bottleneck of a healthy import, a plan is the cause of an unhealthy one.

`vuln_pending_evaluation.enqueued_at` takes the time of the statement on every queueing (`VulnPendingAdd`), because the evaluation deletes a row only while it still holds the time it read. The columns `severity*`, `cvss_*` of `vuln_advisory` stay what every reader reads; a new reader of a record's own decision reads `own_*`.

### B · Matching and findings

Files: [internal/vuln/match/affects.go](../../internal/vuln/match/affects.go) (the OSV algorithm over a format's order), [internal/formats/npm/vuln.go](../../internal/formats/npm/vuln.go) and
[internal/formats/nuget/vuln.go](../../internal/formats/nuget/vuln.go) (the adapters), [internal/vuln/evaluate](../../internal/vuln/evaluate) (`engine.go` the evaluation of names and versions,
`lifecycle.go` the rules that need no database, `scope.go` the claims rule and the scope table of R-VULN-010, `evaluator.go` the port, `hooks.go` the item-store decorator and the repository hook,
`jobs.go` the three jobs), [internal/vuln/store/evaluate.go](../../internal/vuln/store/evaluate.go) over [queries/vuln_evaluate.sql](../../internal/meta/postgres/queries/vuln_evaluate.sql),
[internal/app/wire_vuln_eval.go](../../internal/app/wire_vuln_eval.go), [internal/tools/osvexpect](../../internal/tools/osvexpect) with `make osv-expected`.

- **One evaluation, three entries.** `run.evaluateNames` takes names, the stored versions to evaluate and the findings that exist; the commit hook passes one version, the jobs pass every stored version of a batch of
  names. It prepares the entries of a name once with `match.PrepareAll` (`nameAdvisories.prepare`, [below](#the-cost-of-a-name)), groups entries by canonical identifier (Q-VULN-35), and applies the lifecycle: insert, re-detect, reopen, refresh (`advisory_changed`), re-key, resolve. It resolves only
  when the ecosystem's data is complete (the commit path reads `States`, the jobs read PostgreSQL).
- <a id="the-cost-of-a-name"></a>**The cost of a name.** The entries of a name share one sorted order of the versions they list, built at the first version that an entry with a
  list holds neither by its text nor in a range (Q-VULN-2530). Measured once on 2026-12-26, best of three on a busy `darwin/arm64` machine, before and after that change:

  | Case | Maven | Composer | PyPI |
  |---|---|---|---|
  | One entry listing 10,000 versions, 5,000 stored ones listed by their text | 31 ms, now 30 ms | 39 ms, now 40 ms | 39 ms, now 39 ms |
  | The same, none listed by its text | 83 ms, now 183 ms | 96 ms, now 491 ms | 94 ms, now 491 ms |
  | 400 advisories listing 150 versions each, one stored version (a publish) | 0.3 ms, now 2.6 ms | 1.9 ms, now 6.5 ms | 2.1 ms, now 6.5 ms |
  | The same, 500 stored versions (a job) | 166 ms, now 133 ms | 1.13 s, now 0.70 s | 1.20 s, now 0.71 s |

- **The commit hook costs one round trip** (Q-VULN-82, Q-VULN-384). `Service.OnVersionCommitted` sends one `store.Eval.Pipeline` (`commitReads.steps`): the repository row, the item's version, the findings of the item's package, the state row, the affected entries of the item's package (`VulnFindingsOfRepoItem`, `VulnAffectedForItem`, `VulnClaimHoldersForItem` are the by-name statements with the package taken from `items.version_id`), one claim lookup per format of the ecosystem and `VulnClaimedMatchesForItem`, which inserts the claimed-name matches when a claim may make the name internal. The pipeline sends the statements of its steps as one pgx batch on the commit's transaction (`q.Pipeline`, [pipeline.go](../../internal/meta/postgres/q/pipeline.go)); the affected entries go to `run.affected`, the claims to `txClaims.prime`, the insert's answer to `run.claimed`. `run.recordClaimed` applies the claims rule and keeps the insert when it agrees (`claimedWrite.agrees`); a second round trip only prunes a stale match, or removes the inserted rows (`VulnDeleteClaimedMatches`) when the rule decides otherwise, as the evaluation does when it ends before the rule (scanning off, a companion file). The claims are the name's exact one and the manual ones, by an index each (Q-VULN-24480, [database.md](database.md#the-claims-that-can-cover-one-name-00396)). The insert's condition must stay wider than the rule (the prefilter of `VulnClaimHolders`, the pending auto claims of the transaction), never narrower: a name the rule makes internal and the insert passed over costs the second round trip. A statement added to the hook goes into the round it depends on, and a statement that needs another's answer is a second round: `TestR_VULN_011_TheCommitEvaluationCostsAFixedNumberOfStatements` counts the statements (7) and the round trips (1), `TestR_VULN_010_TheClaimedNameMatchesWrittenWithTheReadsAreTheRulesDecision` the matches, events and round trips of a first publish, a stale match and a name the rule does not cover, and `TestR_VULN_011_PipelineAnswersLikeTheStatementsOneByOne` compares the by-item statements with the by-name ones. `TestR_VULN_028_TheEvaluationCostsAPublishOneRoundTrip` counts the round trip for whole publish requests, in the two shapes of V-4 (Q-VULN-41210).
- **Hooks.** `evaluate.Hooks(inner, evaluator)` runs the evaluation after the format's `OnCommit` (a companion file of a version, not its lead item, is skipped, except a file a copy brought out of a remote into a version without an open finding: `joinsOwn`). Where a copy marks a stored version `fetched`, the pipeline's first statement raises the revision of the version's open findings (`packages.TakeMarkedFetched`, `VulnRaiseOpenFindings`, [Q-VULN-15570](../spec/vulnerability-scanning.md#q-vuln-15570--a-job-resolves-a-finding-only-while-its-version-holds-the-files-it-read-fetched-or-not)); any other copy runs the statements of a publish. It reads the findings of a removal's versions, resolved ones too, before the format's
  `OnItemsRemoved`, and after it resolves those that are open and whose version is not stored (Q-VULN-93710): a finding the evaluation job opened again meanwhile is among them. A removal and the job's insert wait for each other at the package's row, which the removal holds and the finding's `package_id` asks for ([Q-VULN-109880](../spec/vulnerability-scanning.md#q-vuln-109880--a-removal-reads-the-resolved-findings-of-its-versions-too-and-takes-no-further-lock)). `VulnRefreshFinding` moves a finding's link only to a version row that is stored. A job moves it only while the finding carries the revision it read (`f.Revision`, which a write of the same run raises): a finding another transaction wrote meanwhile keeps its link. A commit whose transaction holds the package of its version (`packages.Holds`: the format's writer takes the package's row in a publish, a copy and the fill of a version's file, and in a restore where the format's restore hook writes through it) moves the link whatever the revision (`run.refresh`). A fill that names no version, as a NuGet one whose content is no package, takes no package's row, and its refresh keeps to the revision. A lead in the trash can leads nothing (`VulnItemVersion`). `evaluate.NewRepositoryHook(queue)` is in `wireRepository`'s `MultiHooks` and enqueues `vuln-rescan` in the transaction of a change of `enabled`, `matchPublicAdvisories` or the upstream URL. The replay of `repository.narrowed` (R-REPO-061) enqueues the same job when it raises `enabled` or `matchPublicAdvisories`, through `jobs.EnqueueTx` with the declared kind `vuln.RescanKind`, which `wire_vuln_eval.go` registers (Q-HA-180, Q-ARCH-1392).
- **Jobs.** `vuln-evaluate` (coalescing) serves each full-evaluation request in `vuln_source_state.full_evaluation_requested_at` in batches of 1,000 package names with a checkpoint, clears the request in the
  last batch only when it still holds the value read at the start, then works off `vuln_pending_evaluation` in batches of 1,000 advisories; `vuln-rescan` (coalescing per repository: a change during a run waits as the one job behind it; arguments `{"repository": key, "repositoryId": n}`, the field names of the rescan endpoint) reads the
  repository row at its start and its end and runs again when the inputs differ; after the commit of each of their batches `lookAgain` ([look.go](../../internal/vuln/evaluate/look.go)) resolves, per repository under its packages' rows, the inserted and reopened findings whose version has left (`run.open` notes them where `evaluateBatch` collects them, [Q-VULN-15380](../spec/vulnerability-scanning.md#q-vuln-15380--a-job-looks-once-more-at-the-findings-it-inserted-or-opened-again)); a job that ends before the look leaves such a finding open, and its repeat does not look again; `vuln-findings-retention` deletes resolved findings past `resolved_retention`;
  `vuln-dismissal-expiry` (queue `maintenance`, exclusive, `13 * * * *`, registered in `wire_vuln_eval.go` with the triage service of the area) runs
  `triage.Service.ExpireDismissals` ([expiry.go](../../internal/vuln/triage/expiry.go), R-VULN-031): batches of 500 ended dismissals locked with
  `SKIP LOCKED` (`VulnDismissalsEndedLock`), each returned by `vuln.StatusAfterDismissal` through the evaluation's `VulnSetFindingStatus`, with the
  history row `reopened` (`dismissal_expired`) and `vulnerability.finding.reopened` in the reopen's shape (`block: set` and the journal entry when it
  blocks again). A re-detection after the end passed returns the same way (`redetected` reads `DismissalOver`, computed by `now()` in the statement).
- **The claims rule** is one exported value: `evaluate.ClaimRule{Claims, Repos}`. `Claim(ctx, format, name, fetched, repo)` counts the claims in effect in the
  repository of that id (its own, one it shares a virtual repository with: `ClaimIndex.SharesVirtual`, a global one; Q-VULN-402), none for a version with the mark `package_versions.fetched` (Q-VULN-9560, Q-VULN-78610), and serves the evaluation,
  the download gate and the report (`fetchedHolders` reads the marks of the versions whose name a claim covers, `VulnFetchedHolders`); `Claimant(ctx, format, name)` counts every holder of the installation, for the claimed-name matches; `InternalNames(ctx, format, repo, names)` and `ReachKey` count only the holders an audit
  through `repo` reaches (`Reach`: `repo` when local, its local members when virtual, none for a remote; Q-VULN-301) and serve the client audits through
  `evaluate.AuditRule` ([audit.go](../../internal/vuln/evaluate/audit.go)), which adds `HeldCopies`: the members that serve a name by `Routing.Route`, and one statement, `VulnCopiedVersions`. `Service.Claims()` returns it over the replica's claim index.
- **A change of a claim, or of where it is in effect, re-evaluates** ([claimreach.go](../../internal/repository/claimreach.go)). `queueClaimedNames` queues
  the advisories of the names the patterns cover (`QueueAdvisoriesOfClaimedNames` in [claims.sql](../../internal/meta/postgres/queries/claims.sql))
  and enqueues `vuln-evaluate` with a delay of 5 s, so the worker's claim index and snapshot have the change when the run decides the scope. Its callers:
  `reevaluateClaimed` (a manual claim, its scope), `reevaluateHolder` (`matchPublicAdvisories` to or from `always`), `finishDelete` (global claims), and
  `claimReachBefore` with `reevaluateReach` around every write of a member list (`saveVirtual`, `detachReferences`, `deleteNow`). A new path that writes
  `virtual_members` needs that pair. A first publish does not queue in its transaction: `writeAutoClaim` asks `OtherLocalStoresName` for a member of a
  virtual repository, `raiseAtCommit` enqueues the job `vuln-claimed-names` with the patterns that need it, and `RunClaimedNamesJob` calls
  `queueClaimedNames`.
  Where the ecosystem has `Keys`, the port `repository.ClaimKeys` ([claimkeys.go](../../internal/vuln/evaluate/claimkeys.go), wired in
  [wire_repository.go](../../internal/app/wire_repository.go)) replaces the claimed names by the key names of their stored versions, so an
  ecosystem that gets `Keys` needs nothing here (Q-VULN-32400).
- **The remote miss.** `Service.EvaluateMiss` returns the whole verdict (Q-VULN-38) and writes nothing. `Block.Provisional` says that the
  stored file may be judged otherwise; `GateMiss` hands it to the engine, which holds the fill (R-VULN-015). `Block.Assumed` says that the
  block rests on a version only the path's file name says (`MissKeys.Assumed`, an RPM no row names): `gate` refuses and counts nothing and
  answers provisional, unless the body is not stored (`Miss.Unstored`), where the block holds (Q-RPM-20100). A `HEAD` (`Miss.Head`) waits for
  no stored file: `versionUnknown`. A row's version is provisional where no digest holds the file to the row (`Miss.Unheld`).
- **The npm remote fill** records the version (Q-VULN-37) in the commit that caches the tarball, and the removal of a cached tarball deletes it: see
  [npm.md](npm.md#remote-fills-record-the-version). No other path gives a cached file a version (Q-VULN-67).
- **Kind, merge, re-key.** `VulnAffectedForNames` returns the kind of the record the entry belongs to; `matchVersion` makes a match malicious when a record of the group whose entry affects the
  version is (Q-VULN-65). `apply` takes the findings of a version in id order, re-keys a finding whose advisory joined a group, resolved ones too, and `merge`s it into the finding of the new identifier when
  there is one: the stronger status (`strength`: blocked, confirmed, needs_triage, dismissed; a resolved finding counts as its status before), the history moved (`MergeInto`), the audit event
  `vulnerability.finding.status_changed` with `block` when the version's block changes. `EvaluateMiss` reads the findings by the group's identifier (`RekeyTargets`) and lets the strongest finding decide.
- **Conditional writes.** `upsert` inserts with `RETURNING id` and reads the finding by identity when it exists; `run.transition` is the one place that changes a status for the evaluation: a conditional
  `UPDATE … WHERE status = $read AND revision = $read`, three attempts with a re-read, then the change no longer applies. `run.resolve` resolves at the
  revision the run read, and only a finding that links no stored version or the version of the run with the mark `fetched` the run read (`VulnResolveFindings`); for a finding it leaves, a job notes the name in `run.again` and `evaluateBatch` reads the versions and
  findings of these names again and evaluates them, up to three times, while the commit hook and an image read the finding alone again
  ([Q-VULN-15540](../spec/vulnerability-scanning.md#q-vuln-15540--a-job-evaluates-a-name-again-when-a-finding-it-would-resolve-was-written-meanwhile)). `run.mergeInto` deletes the merged finding at its revision. A new write of the
  evaluation by a finding's id takes the revision its decision was made on. `VulnSetFindingStatus` keeps the triage comment unless the finding leaves `dismissed`.
- **History.** A bare `modified` is `VulnTouchFindingModified` (no revision, no event); `redetectedEvent` takes back a `resolved` event of reason `version_removed` younger than `flapWindow` (one hour) and writes
  `redetected` once (Q-VULN-66).
- **Cost of a commit.** `OnVersionCommitted` reads six statements (`RepositoryInputs`, `ItemVersion`, `FindingsOfRepoNames`, `DataComplete`, `AffectedForNames`, `ClaimHolders`), a seventh for an internal name (the prune of claimed matches, which
  the single-version run skips for a name that is not internal); `TestR_VULN_011_TheCommitEvaluationCostsAFixedNumberOfStatements` counts them with `postgres.WithQueryTracer`.
- **The commit takes no second connection.** The commit holds a pool connection, and concurrent commits that wait for one row lock hold the others, so nothing the hook reads may load through the pool: not the
  repository snapshot, not the claim index, not the state cache (`TestR_NUGET_006_ConcurrentPushesOfOneVersion`, `TestR_VULN_011_TenPublishesOfOneVersionWithDifferentBuildsDoNotStarveTheCommit`). The hook reads the repository row
  (`viewInTx`), the data state and the claims in its transaction. The claims come from `txClaims` ([txclaims.go](../../internal/vuln/evaluate/txclaims.go)), a `HolderIndex` over `Eval.ClaimHolders` (the claims of the format's
  local repositories that can cover the name, with the holder's document and whether it shares a virtual repository with the committed version's, one statement per name) matched by `repository.MatchClaims` (the order and pattern semantics of the claim index); `ClaimRule` stays the one rule
  (Q-VULN-70) and takes the holder from the index instead of the snapshot. The jobs keep the replica's index: a worker's batch does not wait on a row lock.
- **Queue and rescan.** `vuln-evaluate` reads and deletes only the queued advisories of the ecosystems the build has an adapter for; `vuln-rescan`'s checkpoint carries the repository and its inputs
  (`fingerprint`) and the job resumes at the cursor while they are unchanged.

Migration [00037_vulnerabilities_finding_indexes.sql](../../internal/meta/postgres/migrations/00037_vulnerabilities_finding_indexes.sql): `vuln_finding (version_id)`, `(package_id)`, a partial `(resolved_at)`
(Q-VULN-64). Contract changes: `vuln.CommittedVersion` gains `RepoKey`; `wireVuln` takes `repositoryArea` and `virtualArea`; `wireRepository` adds the scanning's hook; the Makefile gains `osv-expected`.

Tests: unit ([evaluate_test.go](../../internal/vuln/evaluate/evaluate_test.go), the table tests and the corpus tests `vuln_test.go` and `vuln_corpus_test.go` of both formats; the corpus compares with
[osv-scanner-expected.json](../../internal/vuln/match/testdata/osv-scanner-expected.json), frozen by osv-scanner v2.7.0 in offline mode, `make osv-expected`), integration
([test/integration/vulnfindings](../../test/integration/vulnfindings), [remote_vuln_test.go](../../test/integration/npm/remote_vuln_test.go)). Not reachable in this tier: the object-store GET counters (the
evaluation reads no blob; the test versions have none), the restore hook (no trash can), the metric of a failed audit.

### C · Enforcement

The download block of [R-VULN-015](../spec/vulnerability-scanning.md#r-vuln-015--download-blocking) and [R-VULN-016](../spec/vulnerability-scanning.md#r-vuln-016--refusals-in-the-protocols-shapes).
Decisions: [Q-VULN-40 to Q-VULN-43](../spec/vulnerability-scanning.md#q-vuln-40--the-download-policy-rides-in-the-item-lookups-repository-reference-and-the-block-is-read-by-that-one-statement).
The security view, with the gaps H-484 and H-485, is [security/vulnerability-scanning.md](../security/vulnerability-scanning.md).

**The flow of one download.** The route that serves a stored item resolves the policy of the repository the item is read in from the replica's
snapshot (`repository.Repository.VulnerabilityPolicy`, through `enforce.Enforcer.PolicyOf`) and puts it in the `items.RepoRef` of the lookup.
`GetLiveItem` (the function `live_item`, [00282_live_item_by_part.sql](../../internal/meta/postgres/migrations/00282_live_item_by_part.sql)) reads the finding of R-VULN-015 in a statement of its own when `enforce` is set,
with `block_malicious` as a parameter, and returns `items.version_id` and the row; [items.Item](../../internal/items/item.go) carries `VersionID`, `Block`
(a `vuln.BlockRow`) and the `Policy` it was read with. The serving function then calls `Enforcer.Decide` (which is `vuln.Verdict` over the cached
`States`) and `Enforcer.Refuse` (count, audit, error). A lookup whose reference carries no policy reads no block, so every other reader of
`Live` is unchanged.

| Where | File | What |
|---|---|---|
| the lookup | [read.go](../../internal/items/read.go), [item.go](../../internal/items/item.go), [items.go](../../internal/items/items.go) | `RepoRef.Vuln`, `Item.VersionID/Block/Policy` |
| the format routes, the remote hit, the cache view, every virtual tier | [formathost/enforce.go](../../internal/formathost/enforce.go), [ingest.go](../../internal/formathost/ingest.go) | `Host.liveRef` (policy by the item's own repository key, through `Options.Repos`), `Host.refuseBlocked` in `itemStore.Serve` after `ServeCheck`; a `403` is no tier miss, so the virtual walk ends |
| `/files/` | [files/download.go](../../internal/files/download.go) | `Service.Stat`, after `ServeCheck` |
| the remote engine | [proxy/artifact.go](../../internal/proxy/artifact.go) | `Engine.liveRef` for `serveStored` and `Cached`; the miss gate `Enforcer.GateMiss` between `mayFill` and the HEAD or the fetch |
| the decision and the refusal | [vuln/enforce](../../internal/vuln/enforce/enforce.go) | `PolicyOf`, `Decide`, `Refuse`, `GateMiss`; the text, the extensions `advisory` and `findingId`, `Cache-Control: no-store`, the metric, the audit event with its one-minute dedup in the replica's memory |
| the name and the mark `fetched` of a refused version | [vuln/store/enforce.go](../../internal/vuln/store/enforce.go), [queries/vuln_enforce.sql](../../internal/meta/postgres/queries/vuln_enforce.sql) | `VersionNames`, read when a download is refused (and kept for a minute), never on a served one |
| the wiring | [app/wire_vuln.go](../../internal/app/wire_vuln.go) (the enforcer, built last), `wireFiles`, `wireProxyEngine`, `wireFormatHost` | `vulnArea.enforcer`; the three consumers take the area |

**The missing-data rule is scoped by the repository (C6, Q-VULN-75).** `Enforcer.PolicyOf` fills `vuln.Policy.Covered` through `enforce.Options.Covered`,
which [app/wire_vuln.go](../../internal/app/wire_vuln.go) wires to `evaluate.RepositoryCovered` ([scope.go](../../internal/vuln/evaluate/scope.go): the
repository-level part of `scopeOf`, no query), and `Enforcer.verdict` applies `onMissingData: block` to a covered policy only, so a remote with a non-public
upstream is served on the miss and on the stored download alike. A policy built by hand must set `Covered`. What the installation does not
import is not covered either ([Q-VULN-344](../spec/vulnerability-scanning.md#q-vuln-344--an-ecosystem-the-installation-does-not-import-is-not-covered-by-a-reason-of-its-own)):
`vulnArea.imports` is one `vuln.Imports`, `sources.osv.ecosystems` and `images.enabled` as the replica read them at its start, and its
`Imported(ecosystem)` decides for every reader:

| Reader | Field | What it decides |
|---|---|---|
| the gate | `enforce.Options.Imports` | `PolicyOf`'s `Covered`: no missing-data refusal on a pull, a miss or a stored item |
| the report | `report.Config.Imports` | `coverOf`: `off_installation` for images, `ecosystem_not_imported` for a package's ecosystem |
| the evaluation | `evaluate.Options.Imports` | `EvaluateMiss` drops a missing-data block, `Covers` answers false |

In a local repository with `auto` the claims
decide by name: `PolicyOf` sets `ClaimFormat` (`Options.NameDecides`, wired to `evaluate.NameDecides`), and `Decide` lifts a missing-data block when
`Options.Internal` (`evaluate.ClaimRule.Claim`) finds the version internal in the policy's `ClaimRepository`; its name and mark are read only on that path.

The refusal needs no code in a format: the npm and NuGet `WriteError` and the problem writer render kind, code, text and headers of an `errs`
error already, so the npm body, the NuGet line and the problem details of R-VULN-016 are one error.

**What the others rely on.** `vulnArea.enforcer` (nil-safe: a nil `*Enforcer` resolves no policy and refuses nothing); `items.Item.Block` and
`Item.VersionID` for any reader of the lookup; `enforce.Enforcer.GateMiss` for a further remote path that fetches an artifact. The API's `blocked`
and `blockReason` use `Policy.BlockReasonOf`, which `Verdict` uses too. The enforcer resolves a repository as unscanned unless the replica has a
`States` (`sync.States`) and the repository's format has the adapter (npm and NuGet).

**Contract changes.** (1) `GetLiveItem` of `files.sql` (the lateral join, `version_id`; its parameters and row type changed, so the generated
`files.sql.go` did too); (2) `items.RepoRef` gains `Vuln` and `items.Item` gains `VersionID`, `Block` and `Policy` (the lookup's contract, not a
file of the list above); (3) `app.Options.Vuln` (`app.VulnOverride`) replaces the `States` and `Evaluator` ports in tests, and the
integration harness passes it (`testenv.ReplicaOptions.Vuln`); (4) `wireFiles`, `wireProxyEngine` take `vulnArea`, `formathost.Options` gains
`Enforce` and `Repos`, `files.Options` and `proxy.Options` gain `Enforce`; (5) `wireVuln` builds the enforcer last, over the ports above.

**The query budget.** R-ARCH-027 budgets one query for a local download and one for a remote hit, and a download meets it
([download-statements.md](download-statements.md)). The scanning adds none:
[querycount_test.go](../../test/integration/vulnblock/querycount_test.go) counts the statements a download runs
by its request ID (`testenv.RequestTransactions`, Q-ARCH-700), on a replica that scans and one that does not, in one database, and requires the same statements per download and
one `GetLiveItem`. Before the serve check's rows joined the item lookup a local download ran `GetLiveItem` and the format's serve check (2 statements) and a remote hit `ProxyEntryGet`,
`GetLiveItem` and `NPMRemoteTarballFacts` twice (4), with the scanning or without it; the item lookup now reads the serve check's rows and the cache entry too.

**Tests.** Unit: [enforce_test.go](../../internal/vuln/enforce/enforce_test.go) (the verdict, the text, the dedup, the report mode, the miss
gate). Integration, in [test/integration/vulnblock](../../test/integration/vulnblock/) (`make test-integration`; findings inserted directly, the
`States` and `Evaluator` ports faked through `app.Options.Vuln`, every test with Valkey unreachable unless it asks for it): the npm tarball,
`/files/`, the remote hit, the cache view, the virtual tiers, the remote miss without an upstream request, `onMissingData`, the
report mode, the dedup, the installation switch, the dismissal on a second replica (with Valkey), and the statement counts. Every format's
answer to both refusals in its declared error shape is check 17 of the conformance kit
([formats.md](formats.md#conformance-kit), `TestR_VULN_016_KitCheck17RefusalsOfTheVulnerabilityBlock`). Not reached at this
tier: the client runs (`npm install`, `npm ci`, `dotnet restore -v n`) and a NuGet remote repository, which are the end-to-end wave's; the
text on an endpoint with exposure rules is not asserted.

### D · Client audits (R-VULN-017, R-VULN-018)

What a client's audit reads of the scanning: npm's `local` mode of the bulk endpoint and NuGet's `VulnerabilityInfo/6.7.0`. Decisions:
[Q-VULN-44 to Q-VULN-47](../spec/vulnerability-scanning.md#q-vuln-44--how-the-format-learns-the-installations-default-for-the-audit-modes-and-what-an-explicit-mode-means-on-a-class);
the security view is [security/vulnerability-scanning.md](../security/vulnerability-scanning.md).

| Part | What it does |
|---|---|
| `npm.audit.mode` | `auditModeOf` ([handlers_audit_local.go](../../internal/formats/npm/handlers_audit_local.go)) resolves the mode: `local` needs `Enabled()` (else it answers like `disabled`), `forward` and `disabled` stand, no mode is the installation's default (`LocalByDefault()`). `local` is a value of the enum, no boolean beside it ([Q-ARCH-341](../spec/architecture.md#q-arch-341--code-shaped-only-by-the-compatibility-rules-is-cleaned-up-the-cluster-minimum-version-stays)) |
| bounds of the local audit | `checkLocalBounds`: 500 versions per name, 200,000 in all, `413 npm_too_large`; `match.Prepare` normalizes and sorts the ranges of an entry once; `store.Audits.ForNames` reads through the runner's read-only `Read` with a cap of `store.MaxAuditRows` entries; the context is checked in `renderLocalAudit` ([Q-VULN-71](../spec/vulnerability-scanning.md)) |
| NuGet on a hidden view | `vulnRefusedOn` ([vuln_documents.go](../../internal/formats/nuget/vuln_documents.go)): the cache view and an endpoint with exposure rules neither list nor serve the resource |

### E · API and triage

Files: [internal/vuln/report](../../internal/vuln/report) (the read side), [internal/vuln/triage](../../internal/vuln/triage) (the status changes,
and in `journal_replay.go` the replay of a download block from the revocation journal: the finding by ID, then by identity, else created, in the shape both download gates read, Q-VULN-114, Q-VULN-131),
[internal/vuln/store/api.go](../../internal/vuln/store/api.go) and [queries/vuln_api.sql](../../internal/meta/postgres/queries/vuln_api.sql) (the statements),
[vulnerabilities_api.go](../../internal/api/v1/vulnerabilities_api.go), [vulnerabilities_views_api.go](../../internal/api/v1/vulnerabilities_views_api.go) (the handlers, the rescan,
the `vulnerabilityData` block of `GET /system/info`), [wire_vuln_api.go](../../internal/app/wire_vuln_api.go) (the step `vuln-api`, which takes `vulnArea` for the
advisories port), tests in [test/integration/vulnapi](../../test/integration/vulnapi) and next to the packages.
How it works:
| Part | What it does |
|---|---|
| `report.Service.Scope` / `PackageScope` | classifies the physical repositories with `authz.ReadScope`; a repository read whole goes to the statements as `whole` (its numeric ID), the versions read in part as `rows` (`repositoryId\x1fname\x1fversion`, built by `store.RowEntry`), decided once per distinct version; the package views load the stored versions of the package as candidates ([Q-VULN-50](../spec/vulnerability-scanning.md)); then `withhold` adds what a request's examination keeps from a caller who does not decide on a remote (`rc.WithheldReader`, Q-VULN-374) as `withheld_rows` (`store.RowEntry`, each stored spelling of the version, so the statements compare exactly and fold no case in SQL, R-HA-013; an image's withheld tags and the manifests no delivered tag holds, `Withheld.ContentOf`) and `withheld_packages`, which every scoped statement excludes, and drops those versions from the holders; the packages a global claim refuses the remote join `withheld_packages` (`withholdClaimed` of [withhold.go](../../internal/vuln/report/withhold.go), over the package view's `RefusedNamesOf`, Q-VULN-51170) |
| `queries/vuln_api.sql` | the filter block is generated into `VulnFindingsList` and `VulnFindingsCount` (the same text); the sort key is `(k_num, k_txt, id)` compared bytewise, so the cursor is `[k_num, k_txt, id]`. `VulnFindingsList` is `WITH base AS NOT MATERIALIZED (filter)` and ten branches, one per sort and direction, each ordering by the expression of an index of [00039](../../internal/meta/postgres/migrations/00039_vulnerabilities_list_indexes.sql) and comparing the cursor against it ([Q-VULN-68](../spec/vulnerability-scanning.md)); a new sort is a branch and an index. `package` also matches the lowercased filter value for NuGet. `blocked`/`blockReason` filters take the repositories' policy as arrays of repository IDs (`enabled_repos`, `malicious_repos`). Every repository set that enters a statement (`whole`, `repos`, `keys`, the policy arrays and the leading part of each `rows` and `package_rows` entry) is a list of repository IDs compared with `f.repo_id` (`p.repo_id` in the package view); the candidate and pair statements return `repo_id`, the finding rows return `repo_id` next to the qualified name `repo_key` of the answer, and Go keeps its topology keyed by ID (Q-VULN-112: `view.Topology`, `report.Snapshot.Topo`; `Topology.ID` and `Topology.IDs` look a name up once per request, `Topology.Name` renders it, no row is parsed into a name). See [Repositories as IDs in the statements](#repositories-as-ids-in-the-statements-r-vuln-028) |
| one scope function | `report.evaluation` calls `evaluate.ScopeOf` ([scope.go](../../internal/vuln/evaluate/scope.go)) with `Options.Rule` (the `evaluate.ClaimRule` of the audits); `ClaimedMatches` asks `Claimant` of it for the holder ([Q-VULN-70](../spec/vulnerability-scanning.md)) |
| one view of the source state | `store.ReadSources` is the one statement over `vuln_source_state`; `report.SourceViews` the one view, for `Sources`, the `vulnerabilityData` facts (`app/vuln_facts.go`) and the gauges |
| the repository filter | `Snapshot.ExpandFor(caller, keys)` expands a virtual repository only when the caller reads it, by the package view's `Topology.ExpandFor` |
| the project filter | `findingRepos` ([vulnerabilities_api.go](../../internal/api/v1/vulnerabilities_api.go)) turns `project` and `repository` into the physical repositories of the statement, as IDs (`findingRepoNames` is the name form; they intersect; an unknown or unreadable project is an empty set, never a 404); list, count, export, summary and trend share it |
| search by advisory | `advisory = '' OR f.id = ANY(ARRAY(the findings of the groups whose id is X or whose aliases or upstream CVEs contain X, through `vuln_finding_advisory`, UNION ALL the findings with canonical id X when no record is or aliases X, through `vuln_finding_advisory_key`))` ([Q-VULN-393](../spec/vulnerability-scanning.md#q-vuln-393--a-search-by-advisory-reads-the-ids-of-the-advisorys-findings-first-and-the-list-reads-them-by-the-primary-key)). The array is an initplan; `id = ANY` of it is a condition of the primary key, so every sort reads the advisory's findings and sorts them. The records the identifier names are a bitmap of `vuln_advisory_id` (00321), `vuln_advisory_aliases` and `vuln_advisory_upstream`; without the first the table was scanned twice per search. An `IN` under the `OR` stays a subplan tested on every row of the sort index's walk (Q-VULN-111's correction). `TestR_VULN_028_TheSearchesOfTheDashboardAtScale` bounds the searches by advisory, package and prefix and the export's count of an advisory at 1,000 of 100,000 findings and 1,000 of 5,000 advisory records |
| weakening a repository's member | `repository.Write.MayWeakenVulnerabilities` (set by `writeRepository` from `vulnerabilities:triage`) and `delegatedVulnerabilities` ([delegated.go](../../internal/repository/delegated.go)): `403 vulnerability_weakening_refused`; every weakening write adds `block: lifted` and `weakened` to `repository.updated` ([Q-VULN-69](../spec/vulnerability-scanning.md)) |
| block of a finding | `vuln.Verdict` over `Repository.VulnerabilityPolicy`, in every mode (Q-VULN-49); a version's verdict adds `missing_data` |
| `triage.Service.Apply` | locks the readable ids in id order, `vuln.CheckTransition`, history row, audit event with `block` set or lifted, journal entry on `set`; per-id results, one bulk id; the end of a dismissal (`Request.DismissedUntil`, `until` in the history and the event, R-VULN-031) |
| `triage.Service.ExpireDismissals` | the task `vuln-dismissal-expiry`: the ended dismissals back to their earlier status, in the reopen's shape (R-VULN-031). The area builds one triage service (`vulnArea.triage`, `wire_vuln.go`) that the API and the task share |
| trend | two aggregate queries (detections and resolutions per day and severity, days before the range summed into the day before) and a running sum in Go |
| search by a CVE | `q` that is one CVE identifier (`cveOf` in [store/api.go](../../internal/vuln/store/api.go), any case, blanks trimmed) is passed as `q_cve`: `VulnSearchRecords` adds the records whose upstream contains it, through the GIN index of `upstream`; other text passes `''` ([Q-VULN-392](../spec/vulnerability-scanning.md#q-vuln-392--the-upstream-cves-are-a-column-of-the-record-written-at-import)) |
| search by text | `readText` ([store/api.go](../../internal/vuln/store/api.go)) runs up to two statements before the list or the count ([Q-VULN-395](../spec/vulnerability-scanning.md#q-vuln-395--the-free-text-search-q-reads-the-records-and-then-the-findings-it-matches-through-trigram-indexes)). `VulnSearchRecords`: the records whose summary, identifier or an alias match `textfold.Pattern(q)`, through `vuln_advisory_text_trgm` ([00322](../../internal/meta/postgres/migrations/00322_vuln_text_search.sql)) and `q_trgm` (`trgmPattern`: the pattern without the Kelvin sign and the long s, which `vuln_trgm_fold` writes as `k` and `s`), at most `SearchRecords` + 1. `VulnSearchFindings`: the findings of the whole table that match the folded package name (`q_like`), the identifier (`q_trgm`) or those records (`q_ids`, `q_ecosystems`, `q_keys`), at most `SearchFindings` + 1. Up to 1,000 go to the statement as `q_found`, read by the primary key and sorted; more set `q_walk`, the parts as an `OR` the planner weighs against the walk. A text without three ASCII letters or digits in a row (`readsRecords`) or of more than 1,000 records keeps `q_each` as well: each finding the walk passes looks its record up by a scalar subquery, which PostgreSQL does not hash into a read of every record ([H-4378](../security/vulnerability-scanning.md#h-4378--a-search-text-without-three-ascii-letters-or-digits-in-a-row-or-matched-by-more-than-1000-advisory-records-tests-each-finding-of-the-scope)). `TestR_VULN_028_TheSearchesOfTheDashboardAtScale` bounds the rows of each `q` and of both statements |
| export | `Count` against `export.max_rows` first (`422 export_too_large` before any byte), then keyset pages of 500; `csvSafe` of the audit export; the export sets `Filter.Upstream`, so the lateral `up` of `VulnFindingsList` reads each row's upstream CVEs for the column `upstream`, which a page of the list leaves empty |
| rescan | enqueues `vuln-rescan` with `vuln.RescanArgs` under the dedup key `vuln.RescanKey`; `409` carries the running job; the kind is registered by work package B (`wire_vuln_eval.go`) |
Contract changes of E: `VulnerabilityVersionBlockReason` (`missing_data`) for the version report; `detailsHtml` on the advisory and `repository` on the source item
(Q-VULN-51); `vuln.RescanArgs` in `internal/vuln/jobs.go`; the journal flag with an optional entry on the two finding events and the two names in `audit` shared types
(Q-VULN-48); the `vuln-api` step in `steps.go` and the `Vuln` option of the API. The integration tests that touch a block or an evaluation state run with the adapters of the formats and the evaluation of work package B (a repository's ecosystem comes from them).
Tests: `TestR_VULN_013_*`, `TestR_VULN_019_*`, `TestR_VULN_020_*`, `TestR_VULN_021_*` in `test/integration/vulnapi` (the `@team-a/*` narrowing in list, counts, trend and
export, the auditor, the scoped service-account token, 412, the bulk results, the scatter paging with three replicas, the journal row). Not reached at this tier: the
`403` of an auditor on the download (the file service's) and the browser journeys. The rescan's `202` and `409` (`TestR_VULN_011_RescanAnswers202ThenTheRunningJobWith409`) and the evaluation states
(`TestR_VULN_001_TheEvaluationStatesOfAVersion`: `pending_data`, `evaluated`, `internal`, `not_covered`) run against the kind and the adapters of work package B; the findings of those tests are inserted by SQL, and the flow that has the
evaluation write them is [vulnflow](../../test/integration/vulnflow).

#### Repositories as IDs in the statements (R-VULN-028)

The statements first compared `(project.key || '/' || repositories.key) = ANY($names)`. The planner cannot move that predicate to
`vuln_finding.repo_id`: it is a filter on the join of findings, repositories and projects, evaluated for every finding that survives
the join, and it estimates its selectivity with the default. Measured on a scratch database with the schema of this tree and 20
projects with 25 repositories each (500), 9,000 packages, 100,000 package versions and 100,000 findings (the scale of R-VULN-028;
PostgreSQL 18 of the integration stack, no parallel workers, best of 5 executions, milliseconds; the statements are the
`base` filter of `VulnFindingsList` and the statements of the same names, with the arrays as constants):

| Statement | Caller | names | IDs |
|---|---|---|---|
| `VulnSummaryCounts` | admin, 500 whole | 58.0 | 52.5 |
| | owner, 25 whole | 57.3 | 4.2 |
| | grants, 2,000 rows + 500 package rows | 64.7 | 40.3 |
| `VulnFindingsList`, severity ascending, 51 rows | admin | 0.42 | 0.38 |
| | owner | 24.1 | 11.0 |
| | grants | 4.8 | 3.5 |
| `VulnFindingsList`, detectedAt descending, 51 rows | owner | 1.77 | 0.51 |
| `VulnFindingsCount` (cap 10,001) | admin | 5.9 | 5.3 |
| | owner | 62.9 | 3.9 |
| | grants | 71.0 | 45.4 |
| `VulnScopeCandidates` | 25 keys | 4.2 | 3.1 |
| | 500 keys | 30.0 | 18.7 |
| `PackageViewCandidates` | 25 keys | 8.0 | 6.5 |
| `PackageViewList` (the visible versions grouped by name) | admin | 182 | 162 |
| | owner | 69.7 | 39.9 |
| | grants | 67.1 | 37.2 |

The name form scans all 80,000 open findings and applies the filter in the join (`Rows Removed by Join Filter: 75990` for the owner of
25 repositories); the ID form reads the findings of the 25 repositories through the index that starts with `repo_id` and, for an admin,
costs the same. No case is worse. The first page of the list stays far below the 300 ms of V-7 in both forms at this scale; the ID form
is what keeps the narrow caller's cost proportional to what it may read. The topologies above the statements are keyed by the ID too ([Q-VULN-112](../spec/vulnerability-scanning.md)): `PackageViewCandidates`, `VulnScopeCandidates`, `VulnScopePackages` and `VulnPackageCandidates` return `repo_id` and no longer build the qualified text per row or join the project, and `report.build` / `view.Service.Scope` ask the decision point with `Topology.Name(id)`, a map lookup. `BastionVirtualClosure` keeps the names (0.3 ms: a handful of
names against 500 repositories, and the audit events it reads carry names). To reproduce, apply the migrations to an empty database, insert the projects, repositories, packages, versions and findings
in the proportions above and run `EXPLAIN (ANALYZE, BUFFERS)` on the statement with each predicate.

### F · The UI (R-VULN-022, R-VULN-023)

Q-VULN-52 to Q-VULN-54, H-490. The description of the screens, their files and specs is in [web-ui.md](web-ui.md#the-vulnerability-screens); the manual page is
[user/vulnerabilities.md](../manual/security/vulnerabilities.md) (registered in [internal/manual/manual.go](../../internal/manual/manual.go) and in the contents of
[docs/manual/README.md](../manual/README.md)); the security view is [security/vulnerability-scanning.md](../security/vulnerability-scanning.md).

- **Files.** `web/src/app/features/vulnerabilities/**`, `web/src/app/api/vulnerabilities-api.ts` (and its spec, and the fake in `api/testing/fakes-vulnerabilities.ts`),
  `core/http/problem-messages-vulnerability.ts`, `web/src/styles/_vulnerabilities.scss` and the severity tokens (`--quader-sev-*`, one scale with the bar since Q-UI-860), the tab, the badge column and the header of
  `features/packages/package-detail.*`, the links of `features/repositories/repository-list.html` and `repository-detail.html`, the route, navigation, help topic and provider blocks marked
  `>>> M4b vulnerabilities`, the German targets in `web/src/locale/messages.de.xlf`, and `web/e2e/vuln/**`.
- **What the others rely on.** The generated types of the contract commit (`schema.d.ts`, regenerated with `npm run generate:api`; the UI compiles against them). The UI reads only the
  API: no screen computes a count, a block or a status the API did not send. A replica that has not wired the scanning answers 503; the package page then shows no
  tab, no badge and no banner, and the report shows the error notice with its retry.
- **Contract changes.** None to the document. Two small additions to shared web code: `ReadOptions.accept` of `ApiClient` (the export asks for `text/csv`), and the trend's tokens
  with their pairs in `palette.spec.ts` (since Q-UI-860 the severity scale's `--quader-sev-*`). The manual page needed a line in `internal/manual/manual.go` (the contents are fixed there) and in `docs/manual/README.md`.
- **The security dashboard (Q-UI-130, Q-UI-165, R-UI-158, R-UI-159).** `/security` of the main area, under the side bar's second context title **Security audit** (after **Your work**, R-UI-168) for the holder of `content:metadata-read`, mounts the report, finding and advisory screens a second time through
  `security.routes.ts` and `VULN_CONTEXT` (links, the project as the link of each qualified repository name ([Q-UI-380](../spec/api-and-ui.md#q-ui-380--the-reports-list-fits-at-1440-px-the-project-is-the-link-of-the-qualified-name-and-fixed-in-gives-way-below-64-rem)), search); the `project` filter is the API's, a whole advisory identifier in the search is its `advisory` filter and any other text its `q`. Files: `vuln-context.ts`, `security.routes.ts`,
  `vulnerability-report.*`, `report-summary.ts`, `report-trend.ts`, the section in `core/navigation.ts`, the guard in `core/auth-guard.ts`, the topic in `core/help-topics.ts`, the
  manual page [user/security-dashboard.md](../manual/security/security-dashboard.md) (registered in `internal/manual/manual.go` and the contents of `docs/manual/README.md`), the integration tests
  `dashboard_test.go` and `search_scale_test.go` in `test/integration/vulnapi`, and the journey `web/e2e/vuln/16-security-dashboard.spec.ts`. Description in [web-ui.md](web-ui.md#the-vulnerability-screens).
- **Left to the e2e wave.** Running `web/e2e/vuln/15-vulnerabilities.spec.ts` in the scatter profile with the test advisory source and `QUADER_E2E_VULN=1` (and the Go harness that
  sets it), the acceptance criterion "the same journey across three `web` replicas with random distribution" (the journey asserts two replicas answered), and the browser tier's axe
  run of the German dark scheme on the vulnerability screens against a real backend (it was run against a mocked API, see web-ui.md).

### G · Operations

R-VULN-024 (the gauges, the alerts, the facts), R-VULN-026 (the restore), R-VULN-027 (nothing built: the page is documentation, the
state is the other packages'), R-VULN-028 (the performance run) and the chart's part of R-VULN-025. Decisions:
[Q-VULN-55 to Q-VULN-58](../spec/vulnerability-scanning.md#q-vuln-55--the-alerts-are-scoped-to-the-releases-namespace-and-the-stale-threshold-is-vulnerabilitiesstale_after);
gaps: H-491 and H-492 on [the security page](../security/vulnerability-scanning.md).


**Files**

| File | Responsibility |
|---|---|
| [queries/vuln_ops.sql](../../internal/meta/postgres/queries/vuln_ops.sql) | three read statements: `VulnOpsSourceStates` (the rows of `vuln_source_state`, `synced_at` as epoch seconds, 0 and `has_synced` false for none), `VulnOpsFindingCounts`, `VulnOpsClaimedMatchCounts` |
| [store/ops.go](../../internal/vuln/store/ops.go) | `SourceStates`, `FindingCounts`, `ClaimedMatchCounts` over a `Database` (a retrying `Read`, which `*postgres.DB` implements) |
| [store/gauges.go](../../internal/vuln/store/gauges.go) | `GaugeSource(db, expected, ecosystems)`: the `observability.GaugeSource` `vuln` over `vmetrics.GaugeDescs()`; `ExpectedSources(config)`; `gaugeMetrics`, the pure part |
| [app/wire_vuln.go](../../internal/app/wire_vuln.go), step 6 of `wireVuln` | `DBGauges().Add(store.GaugeSource(in.db, ...))` on every role, so every replica reports them and the aggregation is `max` |
| [app/vuln_facts.go](../../internal/app/vuln_facts.go) | the block `vulnerabilityData` of `GET /api/v1/system/info`: `vulnerabilityFacts` reads the table through the same `SourceStates`, `vulnFactsFrom` is the pure part. The field `VulnerabilityData` of `v1.Facts` ([handlers.go](../../internal/api/v1/handlers.go)) carries it; `configFacts` sets it when the database answers |
| [deploy/helm/quader/templates/prometheusrule.yaml](../../deploy/helm/quader/templates/prometheusrule.yaml), [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl), [tests/rules_test.yaml](../../deploy/helm/quader/tests/rules_test.yaml) | the three alerts and their promtool tests; see [helm-chart.md](helm-chart.md#the-prometheusrule) |
| [_validate.tpl](../../deploy/helm/quader/templates/_validate.tpl), [values.yaml](../../deploy/helm/quader/values.yaml), [values.schema.json](../../deploy/helm/quader/values.schema.json), [ci/monitoring.yaml](../../deploy/helm/quader/ci/monitoring.yaml) | the worker spool against `max_archive_size`, `metrics.prometheusRule.*`, the typed keys of `config.vulnerabilities` the chart reads |
| [test/integration/vulnrestore](../../test/integration/vulnrestore) | the restore tests and the gauge tests, below |
| [perf/vuln](../../perf/vuln), job `vuln-perf` of [performance.yml](../../.github/workflows/performance.yml) | the performance run, [perf/README.md](../../perf/README.md#the-vulnerability-scanning-run) |

**What the others rely on.** The gauge source is registered once per replica in `wireVuln` and reads the configuration captured at start
(`vcfg`), so a changed `vulnerabilities` section needs a restart like the rest of the configuration. The gauges and the facts read
`vuln_source_state` only through `store.SourceStates`; E's sources operation reads the same table and should agree with the facts on
`state`, `syncedAt` and `failures`. The facts' `stale` is `now - synced_at > stale_after` with the replica's clock, as `DataState.Stale`
is; it does not read A's cache, because the system information is a rare, bounded read and must not depend on the cache's `SafetyTTL`.

**Gauges.** Zero-filling (Q-VULN-56) is what makes `QuaderVulnerabilityDataStale` fire for a restored installation: the gauge carries
`source`/`ecosystem` for every configured source, 0 without a row. If the sync were to create the row of every configured
source at start-up, nothing would change: the value of a row without `synced_at` is 0 as well.

**Blocks the evaluation sets are journaled (F-74).** `vuln.NewBlockEntry` ([block_entry.go](../../internal/vuln/block_entry.go)) is the one builder of the
entry `{finding, repositoryId, repository, ecosystem, package, version, advisory, kind, severity, block: "set"}`; the triage (`triage.record`), the
reopen and the changes of [evaluate/blocks.go](../../internal/vuln/evaluate/blocks.go) all call it, and `readBlockEntry` in
[triage/journal_replay.go](../../internal/vuln/triage/journal_replay.go) reads every member strictly. In `evaluate`, `recordBlockSet` writes
`vulnerability.finding.status_changed` with `block: set` and the `cause` (`detected`, `kind_changed`, `redetected`, `merged`) in the run's
transaction (`r.tx`) when `setsBlock` says the finding blocks its version after the change and did not before; the call sites are `upsert` (first
insert, re-detection, kind change) and `merge` (`blockEvent`). The commit hook also reads `store.Eval.DataGate` (complete, and not synced since the
restore) in its round trip and sets `run.holdBlocked`: `apply` then brings a finding in the evicted shape (`isEvictedBlock`) back as blocked with
`redetectHeld`, and `missVerdict` counts the same shape through `holdsEvictedBlocks`. Every evaluation that can resolve a finding takes `canResolve` from `canResolveWith(gate)` (complete and synced since the restore); `run.journaled` makes a run record one block per finding. The replica's state cache carries the second fact as
`advisory.DataState.NotSyncedSinceRestore`, computed by `VulnStateList` from `vuln_source_state.synced_at` and `system_state.restored_at`, so a
miss costs no query for it. The replay writes the finding with `JournalVulnFindingInsert` and `JournalVulnFindingBlock`; the ecosystem of the
entry's repository is checked against `catalog.Default()`.

| Test | What it pins |
|---|---|
| `TestR_VULN_012_EveryEvaluationChangeThatSetsABlockIsJournaled` (unit) | which changes set a block under which policy, and the event and entry of each |
| `TestR_VULN_012_AMaliciousDetectionIsJournaledInItsTransaction`, `..._AnAdvisoryThatTurnsMaliciousIsJournaled`, `..._AMergeThatSetsABlockIsJournaled`, `..._ARedetectionThatSetsABlockIsJournaled` ([vulnfindings](../../test/integration/vulnfindings/journal_blocks_test.go)) | one outbox row and one audit event per change, none in a rolled-back transaction, none with `blockMalicious` off or in the mode report |
| `TestR_VULN_026_TheEntryOfEveryEvaluationProducerReplaysItsBlock` | the entries the producers wrote bring their findings back after the findings are deleted |
| `TestR_VULN_026_AnEvaluationBlockIsReplayedBeforeTheFirstSync` (vulnfindings and [backup](../../test/integration/backup/journal_vuln_replay_test.go)) | the created shapes, the 403 of a replayed stored version, the miss of a version that is not stored, the forged entry, the second replay |
| `TestR_VULN_013_AReplayedBlockOfAnEvictedVersionKeepsTheShapeTheMissReads` | the correction of Q-VULN-114: the replay leaves the evicted shape alone |
| `TestR_VULN_012_ACommitBeforeTheFirstSyncAfterARestoreRedetectsAnEvictedBlock`, `TestR_VULN_015_AMissAfterAPlatformRestoreCountsAnEvictedBlockUntilTheNextSync`, `TestR_VULN_015_TheStateRowSaysWhetherTheEcosystemSyncedSinceTheRestore` | Q-VULN-132 at the commit, at the miss and in the state row |
| `TestR_VULN_026_TheFirstSyncAfterTheRestoreReconcilesReplayedBlocks` ([vulnrestore](../../test/integration/vulnrestore/replayed_blocks_test.go)) | a block whose advisory affects the version stays, a forged one resolves after the first complete sync and its version downloads again |

**The restore test** ([restore_test.go](../../test/integration/vulnrestore/restore_test.go)) builds the state a restore leaves, by SQL
(`seedInstallation`): four versions published through a replica, the synced state of an earlier life (source state, advisories,
affected entries, a KEV row, a pending evaluation, a claimed match), three findings with their history (a dismissed one, a blocked one in
a second repository, an open malicious one), then `TRUNCATE` of the seven transient tables taken from the export registry
(`transientTables`), so a seventh transient table is emptied too. `snapshot` and `requireHeld` compare the statuses and require that the
history of every finding keeps its first events (an evaluation may add events, never change one).

| Test | Needs |
|---|---|
| `TestR_VULN_026_TheStateARestoreLeaves`: the classes of the thirteen tables, exported or not, the emulated state | nothing beyond the stack |
| `TestR_VULN_026_FailSafeBeforeTheFirstSync`: the facts say `empty`, the gauges show the source at 0 and the findings by status; the 403 answers and the 200 of the dismissed version; an evaluation job on a pending advisory that is not in `vuln_advisory` resolves nothing | the block check (C) for the downloads; the job kind `vuln-evaluate` and the fail-safe of R-VULN-011 (B) for the evaluation, which is inserted into `job` directly because the kind has no task |
| `TestR_VULN_026_AfterTheSyncAndTheFullEvaluation`: the task `vuln-sync-osv` imports from the in-process test source, the full evaluation follows (`full_evaluation_requested_at` cleared, a succeeded `vuln-evaluate` job), the statuses and histories are as before, three findings, the downloads answer as before | the sync and the task (A), the full evaluation after the first complete import (B), the block check (C) |
| `TestR_VULN_024_DatabaseGauges`, `TestR_VULN_024_GaugesWithoutAnyRow`: the values follow the rows on two replicas, `/readyz` stays 200 with a source that failed three times, the zero series | nothing beyond the stack |

The tests run against the whole scanning (the sync from the in-process test source, the evaluation, the enforcement). They
use the environment variables `QUADER_VULNERABILITIES_SOURCES_OSV_BASE_URL`, `..._ECOSYSTEMS`, `..._KEV_MODE` and
`QUADER_METRICS_DB_GAUGE_INTERVAL` (1 s) to point the replicas at the stub and to read the gauges quickly.

**Unit tests.** [store/gauges_test.go](../../internal/vuln/store/gauges_test.go) (the three gauges, the zero series, the 60 series of the
findings gauge, `ExpectedSources`) and [app/vuln_facts_test.go](../../internal/app/vuln_facts_test.go).

**Chart tests.** [test/chart/vuln_rules_test.go](../../test/chart/vuln_rules_test.go): `TestR_VULN_024_PromtoolRules`,
`TestR_VULN_024_PrometheusRuleValues`, `TestR_VULN_025_SpoolHoldsOneArchive`, `TestR_VULN_025_ConfigurationPassesThrough` (`make chart-test`).

**Performance.** `perf/vuln` seeds in SQL and measures V-1 to V-9 against the scanning; its setup is
tested (`TestR_VULN_028_TheSeededInstallation`, 100,000 versions in about 2 s) and the scenarios run in the nightly workflow. How to read
a run: [perf/README.md](../../perf/README.md#reading-a-run). V-5b is counted in the two `web` replicas by request
(`testenv.RequestTransactions` through `testenv.ReplicaOptions.Database`, [Q-VULN-98](../spec/vulnerability-scanning.md#q-vuln-98--v-5b-is-counted-in-the-replicas-by-request-not-from-the-databases-commit-counter)):
every download of a replica with the scanning on and of one with it off runs one statement, `GetLiveItem`, whose lateral join is the block
check ([the download policy](#the-download-policy)); a refill of the authentication caches adds three statements to one or two downloads of each replica about
every 15 s. [Q-VULN-99](../spec/vulnerability-scanning.md#q-vuln-99--v-5b-is-the-largest-count-of-a-download-after-the-refills-r-arch-027-exempts-not-the-mean-of-the-transactions-of-a-window)
takes out by name only those refills, the ones R-ARCH-027 exempts (`refills` in [env_test.go](../../perf/vuln/env_test.go)), and requires
exactly one statement of every download after it. A statement that a change adds to the download path, or a renamed refill, fails the run
with its name and the request ID: add a refill to the list only when R-ARCH-027 exempts its cache, and otherwise the statement is a cost to
remove.

Two integration tests run the paths of V-4 and V-7b in seconds and not in the run's tens of minutes: `TestR_VULN_028_TheEvaluationCostsAPublishOneRoundTrip`
([vulnfindings](../../test/integration/vulnfindings/publish_cost_test.go), two publishes) and `TestR_VULN_028_TheFirstPageOfAPatternGrantAtTheShapeOfTheRun`
([vulnapi](../../test/integration/vulnapi/scale_test.go): 100,000 findings in the shape of the run and the grants of V-7b, ten requests). Neither
bounds a time: the median of V-4 and the p99 of V-7b are this run's gates, the p99 of V-4 stands in its note ([Q-VULN-41210](../spec/vulnerability-scanning.md#q-vuln-41210--v-4-is-asserted-as-a-round-trip-and-a-median-and-its-p99-is-recorded)).
Per change the first asserts that the evaluation of a publish is one round trip (`RequestCost.Batches` of `testenv`), the second that a
page runs exactly the two statements of Q-VULN-81 (`VulnScopePackages`, `VulnFindingsList`) and, for a caller who reads a remote and does
not decide on it, the withheld read of Q-VULN-374 (`DeliveryRequestsPendingNames`, `DeliveryRequestsExamined`), so a regression of the path shows before a runner's load does. To compare a change, run both versions in one process and alternate
request by request; the stack is shared and a load average above 20 moves absolute numbers by a factor of two or more.

**Reading a slow V-7 on a runner** (F-121; added 2026-11-23). The notes of V-7a and V-7b in `perf-vuln.json` name the five slowest
requests of each list: the time, the start in UTC, the `X-Request-Id`, the CPU stall of the job's cgroup while the request ran
(`/sys/fs/cgroup/cpu.pressure`, else `/proc/pressure/cpu`, `some total` in microseconds; `-1` where the kernel reports none) and the
garbage-collection cycles of the process that completed meanwhile (the replicas run in the test's process). The note of V-7a also holds
`pg_stat_user_tables` of `vuln_finding` before and after the lists: `n_mod_since_analyze`, `n_dead_tup` and the counts and times of the
last autovacuum and autoanalyze. A slow request with a stall of about its own time was a neighbour; one with a GC cycle and no stall, the
collection; one inside the window of an autoanalyze that the two snapshots bracket, the autovacuum of the 100,000 inserted rows. The same
lines are in the `go test -json` stream (`test-vuln-perf.json`); both files are in the artifact `vuln-perf`.

| [queries/vuln_audits.sql](../../internal/meta/postgres/queries/vuln_audits.sql) | `AuditAdvisoriesForNames` (one query for a body of names, over `vuln_affected_name`) and `AuditAllAdvisories`; one row per affected entry, times as epoch microseconds, so that no driver type leaves the store |
| [vuln/store/audits.go](../../internal/vuln/store/audits.go) | `Audits` implements `vuln.Advisories`: `ForNames` (per name, the advisories with that name's entries) and `All` |
| [vuln/store/audits_pages.go](../../internal/vuln/store/audits_pages.go) | `Pages`, the cache `vuln_nuget_page`: `Key(ecosystem)` (the data epoch and the applied epochs of `claims` and `repo_config`), `Page(ctx, key, render)` over `cache.Cache.Load` (the fill rule of R-ARCH-018); areas `vuln_data`, `claims`, `repo_config`; 32 MiB of pages (`PagesMaxBytes`, one page per set of reached holders and, where a caller reads copies under their claims that an advisory affects, per set of those copies), safety TTL 15 minutes. The Host's `PageKey` puts `ReachKey` behind `Key` |
| [app/wire_vuln_audits.go](../../internal/app/wire_vuln_audits.go) | `wireAudits`, called from the `WP-D` block: `vulnArea.names` is `evaluate.AuditRule`, also while the scanning is off, over the claim index (`Routing.ClaimsFor`) and the snapshot; `vulnArea.hostPorts()` |
| [npm/handlers_audit.go](../../internal/formats/npm/handlers_audit.go) | the dispatch by mode and the count of every answer (`quader_vuln_audit_requests_total`); the forwarder reads the effective mode |
| [npm/handlers_audit_local.go](../../internal/formats/npm/handlers_audit_local.go) | mode resolution (`auditModeOf`), the local handler, the answer's members, the notice |
| [npm/handlers_audit_ranges.go](../../internal/formats/npm/handlers_audit_ranges.go) | `vulnerable_versions` text with the `\|\| =V` completion; `auditAdapter`, npm's face for the matcher |
| [nuget/vuln_documents.go](../../internal/formats/nuget/vuln_documents.go) | the two documents, the mode (`vulnInfoModeOf`), the listing flag of the service index, the ETags, the page rendering and the NuGet intervals |
| `npm/settings*.go`, `settings.schema.json`; `nuget/settings*.go`, `settings.schema.json`; `nuget/index.go` | `npm.audit.mode` (`local`, `forward`, `disabled`; Q-ARCH-341) on every class; `nuget.vulnerabilityInfo` (`local`, `off`) on every class, `upstream` on remote and virtual (R-NUGET-023, [vuln_upstream.go](../../internal/formats/nuget/vuln_upstream.go)); the index entry and the ETag input |
| [test/integration/vulnaudit](../../test/integration/vulnaudit) | the HTTP tier: rows inserted directly, two replicas, claims and epochs published as a writer does |
**The mode of an audit.** A repository document that sets the mode is read; a document that leaves it out takes the installation's default, which a
format learns through two Host switches (`Enabled`, `LocalByDefault`; the composition root wires the advisories, and so `Enabled`, only while
`vulnerabilities.enabled` is `true`). `auditModeOf` (npm) and `vulnInfoModeOf` (NuGet) are the two places that resolve it; both are pure functions of
the document, the class and the Host, and the table test of `TestR_VULN_017_TheDefaultMode` pins every cell.
**The npm answer.** Body bounds are the forward's (`readAuditBody`); the data state is checked after the body (so a 413 is still a 413), then the names
are split into internal (withheld, never read, but for the requested versions `UpstreamVersions` names: `requestedCopies`) and the rest, whose advisories come from one `ForNames`. An advisory is listed when `match.Affects` finds one
requested version in one of its entries; its `vulnerable_versions` is the ranges as node-semver text plus `|| =V` for each affected version that the
text, evaluated without pre-release inclusion, does not match. Ids are assigned over the whole answer (`NPMAuditIDs`). Everything is a function of
the stored rows and the request, so two replicas answer the same bytes.
**The NuGet documents.** Both are `Computed` routes (the page differs between callers in the copies of claimed names alone). The index ETag covers the feed the `@id`
names and the data state (epoch, time of the last sync); the page ETag and cache key cover the render version, the data epoch and `PageKey`, which names the claim
holders the repository reaches, so two repositories share a page exactly when they withhold the same names. `localVulnPage` reads the page of
that key first, whose first line lists the claimed names with an advisory; only where there is one does it ask `UpstreamVersions`, and a set that is not
empty joins the key and the ETag as a digest (`copiesKey`, Q-VULN-41140). The service index lists
the resource while the mode is `local` and the data is complete, and its ETag covers that flag, so that a client's cached index gains the entry.
**What the other packages rely on.** `Advisories` is complete; B's matcher and adapters are used by the audit through `match.Affects` with
an adapter of the audit's own (`auditAdapter`, below), which the development agent folds into the adapter of B (`internal/formats/npm/vuln.go`) at the
merge. The audits and the evaluation share `evaluate.ClaimRule`; the audits ask it through the audited repository.
**Contract changes**
- `formats.VulnerabilityData` gains `Enabled()`, `LocalByDefault()`, `PageKey(ecosystem)` and `Page(ctx, key, render)` (Q-VULN-44, Q-VULN-45), with
  [formathost/vulnerability.go](../../internal/formathost/vulnerability.go) (`VulnPorts.LocalDefault`, `VulnPorts.Pages`, `PageCache`), the spec block of
  R-ARCH-008 and `internal/formats/testdata/contract.txt`.
- `wireVuln` takes the repository and the virtual areas (`repo repositoryArea, vir virtualArea`), for the claim index and the snapshot; `vulnArea` gains
  `pages` and `localAudits`; `wire_formats.go` hands `vz.hostPorts()` to the Host.
- The NuGet route table gains `nuget.vulnerabilities.index` and `nuget.vulnerabilities.page`; `ServiceIndex` keeps its signature (the rendering with the
  entry is `serviceIndexOf`), `indexETag` gains the listing flag.
**Tests.** Unit: `handlers_audit_local_test.go` (npm: rendering, ids, ranges and the completion, severities, the withheld names and the notice, the 503, the
501 cases, the default table), `vuln_documents_test.go` (NuGet: the listing, both documents, the cache, the ETags, the 304), `vulnerability_audit_test.go` (the
Host's switches), `wire_vuln_audits_test.go` (the internal-name rule). Integration: `test/integration/vulnaudit` (R-VULN-017: every class, byte-identical on two
replicas, the internal name and the notice, a claim that is added, the pre-release, the 503, the 501 cases including the cache view and the rules endpoint of
R-EP-012, the scanning switched off, and `reference_test.go` (`TestR_VULN_017_TheReferenceLockfileMatchesThePublicAnswer`, E4b.5: the bulk body of the reference lockfile and a control body of real packages, posted gzipped to `npm-all`, `npm-local` and `npm-remote` after a `vuln-sync-osv` run from the test source's `reference` records; the GHSA identifiers and severities equal the public registry's answers recorded in [testdata/reference](../../test/osvstub/testdata/reference/README.md), and neither the test source nor the npm test upstream sees a request during the audits); R-VULN-018: the listing on every class, the documents, the 304, the ETag after an epoch change and after a claim, 404 and
503). Not reached at this tier, and why: the client runs (`npm audit`, `pnpm audit`, `yarn npm audit`, `dotnet restore`, NU1903, NU1904,
`NuGetAuditSuppress`, and `npm audit --json` itself on the reference lockfile: the integration test posts the same body the client builds) are the end-to-end tier's; the propagation bound of the page's ETag
"with Valkey stopped" is shown here with the stack's Valkey unreachable (the replicas of the tests run without it) and a poll, not with a timed bound.

| [osv/record.go](../../internal/vuln/osv/record.go) | `Decode`: one OSV record to a `Record` (R-VULN-006): the identifier, `modified` and schema rules, the cut and cleaned texts, the reference filter, aliases, the upstream CVEs (`Record.Upstream`, not a field of the frozen `advisory.Advisory`; `related` is not read, Q-VULN-391), kind, the affected entries normalized by the format's `match.Adapter` (a refused name dropped and counted, a range the format cannot parse stored and counted `Unevaluable`, at most one limit per range: `oneLimit`, Q-VULN-500), `every_version`, `fixed`, the digest of the bytes; every failure wraps `ErrRejected` |
| [osv/stream.go](../../internal/vuln/osv/stream.go) | `DecodeStream`: a record too long to be held whole, read token by token into a reduced record that `Decode` then reads, so both ways apply one set of rules; a member `Decode` starts to read is added to the reducer too (Q-VULN-16500) |
| [osv/severity.go](../../internal/vuln/osv/severity.go) | `ScoreVector` over `github.com/pandatix/go-cvss` (2.0, 3.0, 3.1, 4.0, the rating scale of the vector's version), `DecideOwn` (rules 1, 2, 4, 5 of R-VULN-007), `Decide` (rule 3, the alias records) |
| [osv/kev.go](../../internal/vuln/osv/kev.go) | `DecodeKEV`: the catalog (R-VULN-008), refused whole when a rule fails |
| [store/sync.go](../../internal/vuln/store/sync.go) | the wrappers of [queries/vuln_sync.sql](../../internal/meta/postgres/queries/vuln_sync.sql): the state row (`Ensure`, `Get`, `Lock`, `Attempt`, which returns the `attempted_at` it wrote, `Save`, `Failure`, `Cancelled`, `BumpEpoch`), a batch (`Stored`, `Upsert` as two jsonb documents, `AddPending`, `Delete`), the alias groups (`GroupRows`, `SetCanonical`, `SetSeverity`), the catalog (`ReplaceKEV`; `KEVCandidates`, which looks each listed CVE up in the primary key and the GIN indexes of `aliases` and `upstream` and reads the flagged records by their partial index, Q-VULN-392; `ApplyKEV`, over the group's identifiers, aliases and upstream CVEs), `Orphans`, `Analyze` (Q-VULN-96) |
| [sync/service.go](../../internal/vuln/sync/service.go) | `Service` and its `Options` (database, change log, cache registry, outbound client, spool, job queue, recorder, `Mirror`, adapters read at run time), `Params` (`acceptShrink`, the principal), the `Run` interface (`*jobs.Run` satisfies it), `Result` |
| [sync/run.go](../../internal/vuln/sync/run.go) | `RunOSV`: every ecosystem in turn, a failing one not stopping the others; `syncOne` picks the mode and full or incremental; `incremental` |
| [sync/fetch.go](../../internal/vuln/sync/fetch.go) | the requests: the conditional archive download through the spool, `googMD5` over every `x-goog-hash` line, the change file in ranges of 64 KiB (a `200` read from its start), a record, a document; the mapping of a transport error to `egress_denied`, `upstream_timeout`, `upstream_unreachable` |
| [sync/archive.go](../../internal/vuln/sync/archive.go) | the two passes of a full sync (`scanArchive`, `applyArchive`), the bounds of one entry, the guards and their details, the checkpoint and its identity, `writeChunk`, the deletion, `finishGroups` |
| [sync/reject.go](../../internal/vuln/sync/reject.go) | `rejection`, `rejectLog` (the capped WARN log of rejected records), `entryID`, the cutting and escaping of names |
| [sync/records.go](../../internal/vuln/sync/records.go) | `fetchApply`: eight parallel record fetches, validation, the rejection log, the skip of an unchanged record, one transaction |
| [sync/group.go](../../internal/vuln/sync/group.go) | alias groups: the closure over `aliases` (never `upstream`, Q-VULN-392), union-find, `canonicalOf`, the severity of the canonical row, the known-exploited flags; a round of the closure (`GroupRows`, up to 2,000 names, `VulnAdvisoryGroupRows`) probes the primary key and the `vuln_advisory_aliases` index once per name through a `LATERAL` over `unnest(names)`, and the index has no GIN pending list (00041), so that the import's inserts do not slow the lookups (Q-VULN-90, Q-VULN-91, Q-VULN-94; tested by `TestR_VULN_028_TheGroupRowsRoundReadsTheIndexesOnly`). **Plans of the import.** A statement of the sync that starts with an ecosystem is planned on a sample that, in the first minutes of an installation, knows NuGet only (the advisory source is synced NuGet first, the autovacuum looks a minute in): `ecosystem = 'npm'` is then one row and the index without the identifier ties with the primary key. The statements `VulnAdvisoryStored`, `VulnAdvisoryGroupRows`, `VulnKEVApply` and `VulnAdvisoryOrphans` therefore reach a row only by the primary key (a `LATERAL` per identifier, a scalar subquery per record, `ANY(ARRAY(...))` for the update), the column `ecosystem` of the four tables the sync fills has no statistics (00042, Q-VULN-97), and a run that wrote 10,000 records or more runs `ANALYZE` on them after its last batch, best effort (`analyzeAfterImport` in [sync/archive.go](../../internal/vuln/sync/archive.go), Q-VULN-96). A new statement of the sync that filters by ecosystem and a list of names gets a case in [unanalyzed_test.go](../../test/integration/vulnsync/unanalyzed_test.go) (`eachImport`: three states of a first import, custom and generic plan; the statement timeout of the test ends a plan that would not end). A statement timeout names its statement in the log (`database_timeout: ... [statement: VulnAdvisoryOrphans]`, [stmttag.go](../../internal/meta/postgres/stmttag.go)); the client-facing problem carries the fixed text only. |
| [sync/finish.go](../../internal/vuln/sync/finish.go) | the final transaction of a run (`finishFull`, `finishIncremental`, `finishUnchanged`): state, watermark, epoch, `vuln_data` notification, the request of the full evaluation, `vuln-evaluate`, the import event |
| [sync/failure.go](../../internal/vuln/sync/failure.go) | the failure record (`last_error`, the hourly `vulnerability.source.failed`), written only while the row carries the run's `attempted_at`; `recordEnd` and `interrupted` for a run whose context ended (`sync_lease_lost`, `sync_cancelled`, which leaves `failures` as they are, `sync_interrupted`); `guarded`, which records a panic of one ecosystem's sync (`sync_panicked`) and panics on to the worker (Q-VULN-80) |
| [sync/lost.go](../../internal/vuln/sync/lost.go) | `WorkerLost`, the hook `KindSpec.Reaped` of the seven sync kinds: `worker_lost` on the first ecosystem the job's checkpoint does not list as done; `attemptedAt` in `last_error` tells an ecosystem whose failure the run recorded itself (Q-VULN-16510) |
| [sync/kev.go](../../internal/vuln/sync/kev.go), [sync/mirror.go](../../internal/vuln/sync/mirror.go) | `RunKEV`; mode `repository` (`Mirror`, `RepositoryMirror` over the repository reader and the item store, `fullMirror`) |
| [sync/eol.go](../../internal/vuln/sync/eol.go) | `RunEOL`, the runtimes' end-of-life data (R-VULN-056): `If-None-Match` or `eol/products-full.json` of the mirror, `runtimeeol.Decode`, `markEnded` on every run ([The end of life of a runtime](#the-end-of-life-of-a-runtime-r-vuln-038-r-vuln-056)) |
| [sync/states.go](../../internal/vuln/sync/states.go) | `States`: the cache `vuln_source_state` on the area `vuln_data` (safety TTL 60 s), read once per change, the last state kept when the database cannot be read, `Stale` from `stale_after` at call time |
| [app/wire_vuln_sync.go](../../internal/app/wire_vuln_sync.go) | the wiring: the outbound client of purpose `vuln_source`, the adapters from the catalog, the ecosystem check, the three kinds and tasks, `App.VulnSync()` |
**What the others rely on**
- A rejected record keeps the row it has: a full sync names the identifier of a rejected entry by the entry's name and neither updates nor deletes that row, and an incremental run only ever upserts (Q-VULN-117). Tests: `TestR_VULN_004_ARejectedEntryIsKnownByItsName`, `TestR_VULN_004_TheMeasuredArchiveCompletesWithOneRejectedRecord`.
- `vuln.States` answers from the replica's cache, with no query per call. `Complete` is the state `complete` of a finished full import; `Epoch` is `vuln_source_state.data_epoch`, raised by every run that wrote
  or deleted records, by the first complete import and by a known-exploited change.
- `vuln_advisory` holds one row per published identifier; `canonical_id` is the alias group's canonical identifier (R-VULN-006) and is the identifier a finding carries; the canonical row carries the group's decided
  severity and its known-exploited flag and date; `upstream` the record's upstream CVEs, read by the flag, the EPSS score and the filter `advisory`, never by the groups (00309). `vuln_affected` has one row per surviving affected entry, `ord` its position among them, `ranges` as published (the matcher normalizes event versions),
  `versions` and `fixed` normalized by the format.
- `vuln_pending_evaluation` holds every record a run wrote, every record a full sync deleted, every record whose known-exploited flag changed, and, when a group's canonical identifier or severity changed, the
  identifiers of the group and the old canonical identifier. The evaluation reads advisory rows for the identifiers it finds there; a deleted record has no row left, its findings are the way to its versions.
- `vuln_source_state.full_evaluation_requested_at` is set in the transaction of the first complete import and of a raised `match.MatcherVersion`, and `vuln-evaluate` is enqueued in the same transaction; the
  sync never clears it. The kind `vuln-evaluate` is registered in every build, so an enqueue that finds it unknown is a wiring error and fails the run.
- A run that fails leaves the data as it was: `last_error` is a problem object with `at`, `eventAt` and `attemptedAt` (the attempt that failed; the API leaves it out), `failures` counts consecutive failures. A run that its context ended (other than by a drain) or whose handler panicked fails too, on the ecosystem it was syncing; a cancel records `sync_cancelled` without raising `failures` (Q-VULN-80). A run whose worker died is recorded by the reaper's hook (Q-VULN-16510). The metrics are `quader_vuln_sync_runs_total` and
  `quader_vuln_sync_records_total`; the gauges of R-VULN-024 (work package G) read the same columns.
- The package's goroutines: the eight record fetches of an incremental run end with the batch; nothing outlives a run.
| File | Change |
| [formats/untrusted/zip.go](../../internal/formats/untrusted/zip.go) | `NewZipDeclared`: `NewZip` with limits used as given instead of tightened against the defaults (R-ARCH-028 asks a pass outside `Inspect` to declare its own finite bounds; the advisory archive needs 1,000,000 entries and 4 GiB), every bound required to be set; `NewZip` is unchanged |
| [app/app.go](../../internal/app/app.go), [testenv/replica.go](../../test/integration/testenv/replica.go) | `app.Options.VulnAdapters` and `testenv.ReplicaOptions.VulnAdapters`: replace the adapters of the format registry; production passes nil. The tests of the sync run with adapters of their own, so they need no format |
| [app/wire_vuln.go](../../internal/app/wire_vuln.go) | the field `sync *vsync.Service` of `vulnArea` (built on a role that runs jobs only), `wireVuln` and `registerVulnJobs`; the logic is in `wire_vuln_sync.go` |
| [config/vulnerabilities.go](../../internal/config/vulnerabilities.go) | not changed: the fixed list stays (Q-VULN-34), the registry check is the composition root's, and a test of the composition root fails when a registered ecosystem is not in the list |
| [manual](../manual/security/vulnerability-sources.md) | the page `vulnerability-sources`, in `internal/manual` and `docs/manual/README.md` |
**Tests**
| Test | What it pins |
| [osv_test.go](../../internal/vuln/osv/osv_test.go) | the example vectors of the CVSS 3.1 and 4.0 specifications and their scores (R-VULN-007), the severity rules and the alias rule, every rule of R-VULN-006 (identifier, times, schema version, cut and cleaned texts, references, aliases, affected entries, the unevaluable ranges, limits), the catalog (R-VULN-008) |
| [sync_test.go](../../internal/vuln/sync/sync_test.go) | the canonical identifier, alias groups, `googMD5` over two lines, `Content-Range`, the change file's rows and parts, the state cache (one read per change, stale, last state kept), the problem object, and the problem of a run that ended before its sync (lease lost, cancelled, interrupted, panicked without its value) |
| [vulnsync](../../test/integration/vulnsync) | every criterion of R-VULN-003 to R-VULN-008 that the integration tier reaches, against [test/osvstub](../../test/osvstub) with a worker and a web replica: the requests of the first and the second run, three changed records, the source without `Range`, the change file in parts, the turn to a full sync, the guards and the override, the digest mismatch, the archive too large, `egress_denied` and the failure record, a run that loses its lease, panics or is cancelled and what it records, a run that lost its lease to a newer one (`ended_test.go`), one OSV sync at a time, the sources off, mode `repository` (the upload, the same bytes again, the shrunken archive, the catalog, the repository that is not generic), the records of R-VULN-006, the severities of R-VULN-007, the catalog flag of R-VULN-008, the matcher version of R-VULN-011, a web replica following the worker (R-VULN-027), the release of a job and its resumption |
Not reachable in the integration tier, and why: the drain of a node ("`queued` again with `attempt` unchanged, another worker completes it", R-VULN-004) is the e2e wave's; the test releases the job with
`jobs.ErrReleased` and resumes it with a run handle that keeps the checkpoint, which is what the job table does, and `Service.SetBatchHook` is the seam. The advisory detail naming
"OpenSSF malicious-packages, Apache-2.0" (R-VULN-003) is the API's (work package E, tested in vulnapi); `advisory.SourceOf` is pinned by the contract tests. The finding that returns to `needs_triage` with the event `reopened`
(R-VULN-008) is the evaluation's (work package B, tested in vulnfindings). The alert `QuaderVulnerabilitySyncFailing` and the readiness of the replicas (R-VULN-024) are work package G's, in the chart tests.
The worker of the package's tests has no worker on the default queue (`QUADER_JOBS_WORKERS_DEFAULT=0`): the `vuln-evaluate` job stays queued, which is what the tests read; the evaluation that consumes it is run by vulnfindings, vulnrestore and vulnflow.

### H · End to end (R-VULN-029)

The e2e tier is [test/e2e/vuln_*_test.go](../../test/e2e), the sets `vuln` and `vuln-long` of [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh), the profile `vuln` of
[up.sh](../../deploy/dev/up.sh) with [values-vuln.yaml](../../deploy/dev/values-vuln.yaml), the browser journeys of [web/e2e/vuln](../../web/e2e/vuln) and the jobs `e2e-vuln` of Test and
Release and of the nightly workflow; [e2e.md](e2e.md#the-vulnerability-tests) describes what it deploys, every test, how to run it and what it found. Decisions Q-VULN-59 and Q-VULN-60,
gap H-494. Nothing in `internal` changed for it; what it found about the product (a UI contrast defect, fixed, and the case of the findings filter `package` for NuGet IDs) is in [e2e.md](e2e.md#findings-of-the-vulnerability-tests).


## Container images (R-VULN-033 to R-VULN-037, R-VULN-041 to R-VULN-043, R-VULN-048, R-VULN-049)

A scan is two steps, and both run in a replica of the role `scanner`, the unit `vuln-scanner-<tool>` of the installation's one tool,
Grype by default or Trivy ([the role scanner](#the-role-scanner) and [Grype, the default tool](#grype-the-default-tool-r-vuln-057-r-vuln-058)
below; ADR-212, ADR-229, R-VULN-057): the analysis of the layers once per digest (kept in `vuln_image_sbom`, one row per digest with the analyser version
that made it, Q-VULN-199, Q-VULN-396, and whether the layers hold Java archives the analysis skipped, which `checkLayer` notes on its walk, Q-VULN-303),
and a detection per database of that stored analysis, against the copy of the database the scanner's pod holds
read-only ([the detection in the scanner](#the-detection-in-the-scanner-and-the-loader-r-vuln-048-r-vuln-049) below). The worker runs no
tool: [internal/vuln/imagescan](../../internal/vuln/imagescan) calls the scanner for both steps, checks the analysis in Go while it arrives and
keeps its gzip as answered (`keepAnalysis`, Q-VULN-198, Q-VULN-403), and reads the report in Go under limits (`ParseReport`). The seam `imagescan.Database` names the
database in use for a run and checks that its repository holds the layer (`databaseInUse` in
[wire_vuln_database.go](../../internal/app/wire_vuln_database.go)); the worker reads no byte of it. The job `vuln-image-scan` (queue `vuln`,
`coalesce`) reads its work from `vuln_image_scan`; a push only wakes it (`imagescan.Hooks`), and `vuln-sync-grype-db` or `vuln-sync-trivy-db` (the tool's; the other one skips) makes the
database's repository hold the database ([the database's repository](#the-databases-repository-r-vuln-044-r-vuln-045) below). The rows without a
detection come before the re-detections of a new database (`VulnImageDue`, Q-VULN-200). A run that finds nothing due while a manifest it
discovered waits out `scan_delay` enqueues itself for the moment that manifest is due, at once when its delay ended after the run's look at
the due rows, and a row of a disabled repository or one being deleted sets no wait (`Service.ended`, `VulnImageNextNew`, Q-VULN-268,
Q-VULN-367);
a manifest pushed while a run goes is discovered by the next run, which the push's wake-up queues behind it. Every path that stores a manifest
(a push, a client's fill, a mirror pass, a row of the download queue) wakes the job through the item store's commit alone (R-VULN-050).
**What is scanned** (`VulnImageDiscover`, Q-VULN-269): a manifest whose `oci_manifests.image` the format set at the commit
([signatures_gate.go](../../internal/formats/oci/signatures_gate.go) `IsImage`): an image manifest that is no attachment (`IsAttachment`:
every layer a signature, attestation or SBOM type and, under an image's config, read and no archive; a row whose layers wait, `layers_unread`, is left out and held by the missing-data rule), no build cache (`manifest.BuildCache` with a config read as a cache's, R-OCI-053) and whose config or a layer a runtime
reads as an image's; in an OCI manifest the empty config `{}` under any type but an image's, and a model's config without a root filesystem's layer, are none (R-VULN-059, Q-OCI-364, Q-OCI-5740).
The layer types a runtime unpacks stand in `runtimeLayerType` and `rootfsLayerType`, read from containerd's and Docker Engine's sources (Q-OCI-367).
That is wider than what the scan reads (`readableLayerType` of [layout.go](../../internal/vuln/imagescan/layout.go), Q-VULN-400), on purpose: what
could run is an image, and one the scan cannot read is held.
`VulnImageDropAttachments`,
in the discovery's transaction, drops a row a manifest that is no image got before.
**Layers that came late** (`VulnImageLayersCame`, Q-VULN-3850): the task's slot, or a run an administrator starts, enters through
`Service.RunTask`, which first makes the rows that ended `layer_missing` due again whose blobs are all stored, one of them after the failure.
A woken run (`RunScan`) leaves it out: the statement looks up every blob of every such row.
A tag's state is that of its **platform images** (`VulnImageManifests` for the version view, `VulnImageGradeScans` for the grades and the
list): for an index the children the repository stores that the same column selects, so an attestation and a platform a remote has not
fetched do not count; the index stands alone only while none is stored. `VulnImageVerdict` (below) reads the same column. **A terminal
failure** names what judged it (`vuln_image_scan.judged`, [judged.go](../../internal/vuln/imagescan/judged.go), Q-VULN-270): the four bounds
for a code of a bound, the release for a code of reading; `VulnImageDue` and `VulnImageUnanalysed` take it again when it is none of the
worker's `Judges` (wired from `vulnerabilities.images` and `buildinfo`), with no back-off and whatever its attempts. The result enters the lifecycle of findings
through `evaluate.Service.ApplyImage`, so an image's finding differs from a package's only in its version (the manifest digest) and its
`components`. A pull is gated by `enforce.GateImage` through the Host port `RefuseImage` (Q-VULN-138), and a manifest item of `/files/`, a copy
or a move by `files.Service.vulnOf`, which asks the format for the image of the path (`ImageScanned.ImageManifest`, Q-VULN-16590). Both
decide in `enforce.DecideImage`, on what `VulnImageVerdict` reads
in one statement: the blocking finding, whether a detection has finished (`detected`, Q-VULN-64580), the row's state, `error_code` and `judged`, and `image`, the
discovery's selection applied to the manifest's row (Q-VULN-271). A manifest that is no image to scan (an index, an attestation, a signature)
is never held by `onMissingData: block`, nor is an image of a repository that is not covered, so `docker pull` gets the index and is gated at
the platform image it fetches next; a manifest the repository holds no row of (a remote's miss by digest, before the fetch) counts as an image.
The refusal names the cause by the row (Q-VULN-272): no database, not scanned yet, tried again, or a terminal failure whose class is the
prefix of `judged` (`vuln.JudgedLimitsPrefix`, `vuln.JudgedReleasePrefix`, which `imagescan.LimitsJudge` and `ReleaseJudge` write). The
version view reads `detected` and `judged` of every platform image from `VulnImageManifests` and holds the tag as the gate holds a pull
(`report.imageMissing`: the cause an operator must act on first). **The working space is the scanner's
spool** (Q-VULN-145): an analysis holds the image plus 64 MiB, a detection 64 MiB, before its first file; the worker writes nothing of a scan
to its disk, and the chart checks no worker spool for the image scanning (Q-HA-318, revisited).

Tests: `internal/vuln/imagescan` (bounds and report parsing, the check of an analysis, both calls' clients and their tables of answers, the
job's decisions over stand-in rows: `database_loading`, a second `analysis_outdated`, a refused analysis, the run that wakes itself for
a manifest's scan delay; the unpack of a database; the real Grype and the real Trivy on the Alpine image the test builds and on one with a layer of each admitted type, when `QUADER_TEST_GRYPE_BIN` and `QUADER_TEST_TRIVY_BIN` name them,
`make test-analysers`), `internal/vuln/scanner`
(the handlers of both calls, slots, drain, pull, reaper, the process not dumpable on Linux), `internal/vuln/dbloader` (the loader),
[test/integration/vulnimage](../../test/integration/vulnimage) (push to findings through a scanner replica, a push scanned when its scan delay ends with the schedule off, a download
ahead and a client's fill of a remote scanned and checked for malware with both schedules off (`fill_test.go`), a remote's refused pull that brings its image (`held_test.go`), the selection of an index's
platform images and the retry of a terminal failure over rows the test writes (`selection_test.go`), a busy and a stopped scanner,
the handshake of both links, a blocked private image analysed again without a download, a remote's uncached layer, a disabled repository,
a new database, the block of a pull, the order of work after a new database, the loader's database and a run that waits for it in
`detection_test.go`, the role `all` without a scanner, and in `database_test.go` the database's repository: a local one, a remote of a stub
registry and `upstream/scanner-trivy`), and the case of the set `vuln` in [vuln_scanner_test.go](../../test/e2e/vuln_scanner_test.go)
with Grype, the chart's default, against Grype's fixture database. The integration tier runs Trivy's layout
(`testenv` sets the tool `trivy`): its stand-in analyser writes Trivy's report, and what differs for Grype is tested in the unit tier.

| File | Responsibility |
|---|---|
| [analyser.go](../../internal/vuln/imagescan/analyser.go), [fsize_linux.go](../../internal/vuln/imagescan/fsize_linux.go) | The two steps, `Trivy` (client mode): a process per step with an empty environment, `HOME` and `TMPDIR` in its working directory, a process group of its own; `Limits.WriteBytes` (the spool margin, measured every second, the group killed past it) and `Limits.FileBytes` (`RLIMIT_FSIZE` on Linux) |
| [analysis.go](../../internal/vuln/imagescan/analysis.go) | `keepAnalysis`: the scanner's gzip kept as it arrives (`keptBody`) and unpacked as a stream into `checkAnalysis`, which holds the document to the bounds of R-VULN-043 (`documentReader`: the size, one token; `bomWalker`: one document, depth 32, `bomFormat`, `specVersion`, 1,000,000 components, the names on a path) and counts its packages; `ValidAnalyserVersion` |
| [client.go](../../internal/vuln/imagescan/client.go) | The worker's call of an analysis (R-VULN-041): one connection per call, the busy retries, the table of answers to codes, attempts and waits |
| [detect.go](../../internal/vuln/imagescan/detect.go) | The worker's call of a detection (R-VULN-048): the stored gzip as the body, the three values of the query, the headers checked before the body, the report read by `ParseReport` within 256 MiB, the table of answers (`analysis_outdated`, `database_loading`, a refused analysis) |
| [database.go](../../internal/vuln/imagescan/database.go) | The seam `Database`; the archive checks, `ReadDBMetadata` (the task's), `UnpackDatabase` (the loader's: hashed while it is unpacked, the room held from the headers), `DatabaseIn`, `DatabaseListing`; `DatabaseTag`, `LayerMediaType`, `ErrLayerMissing` |
| [layout.go](../../internal/vuln/imagescan/layout.go) | `BuildLayout`: the OCI layout of an image from a `BlobReader`, with every bound of R-VULN-036; the scanner calls it on what it pulled. `readableLayerType` admits six tar types from the manifest, `readDiffIDs` reads one diff ID per layer from the configuration (Go's decoder, as the runtimes), `checkLayer` compares each with the SHA-256 of the unpacked stream (Q-VULN-400). `walkLayer` reads each layer once, `decompressor` opens gzip and Zstandard by the first bytes and refuses a skippable frame, bzip2 and xz, `countingReader` counts the stream, `passEntry` charges the holes of a sparse entry, `layerError` tells the end of the call, the scanner's disk, a bound and a damaged layer apart |
| [report.go](../../internal/vuln/imagescan/report.go) | The analyser's JSON report, read under limits and turned into advisories |
| [service.go](../../internal/vuln/imagescan/service.go) | The job and one scan: the stored analysis or a call of an analysis (no call while the repository lacks a blob of the manifest, `blobsStored`: put off `blobs_pending` for 30 minutes, then `layer_missing`, Q-VULN-282, Q-VULN-64150), then the call of a detection; the re-analysis on `analysis_outdated`; the run that ends on `database_loading` and runs again after 30 s; an analysis without a database (Q-VULN-168); the port `Rows` |
| [space.go](../../internal/vuln/imagescan/space.go) | The port `Space` (the scanner's spool), `ErrNoSpace`, `spool_too_small` |
| [testdata/analyser/db](../../internal/vuln/imagescan/testdata/analyser/db) | The fixture database of two advisories for Alpine 3.12 (128 KiB), written once by `go run ./internal/tools/trivydbfixture` (the only user of `go.etcd.io/bbolt`); the end-to-end case pushes it (Q-VULN-205) |

### The database's repository (R-VULN-044, R-VULN-045)

The analyser's database is an OCI artifact (`aquasec/trivy-db:2`, one layer of `application/vnd.aquasec.trivy.db.layer.v1.tar+gzip`) that
lies in a repository of the installation, `vulnerabilities.images.database.repository` (default `upstream/scanner-trivy`, the system
repository of [wellknown](../../internal/wellknown/wellknown.go)). The task `vuln-sync-trivy-db` resolves the tag through it, makes it hold
the layer, checks the archive's `metadata.json` and records the layer's digest on the row of the source `trivy` (`etag`, `archive_sha256`):
that row is the database in use (Q-VULN-173), with the build time of its `metadata.json` in the row's `watermark` (Q-VULN-208). The scan
listener serves the layer to the loader of every scanner pod; a worker only looks up that the repository holds it. Nothing falls back to the publisher: a run
that cannot use the repository fails with `database_repository_invalid`, `database_repository_off`, `database_missing`, `upstream_failed`,
`archive_too_large` or `archive_limit` on the source's row, and the database in use stays (Q-VULN-174).

```
vuln-sync-trivy-db (worker)
  vsync.Service.RunTrivyDB ── ImageDatabase.Resolve(repo) ── app.imageDatabase
        │                                                    ├─ remote: MirrorHost.ImageDatabaseUpstream  (background request, system:image-database,
        │                                                    │          usage under system, the repository's settings decide the upstream)
        │                                                    └─ local:  items.Store (the tag's item, the layer's item)
        ├─ Manifest(image, "2") → databaseLayer (the media type, a sha256 digest only)
        ├─ Holds / Store(layer) → readLayerMetadata → recordTrivy (row, data_epoch, vuln_data, wake vuln-image-scan)
vuln-image-scan (worker)
  Database.InUse = app.databaseInUse ── store.Images.DB (the row) ── items.Store.Live (the layer's item, no byte read)
        └─ no item: ErrLayerMissing → the run analyses only and wakes vuln-sync-trivy-db (Options.WakeDatabase)
scan listener (packages)
  GET /scan/v1/trivy-database[/<digest>] ── scanlisten.RegisterTrivyDatabase ── app.trivyDatabaseSource (the row, items.Store)
```

| File | Responsibility |
|---|---|
| [trivydb.go](../../internal/vuln/sync/trivydb.go) | The task: the port `ImageDatabase` and `DatabaseRepository`, the codes of Q-VULN-174, the layer of the manifest, the record of the database in use |
| [wire_vuln_database.go](../../internal/app/wire_vuln_database.go) | The port over the repository model, the worker's mirror host and the item store; the worker's look-up of the layer (`databaseInUse`); the source of the scan listener's database routes (`trivyDatabaseSource`) |
| [image_database.go](../../internal/formathost/image_database.go) | `MirrorHost.ImageDatabaseUpstream`: a background run whose fills record `system:image-database`; `AdmitsName` |
| [mirror_host.go](../../internal/formathost/mirror_host.go) | `filler`: who a background fill is recorded for (a pass, a probe's download, the database task) |
| [vulnerabilities_database.go](../../internal/config/vulnerabilities_database.go) | `vulnerabilities.images.database`: the repository, the image, the size bound, the timeout; `ReadsThroughScannerTrivy` for the admin page's "in use" |
| [sources.go](../../internal/vuln/report/sources.go) | The sources item of the database: `mode: repository`, `repository`, `reference`, `repositoryClass` (Q-API-380) |
| [00089_vuln_image_db_drop.sql](../../internal/meta/postgres/migrations/00089_vuln_image_db_drop.sql) | The private slot dropped; `vuln_image_database_in_use(sha256)`, the exemption the trim and the remote-cache cleanup apply (Q-VULN-190) |
| [vulnerability-sources.ts](../../web/src/app/features/vulnerabilities/vulnerability-sources.ts) | The row of the image database, its titles per code, its run, and the commands for a local repository (Q-UI-890) |

**The trim** (Q-VULN-190, Q-VULN-194). After a run that succeeded, `Service.prune` asks the repository for its own cache period
(`DatabaseRepository.RetentionHours`: `remote.cache.unusedRetentionHours`, 48 on `upstream/scanner-trivy`, 0 on every other repository
today) and, when there is one, `Prune` removes in batches of 200 the files `store.Images.DatabaseStale` names: the layers and manifests of the
database's image stored before the cut-off, other than the manifest the run read and other than content that is the database in use. The
removal is `items.Store.RemoveIn` with the actor `system:image-database`, so the OCI hook drops a manifest's rows and the collection takes
the blob. A run that failed trims nothing; a trim that fails is logged and noted in the run's result (`note`), and `deleted` counts the files.
A run treats the layer as unchanged only when the row also carries its SHA-256 (`archive_sha256`, which the exemption reads); the row an
upgrade left without it is recorded again, without raising the data epoch (Q-VULN-191).

The tests of the trim, one tier each: `prune` against a fake repository with a fixed clock (the cut-off, a failed run, no period, a trim that
fails) in [trivydb_test.go](../../internal/vuln/sync/trivydb_test.go); the statement against the database alone, rows a second either side of
the bound, in [database_trim_test.go](../../test/integration/vulnsync/database_trim_test.go); the whole run in `vulnimage`. To test it
without a public registry: `test/ocistub` serves an artifact through `Empty()` and `PutArtifact` with no token realm and no
redirect (`Mode{Auth: AuthNone, BlobsDirect: true}`), and the worker of `vulnimage` reaches it through `options.workerDial`; a test ages
files by moving `items.created_at` back instead of waiting. No profile of the suite and no local profile runs the task on its schedule
(Q-VULN-195): `values-dev.yaml`, `values-restore.yaml` and `deploy/ui-dev/config.sh` switch it off, and a run is started by hand.

### The role scanner

Both steps run in a replica of the role `scanner` of the same binary, a Deployment of its own that holds no secret of the database, the
object store, Valkey or the key ring ([R-ARCH-036](../spec/architecture.md#r-arch-036--the-role-scanner-what-it-serves-builds-reads-and-holds),
[R-HA-065](../spec/ha-and-helm.md#r-ha-065--the-scanner-deployment), ADR-212, ADR-229). The request path of one analysis:

```text
worker: vuln-image-scan job ── Service.analyse ── IssueScan: a scan token for one manifest (registrytoken/scan.go)
   │  POST /scan/v1/analyses {repository, name, digest, token}         one TLS connection per call, the worker's pair as client
   ▼  vulnerabilities.images.scanner.url, :8080                         certificate, verified against server.internal_tls.ca_file
scanner: scanner.Service.Handler ── a slot, the room (image + 64 MiB), the pull, BuildLayout, the analyser, gzip CycloneDX
   │  GET /v2/<project>/<repo>/<name>/manifests/<digest>, then the blobs by digest, Authorization: Bearer <scan token>
   ▼  vulnerabilities.images.registry.url, :8082                       the scanner's pair as client certificate
packages: the scan listener (endpoint scan) ── auth.byScanToken ── registry enforcement point, digest pin ── authz decideSystem
   ── formathost: no block gate, no download count, no probe; usage under the subject system (credential vuln-scanner-trivy)
worker: keepAnalysis ── store.Images.PutSBOM (gzip as answered, the version, the packages)
```

| Part | File | What it does |
|---|---|---|
| The role and its area | [wire_scanner.go](../../internal/app/wire_scanner.go), [roles.go](../../internal/app/roles.go), [steps.go](../../internal/app/steps.go) | The role builds the area `scanner` alone and the operations listener; the role `all` builds no scanner of any kind and opens no scan listener of its own (Q-ARCH-563). The unit's names (`unitVulnScannerTrivy`, `checkVulnScannerTrivy`): the log component, the listener's and the component's name `vuln-scanner-trivy`, the check `vulnScannerTrivy` (Q-HA-373, Q-OPS-221) |
| The process | [cmd/quader/serve.go](../../cmd/quader/serve.go), [dumpable_linux.go](../../internal/vuln/scanner/dumpable_linux.go) | `quader serve --role scanner` makes the process not dumpable before anything else (`prctl(PR_SET_DUMPABLE, 0)`, Q-VULN-203, Q-VULN-211): the analysers it starts can neither attach to it nor open its memory. In the process entry and not the app, so that a scanner replica a test starts in its own process leaves the test's process as it is |
| The scanner | [internal/vuln/scanner](../../internal/vuln/scanner/scanner.go), [detect.go](../../internal/vuln/scanner/detect.go) | The handlers of both calls (an analysis's body of 16 KiB decoded strictly; a detection's query of three values and its gzip body of at most 64 MiB, 256 MiB decoded), the slots both share (Q-VULN-204), the drain, the answers with `terminal`, the reaper of Q-ARCH-530 ([reaper.go](../../internal/vuln/scanner/reaper.go)), the metrics `quader_scanner_*`, `Database()` for the report |
| The pull | [pull.go](../../internal/vuln/scanner/pull.go) | The manifest and the blobs by digest from the scan listener, the checks of R-VULN-036 on what it brings; `404` or `403` with `Quader-Error-Code: populate_not_permitted` is `layer_missing` (Q-VULN-180), every other `401`/`403` the refused token; a `404` with `Quader-Error-Code: repository_disabled` is answered `409 repository_disabled`, which the worker puts off a minute without an attempt (Q-VULN-226) |
| The worker's calls | [wire_vuln_scanner_call.go](../../internal/app/wire_vuln_scanner_call.go), [client.go](../../internal/vuln/imagescan/client.go), [detect.go](../../internal/vuln/imagescan/detect.go) | The scan signer (`ForScans(pull_timeout)`), the link's TLS, the client with the deadlines `pull_timeout + timeout + 1m` (analysis) and `timeout + 1m` (detection) |
| The scan listener | [wire_scan_listener.go](../../internal/app/wire_scan_listener.go), [wire_endpoints.go](../../internal/app/wire_endpoints.go), [wire_vuln_scanlisten.go](../../internal/app/wire_vuln_scanlisten.go) | `server.scan_listen` on `packages` (never a pool), `web` and, when set, `all`; the endpoint `scan` with its own chain; the image scanning's database routes |
| The scan token | [registrytoken/scan.go](../../internal/auth/registrytoken/scan.go), [auth/scan.go](../../internal/auth/scan.go) | Claims `s`, `sid`, `d`; the endpoint `scan`; the lifetime `pull_timeout`; the stage that accepts nothing else below `/v2/` (R-EP-010) and the image scanner's certificate without a token on `/scan/v1/trivy-database` (`byImageScannerCertificate`, Q-VULN-206) |
| The digest pin and the decision | [registry/scan_pin.go](../../internal/api/registry/scan_pin.go), [authz/system.go](../../internal/authz/system.go) | The manifest of the token's digest and the blobs of its name only; one fixed rule: `read` of the named repository while it is active and not disabled, never `populate` |
| The exemptions | [formathost/system_read.go](../../internal/formathost/system_read.go), [limits/subject.go](../../internal/limits/subject.go) | No block gate, no download, no probe; the subject `system`, limited by nothing (Q-OCI-230, Q-LIM-66) |
| The links' TLS | [httpserver/link_tls.go](../../internal/httpserver/link_tls.go), [outbound/link.go](../../internal/outbound/link.go) | A listener that requires a client certificate of the internal CA listing the one kind's name it admits; the client side that presents the first pair of `server.tls`, checks its `client auth` usage and requires the server's kind name (R-ARCH-038, Q-ARCH-552); the link names (`LinkVulnScannerTrivy`, `LinkMalwareScannerClamav`, `LinkScan`) are the label `listener` of the material at both ends (Q-HA-373) |
| The report of itself | [wire_scanner_report.go](../../internal/app/wire_scanner_report.go), [internal/scanreport](../../internal/scanreport/report.go), [scanlisten/replicas.go](../../internal/api/scanlisten/replicas.go), [cluster/scanner_replicas.go](../../internal/cluster/scanner_replicas.go) | Every `system.heartbeat_interval` the scanner puts its state, reason, Trivy's version (`Service.AnalyserVersion`), its slots and the newest database its directory holds (`Service.Database`) to `/scan/v1/replicas/{uid}` on the scan listener, `draining` at `SIGTERM`, `DELETE` at its end; `packages` takes the kind from the client certificate (`vulnerabilities.images.registry.client_name` is `trivy`), checks the shape and writes `scanner_replica`; `GET /api/v1/system/scanners` lists it (R-OPS-048, Q-OPS-223, Q-OPS-225). The loader reports nothing |
| The chart | [vuln-scanner.yaml](../../deploy/helm/quader/templates/vuln-scanner.yaml), [_vuln.tpl](../../deploy/helm/quader/templates/_vuln.tpl) | The Deployment `<fullname>-vuln-scanner-trivy` with its init container `trivy` (the analyser from `trivy.image`, [below](#the-analyser-from-its-own-image-r-ha-070)), its containers `quader` and `database` and the volumes `trivy-bin` and `trivy-db`, its two Services, its policy, the managed keys, the checks of Q-HA-318 and Q-HA-380 ([helm-chart.md](helm-chart.md)) |

**Run it locally.** `make ui-dev-backend` runs the role `all`, which builds no image scanner: with `vulnerabilities.images.scanner.url`
empty the job ends at once with the result "no image scanner is configured" and touches no row, the images show `pending_scan` and
`GET /api/v1/system/scanners` answers `replicas: "none"` for `trivy` (Q-ARCH-563). The image scanning runs on the kind profile `vuln`
alone ([e2e.md](e2e.md)), which loads the analyser's image into the nodes; every other profile switches it off (Q-HA-382). The integration stack starts a scanner replica beside `web` and `worker` with `StackOptions{TLS: true}`
([test/integration/vulnimage](../../test/integration/vulnimage)), with the analyser replaced at the seam for both steps
(`app.VulnOverride.ImageAnalyser`), and, where a test needs the loader, a replica of the kind `trivy-db` beside it with the same pair and
database directory (`flow.startLoader`, `app.VulnOverride.LoaderPoll` for a poll of 200 ms). Elsewhere the flow writes the database
directory as the loader would (`flow.setDB`) and the worker's look-up is replaced (`app.VulnOverride.ImageDatabase`). With TLS the harness
issues each role a pair of its own from the stack's CA (`rolePairs` in [testenv/tls.go](../../test/integration/testenv/tls.go): the names
`<kind>.quader.test`, `web` carrying `api`'s and `packages`', and `localhost`, `127.0.0.1`) and sets the four names of the links, so the suite
runs the checks of the chart; `Stack.RolePair` hands a test the pair of a role to present itself (Q-ARCH-553).

### The detection in the scanner and the loader (R-VULN-048, R-VULN-049)

The owner's decision of 2026-11-21 (ADR-229): the unit does both steps, and each pod keeps the database read-only.

```text
worker: Service.detect ── store.Images.SBOM (gzip, version, packages) ── Database.InUse (the source's digest, the layer's item looked up)
   │  POST /scan/v1/detections?database=sha256:<hex>&analyser=<version>&digest=sha256:<hex>
   │  Content-Type: application/vnd.cyclonedx+json, Content-Encoding: gzip, the stored bytes; no token
   ▼  vulnerabilities.images.scanner.url, :8080, one connection per call, deadline timeout + 1m
scanner (container quader): 409 analysis_outdated (another analyser version, with its own in Quader-Analyser-Version)
   │                         503 database_loading (no complete <database.dir>/<hex>), 503 scanner_busy / scanner_draining
   │  a slot, 64 MiB of the spool, the body decoded into detection-*/analysis.json,
   │  trivy sbom … --cache-dir <database.dir>/<hex> (read-only mount), HOME and TMPDIR in the working directory
   ▼  200 application/json, gzip, Quader-Analyser-Version, Quader-Database
worker: the headers checked against the call before the body; ParseReport (256 MiB, schema 2, the bounds of an advisory) ── ApplyImage

loader (container database, kind trivy-db): every 5 s before its first database, every 30 s after
   GET /scan/v1/trivy-database                     → {"digest": "sha256:<hex>", "size": 142567123, "builtAt": "…"} or {"digest": ""}
   GET /scan/v1/trivy-database/sha256:<hex>        → the layer, Content-Length and Repr-Digest; another digest or a missing item 404
   UnpackDatabase into <dir>/unpack-*, the room of each file held from its header against dir_budget, each file flushed to the disk every
   32 MiB (Q-VULN-212, syncwrite.Copy, which the scanner's blobs and analyses use too, Q-VULN-225), the hash checked, metadata.json checked, renamed to <dir>/<hex>; the older databases go before a new one; one
   that does not fit beside the newest replaces it
```

| What happened | Code on the row | Attempt | Due again |
|---|---|---|---|
| `200`, the report passes the checks | none: the detection is applied | — | — |
| the first `409 analysis_outdated` of a cycle | none: the image is analysed again, the analysis replaces the stored one, the detection runs once more | — | — |
| the second `409` of a cycle | `scanner_versions_differ` | none | 1 minute |
| `503 database_loading` after three tries within 3 s | none: the run ends with the result `waiting` and runs again after 30 s (Q-VULN-201) | none | the run, 30 s |
| `503 scanner_busy`, `scanner_draining`; no connection; a refused handshake | `scanner_busy`, `scanner_unavailable` | none | 1 minute |
| `503 scanner_disk_failed` (the scanner's own volume refused a write, a flush or the read of a layer it holds, a `*syncwrite.WriteError`, Q-VULN-237) after three tries within 3 s | `scanner_disk_failed` | none | 1 minute |
| `422 analyser_failed` | `analyser_failed`, and the stored analysis is deleted (Q-VULN-202) | spent | the back-off |
| `422 timeout`; a broken connection (`scanner_lost`); the deadline | the code | spent | the back-off |
| `422 report_too_large` and the other terminal codes of R-VULN-034 | the code, and `judged` (Q-VULN-270) | spent | when the bounds (a code of a bound) or the release (a code of reading) change |
| `422 spool_too_small` | `spool_too_small` | none | 1 hour |
| an answer whose `Quader-Database` or `Quader-Analyser-Version` differs, no JSON, or a report that does not parse | `analyser_failed` | spent | the back-off |

**The API the screens of the database per scanner pod read** (built on 2026-11-21: the badge per pod and the count of the ready pods
that do not hold the database in use on the System page and in **Advisory sources**, `podDatabase` and `databaseLag` in
[scanner-model.ts](../../web/src/app/shared/scanner/scanner-model.ts), [api-and-ui.md](../spec/api-and-ui.md) Q-UI-915; no change of the
API):

- `GET /api/v1/system/scanners` (`settings:read`): every row of the kind `trivy` carries `database: {version, builtAt}` once its pod's loader
  completed a database, `null` before. `version` is the 64 lower-case hexadecimal digits of the layer's digest of the **newest** database the
  pod's directory holds (the one its loader wrote last, by the modification time of its `metadata.json`, so after a tag that moved back
  the older database in use, Q-VULN-213); `builtAt` is the build time in its `metadata.json` while `version` is the database in use (the
  source `trivy`'s digest, `vuln_source_state.etag` without its `sha256:`), and `null` for another database. So "Database of <builtAt>" is a
  pod on the database in use, "an older database" a pod whose `builtAt` is `null` with a `version`, "no database yet" a pod whose `database`
  is `null` (R-OPS-048, Q-OPS-225). The kinds list answers `replicas: reporting | unverified | none`; `inProcess` is gone (Q-ARCH-563).
- The database in use itself is the item of the source `trivy` in `GET /api/v1/vulnerabilities/sources` as before (R-VULN-045); its digest is
  `vuln_source_state.etag`. The scan listener's listing (`imagescan.DatabaseListing`: `digest`, `size`, `builtAt`) is internal to the
  pods and not part of the management API.
- A pod that has not loaded the database in use answers detections `database_loading`; the worker's run waits 30 s and counts
  `quader_vuln_image_scans_total{result="database_loading"}`; the scanner counts `quader_scanner_detections_total{result="database_loading"}`.

| Part | File | What it does |
|---|---|---|
| The loader | [internal/vuln/dbloader](../../internal/vuln/dbloader/loader.go) | The loop, the listing, the layer, the budget, the two databases (newest is loaded last, `imagescan.LoadedAt`, Q-VULN-213), the replacement when only one fits, the leftovers at start. A round that fails logs one warning ("the image scanner's database could not be loaded; the loader asks again") and is tried at the next poll. A round whose listing names no database logs one line at info (`the installation names no vulnerability database in use yet`) at the
first round of such a stretch and again only after a listing named one (`Loader.toldNone`, Q-VULN-299). That is every 5 s while the pod holds no database, as the malware scanner's loader asks before its first version ([malware/database/loader.go](../../internal/malware/database/loader.go)), and every 30 s once it holds one (R-VULN-049). This is the intended rate: a pod whose scan listener cannot be reached during a rollout logs twelve lines a minute until its first load, two a minute after |
| Its wiring | [wire_vuln_loader.go](../../internal/app/wire_vuln_loader.go) | The kind `trivy-db`: the area with the loader alone, the pod's pair and CA on the link to the scan listener, its readiness (the pair) and no report |
| The routes | [scanlisten/trivydb.go](../../internal/api/scanlisten/trivydb.go), [wire_vuln_scanlisten.go](../../internal/app/wire_vuln_scanlisten.go) | `GET /scan/v1/trivy-database[/<digest>]`: the principal `system:vuln-scanner-trivy` of the image scanner's certificate (`trivyDatabasePeer`); the layer of the digest in use only, hashed while it is sent; no usage record |
| The configuration | [process.go](../../internal/config/process.go), [scanner_role.go](../../internal/config/scanner_role.go), [vulnerabilities_database.go](../../internal/config/vulnerabilities_database.go) | `process.scanner_kind: trivy-db` reads `process`, `server`, `health`, `log`, `metrics`, `runtime`, `vulnerabilities.images.registry` and `.database`; `database.dir` and `database.dir_budget` |
| The schema | [00099_vuln_image_detection.sql](../../internal/meta/postgres/migrations/00099_vuln_image_detection.sql), [vuln_image.sql](../../internal/meta/postgres/queries/vuln_image.sql), [cluster.sql](../../internal/meta/postgres/queries/cluster.sql) | The analyses stored before removed (Q-VULN-214); one analysis per digest with its version and packages; the order of `VulnImageDue`; a trivy row's database and build time |

**Measured on the kind cluster** (2026-11-21, the set `vuln` on a cluster of this machine, the fixture database of 128 KiB; a measurement, not a
test): the set passed (98 tests and subtests, `go test` 229.5 to 244.9 s, the last run on a new cluster with the code as committed) on an
Apple M1 Ultra of 20 cores under a load of 12 to 80 from other builders' clusters, so every figure is an upper bound. The scanner's case
took 4.8 to 11.6 s. Every loader held the fixture database 1.0 to 2.3 s after the task recorded it (a poll of 5 s before the first
database), the analysis was stored 0.16 to 1.4 s after the task run, the detection 0.15 to 0.17 s after the analysis, and the rest is the
wait for the pods' next report (one heartbeat at most). With the real database of that day (built 13:02 UTC, 1,809,780,879 bytes unpacked) each pod's loader loaded it 5.4 and
5.6 s after its start. Before Q-VULN-212 the container `database` was killed by the kernel five times during that load, with 233,705,472
bytes of dirty file pages and 22 MB of its own memory; with a flush every 32 MiB it loads without a restart. Its cgroup then sits at its
limit of 256 MiB, of which 25.9 MB are the process's own and the rest clean page cache that the kernel takes back, and 4 KiB stay dirty
after the load. Both processes of a pod are not dumpable. A probe container of the same user (65532), started in each container's
process namespace, could not read `/proc/1/environ` or `/proc/1/maps` of `quader`, whose files there are owned by root with mode 0400.
It could read those of a `sleep` it started itself. `/metrics` of both containers answered 200 with the `process_*` series (57 to 61 MB
resident while idle). Not measured: a detection against the real database in a pod (the planner measured 0.06 to 0.32 s per detection in
containers, R-VULN-046), the worker's transaction that applies one, anything on amd64 or on the runners.

### Grype, the default tool (R-VULN-057, R-VULN-058)

An installation scans with one tool, `vulnerabilities.images.scanner.tool`: `grype` (the default) or `trivy` (ADR-371 to ADR-373, the
owner's choice of 2026-12-11). Everything above the analyser is the same for both: the job, the queue, `vuln_image_sbom` and
`vuln_image_detection` (each row names its tool, migration 00238), the scanner's two routes, the loader, the report of itself. What differs:

```
quader-grype (cmd/quader-grype, its own module; Syft and Grype as libraries; in the release image at /usr/local/bin/quader-grype)
  analyse --layout <dir> --out <file>      one process per analysis: Syft's CycloneDX of the image layout
  detect --db <root>                       one long-lived detector per database directory, one detection per line of its input
  import --archive <file> --db <root>      Grype's own import, run by the loader (container database, kind grype-db)

vuln-sync-grype-db (worker, every 6 h at :53)
  fetch <url> (v6/latest.json) ── the archive beside it ── SHA-256 against the listing ── write both into upstream/scanner-grype
  read the listing back from the repository ── the repository holds the archive with that digest ── row of the source grype (etag = checksum)

loader (container database, kind grype-db)
  GET /scan/v1/grype-database[/<digest>]  ── scan listener of packages ── the archive ── quader-grype import ── <dir>/<64 hex>/
```

| Piece | File | What |
|---|---|---|
| The program | [cmd/quader-grype](../../cmd/quader-grype/main.go) | `version`, `analyse`, `detect`, `import`; an empty environment, no network, not dumpable on Linux |
| The analyser in Quader | [grype.go](../../internal/vuln/imagescan/grype.go) | the version (below), the process per analysis, the detector kept open (opening the database costs 7 to 13 s, R-VULN-046), killed with its process group on an overrun, a cancel, a removed directory and the scanner's stop |
| The report | [report_grype.go](../../internal/vuln/imagescan/report_grype.go) | Grype's JSON read as Trivy's: untrusted, bounded, into the same detection |
| The database format | [database_grype.go](../../internal/vuln/imagescan/database_grype.go) | the import into `<dir>/<64 hex of the archive>`; the room held before it, `GrypeExpansion` (20) times the archive |
| The task | [grypedb.go](../../internal/vuln/sync/grypedb.go) | fetch, check, write, record; the older archives pruned after a fetch; without `url` it reads what an operator uploaded into their own repository |
| The wiring | [wire_vuln_grype.go](../../internal/app/wire_vuln_grype.go), [wire_vuln_tool.go](../../internal/app/wire_vuln_tool.go) | the repository port over the item store, the archive in use for the scan listener; the unit's, check's and tool's names |
| The fixture database | [dbfixture](../../cmd/quader-grype/dbfixture/main.go), [testdata/grype/db](../../internal/vuln/imagescan/testdata/grype/db) | written by Grype's own build package: two advisories for Alpine 3.12, 4,594 bytes; `cd cmd/quader-grype && go run ./dbfixture -out ../../internal/vuln/imagescan/testdata/grype/db` writes it again |

**The analyser's version names what makes the analysis**, `0.124.0+syft.1.58.0.stereoscope.0.4.3.rpmdb.0.2.2.readers.1a2b3c4d.settings.1` (`analyserVersion` of `grype.go`,
[Q-VULN-396](../spec/vulnerability-scanning.md#q-vuln-396--the-analysers-version-of-grype-names-its-syft-and-a-new-one-of-either-outdates-an-analysis),
[Q-VULN-16600](../spec/vulnerability-scanning.md#q-vuln-16600--the-analysers-version-of-grype-names-the-libraries-that-read-an-image-and-the-revision-of-quaders-settings),
[Q-VULN-64180](../spec/vulnerability-scanning.md#q-vuln-64180--the-analysers-version-carries-a-fingerprint-of-every-library-that-reads-an-image-and-trivys-the-revision-of-its-settings)).
`quader-grype version` reads the libraries from its own build information; `NewGrype` joins them once, at the scanner's start. `readers` is
the fingerprint of the list `readers` of [main.go](../../cmd/quader-grype/main.go); the image's program is built without cgo, so a module
that needs cgo is not linked and cannot stand in the list. Trivy's version is `0.77.0+settings.1`, its binary's with
`trivyAnalysisRevision` of [analyser.go](../../internal/vuln/imagescan/analyser.go).

| A release brings | Stored analyses | Findings |
|---|---|---|
| another Grype, Syft, `stereoscope` (layers), `go-rpmdb` (an RPM database) or library of the list `readers`, another Trivy, or a raised `analysisRevision` or `trivyAnalysisRevision` | each refused `409 analysis_outdated` at the image's next detection, which the next database starts; the image is analysed again | stay until that detection |
| another library of `quader-grype` that changes what is found | stay, unless `analysisRevision` of [analyse.go](../../cmd/quader-grype/analyse.go) is raised with it | compared with each new database |
| a version that does not fit (a part missing, over 192 characters) | — | the scanner stays not ready, reason `analyser`; `make test-analysers` fails first |

A change of `analyse.go` fails `TestR_VULN_057_AnotherAnalysisHasAnotherRevision`, one of Trivy's arguments
`TestR_VULN_043_AnotherAnalysisOfTrivyHasAnotherRevision`; each says when to raise the revision.
`TestR_VULN_057_EveryListedReaderIsLinked` names a listed library that the program of the image (linux/amd64 and linux/arm64, without cgo)
does not link.

The value stands as one in `Quader-Analyser-Version`, `vuln_image_sbom.analyser`, `vuln_image_scan.tool_version`, the scanner's report
(`toolVersion`) and the grade (`scannerVersion`); the screens show two of its parts
([tool-version.ts](../../web/src/app/shared/scanner/tool-version.ts)), "Grype 0.124.0" and "Syft 1.58.0". No metric carries it.

Tests: [grype_test.go](../../internal/vuln/imagescan/grype_test.go) reads the analysis and the report the real tools wrote of the Alpine
fixture image, and what the version is made of; [grypedb_test.go](../../internal/vuln/sync/grypedb_test.go) the listing and the fetch against a test server;
[real_test.go](../../internal/vuln/imagescan/real_test.go) the pinned `quader-grype` and the pinned Trivy each analyse the Alpine image the
test builds and detect its two vulnerabilities (`make test-analysers`, a few seconds; the container scan job runs it before a release, with
the `quader-grype` of the image it scans);
[analyse_test.go](../../cmd/quader-grype/analyse_test.go) that Syft's archive reader refuses a `.deb` with a negative member size and that
an image holding one is analysed as without it (the same target);
[TestR_VULN_057_AGrypeScannersDatabaseIsInUseByTheSourceGrype](../../test/integration/coordination/scanner_grype_test.go) the scanner row's
database against the source `grype`; the chart's `TestR_VULN_057_OneScannerToolPerInstallationGrypeByDefault`; the end-to-end set `vuln`
with the chart's default.

### The analyser from its own image (R-HA-070)

This is Trivy's way; Grype's program is in the release image (above). Trivy reaches a scanner pod through its init container `trivy`, which runs the
publisher's image `trivy.image` (the pin `TRIVY_IMAGE` of [tools/versions.env](../../tools/versions.env), by its index digest) with the
image's own `cp` and copies `/usr/local/bin/trivy` into the volume `trivy-bin`; the container `quader` mounts it read-only at `/opt/trivy`,
where `vulnerabilities.images.binary` points by default ([vulnerabilities.go](../../internal/config/vulnerabilities.go)). One version of the
analyser in the repository ([Q-HA-381](../spec/ha-and-helm.md#q-ha-381--one-pin-by-digest-the-charts-value-held-equal-by-a-chart-test-and-one-renovate-group-that-reviews-a-new-version)):

```text
tools/versions.env  TRIVY_IMAGE=docker.io/aquasec/trivy:<tag>@sha256:<index digest>
  ├─ deploy/helm/quader/values.yaml  trivy.image (the same line; TestR_HA_070_* holds them equal; Renovate group trivy moves both)
  │    └─ init container trivy: cp /usr/local/bin/trivy /opt/trivy/trivy ──▶ trivy-bin ──(read-only)──▶ quader: /opt/trivy/trivy
  ├─ make trivy: docker create --platform linux/<arch> + docker cp ──▶ .bin/trivy-<tag>-<12 hex>/trivy ──▶ the job container-scan (PATH)
  ├─ deploy/dev/up.sh (profile vuln): docker pull, tag quader-e2e-trivy:dev, docker save --platform linux/<arch>, kind load image-archive ──▶ values-vuln.yaml trivy.image
  └─ make versions-check: the digest, no TRIVY_VERSION or TRIVY_SHA256_* pin, no trivy stage, the binary and a trivy on PATH say <tag>
```

| Part | File | What it does |
|---|---|---|
| The init container and the volume | [vuln-scanner.yaml](../../deploy/helm/quader/templates/vuln-scanner.yaml) | `trivy` with the restricted security context of every container, `trivy.resources`, the one mount `trivy-bin` read-write; `trivy-bin` an `emptyDir` of 256Mi; `quader` requests 1280Mi of ephemeral storage, 256 MiB of it for the copy (Q-HA-378) |
| The values | [values.yaml](../../deploy/helm/quader/values.yaml), [values.schema.json](../../deploy/helm/quader/values.schema.json) | `trivy.image`, `trivy.pullPolicy`, `trivy.resources` |
| The pin and its updates | [tools/versions.env](../../tools/versions.env), [renovate.json](../../renovate.json) | `TRIVY_IMAGE`; the group `trivy`, a digest merges by itself, a version is a pull request labelled `trivy-version` |
| The release image | [Containerfile](../../Containerfile), `make image`, [build.yml](../../.github/workflows/build.yml) | no stage and no build argument of the analyser |
| The binary on a developer's or a runner's machine | [Makefile](../../Makefile) `trivy`, `trivy-dir`, `versions-check` | out of `TRIVY_IMAGE` on Linux; on macOS `make trivy` refuses and names the image, which runs as `docker run --rm <TRIVY_IMAGE> …` (Q-HA-388) |
| The container scan | [release.yml](../../.github/workflows/release.yml) job `container-scan` | `make trivy`, then `make scan-image` for each image |
| The test profiles | [values-dev.yaml](../../deploy/dev/values-dev.yaml), [values-vuln.yaml](../../deploy/dev/values-vuln.yaml), [values-restore.yaml](../../deploy/dev/values-restore.yaml), [up.sh](../../deploy/dev/up.sh), [k8s-matrix.sh](../../deploy/dev/k8s-matrix.sh) | the image scanning off but in `vuln`, which loads the image into the nodes; the platform matrix reads the init container back and loads nothing (Q-HA-382, Q-HA-386, Q-HA-387) |

Tests, one tier each: the chart test `TestR_HA_070_TheLoaderWritesTheDatabaseThatTheScannerReadsReadOnly` (the init container, its command,
security context, resources and mount, `trivy.image` equal to `TRIVY_IMAGE`, a mirrored image with `global.imagePullSecrets`, nothing of it
in another pod); `make versions-check`; and the end-to-end case of the set `vuln`, which reads the live pod's init container and its exit
code, the mounts, and the analyser version every image scanner reports, which only the copied binary can answer.

**Measured on the kind cluster** (2026-11-21, a cluster of this machine, an Apple M1 Ultra of 20 cores, arm64, under a load of 30 to 80 from
other builders, so every figure is an upper bound; a measurement, not a test). The release image is 83,309,810 bytes, 246,494,610 with the
analyser before, and its file list (`docker create` and `docker export`) has `usr/local/bin/quader` alone. Two scanner pods on nodes that
had never held the analyser's image, with the image scanning switched on in the default profile and the image of the pin from Docker Hub:

| Step | Pod 1 | Pod 2 | From |
|---|---|---|---|
| The pull of `TRIVY_IMAGE` by the node (58,556,870 bytes as the kubelet counts them) | 15.6 s | 13.5 s | the kubelet's event `Pulled` |
| The copy: the init container's process from its start to its end | 0.33 s | 0.95 s | containerd's `startedAt` and `finishedAt` of the container |
| The scanner's start: the container `quader` started to its log line `scanner listener bound`, which follows the analyser's answer of its version | 1.69 s | 0.59 s | containerd and the scanner's log |
| The container `quader` started to the pod `Ready` | about 2.6 s | about 2.0 s | the pod's condition (seconds) |
| Scheduled to `Ready` | 21 s | 19 s | the pod's conditions |

The copy belongs to `65532:65532` with mode 0755 and 163,184,800 bytes; the init container ran as user and group 65532 with a read-only root
file system, no capability, no new privileges and the runtime's seccomp profile, with `trivy-bin` its one writable mount; `quader` mounts
`trivy-bin` and `trivy-db` read-only (containerd's runtime spec of each container, read with `crictl inspect` on the node). The load of the
Quader image into the four kind nodes took 41 s for the image without the analyser (`up.sh`, under a load of about 60) and 85.7 s for the
image with it (`kind load docker-image`, under a load of 35 to 52), so a leg that loads the image alone gains tens of seconds on this machine;
the runners were not measured.

### The image scanning's page (R-VULN-053)

`GET /api/v1/vulnerabilities/image-scans` ([vulnerabilities_views_api.go](../../internal/api/v1/vulnerabilities_views_api.go)
`GetVulnerabilityImageScans`) answers what the image scanning does now from `report.Service.ImageScans`
([image_scans.go](../../internal/vuln/report/image_scans.go)): two statements of `store.Images.ScanStates`
([image_states.go](../../internal/vuln/store/image_states.go)), `VulnImageScanStates` (the rows of active repositories grouped by state,
code, whether a pending row's call runs within `Config.ScanCallBound` and whether a scanned row's `db_digest` is not the database in use,
with the earliest `created_at` of each group) and `VulnImageLastFailure` (the row with the latest `failed_at`, which `VulnImageFailed` sets
since migration 00156). `lastScanFailure` gives the repository and the image of the last failure only to a holder of `content:metadata-read`, and
of an image the repository keeps from the caller the code, the attempts and the time alone (`malwareScope.withholds`, Q-VULN-79610). The page,
[vulnerability-settings.ts](../../web/src/app/features/settings/vulnerability-settings.ts), reads it beside the sources, today's database
and the scanners; [web-ui.md](web-ui.md) has its row.

## Tests that pass now

These contract tests carry their requirement IDs in comments or in names that say what they pin; the evidence of a requirement comes from the tests of its work package (Q-ROAD-5).

| Test | What it pins |
|---|---|
| [advisory_test.go](../../internal/vuln/advisory/advisory_test.go), [affects_test.go](../../internal/vuln/match/affects_test.go), [vuln_test.go](../../internal/vuln/vuln_test.go), [metrics_test.go](../../internal/vuln/metrics/metrics_test.go) | ranks, attribution, the audit id and URL rules, the OSV event JSON, the matcher's cases, the transitions, the verdict, the member's defaults and decode, the task defaults against the configuration, the families against the spec |
| [vulnerabilities_test.go](../../internal/repository/vulnerabilities_test.go) | `PATCH npm-all {"vulnerabilities": {"enabled": false}}` is 422 with the reason `not_for_kind` at `/vulnerabilities` (at the level of the document the service validates), the generic format likewise, the partial member, the read model and the policy |
| [vulnerabilities_test.go](../../internal/config/vulnerabilities_test.go) | the defaults, and the refusals of R-VULN-025's criterion |
| [capabilities_test.go](../../internal/formats/capabilities_test.go), [vulnerability_test.go](../../internal/formathost/vulnerability_test.go) | `CapabilitiesOf` finds the adapter, the catalog's ecosystem, a host that has not wired the scanning is not complete |
| [vulnerabilities_triage_test.go](../../internal/authz/vulnerabilities_triage_test.go) | the capability's role sets and its place among the system scope items |
| [formats_allowlist_test.go](../../internal/archtest/formats_allowlist_test.go) | a format may import the two leaves and nothing else of the scanning |
| [TestVulnMigration](../../test/integration/postgres/vuln_test.go) | the schema |
| [vulnflow](../../test/integration/vulnflow) | `TestR_VULN_015_E4b3_E4b4_TheFlowFromTheAdvisorySourceToTheBlockedDownload`: no fake behind any port, three replicas of the real application. The test advisory source is imported by `vuln-sync-osv` started through the task API; the `vuln-evaluate` job writes the findings of `quader-test-vuln@1.0.0` published to a local repository (`matchPublicAdvisories: always`) and cached through an npm remote (its host listed in `vulnerabilities.matching.public_upstreams`); a publish after the import is evaluated in its own commit; the findings API of another replica lists them; a triage PATCH confirms and blocks one (an open finding blocks nothing); the download is refused in npm's shape on another replica, through the virtual repository, and only in the blocked repository; lifting the block serves it again; `quader-test-mal@1.0.0` is refused on a remote miss with no upstream tarball request and nothing stored; npm's bulk audit names the advisory in mode `local` with no upstream request |

## Contract files

A work package that edits one of these has made a contract change: say so in the review and update this page.

[internal/vuln](../../internal/vuln) (root), [internal/vuln/advisory](../../internal/vuln/advisory), [internal/vuln/match/match.go](../../internal/vuln/match/match.go),
[internal/vuln/metrics](../../internal/vuln/metrics), [internal/formats/vulnerability.go](../../internal/formats/vulnerability.go), the Host and capability parts of
[internal/formats/host.go](../../internal/formats/host.go) and [formats.go](../../internal/formats/formats.go), `internal/formats/testdata/contract.txt`,
[catalog.go](../../internal/formats/catalog/catalog.go), [formathost/vulnerability.go](../../internal/formathost/vulnerability.go), the migrations 00035 and 00036,
[tables_vuln.go](../../internal/meta/postgres/tables_vuln.go), [config/vulnerabilities.go](../../internal/config/vulnerabilities.go) (the keys and defaults; A changes only the ecosystem rule),
[audit/events_vuln.go](../../internal/audit/events_vuln.go), the M4b block of [errs/codes.go](../../internal/errs/codes.go), the capability in `internal/authz`, the M4b blocks of
[api/openapi.yaml](../../api/openapi.yaml), the layer rows of [archtest/layers.go](../../internal/archtest/layers.go) and the format allow-list of [archtest/imports.go](../../internal/archtest/imports.go),
the member in [repository/document.go](../../internal/repository/document.go), `validate.go` and `repository.go`, the step list of [app/steps.go](../../internal/app/steps.go), and the structure
(not the blocks) of [app/wire_vuln.go](../../internal/app/wire_vuln.go).
