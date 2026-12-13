# Maven F7 · Maven repositories in the local, remote and virtual class, with Gradle's basics

> **State (2026-12-13):** MVN-P1 and MVN-1 to MVN-9 built (Java in the end-of-life data, the leaves, the class local, its reads, the remote, the presets and the mirror, the virtual, the view and its extractors, the exposure, the sweep); MVN-10 and MVN-11 in work. Specified in this change:
> [formats/maven.md](../../spec/formats/maven.md) (R-MVN-001 to R-MVN-026, Q-MVN-1 to Q-MVN-24, H-3410 to H-3426) and the page's rows in
> [spec/README.md](../../spec/README.md). No platform page gains a requirement; the platform rows F7 changes are named per package below.
> Twelve packages, 21 builder-days. The owner chose on 2026-12-13 that a sweep of a snapshot's superseded builds exists and is off by
> default (Q-MVN-27). A package that lands is deleted here in the same commit.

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
  ROWS -. "hourly, where turned on" .-> SW["maven-sweep: superseded builds after the window (MVN-9)"]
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
| Bounding a snapshot's builds | cleanup rules on versions (R-STOR-038); OCI's `oci-sweep` of untagged manifests ([sweep.go](../../../internal/formatdata/oci/sweep.go), `startOCISweep` of [wire_formats.go](../../../internal/app/wire_formats.go)) | superseded builds removed after a window where a repository turns it on (off by default) | a format-owned sweep in the same shape; the engine unchanged (Q-MVN-14) | R-MVN-009 (MVN-9) |
| Exposure | `Exposure()` in npm, NuGet, OCI, generic and ClamAV; not Helm, not PyPI | packages, versions with Maven ranges, pre-releases | the format's adapter | R-MVN-024 (MVN-8) |
| The format list and the legs | `FORMATS` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) names ten legs; `e2eFormats` of [e2elegs_test.go](../../../internal/tools/ciworkflows/e2elegs_test.go); no path of the repository matches the word `maven` | a leg of its own, its own image | the usual rows; the word `maven` is safe as a name pattern | R-MVN-026 (MVN-11) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct):

| FULL.md or the catalog said | Read on 2026-12-13 | Verdict |
|---|---|---|
| FULL.md F7: "metadata calculation, … layouts" | a document rendered from rows is never stale; Maven 3, 4 and Gradle speak one layout | no calculation step, one layout `maven` (Q-MVN-1, Q-MVN-9) |
| Catalog PKG-MAVEN-010, 011: snapshot naming modes and a maximum of unique snapshots | Maven 3 and Gradle deploy timestamped builds [V-doc]; Q-STOR-643 removed caps | timestamped only; superseded builds swept 7 days after their last read (Q-MVN-7, R-MVN-009, Q-MVN-27) |
| Catalog PKG-MAVEN-006, 018: two checksum policies | Quader hashes every byte (R-STOR-010, Q-STOR-640) [V] | Quader's sidecars; a remote checks the upstream's `.sha1` (Q-MVN-13, Q-MVN-15) |
| Catalog PKG-MAVEN-005, 023, 025, 028: switches for the POM check, POM rewriting, forced authentication, existence checks | — | none of the four (Q-MVN-8, Q-MVN-17, Q-MVN-18) |
| Catalog PKG-MAVEN-012: `overwrite` replaces a release | Maven caches a release for good | a release file never changes (Q-MVN-6) |
| Seven tests use `maven` as the name of an unregistered format: [facts_formats_test.go](../../../internal/app/facts_formats_test.go), [guide_api_test.go](../../../internal/api/v1/guide_api_test.go), [view_test.go](../../../internal/packages/view/view_test.go), [exposure_test.go](../../../internal/authz/exposure_test.go), [clientimages_test.go](../../../internal/tools/ciworkflows/clientimages_test.go), `web/e2e/renders/selection.spec.ts`, `web/src/app/views/packages/version-command.spec.ts` | they fail once `maven` is registered | each takes a name no format has, in the package that changes its truth: MVN-2 the first three, MVN-8 the exposure, MVN-11 the client images, MVN-10 the two web specs |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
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


What MVN-1 left for the packages after it [V in its tests]: a repeated element of a POM that names no coordinate takes the last value,
where Maven refuses the whole POM, so MVN-2 decides whether a deploy refuses every repeated element; a folder such as
`org/acme/lib/4.3-SNAPSHOT` reads both as an artifact's and as a snapshot version's level, and MVN-3 picks the snapshot level; the group
document keeps the first plugin of a prefix, so MVN-6 passes its members in resolution order.

What MVN-2 left [V in its tests, I where marked]: errors are one line of text already, and the document route answers `404` until MVN-3;
a version's facts live in the platform's version attributes (no versions table of Maven's own), and a minimal view exists for the
stored sort keys (MVN-7 extends it); `StoredVersions` and the tombstones are reset on removal only by MVN-3's removal hook; the host's
`DeclareChecksum` (`internal/formathost/sidecars.go`) has no unit test, only `mavenlocal` covers it (MVN-3); matrix parameters are not
read (H-3428) and a checksum file or `maven-metadata.xml` on `/files/` answers `400` (H-3429); that a plugin's `<configuration>` may
repeat elements (Q-MVN-28) is inferred, not checked against Maven [I].

What MVN-3 left: a group's document runs one version query per artifact with a main JAR (H-3442), to batch into one data-port query
(`GroupPluginFacts`) before large groups exist (MVN-7); whether Maven and Gradle retry a `503 malware_check_pending` is unverified (the
e2e set, MVN-11); the plugin prefix lives in the version's facts, read from every main JAR whatever its packaging (Q-MVN-12's note).
## The tests and what they cost in CI

What MVN-4 left: a remote reads the upstream's document at each request, so no version rows come from fetched documents and no
migration was needed; the probe is a `HEAD` of a file, not a document; `ignore` and `pass-through` answer `422` on a Maven remote, as
the SHA-1 check always runs; the download ahead of a version is its POM alone and the create form offers no preset (both MVN-5); a
stored file is never checked again, so a release replaced upstream goes unnoticed (H-3454, with MVN-5's mirror pass); a snapshot
version's document is served as the upstream wrote it and may name builds the caller cannot read (H-3455, once a reader of builds
exists); the descriptor's virtual slot is wired, its fields and handlers are MVN-6's; `docs/spec/README.md`'s status lines still call
Maven and Go not built.

What MVN-5 left: H-3454 stays open, as a mirror pass sees a stored file as present without the gate and cannot notice a release replaced
upstream (the mirror engine would have to compare a stored file's checksum with the upstream's: platform work); no `NameServer`, as
Maven's package document names the versions; the mirror reads only literal `groupId:artifactId` include patterns; Maven's remote form is
the generic one and shows the three presets, but no render screen holds it (MVN-10 adds `new-maven-remote` to `screens.ts` and Maven's
budget in `selection.ts`); the docs shot `upstream-registries` was retaken for 27 registries.

What MVN-7 left: the version page's data is built (`Describe`, `Find`, R-MVN-021 partly built), its screens are MVN-10's; a remote reads
the Java line from a fetched main JAR too; promotion (R-MVN-025) and the copy (R-MVN-011) wait for the platform's R-STOR-119 and
R-STOR-019; H-3442 (a group's document runs one version query per artifact) is in no package's row and needs a small one of its own
before large groups exist; `public_upstreams` gained `maven: [repo.maven.apache.org, repo1.maven.org]`, which matches MVN-5's Central
preset; the manual's vulnerability pages name Maven since the lander's commit.

What MVN-6 left: a caller who may not fill a remote member sees a remote's version only once its POM is stored (the fill that records the
version), so a snapshot of which only the JAR was stored is absent from the artifact document while its snapshot document names it; a
releases-only remote member still asks its upstream for a snapshot folder's document, as the folder also reads as an artifact's (H-3443);
`memberPolicy` and `memberRequest` read direct members only, and whether the core's plan flattens a nested virtual member's remotes is not
checked (if it does, a lookup of a member's configuration beside `MemberDelivery`, for every format); a group's document carries no partial
mark when a member is missing (H-3464, with the next change of the virtual engine); the kit host has no members, so `partialMark` and
check 21 check nothing for Maven, as for Go.

What MVN-8 left: a remote's hidden file and its file missing upstream answer different `404` texts ("The item does not exist upstream."
comes from the shared remote engine in `internal/proxy`, every format's remote); a rule that names packages only hides a group's
document, a rule by paths serves it (H-3470, with the authorization spec if prefix resolution through such rules matters); R-EP-018's
ETag of a filtered document is computed from the filtered bytes, as Go's, not from the endpoint's name and fingerprint.

What MVN-9 left: the two settings may stand on the general repository form through the generated setting texts; MVN-10 renders the form
and puts both behind the advanced settings; a removed build leaves a tombstone (the same bytes deploy again, others are refused with
`409`), and its restore waits for the trash; the in-memory twin records no storing time, so the earlier builds' `storedAt` is shown by
the integration case alone; no metric and no default entry in the maintenance configuration for `maven-sweep`.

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
in and **Test connection**, for a virtual its members; the release and snapshot policy and the sweep of earlier builds (off, its window holding 7 days) stand behind
**Advanced settings**. A package is named `groupId:artifactId`; a version shows the POM's name, description, licenses and SCM, its files
grouped by classifier and extension, its dependencies by scope, its `.asc` signatures, and for a snapshot its newest build and **Earlier
builds** (ten rows, then **Show all**), each named by its time and number; checksums and fingerprints stand in a file's details with a copy
action (R-UI-283). The setup shows `settings.xml`, `distributionManagement` and Gradle's Kotlin and Groovy blocks with the token read from
the environment. Rendered before landing in both schemes, wide and narrow, with a release of five files and a snapshot with 0, 3 and 40
earlier builds (hard rule 11).

## Questions for the owner

None open. A snapshot's earlier builds: the owner chose on 2026-12-13 a sweep that is off by default; a repository turns it on in its
advanced settings, its window then holding 7 days after the last read
([Q-MVN-27](../../spec/formats/maven.md#q-mvn-27--a-superseded-snapshot-build-is-removed-only-where-the-repository-turns-it-on)).

