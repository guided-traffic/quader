# Maven F7 · Maven repositories in the local, remote and virtual class, with Gradle's basics

> **State (2026-12-13):** specified, nothing built; MVN-1 and MVN-P1 in work. Specified in this change:
> [formats/maven.md](../../spec/formats/maven.md) (R-MVN-001 to R-MVN-026, Q-MVN-1 to Q-MVN-24, H-3410 to H-3426) and the page's rows in
> [spec/README.md](../../spec/README.md). No platform page gains a requirement; the platform rows F7 changes are named per package below.
> Twelve packages, 21 builder-days. One question for the owner is open (how long a snapshot's earlier builds are kept); it holds back
> MVN-9's default only. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-13 against `main` at `7a79b4191`. Marks: **[V]** read in this repository's code or a test's
record; **[V-live]** one request to the upstream named, on 2026-12-13; **[I]** computed or inferred. Builder-days and the seconds of tests to
come are estimates [I].

## F7 in one flow

A deploy with Maven into a local repository and a resolve with Gradle through a virtual repository over it and a remote of Maven Central:

```mermaid
flowchart TB
  D["mvn deploy (distributionManagement on maven-all)"] --> G0["GET …/4.3-SNAPSHOT/maven-metadata.xml<br/>(the next build number)"]
  G0 --> PUT["PUT jar, pom, .sha1, .md5 of build 8<br/>to the deploy target (MVN-6)"]
  PUT --> CK{"layout, versionPolicy,<br/>release immutable, POM = path?"}
  CK -- "no" --> E["400 / 409, one line of text (MVN-2, MVN-3)"]
  CK -- "yes" --> ROWS["item + version, build, file rows;<br/>sidecars checked (MVN-2)"]
  PUT --> MD["PUT maven-metadata.xml(.sha1): 201, discarded"]
  R["gradle build: implementation 'org.acme:lib:4.3-SNAPSHOT'"] --> V["GET …/maven-all/…/4.3-SNAPSHOT/maven-metadata.xml"]
  V --> ONE["the one member resolution picks (MVN-6)"]
  ONE --> RENDER["rendered from rows: per classifier and extension<br/>the newest build holding it (MVN-1, MVN-3)"]
  RENDER --> F["GET lib-4.3-20261213.101500-8.jar and .sha1"]
  R --> C["GET junit/junit/4.13.2/…"] --> RM["remote: fetched once with the upstream's .sha1,<br/>documents fresh 600 s, a 404 300 s (MVN-4)"]
  ROWS -. "hourly" .-> SW["maven-sweep: superseded builds after the window (MVN-9)"]
```

## The platform, today and what F7 needs

| Topic | Today [V] | What F7 needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| Adding a format | the contract `ContractVersion = 24` of [formats.go](../../../internal/formats/formats.go); twelve formats in [all.go](../../../internal/formats/all/all.go); the checklist "How to add a format" of [formats.md](../../developer/formats.md), Helm added by it on 2026-12-12 | a format package with three classes | none in the contract | R-MVN-001 (MVN-2, MVN-4, MVN-6) |
| Checksum files | `catalog.Facts.ChecksumSidecars` and [internal/sidecar](../../../internal/sidecar/sidecar.go), declared by generic alone ([generic.go](../../../internal/formats/generic/generic.go)); kit check 26 ([checks_sidecars.go](../../../internal/formats/formattest/checks_sidecars.go)) | sidecars on the format's own route; a computed document's checksums | none: the format calls `internal/sidecar` for files and hashes its rendered documents itself | R-MVN-012 (MVN-2, MVN-3) |
| A document from rows | Helm's index rendered per revision ([internal/formats/helm/index](../../../internal/formats/helm/index)); the route kind `Computed` | three `maven-metadata.xml` levels | none | R-MVN-010 (MVN-1, MVN-3) |
| Untrusted input | `untrusted.DecodeXML` ([xml.go](../../../internal/formats/untrusted/xml.go)), `NewZip` and `ReadEntry` ([zip.go](../../../internal/formats/untrusted/zip.go)), `OpenPGPSignatures` ([openpgp.go](../../../internal/formats/untrusted/openpgp.go)) | a POM, `plugin.xml`, class-file headers, `.asc` | none | R-MVN-007, R-MVN-022, R-MVN-023 (MVN-1, MVN-3) |
| A fill checked against a checksum | `BeforeArtifact` returns `Digests{SHA256, SHA512, SHA1, MD5}` ([hooks.go](../../../internal/formats/hooks.go)); PyPI reads its page through `h.Remote().Metadata` inside it ([remote.go](../../../internal/formats/pypi/remote.go)) | the upstream's `<file>.sha1` before the fill | none: the `.sha1` is read as a document of the remote | R-MVN-014 (MVN-4) |
| The Java runtime | `runtimeeol` knows nodejs, dotnet, dotnetfx, ansible-core, kubernetes, debian, ubuntu, python ([runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go)); `targetRule` judges .NET | Java by its line | one product row `ProductJava = "eclipse-temurin"`, label "Java", `targetRule` over the line's number; endoflife.date lists lines `8` to `27` [V-live] | R-MVN-023 (MVN-P1) |
| Bounding a snapshot's builds | cleanup rules on versions (R-STOR-038); OCI's `oci-sweep` of untagged manifests ([sweep.go](../../../internal/formatdata/oci/sweep.go), `startOCISweep` of [wire_formats.go](../../../internal/app/wire_formats.go)) | superseded builds removed after a window | a format-owned sweep in the same shape; the engine unchanged (Q-MVN-14) | R-MVN-009 (MVN-9) |
| Exposure | `Exposure()` in npm, NuGet, OCI, generic and ClamAV; not Helm, not PyPI | packages, versions with Maven ranges, pre-releases | the format's adapter | R-MVN-024 (MVN-8) |
| The format list and the legs | `FORMATS` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) names ten legs; `e2eFormats` of [e2elegs_test.go](../../../internal/tools/ciworkflows/e2elegs_test.go); no path of the repository matches the word `maven` | a leg of its own, its own image | the usual rows; the word `maven` is safe as a name pattern | R-MVN-026 (MVN-11) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct):

| FULL.md or the catalog said | Read on 2026-12-13 | Verdict |
|---|---|---|
| FULL.md F7: "metadata calculation, … layouts" | a document rendered from rows is never stale; Maven 3, 4 and Gradle speak one layout | no calculation step, one layout `maven` (Q-MVN-1, Q-MVN-9) |
| Catalog PKG-MAVEN-010, 011: snapshot naming modes and a maximum of unique snapshots | Maven 3 and Gradle deploy timestamped builds [V-doc]; Q-STOR-643 removed caps | timestamped only; superseded builds swept after a window (Q-MVN-7, R-MVN-009, question 1) |
| Catalog PKG-MAVEN-006, 018: two checksum policies | Quader hashes every byte (R-STOR-010, Q-STOR-640) [V] | Quader's sidecars; a remote checks the upstream's `.sha1` (Q-MVN-13, Q-MVN-15) |
| Catalog PKG-MAVEN-005, 023, 025, 028: switches for the POM check, POM rewriting, forced authentication, existence checks | — | none of the four (Q-MVN-8, Q-MVN-17, Q-MVN-18) |
| Catalog PKG-MAVEN-012: `overwrite` replaces a release | Maven caches a release for good | a release file never changes (Q-MVN-6) |
| Seven tests use `maven` as the name of an unregistered format: [facts_formats_test.go](../../../internal/app/facts_formats_test.go), [guide_api_test.go](../../../internal/api/v1/guide_api_test.go), [view_test.go](../../../internal/packages/view/view_test.go), [exposure_test.go](../../../internal/authz/exposure_test.go), [clientimages_test.go](../../../internal/tools/ciworkflows/clientimages_test.go), `web/e2e/renders/selection.spec.ts`, `web/src/app/views/packages/version-command.spec.ts` | they fail once `maven` is registered | each takes a name no format has, in the package that changes its truth: MVN-2 the first three, MVN-8 the exposure, MVN-11 the client images, MVN-10 the two web specs |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| MVN-P1 | The product Java of the end-of-life data: `ProductJava = "eclipse-temurin"`, label "Java", `targetRule` over the line's number; one case of the verdict test; R-VULN-056's product list | R-MVN-023 (the product) | `internal/vuln/runtimeeol/runtimeeol.go`, its test, `docs/spec/vulnerability-scanning.md` | unit: three lines of end-of-life data, milliseconds | 0.5 | — |
| MVN-1 | The leaves: the Maven 2 layout's parse (coordinates, builds, classifier, double extensions); the generic version order with ranges; the POM reader (parent, own properties, the bounds); the metadata model and its writer for three levels; `plugin.xml`'s `goalPrefix` and the class-file version of a JAR | R-MVN-003, R-MVN-004, R-MVN-007 (the reader), R-MVN-010 (the writer) | `internal/formats/maven/{layout,version,pom,metadata,jar}/` | unit: about 400 version pairs of Maven's reference tests, a dozen POMs, three golden documents, a JAR of about 600 bytes built in code; about 2 s | 2 | — |
| MVN-2 | The format with the class local: descriptor, routes, the layout `maven` and R-REPO-006's row, `maven.versionPolicy` and the settings schema (`settings.go`), the deploy's rules (a release once and its tombstone, builds, the base-version refusal, the POM check, a client's metadata discarded), the files' sidecars, the store and its migration (versions, builds, files, the POM's facts, tombstones), the commit hook and the revision, `RawDeployer`, `ScreenPublisher`, `formatPorts`; `maven` among `FormatName` and `LocalFormatName`; R-ARCH-005's and R-API-079's rows; three of the seven tests | R-MVN-001, R-MVN-002, R-MVN-005 to R-MVN-008 (the builds), R-MVN-012 (files), R-MVN-018, R-MVN-019 | `internal/formats/maven/{format,routes,settings,upload,store,hooks}.go`, `internal/formatdata/maven/store.go`, a migration `<n>_maven.sql`, `internal/formats/all/all.go`, `internal/app/wire_formats.go`, `api/openapi.yaml`, `test/integration/mavenlocal/` | kit: the conformance test, checks 10 and 26; integration `mavenlocal` (deploy, `409`, `400`, sidecars before and after), about 2 s | 2.5 | MVN-1 |
| MVN-3 | The local's reads: the three documents with `ETag` and `304`, their checksum files, the base-version read, plugin prefixes at the upload; removal's cascade, tombstones, restore; the signature declaration and the `.asc` detector; the Bastion's facts; `WriteError` in one line of text; R-SIG-002's, R-MAL-016's and R-STOR-010's rows | R-MVN-008 (the read), R-MVN-010, R-MVN-011, R-MVN-012 (documents), R-MVN-013, R-MVN-017, R-MVN-022, R-MVN-023 (the gate's answer) | `internal/formats/maven/{handlers_local,documents,signatures,bastion,errors,hooks_remove}.go`, `test/integration/mavenlocal/` | kit checks 12, 18, 19, 21, 25; integration `mavenlocal` (two snapshot builds, the documents' bytes and checksums, a removal), about 1 s more | 2 | MVN-2 |
| MVN-4 | The remote: the adapter (files `Download`, documents and base-version names `Metadata`, the `.sha1` read in `BeforeArtifact`), every descriptor field of the classes remote and virtual (periods, `MaxDocumentBytes`, `NotifyAreas`, `Probes`, `Catalogue` with `Lookup` and `NoLevels`, `VersionCanon`, `DownloadUnit`, `VerifyAnnouncedDigests`), the remote's version rows from fetched documents, the purge of the format's rows, the counting stub; `RemoteFormatName`; R-REPO-065's and R-OPS-049's rows | R-MVN-014 | `internal/formats/maven/{remote,format,handlers_remote}.go`, `internal/formatdata/maven/`, a migration `<n>_maven_remote.sql`, `internal/backup/fixup/maven.go`, `test/mavenstub/` on `test/stubkit`, `test/integration/mavenremote/` | unit: the stub, about 0.3 s; kit remote checks 4, 22, 23, 24, 28; integration `mavenremote` (a file once, a document revalidated, the negative cache, a `.sha1` mismatch, a snapshot upstream), about 3 s | 2.5 | MVN-3 |
| MVN-5 | The presets (`maven-central`, `google`, `gradle-plugins`), the probe, `ProbeHinter`, the catalogue's `Lookup` and `VersionProbe`, `NameServer`, the mirror's lister; R-REPO-062's and R-REPO-066's rows, the hint `noSearch` | R-MVN-015 | `internal/formats/maven/{presets,probe_hint,catalogue,names_server,mirror}.go`, `test/integration/mavenremote/`, `docs/spec/repositories-and-proxy.md` | unit: the hint, about 0.2 s; kit check 22; integration (a shadowing check, a mirror pass), about 1 s | 2 | MVN-4 |
| MVN-6 | The virtual: the artifact's and the group's documents merged from rows, the snapshot document of one member, the deploy target, the members skipped by `versionPolicy`; `VirtualFormatName`; kit check 5 | R-MVN-016, R-MVN-017 | `internal/formats/maven/{virtual,handlers_virtual}.go`, `test/integration/mavenvirtual/` | unit: the merge over fakes, 0.2 s; integration `mavenvirtual` (a local and the stub), about 2 s | 1.5 | MVN-4 |
| MVN-7 | The view and its extractors: the POM's facts, files grouped, dependencies by scope; the Java extractor and its source in `runtimeSources()`; `DependencyRanges`, `VersionLiner`, `VulnerabilityAdapter` (OSV `Maven`); R-STOR-038's row and `TestR_VULN_038_…`'s row | R-MVN-004 (lines), R-MVN-023, R-MVN-025 | `internal/formats/maven/{view,dependencies,cleanup,vulnerability}.go`, `internal/formatdata/maven/facts.go`, `internal/packages/runtimes/runtimes.go`, `internal/formats/all/runtimes_test.go`, `internal/app/wire_remote_describe.go` | unit: the extractor over the JAR of MVN-1, ranges and lines, about 1 s; kit check 11 | 2 | MVN-2, MVN-P1 |
| MVN-8 | `Exposure`: packages, paths, versions with Maven ranges, pre-releases; the documents filtered by it; R-EP-018's row; `exposure_test.go`'s unregistered name | R-MVN-024 | `internal/formats/maven/exposure.go`, `internal/formats/maven/documents.go` (the filter), `internal/authz/exposure_test.go`, `docs/spec/endpoints.md` | unit: ranges and globs, 0.2 s; integration `mavenlocal` (an endpoint's rule), about 1 s | 1 | MVN-3 |
| MVN-9 | The sweep of superseded builds: `maven-sweep` hourly, the window `maven.snapshotBuildRetentionDays` with the owner's default, the dry run, the earlier builds in the version's API data | R-MVN-009 | `internal/formatdata/maven/sweep.go`, `internal/formats/maven/settings.go`, `internal/app/wire_formats.go` | unit: the sweep over fakes, 0.3 s; integration `mavenlocal` (a window of one day under a test clock), about 1 s | 1.5 | MVN-3; question 1 for the default |
| MVN-10 | The screens and the setup: the snippets of `maven` and `gradle` for three classes, the guide, the clients in the web's lists, the creation flow with the presets and the advanced settings, the version page (the POM's facts, files, dependencies, **Earlier builds**), the renders; the two web specs' unregistered name | R-MVN-020, R-MVN-021 | `internal/formats/maven/{setup,guide}.go`, `internal/formats/maven/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/`, `web/src/app/views/packages/`, `web/e2e/renders/selection.ts` | kit check 8; web unit specs; the renders of hard rule 11 | 2 | MVN-5, MVN-7, MVN-9 |
| MVN-11 | The e2e set `maven`: the client image `test/e2e/mavenclients` (Temurin JDK 21, Maven 3.10.3, Gradle 9.9.4, the deploy and dependency plugins prefetched; pins `E2E_MAVENCLIENTS_IMAGE`, `MAVEN_VERSION`, `GRADLE_VERSION` with checksums, kept current by Renovate), the stub in the cluster, the four cases, the leg's paths, `e2e-maven`, the nightly's `format-maven`, test-cost.md's section | R-MVN-019, R-MVN-026 | `test/e2e/maven_test.go`, `test/e2e/mavenclients/`, `deploy/dev/{mavenstub,maven-clients}.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `renovate.json`, `.github/workflows/{release,performance}.yml`, `internal/tools/ciworkflows/`, `docs/developer/test-cost.md` | e2e, four cases with the stub's three artifacts and the test's JARs of about 600 bytes; the step about 2 min | 1.5 | MVN-5, MVN-6 |

F7: 21 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Days 0 to 9 | Then |
|---|---|---|
| 1 | MVN-1 (0 to 2), MVN-2 (2 to 4.5), MVN-3 (4.5 to 6.5), MVN-4 (6.5 to 9) | MVN-5 (9 to 11) |
| 2 | MVN-P1 (0 to 0.5), MVN-7 (4.5 to 6.5), MVN-8 (6.5 to 7.5), MVN-9 (7.5 to 9) | MVN-10 (11 to 13) |
| 3 | — | MVN-6 (9 to 10.5) |
| 4 | — | MVN-11 (11 to 12.5) |

The longest chain is MVN-1 → MVN-2 → MVN-3 → MVN-4 → MVN-5 → MVN-10, about 13 days. Side by side without a shared file: MVN-7's
methods live in files of their own and add no descriptor field; MVN-8 and MVN-9 touch `documents.go` and `settings.go`, which MVN-4 does
not, and every descriptor field of the classes remote and virtual is MVN-4's, so MVN-5 and MVN-6 touch no `format.go`. MVN-P1 names no
format and runs in no format's leg. F6's packages ([go-plan.md](go-plan.md)) touch the same shared rows (`all.go`, `api/openapi.yaml`,
`wire_formats.go`, `e2e-legs.sh`, the two workflows and the `ciworkflows` tests): MVN-2, MVN-4, MVN-6 and MVN-11 do not run beside a GO
package that edits one of them.

Notes for the builders [I]: the cases' `settings.xml` names Quader's mirror `central`, so the plugins the image prefetched from Maven
Central count as available (Maven's local repository records the repository's ID); each case runs `mvn` with `--strict-checksums`, so a
wrong sidecar or document checksum fails it; Gradle runs with the Groovy DSL and `--no-daemon`.

## The tests and what they cost in CI

| Tier | F7 [I] | Mean of §17 [V] | What every push gains [I] |
|---|---|---|---|
| Unit | about 6 s: the leaves 2 s, the format 3 s, the product milliseconds | 88 s; Helm 6.8 s, PyPI 6.8 s | the job `unit tests`: about 6 s |
| Kit | about 0.5 s | 0.5 s | inside the unit job |
| Integration | about 8 s in `mavenlocal`, `mavenremote`, `mavenvirtual`, placed by the shards' rule (a, c, d) | 200 s; Helm 4.8 s, PyPI 7.3 s | about 8 s on one or more shards |
| e2e leg `e2e (maven)` | the step about 2 min (four cases of 5 to 25 s, JVM starts included; the pod and the stub 30 s with the image cached); the leg about 8 min in CI, as PyPI's 7.2 min plus the longer step | 18 min; PyPI 7.2 min, Helm 6.4 to 8.5 min | only a push that changes Maven's own files: about 8 runner minutes; the image rebuilt only when its key changes, 1.5 to 2.5 min |
| Client image | about 365 MB compressed: the JDK 213.6 MB, Gradle 135.1 MB, Maven 9.3 MB, two plugins with their dependencies about 5 MB [V-live sizes] | PyPI's 323 MB [V] | `e2e (maven)` only |
| Nightly `format-maven` | about 10 min, in the lane that ends first | lanes 2 and 3 end at 151 to 168 min, lane 1 at 260 [V] | none on a push |

The leg's paths, an explicit list in `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh):

```text
^internal/formats/maven/
^internal/formatdata/maven/
^(internal|cmd)/(.*[/_.])?maven([/_.]|$)
^test/mavenstub/
^deploy/dev/(mavenstub|maven-clients)\.yaml$
^test/e2e/maven_
^test/e2e/mavenclients/
```

**With 25 formats** the cost stays a constant of the format's own: the leg starts on these paths alone, a change of shared code runs npm's
leg and not Maven's, no other leg loads the image, and the nightly gains about 10 minutes in one lane, which still ends below lane 1. What
the deploy, the documents, the remote and the virtual repository do between a client and the upstream is tested once, in process, in the
three integration areas; the e2e set keeps one case per thing a client does differently.

## Screens

By "simple by default" (R-UI-067): "New Maven repository" asks the class, the key, for a remote the three presets with Maven Central filled
in and **Test connection**, for a virtual its members; the release and snapshot policy and the window of earlier builds stand behind
**Advanced settings**. A package is named `groupId:artifactId`; a version shows the POM's name, description, licenses and SCM, its files
grouped by classifier and extension, its dependencies by scope, its `.asc` signatures, and for a snapshot its newest build and **Earlier
builds** (ten rows, then **Show all**), each named by its time and number; checksums and fingerprints stand in a file's details with a copy
action (R-UI-283). The setup shows `settings.xml`, `distributionManagement` and Gradle's Kotlin and Groovy blocks with the token read from
the environment. Rendered before landing in both schemes, wide and narrow, with a release of five files and a snapshot with 0, 3 and 40
earlier builds (hard rule 11).

## Questions for the owner

**1. How long are a snapshot's earlier builds kept?** A CI that deploys `4.3-SNAPSHOT` on every commit adds a build each time: its JAR,
POM, sources and their checksum files. Maven and Gradle read only the newest build; an earlier one is read only by a build that names its
stamp. [Q-STOR-643](../../spec/storage.md) (yours, 2026-12-06) made cleanup rules the one bound of versions and left the unit of a snapshot to
this plan: a snapshot version is one version (Q-MVN-14), so its earlier builds need a bound of their own. For a tag's earlier images you
chose a window, configurable, 90 days by default (oci.md R-OCI-018, 2026-12-05).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A window of 90 days, as a tag's earlier images | a superseded build goes once it was superseded and last read 90 days ago; a detail setting per repository | the same default as OCI's | with 20 deploys a day of 1.5 MB, about 2.7 GB per artifact kept for builds nobody reads [I] |
| **(b) The same mechanism with 7 days (recommended)** | as (a), the field holding `7` | a build still read stays whatever the window; a week covers a weekend and a re-run of a pipeline that pinned a stamp; about 210 MB per artifact in the same case [I] | a default that differs from OCI's |
| (c) The newest N builds per snapshot, removed on arrival | the catalog's "maximum unique snapshots" | a fixed count | the per-push cap you removed with Q-STOR-643; a build still read can go |
| (d) No bound | builds stay until a cleanup rule removes the version | nothing to build | a per-commit CI grows without end |

Recommendation (b): OCI's window protects an image someone may set a tag back to; a snapshot's earlier build has no such reader, and the
window's rule that counts from the last read keeps every build still in use. The spec carries (b) (R-MVN-009); MVN-9 takes your answer as
the field's value, and every other package is independent of it.
