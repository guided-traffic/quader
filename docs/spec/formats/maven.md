# Maven repositories

Status: specified on 2026-12-13 for block B's F7 and built whole; built are its rule libraries (MVN-1), the product Java of the end-of-life data
(MVN-P1), the deploy and the file reads of the class local (MVN-2) and its documents, removal, signatures and Bastion facts (MVN-3), and
the class remote with its presets and mirror (MVN-4, MVN-5), the class virtual (MVN-6), the view's facts and the adapters of the
scanning, the runtime, the dependencies and the cleanup (MVN-7), the exposure on an endpoint (MVN-8), the sweep of superseded snapshot
builds (MVN-9), the setup, the guide and the screens (MVN-10), the e2e set of Maven and Gradle (MVN-11), the copy and the promotion
(M8-5) and the screen's upload (FC-36). Every requirement names the package of [maven-plan.md](../../projektplan/plans/maven-plan.md) that builds it
(`MVN-<n>` the format's, `MVN-P<n>` the platform's). Facts marked [V] were read in the code at `7a79b4191` (2026-12-13).
sbt as a client of the format is specified on 2026-12-18 by the owner's order of that day ("sbt comes now", the Maven layout only, Ivy
later): R-MVN-027 to R-MVN-031 and the changes they make to R-MVN-003, R-MVN-006, R-MVN-008 and R-MVN-019, each naming its package of
[sbt-plan.md](../../projektplan/plans/sbt-plan.md) (`SBT-<n>`); their facts marked [V] were read at `8433f3b44` (2026-12-18). Built are
the stamp of a base-version deploy (SBT-2, R-MVN-028), a remote's read of an sbt plugin's legacy names (SBT-1, R-MVN-029), sbt's
setup, guide and screens (SBT-3, SBT-4, R-MVN-030) and sbt's case in the e2e set `maven` (SBT-5, R-MVN-031).

This page specifies how Quader serves Maven repositories: the format `maven` with the classes `local`, `remote` and `virtual`; the
Maven 2 layout that Maven, the Maven Wrapper, Gradle and sbt read and deploy to with plain `GET` and `PUT`; releases and timestamped snapshot
builds, and the stamp Quader gives a snapshot sbt 1 deploys by its base-version name; the `maven-metadata.xml` documents Quader computes;
checksum files and `.asc` signatures; how a remote reads Maven Central and other upstreams, sbt plugins' older file names included; how a
virtual repository merges its members; what is read of a POM and a JAR; the screens, the setup and the tests. sbt is a client of this
format and has no page of its own ([Q-MVN-57](#q-mvn-57--sbt-is-a-client-of-the-format-maven-with-no-format-and-no-page-of-its-own)). Mechanisms
shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, layouts, patterns, the virtual resolution and its merged metadata, claims and pins, the deploy target | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-003, R-REPO-006, R-REPO-018 to R-REPO-023) |
| Remote request path, flights, caches, the negative cache, presets, probes, the shadowing check, mirrors | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-048, R-REPO-062, R-REPO-065, R-REPO-066) |
| Ingestion, items, checksum files, the trash can, quotas, cleanup rules, copy of a version, conditional requests | [storage.md](../storage.md) (R-STOR-003, R-STOR-010, R-STOR-015, R-STOR-022, R-STOR-037 to R-STOR-039, R-STOR-119) |
| Basic credentials with any user name, the `401` challenge | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002) |
| Actions `deploy`, `overwrite`, `delete`, name and path patterns, hidden existence | [authorization.md](../authorization.md) (R-AUTHZ-005, R-AUTHZ-006, R-AUTHZ-016, R-AUTHZ-017) |
| Format contract, kit, untrusted input, the route table | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-008, R-ARCH-010, R-ARCH-028) |
| The fetch of a version, its dependencies | [api-and-ui.md](../api-and-ui.md) (R-API-079, R-API-085, R-API-086) |
| Vulnerability matching, the runtimes' end of life | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-009, R-VULN-038, R-VULN-056) |
| The malware gate, signatures, the Bastion, exposure rules | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002), [bastion.md](../bastion.md), [endpoints.md](../endpoints.md) (R-EP-012, R-EP-018) |

Covers: [features/formats/maven.md](../../features/formats/maven.md) (`PKG-MAVEN-*`): every P1 entry and the P2 entries `PKG-MAVEN-013`,
`PKG-MAVEN-024` and `PKG-MAVEN-028`; the other P2 entries and the Later entry are in the Deferred table. Of
[features/formats/jvm-other.md](../../features/formats/jvm-other.md) the sbt entries `PKG-JVM-012`, `PKG-JVM-014` and `PKG-JVM-016` (P2);
`PKG-JVM-013` and `PKG-JVM-015`, the Ivy layouts and Ivy proxies, are in the Deferred table.

External references, normative wherever this page does not say otherwise: Maven's [repository layout](https://maven.apache.org/repository/layout.html),
[repository metadata](https://maven.apache.org/repositories/metadata.html) and its
[model](https://maven.apache.org/ref/3.9.9/maven-repository-metadata/repository-metadata.html),
[checksums](https://maven.apache.org/resolver/about-checksums.html), [POM reference](https://maven.apache.org/pom.html),
[version order](https://maven.apache.org/pom.html#version-order-specification),
[settings](https://maven.apache.org/settings.html) and [mirrors](https://maven.apache.org/guides/mini/guide-mirror-settings.html);
Gradle's [Maven Publish plugin](https://docs.gradle.org/current/userguide/publishing_maven.html),
[declaring repositories](https://docs.gradle.org/current/userguide/declaring_repositories.html) and
[module metadata](https://docs.gradle.org/current/userguide/publishing_gradle_module_metadata.html); sbt's
[proxy repositories](https://www.scala-sbt.org/1.x/docs/Proxy-Repositories.html) and
[publishing](https://www.scala-sbt.org/1.x/docs/Publishing.html), and for what those pages leave open the sources of sbt at the tags
`v1.13.2` and `v2.1.3`, of sbt-coursier at `v2.1.16` (the resolver sbt 1.13.2 runs) and of Coursier at `v2.1.27` (the one sbt-coursier
pins).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/maven/<p>/<r>/` *(example)*: what a `<repository>`, `<mirror>` or `distributionManagement` `<url>` takes |
| `<p>/<r>` | The project key and the repository key; `maven-local`, `maven-central`, `maven-all` are example keys of the three classes |
| `<g>` | A group ID as a path, dots turned into slashes: `org.acme.tools` is `org/acme/tools` |
| `<a>`, `<v>`, `<c>`, `<ext>` | Artifact ID, version, classifier, extension: `http-client`, `4.2.0`, `sources`, `jar` |
| `<base>` | A snapshot's base version without `-SNAPSHOT`: `4.3` of `4.3-SNAPSHOT` |
| `<build>` | A snapshot build's stamp `<yyyyMMdd.HHmmss>-<n>`: `20261213.101500-7` |

Tags: [V] read in this repository's code; [V-live] one request to the upstream named, on 2026-12-13; [V-doc] read in the references above
on 2026-12-13; [V-e2e] seen by the set `maven` (R-MVN-026) with Maven 3.10.3 and Gradle 9.9.4 on 2026-12-13; [V-run] the client named,
run once in the set's client image against a stand-in on loopback that answers as Quader does, or against a replica of the integration
stack, on 2026-12-16; [I] inferred from the
clients' documented behaviour and not run here, proven by the test the requirement names. For sbt (R-MVN-027 to R-MVN-031): [V-doc] read in
the sources named above on 2026-12-18; [V-live] a request by hand to Maven Central or Docker Hub on 2026-12-18; [V-run] sbt 1.13.2 and
2.1.3 in the images `sbtscala/scala-sbt:eclipse-temurin-21.0.13.1_2_1.13.2_3.3.9` and `sbtscala/scala-sbt:eclipse-temurin-21_2.x`, run
offline on 2026-12-18 against a stand-in over TLS that answers as Quader does (the layout and its `400` and `404`, the `401` with
`realm="Quader"`, the computed documents and checksum files, a base-version name read as the newest build's file) and logged every request;
[V-e2e] sbt 1.13.2 against Quader in the set `maven` (R-MVN-031) on 2026-12-19, read from Quader's request log and the case's output.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| A repository is plain files under the Maven 2 layout read with `GET` and written with `PUT`; a client never lists a directory | [V-doc] layout | R-MVN-002, Q-MVN-3 |
| A deploy sends one `PUT` per file, then a `PUT` of each file's `.sha1` and `.md5`, then the `maven-metadata.xml` documents it merged from a `GET` before the deploy, with their checksum files; artifacts before metadata | [V-doc] metadata, [I] the order | R-MVN-006, Q-MVN-9 |
| Maven 3 and 4 deploy and resolve snapshots only as timestamped builds (`<a>-<base>-<build>.<ext>`); the build number comes from the snapshot version's document read before the deploy | [V-doc] layout, metadata, [V-e2e] Maven 3's builds 1 and 2 | R-MVN-008, Q-MVN-7 |
| A `<mirror>` keeps the policies of the repositories it stands for: the super POM's `central` reads no snapshot, so behind a mirror of `*` Maven asks for a snapshot only when a profile names `central` again with snapshots enabled; without one `dependency:get` ends on `Could not find artifact <g>:<a>:jar:<v>-SNAPSHOT` | [V-e2e] | R-MVN-020, R-MVN-026 |
| A resolver finds a snapshot's file through the `<snapshotVersion>` of its classifier and extension, else through `<snapshot>` | [I] | Q-MVN-10 |
| A download is checked against `<file>.sha1`, then `.md5`, by default with a warning; `--strict-checksums` fails the build | [V-doc] checksums, [I] the default, [V-e2e] a strict resolve over Quader's checksum files | R-MVN-012 |
| Credentials are sent on a `GET` only after a `401` with `WWW-Authenticate: Basic`, on a `PUT` at once; a `404` is never retried with credentials | [V-e2e] Maven's and Gradle's first `GET` of a resolve met one `401`, no `PUT` met one; [I] the `404` | R-MVN-018 |
| A refusal prints its status alone, neither the reason phrase nor the body: Maven 3.10.3 ends with `Could not transfer artifact <g>:<a>:<ext>:<v> from/to <server id> (<repo>): HTTP Status: 409` | [V-e2e] | Q-MVN-22 |
| A `503` is retried by default, Maven 3.10.3 and 3.9.16 3 times, each after the response's `Retry-After`, Gradle 9.9.4 twice, after 1 s and 2 s, whatever `Retry-After` says; Maven 3.10.3 prints one `[WARNING] GET request to <url> failed (attempt 1 of 4) due to status 503. Retrying in 30000 ms (due to Retry-After header with seconds value 30)...` per retry, Maven 3.9.16 and Gradle nothing; a `503` that persists ends the build with exit code 1 and the status line (Maven 3.10.3 `HTTP Status: 503`, 3.9.16 `status code: 503, reason phrase: Service Unavailable (503)`, Gradle `Received status code 503 from server: Service Unavailable`); the next run asks again, no client keeps the failure; Maven 4 has no release yet (4.0.0-rc-7 is the newest) and was not run | [V-run] | R-MVN-023 |
| The retries are set by `-Daether.transport.http.retryHandler.count=<n>` (Maven 3.10, resolver 2.0.27), `-Daether.connector.http.retryHandler.count=<n>` (Maven 3.9, resolver 1.9.27), each with `.interval` (default 5000 ms, times the attempt, used without `Retry-After`) and `.intervalMax` (default 300000 ms): a longer wait is cut to it by resolver 2.0.27 and ends the retries at once in resolver 1.9.27 (with `intervalMax=1000` and `Retry-After: 2`, Maven 3.10.3 retried after 1 s, 3.9.16 sent one request and failed), and Gradle's internal system properties `org.gradle.internal.repository.max.tentatives` (requests in all, default 3) and `org.gradle.internal.repository.initial.backoff` (ms, default 1000, doubled per retry), on the command line or as `systemProp.` in `gradle.properties` | the clients' classes `ConfigurationProperties` and `ErrorHandlingModuleComponentRepository` read with `javap`; [V-run] each changed the count | R-MVN-023 |
| Gradle's `maven-publish` writes timestamped snapshots, a `.module` file beside the POM and the metadata documents; Gradle resolves `1.+` and `latest.release` from the artifact's document | [V-doc] Gradle, [V-e2e] a release's `.module` and `1.+`, [I] the rest | R-MVN-019 |
| Maven's and Gradle's HTTP transports (Java's TLS socket) send no SNI for a host without a dot such as `localhost`; `java.net.http` sends it | [V-e2e] | R-MVN-026, Q-MVN-43 |
| Maven Central: `maven-metadata.xml` is `text/xml` with an `ETag` and no `Cache-Control`; artifacts are `application/java-archive`, an `.asc` of 228 bytes `text/plain`; `maven-core` 4.0.0-rc-5 has no `.sha256`, no `.sigstore.json` and no `.module` (`404`, `text/html` bodies); `org/apache/maven/apache-maven` names `<release>4.0.0-rc-7</release>` | [V-live] | R-MVN-014, Q-MVN-15, Q-MVN-19 |
| Maven Central's publishing requirements ask an `.md5`, a `.sha1` and an `.asc` for every file, accept `.sha256` and `.sha512`, and name no Sigstore bundle | [V-live] | R-MVN-012, Q-MVN-19 |
| Current releases: Maven 3.10.3 and 4.0.0-rc-7, Gradle 9.9.4 | [V-live] | R-MVN-026 |
| `mvn archetype:generate` reads the catalogues `remote,local` by default; remote is `archetype-catalog.xml` of the repository with the id `archetype`, else of `central`, else of the mirror that stands for one of them, with that mirror's credentials, then the catalogue's `.sha1`; where none answers it offers its built-in list | [V-doc] the parameter and the ids, [V-run] the mirror, the credentials and the `.sha1` (Maven 3.9.16, archetype plugin 3.4.0, 2026-12-26), [I] the built-in list | R-MVN-4900 |
| The plugin takes a JAR as an archetype when it holds `META-INF/maven/archetype-metadata.xml`, `META-INF/maven/archetype.xml` or `META-INF/archetype.xml`; the POM's packaging does not decide | [I] | R-MVN-4900 |
| sbt 1.13.2 publishes through Ivy (`sbt-ivy/2.3`): one `PUT` per file, then its `.sha1` and `.md5`, the POM first, then the JAR, `-sources.jar` and `-javadoc.jar`; no `GET` before and no `maven-metadata.xml` at any level; a snapshot by its base-version names (`lib_3-0.1.0-SNAPSHOT.jar`), never stamped | [V-run] | R-MVN-028, Q-MVN-54 |
| Its first `PUT` carries no credentials: after the `401` it sends that file again with them and every later request at once, so a JAR of 6 MB met no `401` | [V-run] | R-MVN-028, R-MVN-030 |
| A release's publish asks a `HEAD` of each file first (sbt 1.13.2 met `401`, then `404` with credentials); a `200` stops the publish in the client before its `PUT`, sbt 1.13.2 with `PUT operation failed because the destination file exists and overwriting is disabled`; a snapshot's publish asks none | [V-run] sbt 1, [V-doc] sbt 2's `checkRemoteOverwrite` | R-MVN-030 |
| A refusal: sbt 1.13.2 prints `Server returned HTTP response code: 400 for URL: <url>` and no body; sbt 2.1.3 prints `PUT <url> failed: <status> <reason><body>` | [V-run] sbt 1, [V-doc] sbt 2 | R-MVN-030 |
| sbt 2.1.3 publishes without Ivy (`sbt/2.1`): for a `-SNAPSHOT` a `GET` of `<v>/maven-metadata.xml` first (`404` is build 1), then each file under `<a>-<base>-<yyyyMMdd.HHmmss>-<n>`, UTC, with its `.sha1` and `.md5`, then the snapshot version's `maven-metadata.xml` with its own; no artifact-level document; credentials at once, matched by host | [V-doc] `GenericPublisher.scala`, [V-run] | R-MVN-027 |
| sbt resolves through Coursier (sbt 1.13.2 through lm-coursier 2.1.16 over Coursier 2.1.27): a snapshot by its base-version POM first, `<v>/maven-metadata.xml` only when that fails; versions, a range and `latest.integration` from `<g>/<a>/maven-metadata.xml`, an HTML listing of the folder only when that fails; each file, then its `.sha1`; no `HEAD` before a `GET` | [V-doc], [V-run] sbt 1 and 2 asked the base-version POM and JAR and no document | R-MVN-008, R-MVN-027 |
| Coursier sends credentials only after a `401` whose realm is the credential's (or to a credential without one), and only to the credential's host: every file is asked twice (254 `401` for 254 `200` in one sbt 1 build); a `404` is not asked again with credentials, and is remembered for the TTL | [V-doc] `DirectCredentials.autoMatches`, [V-run] a credential of realm `Wrong` failed `unauthorized: <url> (Quader)` | R-MVN-018, R-MVN-030, H-4254 |
| A snapshot and a document are changing: kept for `COURSIER_TTL` (24 h by default), then a `HEAD`; fetched again when the answer has no `Last-Modified` or a newer one | [V-doc] | R-MVN-027 |
| Against Quader sbt 1.13.2's publish of a snapshot met one `401` and then twelve `201` (the POM, the JAR, the sources and the javadoc JAR, each with `.sha1` and `.md5`); its resolve asked the base-version POM and JAR, each after a `401`, and no document; Coursier asks a file's `.sha1` also after the file's `404` | [V-e2e] | R-MVN-028, R-MVN-031 |
| Without the override sbt 1.13.2's build reads its own resolvers before the repositories file's entries: a resolver of the build that holds the snapshot's older bytes wins over Quader | [V-e2e] the case with the override's line removed | R-MVN-030, Q-MVN-60 |
| Credentials are sbt's `credentials` setting alone: those of `build.sbt` do not reach the meta-build (`project/`), whose resolve then fails `unauthorized: … (Quader)`; a `global.sbt` (`~/.sbt/1.0/` for sbt 1, `~/.config/sbt/2/` for sbt 2) reaches both; Coursier's `credentials.properties` and `COURSIER_CREDENTIALS` are not read, as lm-coursier replaces Coursier's credentials | [V-doc], [V-run] | R-MVN-030, Q-MVN-59 |
| The launchers of sbt 1 and 2 read `~/.sbt/repositories` and `-Dsbt.override.build.repos=true`; the runner script reads options from `~/.config/sbt/sbtopts`, a project's `.sbtopts` and `SBT_OPTS`; with the override sbt reads the file's repositories alone, for itself, its plugins and every build | [V-doc] the images' runner and boot properties, [V-run] sbt 1 | R-MVN-030, Q-MVN-60 |
| sbt plugins: sbt 1.13.2 publishes the Maven-valid names `<a>_2.12_1.0-<v>.*` by default and the legacy `<a>-<v>.*` in the folder `<a>_2.12_1.0/<v>/` only with `sbtPluginPublishLegacyMavenStyle := true`; Coursier asks the valid name, then the legacy one; sbt 2's plugins are Maven-valid and its one default plugin repository is Maven Central; sbt 1's meta-build adds the Ivy repositories `sbt-plugin-releases` and `typesafe-ivy-releases` unless the override is on | [V-doc], [V-run] the legacy name resolved after the valid name's `404` | R-MVN-029, Q-MVN-58, Deferred |
| Maven Central holds sbt-assembly 2.3.1 (`com/eed3si9n/sbt-assembly_2.12_1.0/2.3.1/`) under legacy names only, 2.5.0 under valid names; sbt-scalafmt 2.6.2 under valid names | [V-live] | R-MVN-029 |
| A Scala library's artifact ID carries its Scala version (`lib_2.13`, `lib_3`, sbt's `%%`); to the layout it is a plain artifact ID | [V-run] `lib_3` | R-MVN-027 |
| Current releases: sbt 1.13.2 and 2.1.3 (`org/scala-sbt/sbt/maven-metadata.xml`); `sbtscala/scala-sbt` with sbt 1.13.2 is 982 MB, about 533 MB compressed in Docker Hub's listing, with `~/.sbt/boot` of 76 MB and Coursier's cache of 99 MB | [V-live], [V-run] | R-MVN-031 |
| sbt's release archive `sbt-<v>.tgz` on GitHub (46 MB, its SHA-256 in `sbt-<v>.tgz.sha256` beside it) holds the runner script `bin/sbt`, which reads `~/.config/sbt/sbtopts`, and `bin/sbt-launch.jar`, the bytes of Maven Central's `org.scala-sbt:sbt-launch` (SHA-256 equal for 1.13.2); Maven Central publishes `.sha1` and `.md5` for the launcher, no `.sha256` | [V-live] 2026-12-19 | Q-MVN-62 |

## The format

### R-MVN-001 · The Maven format and its descriptor
Priority: **P1** · Covers: PKG-MAVEN-001

Status: **Built**: the format is registered with the classes local (MVN-2, [format.go](../../../internal/formats/maven/format.go))
remote (MVN-4, [remote.go](../../../internal/formats/maven/remote.go)) and virtual with `priorityMembers` (MVN-6,
[virtual.go](../../../internal/formats/maven/virtual.go)), the remote's rows of the descriptor (`probePath`, the TTLs,
`checksumAlwaysVerified`, `checksumRequireUnsupported`, `MaxDocumentBytes`, `VersionCanon`, `DownloadUnit`, `Probes`, `Catalogue`,
`NotifyAreas`), its data port ([formatdata/maven](../../../internal/formatdata/maven/store.go)), `RawDeployer`, `ScreenPublisher` and on
the remote adapter `Catalogue` and `VersionProber`; kit `TestR_MVN_001_R_MVN_022_Conformance`. MVN-5 added `upstreamPresets`
([presets.go](../../../internal/formats/maven/presets.go)) and on the remote adapter `MirrorLister` and `ProbeHinter`. MVN-10 added
`clients` ([setup.go](../../../internal/formats/maven/setup.go)) and the guide ([guide.go](../../../internal/formats/maven/guide.go)), kit check 8.
MVN-6 added the class virtual with `priorityMembers` and its adapter ([virtual.go](../../../internal/formats/maven/virtual.go), kit check 5).
MVN-7 built `VulnerabilityAdapter`, `VersionLiner` and `DependencyRanges` (R-MVN-023, R-MVN-025) and the view's facts (R-MVN-021).
M8-5 added `ItemsCopier` ([copy.go](../../../internal/formats/maven/copy.go), kit check 31).

The format `maven` is registered in `internal/formats/all` ([all.go](../../../internal/formats/all/all.go) [V]) after `go` (F6), with this
descriptor; `GET /api/v1/formats` returns it:

| Field | Value | Why |
|---|---|---|
| `name`, display name | `maven`, `Maven` | the name the ecosystem's users know; Gradle reads the same repositories (R-MVN-019) |
| `classes` | `["local","remote","virtual"]` | FULL.md F7 |
| `protocolBasePath` | `/api/maven/{project}/{key}/` | the URL a POM, a `settings.xml` and a Gradle build take (Q-MVN-1) |
| layouts | `maven`, the one built-in layout (R-REPO-006) | Maven 2 only; another answers `422 not_one_of` (Q-MVN-1) |
| `upstreamPresets` | `maven-central` (the default), `google` with a probe of its own, `gradle-plugins` | R-MVN-015, Q-MVN-15, Q-MVN-33 |
| `probePath` | `org/apache/maven/apache-maven/maven-metadata.xml` | R-MVN-015 |
| `defaultMetadataTtlSeconds`, `defaultNotFoundTtlSeconds` | `600`, `300` | Q-MVN-15 |
| `patternSubject`, `packageNames` | `name`, `true` | patterns, claims and rules act on `groupId:artifactId` (Q-MVN-2) |
| `noPackageDocument` | empty: a package's document is `<g>/<a>/maven-metadata.xml` | R-MVN-010 |
| `priorityMembers`, `pinsAndClaims`, `ownershipDefault` | `true`, `true`, `enforce` | a local's group keeps remotes away from it (R-MVN-016) |
| `checksumSidecars` | `true` | Maven fetches and deploys `.sha1` and `.md5` beside every file (R-MVN-012) |
| `checksumAlwaysVerified`, `VerifyAnnouncedDigests` | `true` | a remote checks a fetched file against its upstream's `.sha1` (R-MVN-014) |
| `checksumRequireUnsupported` | `true` | an upstream announces a SHA-1 alone, so `require` could only refuse every file (Q-MVN-32) |
| `wiki`, `unlistable`, `namespaces` | `false`, `false`, none | a POM's description is shown; nothing to list |
| `clients` | `maven`, `gradle` | R-MVN-020 |
| `PropertyPrefix` | `maven.` | `maven.groupId`, `maven.artifactId`, `maven.version`, `maven.classifier` on every file (R-MVN-003) |
| `MaxDocumentBytes` | 128 MiB | an upstream's `archetype-catalog.xml` (R-MVN-4900); every other document is read to 4 MiB (R-MVN-014) |
| `VersionCanon` | the version as its folder names it (R-MVN-004) | delivery rules and the catalogue |
| `VersionFetch` | `FetchLeadFile`, the POM | every resolve reads the POM; a version of packaging `pom` has nothing else (Q-MVN-24) |
| `DownloadUnit` | `DownloadUnitVersion` | a POM, its JAR and its sources one caller fetches are one download (Q-MVN-24) |
| `Probes` | `maven.file.get`, `HEAD`: a version's file names its version; a document is no probe | R-MVN-015, R-REPO-065 |
| `PassThrough` | `true` | a file is answered from the remote engine's answer and never read back from the store, so a remote may pass it through ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595); kit check 32 |
| `Catalogue` | `Lookup` from the artifact's document; `NoLevels` with its reason | R-MVN-015 |
| Bastion facts | error shape `catalog.ShapeText`; no route read with a body | R-MVN-022, Q-MVN-22 |
| `DataPort`, `NotifyAreas` | the format's store; `metadata_changed` | the side tables; a remote's document replaced |

- The format implements, of R-ARCH-008's tables, `ItemsRestorer`, `RawDeployer`, `ScreenPublisher`, `VulnerabilityAdapter`,
  `VersionLiner`, `DependencyRanges` and `Exposure`; on its remote adapter `Catalogue`, `VersionProber`, `MirrorLister` and `ProbeHinter`;
  no `NameServer`, as an artifact's document is its package document (R-REPO-048). It implements no `Yanker` and no `Deprecator` (Maven has neither; a relocation is a fact of the version, R-MVN-021) and no `VersionCopier`
  (Q-MVN-14).
- `internal/archtest` keeps the platform free of the format: no package outside `internal/formats/maven`, `internal/formatdata/maven` and
  the composition root names it ([imports.go](../../../internal/archtest/imports.go) [V]). The one platform change F7 needs names no
  format (MVN-P1, R-MVN-023).

### R-MVN-002 · Routes
Priority: **P1** · Covers: PKG-MAVEN-036

Status: **Built**: every route of the class local is built: the `PUT` and the read of a file and its checksum files (MVN-2,
[routes.go](../../../internal/formats/maven/routes.go), [handlers_local.go](../../../internal/formats/maven/handlers_local.go)), the
documents and the base-version name on `maven.metadata.get` (MVN-3, [documents.go](../../../internal/formats/maven/documents.go)); kit
`TestR_MVN_001_R_MVN_022_Conformance`, integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation` of `mavenlocal`. The reads of the class
remote are built (MVN-4, [handlers_remote.go](../../../internal/formats/maven/handlers_remote.go)); integration
`TestR_MVN_014_ARemoteProxiesAnUpstreamInTheMaven2Layout` of `mavenremote`. The reads of the class virtual are built (MVN-6,
[handlers_virtual.go](../../../internal/formats/maven/handlers_virtual.go)), and its `PUT` is the dispatcher's to the deploy target; integration
`TestR_MVN_016_R_MVN_017_AVirtualRepositoryMergesItsMembersAndDeploysToItsTarget` of `mavenvirtual`.

Below `<repo>` (R-ARCH-005's route row; every path is the Maven 2 layout of R-MVN-003):

| Method | Path | Kind | Classes | Answer |
|---|---|---|---|---|
| `GET`, `HEAD` | `<g>/<a>/<v>/<file>` | `Download` | all | the stored file; a remote fetches and keeps it (R-MVN-014); a virtual resolves it (R-MVN-016) |
| `GET`, `HEAD` | `<g>/<a>/maven-metadata.xml`, `<g>/<a>/<base>-SNAPSHOT/maven-metadata.xml`, `<g>/maven-metadata.xml` | `Metadata`: computed from the rows (local, virtual), fetched and rendered (remote, Q-MVN-31) | all | the document of R-MVN-010 |
| `GET`, `HEAD` | `<g>/<a>/<base>-SNAPSHOT/<a>-<base>-SNAPSHOT[-<c>].<ext>` | `Metadata`; a remote fetches the build's file as a `Download` (Q-MVN-31) | all | the newest build's file (R-MVN-008) |
| `GET`, `HEAD` | `archetype-catalog.xml` at the root | `Metadata`: computed at each read | all | the archetypes the caller can fetch (R-MVN-4900) |
| `GET`, `HEAD` | any of the above plus `.sha1`, `.md5`, `.sha256`, `.sha512` | the kind of its file | all | R-MVN-012 |
| `PUT` | `<g>/<a>/<v>/<file>` and its checksum files | `Upload` | local; virtual with a deploy target | R-MVN-006 |
| `PUT` | a `maven-metadata.xml` and its checksum files | `Upload` | local; virtual with a deploy target | `201`, nothing stored (Q-MVN-9) |
| `DELETE` | any | — | all | `405`: removal is the management API's and `/files/`'s (R-MVN-013) |

- A path outside the layout, and the repository-root folders `.index/…` and `.meta/…`, answer `404` on a read and `400 invalid_path` on a
  `PUT` (Q-MVN-3). The root's `archetype-catalog.xml` and its checksum files are a computed document on a read (R-MVN-4900) and answer
  `400 invalid_path` on a `PUT`, with the sentence that the catalogue is computed (Q-MVN-5720).
- Every answer of a document and of a stored file carries a strong `ETag` and answers `If-None-Match` with `304`; a file's `ETag` is its
  SHA-256, a document's the SHA-256 of its rendered bytes (R-ARCH-005, the Bastion's duties).
- `/files/<p>/<r>/<path>` reads and writes the same items; a write through it passes the same checks (`RawDeployer`, R-MVN-006).

### R-MVN-003 · Coordinates, names and the Maven 2 layout
Priority: **P1** · Covers: PKG-MAVEN-002, PKG-MAVEN-038

Status: **Built**: the parse is built (MVN-1): `Parse`, `Path.String` (its inverse) and `ParseBuild` of
[layout/layout.go](../../../internal/formats/maven2/layout/layout.go); unit `TestR_MVN_003_*`. The rows, the properties and the `400` are
built (MVN-2): `properties` of [format.go](../../../internal/formats/maven/format.go) set by the deploy's hook
([hooks.go](../../../internal/formats/maven/hooks.go)), the `400 invalid_path` of [upload.go](../../../internal/formats/maven/upload.go);
integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation` (its case "a path outside the layout is refused"). An sbt plugin's legacy
name is built (SBT-1): `KindLegacyPluginName` and `File.Legacy` of layout.go; unit `TestR_MVN_029_AnSbtPluginsLegacyNameIsAKindOfItsOwn`.
The bound of a name is built (SRF-CLAIMLEN-1): `MaxPackageBytes` of layout.go; unit `TestR_MVN_003_APackageNameHasAtMost1024Bytes`.

```text
<g>/<a>/<v>/<a>-<v>[-<c>].<ext>[.asc][.<sha1|md5|sha256|sha512>]        a release or a snapshot build's file
<g>/<a>/<base>-SNAPSHOT/<a>-<base>-<yyyyMMdd.HHmmss>-<n>[-<c>].<ext>     a snapshot build (Q-MVN-7)
<g>/<a>/maven-metadata.xml                                               the artifact's document
<g>/<a>/<base>-SNAPSHOT/maven-metadata.xml                               the snapshot version's document
<g>/maven-metadata.xml                                                   the group's plugin prefixes
```

- **The package** is `groupId:artifactId` (`org.acme.tools:http-client`), kept as written, case included (Q-MVN-2). The group is the path
  up to the artifact's folder with `/` read as `.`; an artifact segment is 1 to 255 characters of `A-Za-z0-9._-`, not `.` or `..`, a
  group segment the same without `.`: Maven writes a group ID's dots as slashes, so `org.acme/lib/` would be a second path of
  `org.acme:lib`. The whole name has at most 1,024 bytes, the longest a claim can hold; a longer one is `400 invalid_path` naming the bound
  ([Q-MVN-64](#q-mvn-64--a-packages-name-has-at-most-1024-bytes)).
- **The version** is the version folder (R-MVN-004). A file belongs to it when its name starts with `<a>-<v>` (a release) or
  `<a>-<base>-<build>` (a snapshot, `<build>` matching `\d{8}\.\d{6}-\d+`, a UTC time that exists and a number from 1 without a leading
  zero, at most nine digits); the rest is `-<c>` and `.<ext>`, where the extension is the longest of the known double extensions (`tar.gz`,
  `tar.bz2`, `tar.xz`) or the text after the last dot, and never a checksum's or `asc`. A file name of more than 255 bytes, a checksum's
  ending not counted ([Q-GENERIC-21220](generic.md#q-generic-21220--the-ending-of-a-checksum-file-is-not-counted-into-the-bounds-of-a-path)), or of other
  characters than `A-Za-z0-9._+-`, one that fits neither, and a folder named by a build's version (`4.3-20261213.101500-7`, whose files
  lie in `4.3-SNAPSHOT`) are outside the layout (`400 invalid_path` on a `PUT`).
- Every stored file gets the properties `maven.groupId`, `maven.artifactId`, `maven.version`, `maven.classifier` (when it has one) and,
  for a build, `maven.build` (R-STOR-020).
- A checksum file and an `.asc` are files of the file they name; a Gradle `.module` file is a version file with the extension `module`
  (R-MVN-019).
- **An sbt plugin's legacy name**: in an artifact folder whose name ends in `_2.10_0.13` or `_2.12_1.0`, a file named
  by the artifact ID without that suffix (`sbt-assembly_2.12_1.0/2.3.1/sbt-assembly-2.3.1.pom`) is a file of the layout of its own kind,
  which a remote fetches and a local refuses (R-MVN-029, Q-MVN-58). Every other name outside the layout stays outside it.

### R-MVN-004 · Versions, their order, pre-releases and lines
Priority: **P1** · Covers: PKG-MAVEN-013

Status: **Built**: the order is built (MVN-1): `Check`, `Base`, `IsSnapshot`, `IsPrerelease`, `Order`, `Compare` and `Sort` of
[version/version.go](../../../internal/formats/maven2/version/version.go), `SortKey` of
[version/sortkey.go](../../../internal/formats/maven2/version/sortkey.go), `ParseRange` and `ParseConstraint` of
[version/ranges.go](../../../internal/formats/maven2/version/ranges.go); unit `TestR_MVN_004_*` over 1,184 pairs of Maven's reference
tests, and the port compared with Maven Resolver 2.0.27 itself on 205,984 comparisons without a difference [V, run on 2026-12-13]. The
`400` is built (MVN-2): unit `TestR_MVN_006_APathOutsideTheLayoutIsRefused`. The lines are built (MVN-7): `VersionLine` of
[cleanup.go](../../../internal/formats/maven/cleanup.go); kit check 11, unit `TestR_MVN_004_AVersionLineIsItsLeadingNumbers`.

- **Order** is Maven Resolver's generic version scheme ([version order](https://maven.apache.org/pom.html#version-order-specification)):
  numbers compared as numbers, the qualifiers `alpha` < `beta` < `milestone` < `rc` = `cr` < `snapshot` < the release < `sp`, other
  qualifiers after them in lexical order, `a1`, `b1`, `m1` short forms, trailing zeros ignored (`1.0` = `1`). Two strings the order
  makes equal are distinct versions ordered by their string (Q-MVN-4). A leaf `internal/formats/maven2/version` holds it, with the
  reference vectors of Maven's own tests as the unit test.
- **A pre-release** is a version with a qualifier the order places below the release (`alpha`, `beta`, `milestone`, `rc`, `cr`) and every
  snapshot version (`-SNAPSHOT`). The stored `Prerelease` answer feeds the cleanup's `prereleasesOnly` (R-STOR-038) and the exposure's
  `prereleases` (R-MVN-024).
- **A version line** (`VersionLiner`) is the version's leading numbers: major, minor, patch, one line; a version without a leading number
  has none. Each number is a dot-separated run of digits up to the first other character (`1.0.0.RELEASE` is 1, 0, 0; `2.0-rc1` 2, 0, 0); a
  number the version does not write is `0`.
- A version string is 1 to 128 characters of `A-Za-z0-9._+-`, not ending in `.`; else `400 invalid_version`.

### R-MVN-005 · Releases and snapshots in one repository
Priority: **P1** · Covers: PKG-MAVEN-003

Status: **Built** (MVN-2, MVN-4, MVN-6): one repository takes both kinds, and the setting `maven.versionPolicy`
([settings.go](../../../internal/formats/maven/settings.go)) refuses the other kind on a local's `PUT` and in a copy into it
(`policyRefusal`, [Q-MVN-850](#q-mvn-850--a-copy-asks-the-targets-version-policy-as-a-deploy-does)); unit
`TestR_MVN_005_AVersionPolicyRefusesTheOtherKind`, `TestR_MVN_005_ACopyAsksTheTargetsVersionPolicy`. The remote's half is built (MVN-4): a file, a checksum file, a snapshot document and a
base-version name of the other kind answer `404` without asking the upstream, on every road to the file (`BeforeArtifact`), and an
artifact's document leaves the other kind out; unit `TestR_MVN_014_AFileIsCheckedAgainstItsUpstreamsSHA1`,
`TestR_MVN_014_ARemotesDocumentListsTheUpstreamsVersionsAndTheHeld`. The virtual's half is built (MVN-6): a remote member that does
not take the kind is skipped for a file, a checksum file, a snapshot document and a base-version name, and its versions of the other kind
are left out of the merge; a local member answers what it holds; unit `TestR_MVN_016_AVersionComesFromTheFirstMemberThatHasIt`,
integration `TestR_MVN_016_R_MVN_017_AVirtualRepositoryMergesItsMembersAndDeploysToItsTarget`.

- A new repository takes releases and snapshots (Q-MVN-5): the creation flow asks nothing about it, and a `distributionManagement`
  with the same URL for `<repository>` and `<snapshotRepository>` works.
- The detail setting `maven.versionPolicy` (`releasesAndSnapshots` by default, `releases`, `snapshots`), behind the advanced-settings
  disclosure, restricts it: a local refuses a `PUT` of the other kind with `400 version_policy`, and a copy, a move or a promotion of such
  a version with the same code; a remote answers `404` for a path of the
  other kind without asking its upstream; a virtual skips a member that does not take the kind of the path.

### R-MVN-006 · Deploy: one `PUT` per file
Priority: **P1** · Covers: PKG-MAVEN-004, PKG-MAVEN-008, PKG-MAVEN-012

Status: **Built** (MVN-2): [upload.go](../../../internal/formats/maven/upload.go), [hooks.go](../../../internal/formats/maven/hooks.go);
integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation` of `mavenlocal` (its subtest "R-MVN-006 … a deploy by one PUT per file"), unit `TestR_MVN_006_*`. Matrix parameters on Maven's address
([Q-MVN-51](#q-mvn-51--matrix-parameters-are-read-on-mavens-own-address-a-put-takes-them-a-read-ignores-them)) and a checksum file or a
`maven-metadata.xml` through `/files/` ([Q-MVN-52](#q-mvn-52--through-files-a-checksum-file-and-a-maven-metadataxml-are-taken-as-the-maven-route-takes-them))
are built (LO-90): unit `TestR_STOR_009_AFormatsAddressTakesMatrixParametersWhereItDeclaresThem`,
`TestR_MVN_006_ADeployThroughFilesTakesWhatTheMavenRouteTakes`, integration subtests "R-STOR-009 …" and "R-MVN-006 … through /files/" of
`mavenlocal`. A base-version name is stamped (SBT-2, R-MVN-028): `deployStamped` of [stamp.go](../../../internal/formats/maven/stamp.go),
unit `TestR_MVN_028_ADeployThroughFilesAnswersTheStampedPath`. The screen's upload is built (FC-36,
[Q-MVN-50](#q-mvn-50--the-screens-upload-reads-the-pom-and-takes-a-release-version)):
[maven-upload-dialog.ts](../../../web/src/app/features/repositories/content/maven-upload-dialog.ts),
[maven-upload-plan.ts](../../../web/src/app/features/repositories/content/maven-upload-plan.ts), [maven-api.ts](../../../web/src/app/api/maven-api.ts);
web unit `maven-upload-plan.spec.ts`, `maven-upload-dialog.spec.ts`, `maven-api.spec.ts`, render `repository-maven-upload`.

```mermaid
flowchart LR
  P["PUT &lt;g&gt;/&lt;a&gt;/&lt;v&gt;/&lt;file&gt;"] --> L{"in the layout?<br/>kind allowed?"}
  L -- "no" --> E1["400 invalid_path / version_policy"]
  L -- "yes" --> R{"release file<br/>already stored?"}
  R -- "same bytes" --> OK1["200, nothing changes"]
  R -- "other bytes" --> E2["409 maven_file_exists"]
  R -- "no" --> POM{"a POM?"}
  POM -- "yes" --> C{"coordinates = path?<br/>(parent applied)"}
  C -- "no" --> E3["409 pom_coordinates"]
  C -- "yes" --> S["store, rows, revision raised: 201"]
  POM -- "no" --> S
  M["PUT …/maven-metadata.xml(.sha1)"] --> D["201, nothing stored (Q-MVN-9)"]
```

- A `PUT` needs `deploy` on the path (R-AUTHZ-006); a file goes through ingestion (R-STOR-003), the malware gate and the quota of every
  upload. Properties at deploy come in the header `Quader-Properties` or as matrix parameters after the repository key
  (`/api/maven/web/maven-local;build.number=17/…` *(example)*); both need `annotate` besides `deploy` (R-STOR-009). A read on such an
  address is served without them, since Maven reads the documents from the deploy URL during the deploy (Q-MVN-51). Every reader of
  the address outside the dispatcher reads it without them with the same cut (`qname.CutAddressMatrix`): the rate limiter's challenge
  from memory ([api-and-ui.md](../api-and-ui.md) R-API-016), so a document read without a credential during a deploy gets the
  challenge as it does without them; the limits' repository ([usage-and-limits.md](../usage-and-limits.md) R-LIM-005); and a Bastion,
  which serves a read as the address without them and refuses a write as every write ([bastion.md](../bastion.md) R-BAS-018).
- Through `/files/` the same file is the same deploy: a checksum file answers as R-STOR-010's (`201` with its file's description, `202`
  pending, `409 checksum_mismatch`), a `maven-metadata.xml` and its checksum files `201` without a body (Q-MVN-52).
- **A release file never changes** (Q-MVN-6): the same bytes again answer `200` and change nothing (a retried deploy passes); other bytes
  answer `409 maven_file_exists` for every caller, the holder of `overwrite` included (R-AUTHZ-006's formats with immutable versions). A
  removed release file can be deployed again only with the same bytes: its tombstone stays (R-MVN-013).
- **An interrupted deploy** leaves the version listed with the files that arrived. The same files sent again complete it; a build whose
  bytes differ needs a new version, also after this one is removed.
- **A snapshot build's file** is new by its stamp; the same stamp and name again is treated as a release file.
- A `PUT` of a base-version snapshot name (`<a>-<base>-SNAPSHOT.jar`) is stamped by Quader as a build's file (R-MVN-028, Q-MVN-54), on
  the format's route and through `/files/` alike; `/files/` answers the stamped path.
- A `PUT` of a `maven-metadata.xml` at any level, and of its checksum files, answers `201` and stores nothing; Quader's document is
  computed (R-MVN-010).
- A file's checksum files are R-STOR-010's: after the file `201` or `409 checksum_mismatch`, before it pending (R-MVN-012).
- A version row is written with its first file; the POM's facts fill it when the POM arrives (R-MVN-007).
- **The screen's upload** (Q-MVN-50): **Upload package** of a local repository's content view, and of a virtual one's with a deployment
  target, takes the POM and the files of one release version, chosen or dropped together. The screen reads the coordinates as R-MVN-007
  does (the parent's group ID and version, `${…}` from the POM alone) and lists each file's path before anything is sent: the POM as
  `<a>-<v>.pom` whatever its name, a file named `<a>-<v>.<ext>` or `<a>-<v>-<c>.<ext>` in the version's folder; a checksum file, a
  `maven-metadata.xml` and a file of another name are listed as not sent, with the reason. No POM, several, one it cannot read and a
  snapshot version are refused with the reason. Each file is one `PUT` through `/files/` with an upload token of its own (R-ANS-061's), the
  POM first; the first refusal holds back the files after it, and each file's row says what became of it.

### R-MVN-007 · The POM and its consistency check
Priority: **P1** · Covers: PKG-MAVEN-005

Status: **Built**: the reader is built (MVN-1): `Read`, `Coordinates` and `Resolve` of
[pom/pom.go](../../../internal/formats/maven/pom/pom.go); unit `TestR_MVN_007_*`. The check and its answers are built (MVN-2):
`checkPOM` of [upload.go](../../../internal/formats/maven/upload.go), unit `TestR_MVN_007_APOMNamesItsPathsCoordinates`. Only the identity's
elements are refused when repeated (Q-MVN-28). The facts the version shows are read by the version page (MVN-10, R-MVN-021).

- A `.pom` of a version (not a build's other files) is read within R-ARCH-028's bounds (1 MiB, XML without DTDs or entities,
  [xml.go](../../../internal/formats/untrusted/xml.go) [V]): `groupId`, `artifactId`, `version`, `packaging`, `parent`'s `groupId` and
  `version`, `name`, `description`, `url`, `licenses`, `scm`, `dependencies` with `scope` and `optional`, and `distributionManagement/relocation`.
  A POM declared ISO-8859-1 or US-ASCII is read as such (Q-MVN-26); an element of the identity (`groupId`, `artifactId`, `version`,
  `packaging`, `parent` and the parent's three) given twice is `400 invalid_pom`: Maven 3.10.3's reader refuses a duplicated tag, strict or
  not [V, run on 2026-12-13].
- **The check** (Q-MVN-8): the POM's `groupId` (else its parent's), `artifactId` and `version` (else its parent's) equal the path's; a
  snapshot build's POM names `<base>-SNAPSHOT`. A difference answers `409 pom_coordinates` with both triples in the detail; a POM that does
  not parse answers `400 invalid_pom`. A property in a coordinate (`${revision}`) is compared after the names `project.groupId`,
  `project.artifactId`, `project.version`, `project.parent.*` (also as `pom.*`) and then the POM's own `<properties>` are applied; one it
  cannot resolve, a cycle, and a resolution past 1,000 references, 32 levels or 4,096 bytes are `400 invalid_pom`.
- There is no switch to turn the check off, so an old artifact whose POM names other coordinates than the path it was put at cannot be
  deployed there. A remote's POMs are not checked: they are the upstream's (R-MVN-014).

## Snapshots

### R-MVN-008 · Snapshot builds
Priority: **P1** · Covers: PKG-MAVEN-010, PKG-MAVEN-013, PKG-MAVEN-038

Status: **Built** (MVN-2, MVN-3) for the class local: a build's files and its row of time, number, uploader and mark
([hooks.go](../../../internal/formats/maven/hooks.go)); a base-version name's file stamped as a build's (SBT-2, R-MVN-028,
[stamp.go](../../../internal/formats/maven/stamp.go)); the newest build and the read by the base-version name
(`snapshotName` of [documents.go](../../../internal/formats/maven/documents.go)); unit `TestR_MVN_008_ASnapshotIsDeployedUnderItsBuildsStamp`,
`TestR_MVN_008_ABaseVersionNameIsTheNewestBuildsFileOfItsKind`, integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation`. A remote's
read of a base-version name is built (MVN-4, Q-MVN-31): unit `TestR_MVN_008_ARemotesBaseVersionNameIsTheBuildItsUpstreamNames`,
integration `TestR_MVN_014_ARemoteProxiesAnUpstreamInTheMaven2Layout`. A virtual's read is built (MVN-6): the build the snapshot
document of the member R-MVN-016 picks names, read through the tiers (`virtualSnapshotName` of [handlers_virtual.go](../../../internal/formats/maven/handlers_virtual.go));
integration `TestR_MVN_016_R_MVN_017_AVirtualRepositoryMergesItsMembersAndDeploysToItsTarget`.

- **A snapshot version** (`4.3-SNAPSHOT`) is one version of its package (R-MVN-004, Q-MVN-14). **A build** is the set of its files that
  share one stamp `<yyyyMMdd.HHmmss>-<n>`; the stamp is the client's, read from the file name, or Quader's for a base-version deploy
  (R-MVN-028). Builds are rows below the version (time, number, uploader, and whether Quader stamped it), ordered by number, then stamp.
- **The newest build** of a snapshot version is the one with the highest number. Its files are what the snapshot's document names
  (R-MVN-010).
- **A read by the base-version name** `<a>-<base>-SNAPSHOT[-<c>].<ext>` on a local or a virtual answers the bytes of the newest build that
  holds a file of that classifier and extension among the files the caller may read, with that file's `ETag`; `404` when no build has
  one. The read is decided on the name's path and on the build file's own, so a path pattern that excludes the file refuses it. The read
  is decided as a download of the build's file and passes every gate of a download ([architecture.md](../architecture.md) Q-ARCH-140600,
  Q-ARCH-140610; unit `TestR_MVN_008_ABaseVersionNameIsDecidedAsTheDownloadOfItsBuild`,
  `TestR_MAL_013_ABaseVersionNameMeetsTheGatesOfItsBuildsDownload`); a Bastion keeps its answer as a document
  ([bastion.md](../bastion.md) R-BAS-023), since which build answers depends on what the caller may read and on what was deployed last. Its
  checksum files answer that file's digests. Maven 3 never asks it; the Maven 2 clients, Ivy and sbt do: Coursier asks the base-version
  POM before any document, in sbt 1 and 2 (R-MVN-027).
- A deploy of a base-version file name is stamped by Quader: the build is a row as every other, marked as stamped by Quader (R-MVN-028,
  Q-MVN-54).

### R-MVN-009 · Superseded snapshot builds
Priority: **P1** · Covers: PKG-MAVEN-011

Status: **Built** (MVN-9). Off by default, the owner's choice ([Q-MVN-27](#q-mvn-27--a-superseded-snapshot-build-is-removed-only-where-the-repository-turns-it-on)).
The sweep and its decision `dueBuilds` ([sweep.go](../../../internal/formatdata/maven/sweep.go)) over
[maven_sweep.sql](../../../internal/meta/postgres/queries/maven_sweep.sql), the task's registration in
[wire_formats.go](../../../internal/app/wire_formats.go), the settings in [settings.schema.json](../../../internal/formats/maven/settings.schema.json),
the members `earlierBuilds` and `earlierBuildCount` of a version's details (`earlierBuilds` of [view.go](../../../internal/formats/maven/view.go));
unit `TestR_MVN_009_ABuildIsDueOnceSupersededAndUnusedForTheWindow`, `TestR_MVN_009_TheWindowIsTheRepositorysDaysOrTheFieldsDefault`,
`TestR_MVN_009_ARepositoryABastionLeftUnreportedIsHeld`, `TestR_MVN_009_AChangedRetentionIsNotTheRuns`, `TestR_MVN_009_TheSweepIsOffAndItsWindowHoldsSevenDays`,
`TestR_MVN_009_ASnapshotVersionListsItsEarlierBuildsNewestFirst`, `TestR_MVN_009_AnOutsideCallersEarlierBuildsNameNoUploader`, integration
`TestR_MVN_002_ALocalRepositoryOnOneInstallation` (its cases R-MVN-009). The task's entry in the default `maintenance.tasks`
([maintenance.go](../../../internal/config/maintenance.go)) and the counter `quader_maven_sweep_builds_removed_total` (LO-91), counted by
the same integration case. The screen's **Earlier builds** (MVN-10,
[maven-builds.ts](../../../web/src/app/views/packages/maven-builds.ts), render `package-version-maven-snapshot`).

- A build that is no longer its snapshot's newest is **superseded**: it stays downloadable by its stamped name and listed under the
  version's **Earlier builds**, newest first: the details' `earlierBuilds` (each with `build`, `number`, `builtAt`, `storedAt`, the
  `uploader`'s name and `size`, at most 100) and `earlierBuildCount` ([Q-MVN-40](#q-mvn-40--a-versions-page-lists-at-most-100-earlier-builds-and-counts-them-all)).
  The `uploader` is named to internal callers only ([Q-SIG-2240](../signatures.md#q-sig-2240--who-is-shown-who-uploaded-a-file)); where no
  build names one, the screen has no column **Deployed by**.
- **By default nothing removes a single build**: a superseded build stays as long as its version, so a build a `pom.xml` pins by its stamp
  (`<version>4.3-20261213.101500-7</version>`) resolves also when every client reads it from its own cache. A cleanup rule or a person
  removes whole versions, a snapshot version with all its builds (Q-MVN-14).
- **Where a repository turns the sweep on**, a superseded build is removed once it has been superseded **and** was last downloaded (or,
  never downloaded, stored) at least the window ago, counted from the later of the two, by the task `maven-sweep` of a local repository
  (`30 * * * *`, queue `maintenance`, exclusive), at most 10,000 files a run, through the item store with the system actor `removal`; the
  snapshot's document then names what is left. The newest build is never removed by it. A build is superseded from the first storing of a
  live build above it ([Q-MVN-39](#q-mvn-39--a-build-is-superseded-from-the-first-storing-of-a-live-build-above-it)); the sweep decides
  each snapshot version under its package's lock, so a deploy or a removal meanwhile is read with the decision.
- **A saved window holds at once**, also for a run in progress: every removing transaction reads the switch and the window again under the
  lock of the repository's settings, and where they changed the run removes nothing more in that repository and names it under `held`
  ([Q-ARCH-114060](../architecture.md#q-arch-114060--a-saved-retention-holds-for-the-next-removal-of-a-run)).

```mermaid
flowchart LR
  T["maven-sweep, hourly"] --> R["local repositories with<br/>maven.snapshotBuildSweep"]
  R --> V["snapshot versions of two or more builds"]
  V --> L["per version, under the package's lock:<br/>dueBuilds(live files, now − window)"]
  L -->|"superseded and unread for the window,<br/>the window still the saved one"| X["RemoveIn, actor removal:<br/>tombstones, build row, .asc"]
  L -->|"newest, read or superseded recently"| K["kept"]
```

- The sweep is the repository's detail setting `maven.snapshotBuildSweep` (`false` by default) with its window
  `maven.snapshotBuildRetentionDays` (1 to 3650; the field holds `7`, used only while the sweep is on; a stored value that is no plain
  integer counts as `7` and stops no other repository's sweep,
  [Q-REPO-735](../repositories-and-proxy.md#q-repo-735--a-whole-number-of-a-formats-settings-is-stored-as-a-plain-integer)), the mechanism
  of OCI's untagged manifests (oci.md R-OCI-018). A build still read through Quader stays, whatever the window, as long as it is read within it; a read from
  a client's cache does not count, so a pinned build only caches read can go. `POST /api/v1/system/tasks/maven-sweep/run` with
  `{"dryRun": true}` counts what it would remove: the job's result names `repositories`, `superseded`, `buildsRemoved`, `filesRemoved`,
  `bounded` and `held`. `quader_maven_sweep_builds_removed_total` counts the builds a run removed; `maintenance.tasks.maven-sweep`
  (default `{enabled: true, schedule: "30 * * * *"}`) moves or stops the task ([operations-and-observability.md](../operations-and-observability.md) R-OPS-019).
- A download a Bastion served from its cache counts once its report arrives ([bastion.md](../bastion.md) R-BAS-140): while a registration
  that distributes the repository is overdue or lost a download within the window, the run removes nothing there and names the repository
  under `held` with the reason, as oci-sweep does (oci.md R-OCI-018). While deletions are paused (R-HA-025) a run removes nothing and ends
  with `paused`.

## Metadata

### R-MVN-010 · The computed `maven-metadata.xml`
Priority: **P1** · Covers: PKG-MAVEN-014, PKG-MAVEN-037

Status: **Built**: the writer is built (MVN-1): `Render` and `Newest` of
[metadata/metadata.go](../../../internal/formats/maven/metadata/metadata.go), and `Plugin` of [jar/jar.go](../../../internal/formats/maven/jar/jar.go), the
read of a plugin's `goalPrefix`; unit `TestR_MVN_010_*` with three golden documents, the bytes Maven 3.10.3's own writer writes of them
[V, run on 2026-12-13]. The documents of the class local are built (MVN-3): `handleDocument` and `renderDocument` of
[documents.go](../../../internal/formats/maven/documents.go), the prefix taken at the upload by `readPlugin` of
[facts.go](../../../internal/formats/maven/facts.go); unit `TestR_MVN_010_TheLocalsDocumentsAreTheWritersGoldenBytes` (the three documents
through the route equal the golden files), `TestR_MVN_010_ASnapshotFolderIsReadAsItsVersionsLevel`,
`TestR_MVN_010_AGroupsDocumentReadsAsMuchForTwentyPluginsAsForOne` (a group's read does not grow with its plugins), kit check 12,
integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation`. The virtual's are built (MVN-6, R-MVN-016).

Quader computes the three documents of a local repository from its rows at each read and stores none of them (Q-MVN-9):

| Level | Path | Content |
|---|---|---|
| Artifact | `<g>/<a>/maven-metadata.xml` | `groupId`, `artifactId`; `versioning`: `latest` (the highest version), `release` (the highest release), `versions` in ascending order, `lastUpdated` (Q-MVN-11) |
| Snapshot version | `<g>/<a>/<base>-SNAPSHOT/maven-metadata.xml` | `groupId`, `artifactId`, `version`; `versioning`: `snapshot` (`timestamp`, `buildNumber` of the newest build), `lastUpdated`, `snapshotVersions`: per classifier and extension the newest build holding such a file, with its `value` and `updated` (Q-MVN-10) |
| Group | `<g>/maven-metadata.xml` | `plugins`: per artifact whose newest version's main JAR holds a `META-INF/maven/plugin.xml` with a `goalPrefix`, its `prefix`, `artifactId` and `name` (the POM's `name`, else the descriptor's) (Q-MVN-12) |

- `modelVersion="1.1.0"`; times are UTC, `lastUpdated` and `updated` as `yyyyMMddHHmmss`, from the newest row the document reads, so the same
  rows render the same bytes. A document lists a version once a file of it is stored, so a client that resolves a range or
  `latest.release` during a release's deploy can be given a version whose JAR has not arrived; a level with nothing to list answers `404`.
- The order is fixed and the form is Maven's writer's (its element order, two spaces of indent): versions once each in R-MVN-004's order;
  a snapshot's file kinds the main files first, then by classifier and extension; plugins by prefix, one per prefix, the first given.
- Each answer is `text/xml`, with an `ETag` of its bytes and `304` to `If-None-Match`. Its checksum files are the digests of the same
  rendered bytes (R-MVN-012). They are rendered per request: where a deploy falls between a client's read of the document and of its
  checksum the two differ, which Maven reports as a warning, with `--strict-checksums` as a failure; a second run passes.
- A path that is both an artifact's folder and another group's (`org/acme/maven-metadata.xml` where `org.acme:x` and `org.acme.x:y` exist)
  carries both levels in one document, as the model allows. A folder whose last segment is a snapshot version
  (`org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml`) is the snapshot version's level; it answers as the artifact's level it also names
  (`org.acme.lib:4.3-SNAPSHOT`) only when the snapshot version lists nothing
  ([Q-MVN-30](#q-mvn-30--a-snapshot-versions-folder-is-read-as-the-snapshots-level-first)). While it lists one, a client cannot list
  that artifact's versions; its files are read by their own paths. No known build tool writes such an artifact ID; the owner kept the
  limit on 2026-12-15 ("(a) Als Grenze lassen").
- A document lists only the files the caller may read (R-AUTHZ-005), so it is `private` to the caller: `Cache-Control: private,
  max-age=0, must-revalidate`; the read is decided on the document's path first.
- **The plugin prefix is taken at the upload.** The deploy of a main JAR (no classifier, extension `jar`) reads its descriptor within
  untrusted's bounds and keeps the prefix and the descriptor's name in the version's facts beside the POM's, with the build it came from;
  a prefix of other than 1 to 128 letters, digits and `._-`, a name that is not text of at most 1,024 bytes, and a JAR the reader refuses
  name no plugin and are stored as they are. The reader refuses a JAR of more than 200,000 entries, 32 MiB of entry names or 2 GiB
  declared in all ([Q-MVN-27750](#q-mvn-27750--a-jars-facts-are-read-up-to-200000-entries)), in a remote as in a local repository; the JAR is stored, only its
  facts are not taken. A newer build's prefix replaces an older one's; the POM's arrival keeps it. The document names the prefix of the newest
  version alone, so where a plugin changed its prefix the older one stops resolving.
- **A group's document costs two statements whatever its size**: the group's main JARs, then the facts of each artifact's newest
  readable version in one statement (`GroupPluginFacts` of the data port).

```mermaid
flowchart LR
  rq["GET …/maven-metadata.xml"] --> az{"read on the path?"}
  az -- no --> e401["401 / 403"]
  az -- yes --> lv["levels of the path<br/>(snapshot first, Q-MVN-30)"]
  lv --> rows["live maven_files rows<br/>PathsAllowed per file"]
  lv --> pl["group: main JARs, then the facts<br/>of each newest version, one statement"]
  rows --> r["metadata.Render"]
  pl --> r
  r -- "nothing to list" --> e404["404 not_found"]
  r --> et{"If-None-Match = SHA-256?"}
  et -- yes --> n304["304"]
  et -- no --> ok["200 text/xml, ETag<br/>or .sha1/.md5/.sha256/.sha512 of the bytes"]
```

### R-MVN-011 · Metadata follows every change
Priority: **P1** · Covers: PKG-MAVEN-015, PKG-MAVEN-016

Status: **Built** (MVN-3) for the deploy, the removal and the restore of the class local: the documents read the live rows at each
request, and the hooks change those rows in the item's transaction and raise the revision ([hooks.go](../../../internal/formats/maven/hooks.go),
[hooks_remove.go](../../../internal/formats/maven/hooks_remove.go)); kit check 9, unit `TestR_MVN_013_ARemovalLeavesTombstonesAndRestoreLiftsThem`,
integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation`. Built (M8-5) for a copy and a move into a local repository
([storage.md](../storage.md) R-STOR-019): the copier writes the target's rows in the copy's transaction and raises its revision
([copy.go](../../../internal/formats/maven/copy.go)); kit check 31, unit `TestR_MVN_025_ACopiedVersionIsStoredAsItsDeploy`, the case
R-MVN-025 of the integration test. The sweep is MVN-9's.

- A deploy, a removal (a file, a build, a version, a folder through `/files/`), a restore from the trash, a copy and a sweep change rows in
  their transaction and raise the repository's revision; the next read renders the documents anew. There is no recalculation operation:
  nothing stored can fall out of step.
- Concurrent deploys of one artifact from several clients each add their rows; no deploy's version or build is lost, as it would be by the
  last client's `maven-metadata.xml` winning.

### R-MVN-012 · Checksum files
Priority: **P1** · Covers: PKG-MAVEN-006, PKG-MAVEN-007

Status: **Built** (MVN-2, MVN-3) for the class local: a file's checksum files, read and deployed before and after their file
([handlers_local.go](../../../internal/formats/maven/handlers_local.go), the host's pending checksums of Q-MVN-29), a document's and a
base-version name's ([documents.go](../../../internal/formats/maven/documents.go)); kit `TestR_MVN_001_R_MVN_022_Conformance` (check 26), unit
`TestR_STOR_010_AFormatsRouteDeclaresAChecksumFileAsFilesDoes` of the host's declaration, `TestR_MVN_010_TheLocalsDocumentsAreTheWritersGoldenBytes`,
integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation`. Built for the class remote (MVN-4, R-MVN-014): unit
`TestR_MVN_014_ARemoteRecordsWhatItFetchesAsALocalDoes`, integration `TestR_MVN_014_ARemoteProxiesAnUpstreamInTheMaven2Layout`.

- A file's `.sha1`, `.md5`, `.sha256` and `.sha512` are storage.md R-STOR-010's sidecars, answered from Quader's digests through
  [internal/sidecar](../../../internal/sidecar/sidecar.go) [V]: a read answers the lowercase hex; an upload after its file answers `201` or
  `409 checksum_mismatch`; one before it waits as pending and binds the uploader's file. No per-repository policy (Q-MVN-13).
- A document's checksum files are the digests of its rendered bytes; a `PUT` of them answers `201` and stores nothing.
- Checksum files are not listed as files and are the file's metadata: no download counts, no gate applies (R-STOR-010). A remote's
  delivery rules do apply: where they refuse the file, its checksum files answer the same refusal, stored or not
  ([Q-CUR-440](../remote-curation.md#q-cur-440--the-digest-of-a-stored-file-is-told-only-where-the-rules-deliver-the-file)).
- No answer carries a checksum header of its own; clients read the checksum files (Q-MVN-13).

### R-MVN-013 · Removal and restore
Priority: **P1** · Covers: PKG-MAVEN-016

Status: **Built** (MVN-3) for the class local: `OnItemsRemoved` and `OnItemsRestored` of
[hooks_remove.go](../../../internal/formats/maven/hooks_remove.go); kit check 9, unit `TestR_MVN_013_ARemovalLeavesTombstonesAndRestoreLiftsThem`,
`TestR_MVN_006_ARemovedFilesPathTakesItsOwnBytesAlone`, integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation`. A remote's removed
files are recorded by the same hooks (MVN-4); a remote's file fetched again after its removal takes the bytes its upstream holds then, and a
restore's purge of a remote's cache deletes its rows ([remote_purge.go](../../../internal/formatdata/maven/remote_purge.go), R-BAK-008).
The screens of a removal and a restore are the platform's, for Maven as for every format.

- A file, a build, a version or a folder is removed through the management API, the screens and `/files/`, with `delete` (R-AUTHZ-006).
  The removal's hook, in the removing transaction, makes each removed file's row a tombstone and drops a version row with its last live
  file (into the trash with a trash, else deleted). A removal takes a file's `.asc` along whatever its reason, into the trash with a trash
  (`ItemsEvent.Cascade`, [Q-STOR-744](../storage.md#q-stor-744--a-cascade-follows-the-reason-of-its-removal)); a permanent removal also takes a build's row with its last file, one in the trash can counted, so a restored build keeps its number and
  the next one gets the number above it. A version's row stays while a file of it lies in the trash can
  ([Q-STOR-857](../storage.md#q-stor-857--the-item-store-tells-a-hook-what-another-file-still-holds)). A purge leaves a path that holds a live file again alone ([Q-STOR-757](../storage.md#q-stor-757--a-purge-leaves-a-path-that-holds-a-live-item-again)).
- A removed file leaves a tombstone of its SHA-256 that stays (storage.md R-STOR-022: a format's tombstone survives the purge): a deploy
  of other bytes at its path answers `409 maven_file_exists`, the same bytes are taken again, so a client's cached copy never meets
  another file of the same name.
- A restore from the trash makes the file's tombstone live again (`ItemsRestorer`); the item store re-links its version, and the
  documents follow (R-MVN-011).

```mermaid
sequenceDiagram
  participant S as item store
  participant H as OnItemsRemoved
  participant R as maven_files and maven_builds
  S->>H: removed items and the reason
  H->>R: tombstone each file (removed_at)
  alt permanent
    H->>R: delete the build row without files, live or trashed
    H-->>S: Cascade of the file's .asc
  end
  H->>S: a version without live files: trash, or delete when none lies in the trash can
  H->>S: BumpRevision
```

### R-MVN-4900 · The archetype catalogue
Priority: **P2** · Covers: PKG-MAVEN-039

Status: **Built** for every class: the answer ([archetypes.go](../../../internal/formats/maven/archetypes.go)), each class's parts and
what the caller can fetch of them ([archetypes_parts.go](../../../internal/formats/maven/archetypes_parts.go)), the reader and the writer
([archetypes/](../../../internal/formats/maven/archetypes/archetypes.go)), the mark ([jar.go](../../../internal/formats/maven/jar/jar.go),
[facts.go](../../../internal/formats/maven/facts.go)); unit `TestR_MVN_4900_*` of the three packages, kit checks 3, 7, 12, 19 and 35,
the subtests `R-MVN-4900` of the integration areas `mavenlocal`, `mavenremote` and `mavenvirtual`, and
`TestR_MVN_4900_TheCataloguesPageReadsItsIndex` of `postgres`. `mvn archetype:generate` was run once by hand against a virtual of a local
and a remote member (2026-12-26): it listed both members' archetypes and generated a project from the local's.

```mermaid
flowchart LR
  G["GET archetype-catalog.xml"] --> C{class}
  C -->|local| H["the archetypes it holds"]
  C -->|remote| Q{"may the caller fill it, and<br/>has the upstream a catalogue?"}
  Q -->|yes| U["the upstream's entries"]
  Q -->|no| H
  C -->|virtual| M["each member's part in resolution order,<br/>a version once, from the first"]
  M --> H
  M --> Q
  H --> F["what the caller can fetch:<br/>version policy, claims and rules, exposure, read"]
  U --> F
```

- `GET` and `HEAD <repository>/archetype-catalog.xml` answer the archetypes the caller can fetch from this repository, in the form Maven's
  archetype plugin reads: one `archetype` per version with `groupId`, `artifactId`, `version` and, where the POM has one, `description` on
  one line. Nothing else is written; a client resolves every listed archetype from the repository it asked.
- An archetype is a version whose main JAR holds one of the descriptors the plugin looks for (`META-INF/maven/archetype-metadata.xml`,
  `META-INF/maven/archetype.xml`, `META-INF/archetype.xml`). The POM's packaging does not decide. The mark is read when the JAR is stored
  (a deploy, a remote's fetch) and travels with a copy; a JAR the reader refuses (R-MVN-010) gets none.
- A local repository lists every live version with such a JAR that the endpoint lets through and whose JAR and POM the caller may read; an
  artifact's versions newest first (R-MVN-004), a snapshot version once.
- A remote repository answers its upstream's catalogue, a document of the metadata period (R-MVN-014), with only the entries this
  repository would serve the caller: valid coordinates, a name the claims, pin rules and patterns leave to it, a version its version
  policy takes and the delivery rules and the endpoint let through, a POM and a JAR the caller may read. Where the upstream has no
  catalogue, and for a caller who may not fill the remote (R-AUTHZ-008), it lists what it holds; where the upstream fails and no copy is
  stored, what it holds with the partial mark.
- A virtual repository lists its members' parts in resolution order, each version once, from the first member that lists it. A remote
  member's part is the one above; a member that could not be asked is left out, and the answer carries
  `Cache-Status: quader; detail=partial` (R-REPO-020).
- Nothing to list answers `404`. The document is computed for every request; its `ETag` is the SHA-256 of its bytes and `If-None-Match`
  answers `304`; `.sha1`, `.md5`, `.sha256` and `.sha512` are the digests of the same bytes. No request holds a catalogue: a large one is
  rendered once for its digests and once as it is sent, and an answer whose archetypes changed in between is broken off.
- Bounds: Quader reads an upstream's catalogue of at most 128 MiB and 1,000,000 entries, else `502 upstream_item_too_large`; a copy
  of Maven Central's of 2025-08-16 had 17 MB and 69,346 entries. A document that is no catalogue answers `502 upstream_error`; the stored
  copy stays in both cases. A merged catalogue lists its first 1,000,000 entries and carries the partial mark when there are more.
- The catalogue cannot be uploaded: a `PUT` of it or of its checksum files answers `400 invalid_path` and says why (Q-MVN-5720).

## The remote class

### R-MVN-014 · The remote: upstreams, what expires, the check of a fetched file
Priority: **P1** · Covers: PKG-MAVEN-017, PKG-MAVEN-018

Status: **Built** (MVN-4): the adapter of [remote.go](../../../internal/formats/maven/remote.go), the reads of
[handlers_remote.go](../../../internal/formats/maven/handlers_remote.go), the fill's rows of
[remote_fill.go](../../../internal/formats/maven/remote_fill.go), the reader of an upstream's document
([metadata/read.go](../../../internal/formats/maven/metadata/read.go)), the purge of a restore
([remote_purge.go](../../../internal/formatdata/maven/remote_purge.go)); kit checks 4, 22, 23, 24 and 28 of `TestR_MVN_001_R_MVN_022_Conformance`,
unit `TestR_MVN_014_AnUpstreamsDocumentIsReadAsMavenReadsIt`, `TestR_MVN_014_AFileIsCheckedAgainstItsUpstreamsSHA1`,
`TestR_MVN_014_ARemoteRecordsWhatItFetchesAsALocalDoes`, `TestR_MVN_014_ARemotesDocumentListsTheUpstreamsVersionsAndTheHeld`,
integration `TestR_MVN_014_ARemoteProxiesAnUpstreamInTheMaven2Layout` of `mavenremote` over the counting stub
[test/mavenstub](../../../test/mavenstub/stub.go). A main JAR streams (`StreamsFill`, package MAVEN-STREAM,
[Q-MVN-63](#q-mvn-63--a-remotes-main-jar-streams-and-is-read-whole-before-its-last-64-kib)).

```mermaid
flowchart LR
  F["GET a file"] --> G{"stored?"}
  G -- yes --> S["the item"]
  G -- no --> C["BeforeArtifact: upstream's .sha1 (a document)"] --> U["fetch the file, its SHA-1 checked"] --> R["the item and its rows"]
  D["GET a maven-metadata.xml"] --> M["upstream's document (600 s)"] --> L{"snapshot level?"}
  L -- yes --> W["as the upstream wrote it"]
  L -- no --> X["rendered: upstream's versions and the held, delivered and readable ones"]
  B["GET a base-version name"] --> M2["snapshot version's document"] --> F
```

- A remote proxies one upstream URL in the Maven 2 layout and caches what clients ask (R-REPO-025). **A file** is fetched once and kept:
  releases and snapshot builds never change (`Download`). **A document** (`maven-metadata.xml` at every level, a checksum file of the
  upstream's and its `archetype-catalog.xml`) is kept for the remote's metadata period, 600 s by default, then revalidated with the upstream's `ETag` or `Last-Modified`; a
  failure serves the stale copy (R-REPO-027, R-REPO-029). An upstream `404` is remembered for the negative period, 300 s by default
  (R-REPO-028). A path outside the layout is never asked (Q-MVN-3).
- **The remote's check** (Q-MVN-15): before a file that is not stored is fetched, the upstream's `<file>.sha1` is read as a document and
  its SHA-1 announced to the engine (`BeforeArtifact`, read as Maven Resolver reads one: the first word, or the last of BSD's
  `SHA1 (<file>) = <hex>`); a difference stores nothing and answers `502 upstream_integrity_mismatch`; an upstream without a `.sha1`, or
  with one that names no SHA-1, stores the file with Quader's digests (H-3418). A stored file is not checked again (H-3454). Quader's
  own checksum files then answer for it (R-MVN-012); before the file is stored, a checksum file is the digest the upstream's names, `404`
  where it has none. A file the delivery rules refuse has neither (R-MVN-012).
- **The upstream's documents** are read within 4 MiB, else `502 upstream_item_too_large`, and refused with `502 upstream_error` when they
  are no metadata document; the archetype catalogue alone has the bound of `MaxDocumentBytes` and answers as R-MVN-4900 says. An artifact's and a group's level are rendered (Q-MVN-31): the upstream's versions and the versions the remote holds that it no
  longer lists (Q-REPO-494), less those the delivery rules or an endpoint's exposure refuse, the kind `maven.versionPolicy` does not take
  and those whose POM the caller may not read; the group's plugin prefixes whose artifact the caller may read. A snapshot version's level
  is served as the upstream wrote it (H-3455). A checksum file of a document is the digest of the bytes answered.
- **The mark of a version the repository no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored artifact-level `maven-metadata.xml` names every version,
  so a held version it leaves out is marked and one it names again loses the mark. A 404 marks nothing: a repository may publish no
  metadata at all, and a file's absence is not its version's. A person's screen of the artifact renews that document stored past its
  period in the background ([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)); everything else the screens show is a version's POM, a file no renewal changes.
- **A base-version name** reads the snapshot version's document and answers the build it names for the classifier and extension, fetched
  and kept as that build's file (Q-MVN-31). An upstream that holds such files without a snapshot document (a web server or a bucket sbt 1
  publishes to) is answered with `404` for them.
- **A main JAR streams** to the client that leads its fetch while it arrives; its SHA-1 and its plugin prefix and Java (R-MVN-023) are
  read from the spooled whole before its last 64 KiB go out, so that client's answer of a refused JAR is cut and every request that waited
  gets the `502`. A POM, and any file of at most 64 KiB, is held until the checks passed
  ([Q-MVN-63](#q-mvn-63--a-remotes-main-jar-streams-and-is-read-whole-before-its-last-64-kib)); every other file has no hook and streams.
- **The rows of a remote's versions**: a fetched file gets its row in `maven_files` and its build's in `maven_builds`, joins its version,
  and a POM becomes the version's lead with its facts when it is the newest build's, as a deploy's (R-MVN-006, R-MVN-008); a fill claims
  nothing and records no publish. The upstream's document is read at each request, so its versions are rows of no table.
- A remote of a snapshot upstream serves its snapshot documents and builds as above; its `maven.versionPolicy` restricts what it asks
  (R-MVN-005).
- A remote's POMs are read for the version's facts and never refused (R-MVN-007); one that does not read is stored without them and served
  as fetched (Q-MVN-17). A POM a deploy at its path would refuse carries the property `maven.unread` with the deploy's code (`invalid_pom`,
  `pom_coordinates`), and a copy of its version is refused (R-MVN-025) until a later release reads the stored POM and takes it
  ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)); unit
  `TestR_MVN_014_APOMADeployWouldRefuseIsMarked`.
- `integrity.checksumPolicy` keeps `verify-if-available` for a Maven remote: `require` answers 422 with the reason `not_for_kind`
  (Q-MVN-32), and so do `ignore` and `pass-through`, since the check above runs whatever the policy says (`checksumAlwaysVerified`).

### R-MVN-015 · The remote's presets, probe, catalogue and mirror
Priority: **P1** · Covers: PKG-MAVEN-017

Status: **Built** (MVN-4, MVN-5): `probePath`, the probe and the catalogue's lookup ([catalogue.go](../../../internal/formats/maven/catalogue.go);
kit check 22, unit `TestR_REPO_065_WhatAProbeOfMavenIs`) (MVN-4); the presets and their repositories in the project `upstream`
([presets.go](../../../internal/formats/maven/presets.go), `TestR_REPO_066_…`), a preset's own probe
(`catalog.UpstreamPreset.ProbePath`, `TestR_REPO_062_RegisterRefusesPresetsThatBreakTheRules`), the hint
([probe_hint.go](../../../internal/formats/maven/probe_hint.go), unit `TestR_MVN_015_TheHintTellsAWebSiteFromAMavenRepository`), a version's
files and the mirror ([mirror.go](../../../internal/formats/maven/mirror.go), unit `TestR_MVN_015_AVersionsDownloadIsItsPOMAndTheFilesThePOMNames`,
`TestR_MVN_015_AMirrorPassReadsTheVersionsTheEngineKeeps`, `TestR_MVN_015_AVersionWhosePOMHadToWaitIsPlannedAgain`, kit check 28) and the integration cases of
[catalogue_test.go](../../../test/integration/mavenremote/catalogue_test.go) (MVN-5). The shadowing check needed no code of its own: an
artifact's `maven-metadata.xml` is the format's package document (R-MVN-001), so the format implements no `NameServer`; its case writes
the virtual repository as rows before the replica starts.

| Preset | Display name | Upstream URL | `extraHosts`, no credential | Probe |
|---|---|---|---|---|
| `maven-central` (the default) | Maven Central | `https://repo.maven.apache.org/maven2/` | none | `probePath` |
| `google` | Google Maven | `https://maven.google.com/` | `dl.google.com` | `com/android/tools/build/gradle/maven-metadata.xml` |
| `gradle-plugins` | Gradle Plugin Portal | `https://plugins.gradle.org/m2/` | `plugins-artifacts.gradle.org`, `repo.maven.apache.org` | `probePath` |

- **The presets** (R-REPO-062, Q-MVN-15, [Q-MVN-33](#q-mvn-33--googles-preset-asks-a-probe-of-its-own-the-hosts-a-preset-redirects-to-are-its-extra-hosts)):
  each a switched-off repository of the project `upstream` (R-REPO-066), offered as one-click choices by the creation flow, the URL field
  holding Maven Central's. A host a preset's upstream redirects to is its extra host [V-live]: Google's repository redirects every path to
  `dl.google.com`; Gradle's portal a plugin's file to `plugins-artifacts.gradle.org` and every other path to Maven Central.
- **Test connection** asks `probePath` (`org/apache/maven/apache-maven/maven-metadata.xml`), which every repository that mirrors Maven
  Central holds; the URL of `google`, which holds none of Central's, asks the preset's own. The format's hint (`ProbeHinter`), each
  sentence after the address asked:

  | The answer | Code | Sentence |
  |---|---|---|
  | a web page with `2xx` | `maven_repository_expected` | "answered with a web page. A Maven repository's URL is the folder its group folders start in, such as https://repo.maven.apache.org/maven2/." |
  | `404` or `410` | `maven_probe_absent` | "is not there. Either the URL is not the folder a Maven repository's group folders start in, or the repository holds only its own artifacts and none of Maven Central's." |
  | a document, a refusal, a `5xx` | none | a refusal and a server's failure say nothing of the address |

  A `404` cannot tell a web site: Maven Central answers an absence with a page too [V-live].
- **The probe** (R-REPO-065) is a `HEAD` of a version's file (`maven.file.get`); a `GET`, a checksum file and a document hand over none.
  **A version's download**, ahead of a client or in a mirror pass, stores what a build fetches of it
  ([Q-MVN-34](#q-mvn-34--a-versions-download-is-its-pom-its-packagings-main-file-and-gradles-module)): the POM (a snapshot version's
  newest build's), then the main file its `<packaging>` names (none for `pom`, `.war` for `war`, a `.jar` for `jar`, `maven-plugin`,
  `bundle` and the other handlers that write one, the packaging's own name as the extension for any other, as Maven's default handler),
  and the `.module` where the POM carries Gradle's `published-with-gradle-metadata` marker. A POM that is not there, is refused or does
  not read plans itself alone. One that could not be fetched now (no room in the replica's memory, a wait before the upstream, an upstream
  that failed) ends the plan, which the pass or the download then asks for again, so that no version is stored without its main file.
  Sources, javadoc and signatures are fetched when a client asks for them.
- **The catalogue**'s `Lookup` reads an artifact's document for its versions, newest first. It offers no `Search`, whose hint is
  `noSearch` ([remote-curation.md](../remote-curation.md) Q-CUR-166): the layout has no search and lists no folders. The lookup takes
  `groupId:artifactId` and `groupId:artifactId:version` (the version left out), on the Gradle Plugin Portal also a plugin ID, looked up
  as its marker `<id>:<id>.gradle.plugin`; each preset links its site's search (Central's, Google's index, the portal's)
  ([R-CUR-029](../remote-curation.md#r-cur-029--where-the-upstream-answers-no-search-the-tab-upstream-links-the-providers-own-search-and-says-how-to-enter-a-name)).
- **The mirror** (R-REPO-051, `MirrorLister`): `names` alone, the `groupId:artifactId` the include patterns name literally. A pass's plan
  of an artifact reads its document and reads the POM only of the versions the engine keeps (the kind `maven.versionPolicy` takes, the
  delivery rules, the version bounds), newest first, each planned as its download above.
- **The shadowing check** (R-REPO-048) reads an artifact's `maven-metadata.xml` through the remote, its package document.

## The virtual class

### R-MVN-016 · The virtual repository
Priority: **P1** · Covers: PKG-MAVEN-022

Status: **Built** (MVN-6): the adapter ([virtual.go](../../../internal/formats/maven/virtual.go)) and the reads ([handlers_virtual.go](../../../internal/formats/maven/handlers_virtual.go));
unit `TestR_MVN_016_AVersionComesFromTheFirstMemberThatHasIt`, `TestR_MVN_016_ALocalMembersPartIsWhatItHolds`,
`TestR_MVN_016_AGroupsDocumentSaysThatAMemberIsMissing` (the partial mark, LO-91), kit `TestR_MVN_001_R_MVN_022_Conformance` (check 5), integration
[`TestR_MVN_016_R_MVN_017_AVirtualRepositoryMergesItsMembersAndDeploysToItsTarget`](../../../test/integration/mavenvirtual/virtual_test.go).

```mermaid
flowchart LR
  C[client] -->|"GET g/a/maven-metadata.xml"| M["core merge<br/>(merged-metadata cache)"]
  M --> L["local: versions<br/>from its rows"]
  M --> R["remote: upstream's document<br/>+ held versions"]
  M -->|"each version from the<br/>first member that has it"| F["handler: versions the caller<br/>may read in that member"]
  C -->|"GET g/maven-metadata.xml"| G["members in order:<br/>first plugin per prefix (Q-MVN-37)"]
  C -->|"GET …/v-SNAPSHOT/maven-metadata.xml"| S["first member that<br/>has the version, whole"]
  C -->|PUT| T[deploy target]
```

- A file resolves through the members in the tiers of R-REPO-019 (locals, remote caches, upstreams); a claim of a local's group or
  package keeps every remote away from it (R-REPO-023). A checksum file comes from the first member that stores its file; a remote member
  whose delivery rules refuse the file is passed over (R-MVN-012).
- **The artifact's document** merges its members' versions (R-REPO-020): the union, in Maven's order, `latest` and `release` recomputed
  (Q-MVN-11), `lastUpdated` the newest of the members'. **The group's document** merges the plugins, the first member naming an artifact
  winning, assembled from the members at each read ([Q-MVN-37](#q-mvn-37--a-virtuals-group-document-is-assembled-from-its-members-at-each-read)).
  **The snapshot version's document** is the one member's that resolution picks for that version, whole, so a build's files and
  the document that names them come from one member (Q-MVN-16). **The archetype catalogue** joins the members' parts (R-MVN-4900).
- **What a caller sees** is what it may read in the member each entry comes from. A remote member the caller may not fill gives only what
  it stored (R-AUTHZ-008): of an artifact's document the versions whose POM it stored
  ([Q-MVN-38](#q-mvn-38--a-remote-members-version-counts-as-stored-by-its-pom-not-by-a-jar-stored-without-it)), of a snapshot version's document the builds it
  stored, of a group's document the plugins whose JAR it stored. A remote member whose upstream fails gives the versions and the builds it
  holds (Q-REPO-500).
- A group's or a snapshot version's document that a member could not be asked for is answered from the others with
  `Cache-Status: quader; detail=partial` (R-REPO-020), as the core marks an artifact's merge.
- A merged document carries the checksums of its own bytes. A `PUT` through the virtual goes to its deploy target (R-REPO-021), else
  `405 no_deploy_target`.
- A member that does not take the kind of the path is skipped (R-MVN-005).

### R-MVN-017 · POMs are served as stored
Priority: **P1** · Covers: PKG-MAVEN-023, PKG-MAVEN-024

Status: **Built** (MVN-3) for the class local: a POM is read as any file, its stored bytes through `Items().Serve`
([handlers_local.go](../../../internal/formats/maven/handlers_local.go)); integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation`.
**Built** (MVN-6) for the class virtual: a POM is the member's bytes through the engine's walk of the tiers (`handleVirtualFile` of
[handlers_virtual.go](../../../internal/formats/maven/handlers_virtual.go)); integration `TestR_MVN_016_R_MVN_017_AVirtualRepositoryMergesItsMembersAndDeploysToItsTarget`.

- No class rewrites a POM: the `<repositories>` and `<pluginRepositories>` a third-party POM names stay, so its bytes keep their checksums
  and their `.asc` signature (Q-MVN-17). The setup's mirror (`<mirrorOf>*</mirrorOf>`, R-MVN-020) routes every repository a POM names
  through Quader.
- A virtual repository keeps no copies of its members' POMs, so there is no cache to clean.

## Clients and screens

### R-MVN-018 · Authentication
Priority: **P1** · Covers: PKG-MAVEN-025, PKG-MAVEN-027, PKG-MAVEN-028

Status: **Built** (MVN-2): Basic credentials with any user name, and a `401` with the Basic challenge of every Maven route
([errors.go](../../../internal/formats/maven/errors.go)); integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation`. The setup's snippets
(MVN-10) are R-MVN-020's.

- Maven and Gradle send Basic credentials: any user name and a token as the password (R-AUTH-001). The setup reads the token from the
  environment variable `QUADER_TOKEN` (Maven, `${env.QUADER_TOKEN}` in `settings.xml`) or from `~/.gradle/gradle.properties` (Gradle), never
  from the POM or a build file ([Q-MVN-45](#q-mvn-45--one-credential-named-quader-the-token-from-the-environment)).
- A read an anonymous caller may not make answers `401` with `WWW-Authenticate: Basic realm="Quader"`, so Maven retries with its
  credentials; a repository that hides its existence answers `404`, and Maven never retries. sbt's resolver Coursier does the same
  [V-doc, V-run], so neither reads a private repository with hidden existence; the guide's troubleshooting says so.
- There is no setting to force authentication and no existence check before authentication (Q-MVN-18): a repository an anonymous caller
  may read serves it what it holds, and a `401` already tells a client to authenticate.

### R-MVN-019 · Gradle
Priority: **P1** · Covers: PKG-MAVEN-001

Status: **Built** (MVN-2, MVN-11): Gradle's files, the `.module` among them, are deployed and served as any version file
([upload.go](../../../internal/formats/maven/upload.go)); unit `TestR_MVN_019_GradlesModuleFileIsAVersionFile`. Gradle 9.9.4 on the kind
cluster (MVN-11): `gradle publish` of a `java-library` with `maven-publish` through a virtual repository stores the `.module`, the POM and
the JAR in its deploy target as Gradle built them, and a second build resolves `1.+` of that library through its `.module` (the variant
`runtimeElements`) and `1.+` of a remote's artifact through the merged document (the variant `runtime`, which Gradle derives from a
POM); e2e `TestR_MVN_026_MavenAndGradle` ([maven_test.go](../../../test/e2e/maven_test.go)).

- Gradle reads and publishes through the same URL with `maven { url = … }`; its publications are timestamped snapshots and releases as
  Maven's (R-MVN-006, R-MVN-008). A `.module` file is stored, checksummed and served as a version file; nothing reads its variants,
  capabilities and dependency constraints, and the screens show the POM's dependencies alone.
- A Gradle plugin is resolved through a remote of the preset `gradle-plugins`: its marker `<id>:<id>.gradle.plugin` is an ordinary POM.
- Ivy layouts and Gradle's Ivy repositories are not served (Q-MVN-1, [Deferred](#deferred)). sbt reads and publishes through the same URL
  (R-MVN-027 to R-MVN-030); sbt 1's base-version snapshots are stamped by Quader (R-MVN-028).

### R-MVN-020 · Clients, setup and guide
Priority: **P1** · Covers: PKG-MAVEN-029

Status: **Built** (MVN-10): [setup.go](../../../internal/formats/maven/setup.go), the guide ([guide.go](../../../internal/formats/maven/guide.go),
[guide/](../../../internal/formats/maven/guide/)); unit `TestR_MVN_020_TheSnippetsOfEveryClass`, kit `TestR_MVN_001_R_MVN_022_Conformance` (check 8);
a class guide's XML snippet names the address with `<project>/<repository>` as written and marks it as one part, so Maven's
`<repository>` element is no reader's part ([Q-UI-2182](../api-and-ui.md#q-ui-2182--a-class-guides-xml-file-shows-the-placeholders-of-its-address-as-written),
`xmlText` and `snippetMarks` of [setup_snippets.go](../../../internal/api/v1/setup_snippets.go), unit `TestR_MVN_020_AnElementOfSettingsXMLIsNoReadersPart`);
the clients in `FORMAT_CLIENTS` and their captions ([clients.ts](../../../web/src/app/features/setup/clients.ts)); renders `setup-maven`,
`setup-maven-virtual`, `setup-maven-gradle`. The client cases on the kind cluster are MVN-11's.

The setup of a repository offers, for each class, the snippets of `maven` and `gradle`, the URL, the user name and the token's variable
filled in ([Q-MVN-45](#q-mvn-45--one-credential-named-quader-the-token-from-the-environment)):

| Client | Configure | Install | Publish (local, virtual) |
|---|---|---|---|
| `maven` | `~/.m2/settings.xml`: a `<server>` `quader` with `${env.QUADER_TOKEN}` ([Q-MVN-49](#q-mvn-49--settingsxml-names-the-token-as-the-property-envquader_token)); for a remote and a virtual a `<mirror>` of `*`; a profile with the repository and plugin repository, snapshots on | `mvn dependency:get -Dartifact=<groupId>:<artifactId>:<version>` | `distributionManagement` with `<repository>` and `<snapshotRepository>` `quader` |
| `gradle` | the token into `~/.gradle/gradle.properties` (`quaderUsername`, `quaderPassword`, the file the reader's alone); `repositories { maven { name = 'quader'; url = …; credentials(PasswordCredentials) } }` in `build.gradle` | `implementation '<groupId>:<artifactId>:<version>'` | `plugins { id 'maven-publish' }`, `publishing { publications { … } repositories { maven { … } } }` |

- **The local class** gets the profile without the mirror: a build still reads Maven Central beside it, and Gradle the build's own
  repositories. The guide names the project's virtual repository as the one address for everything else
  ([Q-UI-2194](../api-and-ui.md#q-ui-2194--a-local-guide-names-the-projects-virtual-repository-for-everything-else)). A remote and a
  virtual mirror every repository a build names, so nothing is read past them (Q-MVN-17).
- **Snippets in Groovy**; the guide gives the Kotlin DSL's block and `pluginManagement` for Gradle's plugins (a remote of
  `gradle-plugins` or a virtual over one). The install of `maven` is a command, as the coordinates do not split into a POM's three
  elements by the setup's substitution; the guide shows the `<dependency>` block.
- A repository open to anonymous readers gets no `<server>`, no `gradle.properties` and no `credentials(…)`.
- The guide (R-UI-049) explains the repository URL, releases and snapshots in one repository, a deploy and a resolve with both clients,
  and, for a local repository, how to bound earlier builds (R-MVN-009).
- The third client, `sbt`, with its snippets and its parts of the guide, is R-MVN-030's.

### R-MVN-021 · Screens
Priority: **P1** · Covers: PKG-MAVEN-001

Status: **Built** (MVN-7, MVN-10): the data of the version page, `Describe` and `Find` of [view.go](../../../internal/formats/maven/view.go)
over one query of the data port ([maven_view.sql](../../../internal/meta/postgres/queries/maven_view.sql)): the POM's description,
licences, facts and dependencies by scope (`compile`, `provided`, `runtime`, `test`, `system`, `import`), the files per classifier and
extension, a snapshot version's newest build, each with its size and its `.asc`, and `java`, `plugin` and the annotation processors as content of the main JAR; unit
`TestR_MVN_021_*`. A snapshot version's earlier builds are in the same data (MVN-9, R-MVN-009). The screens (MVN-10): the version page's
facts, files, dependencies and **Earlier builds** ([maven-facts.ts](../../../web/src/app/views/packages/maven-facts.ts),
[maven-builds.ts](../../../web/src/app/views/packages/maven-builds.ts), web unit `maven-facts.spec.ts`); the creation form is the generic
one with the presets and the format's settings; renders `new-maven-local`, `new-maven-remote`, `new-maven-virtual`, `package-maven-versions`,
`package-version-maven`, `package-version-maven-details`, `package-version-maven-snapshot`. A file's SHA-1 is the blob's, which the
version's file list carries (`PackageFile.sha1`, [storage.md](../storage.md) R-STOR-002).

- **Creation** follows the plain path: "New Maven repository", the class, the key, for a remote the presets (R-MVN-015), for a virtual its
  members; `maven.versionPolicy` and the sweep of earlier snapshot builds (off, its window holding `7` days) are behind **Advanced settings**.
- **A package** is named `groupId:artifactId`; its versions list releases and snapshot versions in Maven's order, newest first, a
  snapshot marked as such.
- **A version** shows the POM's name, description, URL, licenses and SCM; its files grouped by classifier and extension (the POM first,
  then the main artifact, then the classified ones) with sizes; its dependencies by scope; its signatures; a snapshot version its newest
  build and **Earlier builds**, each named by its time and number, ten rows, then **Show all** growing the page. A file is named by the
  name Maven resolves it by (`http-client-4.3-SNAPSHOT.jar`), its stamped stored name a detail
  ([Q-MVN-46](#q-mvn-46--a-file-is-named-by-its-coordinates-a-build-by-its-number-and-time)).
- An artifact its POM relocates (`distributionManagement/relocation`) says **Moved to** with the new coordinates and the POM's message. The
  coordinates link to the artifact's page where the project holds it in a repository the reader may read; else they are text
  ([Q-MVN-13650](#q-mvn-13650--moved-to-links-to-the-new-coordinates-wherever-the-project-holds-them); web unit `package-moved.spec.ts`,
  render `package-version-maven-moved`).
- A file's SHA-1, SHA-256 and the `.asc`'s fingerprint stand in the file's details with a copy action, never as a name or a column
  (R-UI-283). The views read again by themselves while a deploy runs (R-UI-213) and load with the spinner (R-UI-217).

## Scanning, signatures and the Bastion

### R-MVN-022 · Signatures and the Bastion
Priority: **P1** · Covers: PKG-MAVEN-007

Status: **Built** (MVN-3): the declaration, the detector, the gate and the attestation's subjects of
[signatures.go](../../../internal/formats/maven/signatures.go), the Bastion's facts of [bastion.go](../../../internal/formats/maven/bastion.go);
kit checks 18 and 19, integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation` (an `.asc` that goes with its file).

- **Signatures** (R-SIG-002's row): a file's `<file>.asc` is a detached OpenPGP signature of the file, kind "signature file" (the
  generic format's name for a signature beside its file, so the screens word it already), role `publisher`, uploaded beside it, read by
  `gpg --verify` and Maven's signature-checking plugins; the detector counts its packets (at most
  16) with [openpgp.go](../../../internal/formats/untrusted/openpgp.go) [V] and names the file as the subject; a file names its `.asc` as
  the place of its signature. The gate treats a file as the artifact and an `.asc` as a signature file. Quader's receipt attestation is
  made of every file that is not a checksum file or an `.asc`, each named `groupId:artifactId:extension[:classifier]:version` (a build's
  file under its stamped version). A `.sigstore.json` is stored as a plain file (Q-MVN-19, H-3414).
- **The Bastion** serves the format through R-BAS-058's rules: files are `Download`, documents and the base-version name `Metadata` with an
  `ETag` of their bytes; the error shape is `catalog.ShapeText` (Q-MVN-22); nothing is declared for `ReplayHeaders`.

### R-MVN-023 · Vulnerabilities, the runtime and malware
Priority: **P1** · Covers: PKG-MAVEN-001

Status: **Built**: the runtime's product (MVN-P1): `runtimeeol.ProductJava`, shown as "Java", judged by `targetRule` in
[runtimeeol.go](../../../internal/vuln/runtimeeol/runtimeeol.go); unit `TestR_VULN_038_TheVerdictOnARuntime`. The read of the class-file
version (MVN-1): `ClassVersion` of [jar/jar.go](../../../internal/formats/maven/jar/jar.go), and a range's read by `ParseConstraint` of the
version leaf; unit `TestR_MVN_023_*`. The gate's answer (MVN-3): `writeText` of [errors.go](../../../internal/formats/maven/errors.go)
writes the refusals and `Retry-After`; kit check 17. The adapter and the extractors (MVN-7): `VulnerabilityAdapter` of
[vulnerability.go](../../../internal/formats/maven/vulnerability.go), `DependencyRanges` of
[dependencies.go](../../../internal/formats/maven/dependencies.go), the main JAR's read at a deploy and a fill (`readJAR` of
[facts.go](../../../internal/formats/maven/facts.go)), and `Runtimes`, `Dependencies` and their sources of the task describe in
[formatdata/maven/facts.go](../../../internal/formatdata/maven/facts.go); kit check 11, unit `TestR_MVN_023_*` of the format and of its
data port.

- **Vulnerabilities** (`VulnerabilityAdapter`): the OSV ecosystem `Maven`; an advisory's name `groupId:artifactId` as stored, its versions
  in R-MVN-004's order. A snapshot version is matched by its place in that order (`4.3-SNAPSHOT` below `4.3`). `Maven` is among the
  ecosystems an installation imports by default, and a remote of `repo.maven.apache.org` or `repo1.maven.org` is matched without a
  setting (vulnerability-scanning.md R-VULN-003, R-VULN-010).
- **The runtime** (Q-MVN-20, R-VULN-056): a version declares Java by the class-file version of its main JAR (the file without a
  classifier, extension `jar`): the highest `major_version` of the first 64 `.class` entries outside `META-INF/versions/` and other than
  `module-info.class` (Q-MVN-25), read as the line `major_version − 44` (52 is `8`, 65 is `21`). An entry that does not start as a class
  file is not counted; a JAR the zip reader refuses (R-MVN-010) declares nothing. Where
  a class after the first 64 needs a higher Java the line is too low, and code in a JAR with a classifier is not read. The product is
  `eclipse-temurin` (`runtimeeol.ProductJava`), whose lines endoflife.date names `8` to `27` [V-live], shown as "Java" and judged as a
  target: every line from it runs it, as .NET's.
  A version without a main JAR declares nothing. The JAR is read when a local stores it and when a remote fetches it; of a snapshot
  version the newest build's JAR that names a line decides, and a POM keeps the line its version holds. The row of `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed` is
  `{runtimeeol.ProductJava}` ([runtimes_test.go](../../../internal/formats/all/runtimes_test.go) [V]).
- **Annotation processors:** the page says that a version has them (R-UI-221): the classes the main JAR names in
  `META-INF/services/javax.annotation.processing.Processor`, at most 32 of an entry of at most 64 KiB, of a snapshot version those of its
  newest build. They are read with the Java line and shown, as the Java line is, to who may read the JAR and is served it now.
- **Dependencies** (`DependencyRanges`, R-API-086): the POM's `dependencies` with their scopes, the kind of each row (`compile` for none),
  a property the POM itself defines resolved; a version range in Maven's syntax (`[1.0,2.0)`, `(,1.5]`, `[1.2]`, several joined by
  commas) is read by the leaf of R-MVN-004 and holds what it contains in that order. A plain version (`2.0.17`) holds that version alone
  ([Q-MVN-35](#q-mvn-35--a-dependencys-plain-version-holds-that-version-alone)); no version, a property left unresolved (`${…}`) and a
  text the grammar does not read are unknown.
- **Malware**: every stored file passes the gate (R-MAL-013). A refused download answers `403` with one line `malware_found: <text>` of
  `text/plain`, a pending check `503` with `Retry-After` (30 s) and `malware_check_pending: <text>` (R-MAL-016's row); a client prints
  the status line only (Q-MVN-22). Maven and Gradle retry the `503` themselves (the client table above), and each request waits up to
  `malware.download_wait` for the scan the first one asked (R-MAL-014), so a file whose scan ends within the window below is served in the
  same build; a longer scan fails the build, and the next run gets the file. The window per file is requests × the wait + the pauses
  between them, measured against a replica [V-run] with no verdict: with the default wait every request was held 25.0 s, with a wait of
  3 s 3.0 s, and each run ended as the sum says.

  | Client | Requests | Window, wait 25 s | Window, wait 3 s |
  |---|---|---|---|
  | Maven 3.10.3 (3.9.16 the same at 3 s) | 4, 30 s apart (`Retry-After`) | 190.0 s | 102.0 s |
  | Gradle 9.9.4 | 3, 1 s and 2 s apart | 78.0 s | 12.0 s |

  A verdict written 40 s after the build started was served in the same build: Maven's second request, 55 s after its first, got the
  file at once (build 57 s, with Valkey and without); Gradle's second, 26 s after its first, was held until the verdict arrived (build
  40 s, without Valkey). A held request learns the verdict from the signal another replica's job raises within about 60 ms with Valkey,
  and from its next read of the row, once a second, without (510 ms in the run). A client's first request carries no credential and is
  answered `401` at once (R-MVN-018); it is not counted.

### R-MVN-024 · Exposure
Priority: **P1** · Covers: PKG-MAVEN-001

Status: **Built** (MVN-8): the adapter of [exposure.go](../../../internal/formats/maven/exposure.go), the documents' filter (`visible` of
[documents.go](../../../internal/formats/maven/documents.go); `readableVersions` and `remotePlugins` of the remote and the virtual), a
missing path's `404` in the decision point's sentence (`notFound` of [errors.go](../../../internal/formats/maven/errors.go)); unit
`TestR_MVN_024_*`, kit checks 29 and 35, integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation` (its subtest `R-MVN-024`, a rule by
package names). The group's level alone on an endpoint whose exposure hides the folder's artifact (Q-MVN-53, LO-91): `groupAlone` and
`authorizeDocument` of [exposure.go](../../../internal/formats/maven/exposure.go), unit `TestR_MVN_024_ARuleByPackageNamesServesTheGroupsDocument`.

Maven implements `Exposure` (R-EP-012, R-EP-018, Q-MVN-21):

| Dimension | Maven |
|---|---|
| `packages` | globs over `groupId:artifactId` (`org.acme:*`, `org.acme.*:*`) |
| `paths` | the Maven 2 paths of R-MVN-003; a pattern inside a package's folder is refused at the save (Q-AUTHZ-255) |
| `versions` | globs over the version, and `range`: one or more of Maven's ranges joined by commas (`[2.0,4.0)`, `[1.0],[3.0,)`), each bound a version of R-MVN-004, at most 256 bytes, held by Maven's order ([Q-MVN-41](#q-mvn-41--a-rules-range-is-mavens-ranges-a-plain-version-is-none)) |
| `prereleases` | `true` exposes R-MVN-004's pre-releases, snapshot versions included |
| `distTags` | none: Maven has no tags |

| Read on an endpoint with rules | Decided on | What the rules hide |
|---|---|---|
| A file, its `.asc` and checksum files, a base-version name | the package, the version and the path | `404`, the bytes of a missing path |
| An artifact's document | the package; then each version | the version is left out; nothing left is `404` |
| A snapshot version's document | the package and the version | `404` |
| A group's document `<g>/maven-metadata.xml` | the folder's artifact, as for grants ([Q-MVN-42](#q-mvn-42--on-an-endpoint-a-groups-document-is-decided-as-its-folders-artifact)); then each plugin by its main JAR's version; where the exposure hides that artifact, the group's level alone ([Q-MVN-53](#q-mvn-53--on-an-endpoint-that-hides-a-folders-artifact-its-groups-document-lists-the-plugins-it-exposes)) | the plugin is left out |

- A document's checksum files and its `ETag` are of its filtered bytes, so they change with what it lists. The same filter serves a
  remote's rendered document and a virtual's merge.
- Every missing path answers the one `404` of the decision point (`not_found: The resource does not exist.`), so a hidden file and a
  missing one answer the same bytes (R-EP-013).

### R-MVN-025 · Cleanup, quotas and promotion
Priority: **P1** · Covers: PKG-MAVEN-011

Status: **Built** (MVN-7, M8-5): the cleanup's row, `VersionLine` of [cleanup.go](../../../internal/formats/maven/cleanup.go) (kit check
11, unit `TestR_MVN_004_AVersionLineIsItsLeadingNumbers`); a rule removes a version's linked items, every file of every build linked to
its version at its deploy or fill ([hooks.go](../../../internal/formats/maven/hooks.go)). Quotas count stored items with nothing of the
format's. Promotion (M8-5): the copier of [copy.go](../../../internal/formats/maven/copy.go); kit check 31 over a snapshot version of two
builds and a signature, unit `TestR_MVN_025_ACopiedVersionIsStoredAsItsDeploy`, integration
`TestR_MVN_002_ALocalRepositoryOnOneInstallation` (case R-MVN-025: a copy by the version route and a move by the folder).

- **Cleanup rules** (R-STOR-038) act on versions: a release, or a snapshot version with all its builds (Q-MVN-14). R-STOR-038's table
  gains the row: Maven, version line major.minor.patch, nothing protected by the format, a removal removes every file of the version and
  of each build. Superseded builds are R-MVN-009's.
- **Quotas** count every stored file, superseded builds until their version or, with the sweep on, the sweep removes them.
- **Promotion** (R-STOR-119): a version's closure is its files, every build of a snapshot version included; Maven names no
  `VersionCopier`, and a copy cannot rename (`422 rename_not_supported`): the coordinates are inside the POM. The target stores the
  copy as a deploy of the same files: its version policy first (R-MVN-005), the package's claim for the caller (Q-STOR-762), a new version with the source's facts and lead
  POM, each file's and build's row, `package.published` with `copiedFrom`. A version the target holds takes the files it lacks, and the
  same files again change nothing ([Q-MVN-47](#q-mvn-47--a-copy-into-a-version-the-target-holds-adds-the-files-it-lacks)); a copied
  build is the caller's ([Q-MVN-48](#q-mvn-48--a-copied-build-is-the-copys-callers)). A path the target holds or held with other bytes
  refuses the version with `maven_file_exists`, `overwrite` included (Q-MVN-6). No document is written: `maven-metadata.xml` and the
  checksums follow the rows (R-MVN-011). A move leaves the source's tombstones (R-MVN-013). Out of a remote, a version whose POM a deploy
  would refuse (`maven.unread`, R-MVN-014) is refused with `upload_would_be_refused`
  ([Q-STOR-2210](../storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it)).

```mermaid
flowchart LR
  S["source version<br/>every build's files"] -->|"engine links blobs"| T["target items"]
  T --> C["copier: claim, version row,<br/>file and build rows, revision"]
  C --> D["maven-metadata.xml and checksums<br/>computed at the next read"]
```

## Tests

### R-MVN-026 · Tests and what they cost
Priority: **P1** · Covers: quader-only

Status: **Built**: the unit tier of the leaves is built (MVN-1): five packages, 0.5 s together, 6.1 s as `make test` runs them
with the race detector and coverage [measured 2026-12-13]. The local class's tiers are partly built (MVN-2): the kit's local fixture
(`TestR_MVN_001_R_MVN_022_Conformance`, 0.01 s), the format's unit tests (0.23 s, 1.54 s with the race detector and coverage) and in
`mavenlocal` the deploy by one `PUT` per file (about 20 files under 300 bytes, 3.3 to 5.2 s with the stack's start) [measured 2026-12-13].
MVN-3 adds to the same tiers [measured 2026-12-13]: kit checks 9, 12, 17, 18, 19, 21 and 25 over the local fixture (the fixture 0.02 s);
five unit tests of the documents through the route, the level pick, the base-version read, removal and restore and the prefix's merge
(together under 0.01 s, the package 0.26 s, 1.7 s with the race detector and coverage); the host's `TestR_STOR_010_AFormatsRouteDeclaresAChecksumFileAsFilesDoes`
(under 0.01 s); in `mavenlocal`, which became one test `TestR_MVN_002_ALocalRepositoryOnOneInstallation` on one installation, the
documents of two snapshot builds, a release and a plugin (0.7 to 0.8 s, 10 files under 1 KiB) and a removal with its tombstone (0.3 s, 4 files),
the whole test 4.8 to 5.1 s over two runs. MVN-4 adds [measured 2026-12-13]: kit checks 4, 22, 23, 24 and 28 over a remote fixture of one
artifact with two versions (the fixture 0.05 s with the local's); five unit tests of the remote and one of the document's reader (each
under 0.01 s); the stub's own test (0.01 s); and `mavenremote`, one test on one installation over the counting stub with five cases and the
purge (3.7 s, 4.7 s with the stack's start; 9 files under 1 KiB and one wait of 1.1 s for a document's period). MVN-5 adds [measured 2026-12-13]: three unit tests of the hint, a version's files and the mirror's plan (each under 0.01 s, the package 0.37 s); the presets' rules in `catalog` (under 0.01 s); kit check 28 now compares a POM and its JAR; and in `mavenremote` a mirror pass of one artifact (0.44 to 0.47 s, 4 files of bytes) and the shadowing check of a local's first deploy (0.10 to 0.15 s, two POMs), the test 4.5 to 6.0 s over two runs. MVN-7 adds [measured 2026-12-13]: kit check 11 over the local fixture (the fixture still 0.03 s); nine unit tests of the Java's read, the view, the lines, the ranges, the advisory's order and the extractors (each under 0.01 s; the format's package 0.26 to 0.30 s, 1.9 s with the race detector and coverage); in `mavenlocal` one case of a version's facts over the store's SQL (1.0 to 1.3 s, 9 files under 1 KiB). MVN-9 adds [measured 2026-12-13]: five unit tests of the sweep's decision, its window, a Bastion's hold, the settings' defaults and the earlier builds (each under 0.01 s, `formatdata/maven` 0.37 s); in `mavenlocal` one case of the sweep under a test clock and a one-day window, a dry run through the API included (1.0 to 1.5 s over three runs, the upper two on a loaded machine; 11 files of bytes). MVN-10 adds [measured 2026-12-13]: two unit tests of the snippets and the marks of settings.xml (each under 0.01 s), kit check 8 (the kit 0.08 s), five web unit cases (0.02 s together) and the renders: 11 pairs of screen and kind, 56 s of worker time, of which the 9 pairs of Maven's budget take 48 s on every push. MVN-11 adds [measured 2026-12-13]: the stub's test of its e2e corpus (`TestR_MVN_026_TheStubServesTheE2ECorpusOnItsOwnHost`, 0.01 s); the leg's cases in `internal/tools/ciworkflows`; and the e2e set `maven` on the kind cluster ([maven_test.go](../../../test/e2e/maven_test.go)): `TestR_MVN_026_MavenClients` (3.2 to 4.3 s) and the four cases of `TestR_MVN_026_MavenAndGradle` (36.9 to 38.3 s, the installation 1.5 to 1.9 s), the step 80 s on a running cluster and 108 s on a fresh one, run by the leg `e2e (maven)` and the nightly's `format-maven` ([e2e.md](../../developer/e2e.md#the-maven-tests)); each case failed first. M8-5 adds [measured 2026-12-14]: kit check 31 over a snapshot version of two builds and a signature (under 0.01 s); one unit test of the copier (under 0.01 s); in `mavenlocal` one case of a copy and a move into a second local repository (0.98 s on a loaded machine, 6 files of bytes).

| Tier | What | Data | Run time [I] |
|---|---|---|---|
| Unit | the layout's parse, the version order with Maven's reference vectors, ranges, the POM reader with parents and properties, the metadata writer's golden files, `plugin.xml`, the class-file version | strings and XML of bytes; one JAR of about 600 bytes built in code | about 3 s |
| Kit (`formattest`) | checks 4, 5, 8, 10, 11, 12, 18, 19, 21 to 26 and 28 over a local, a remote and a virtual fixture; the sidecar cases of check 26 | a POM, a JAR and an `.asc` of a few hundred bytes | about 0.5 s |
| Integration `mavenlocal` | deploy rules, a snapshot's builds and its document, checksum files, the base-version read, removal, `/files/` | about 20 files of bytes | about 3 s |
| Integration `mavenremote` | the counting stub `test/mavenstub`: a file fetched once, a document revalidated, the negative cache, the `.sha1` check, a snapshot upstream, a restore's purge, a mirror pass, the shadowing check | the stub's 4 artifacts of bytes | about 5 s |
| Integration `mavenvirtual` | the merge after a claim, the group's plugins, the snapshot document of one member, a file and its checksum, the version policy, a caller who may not fill, the deploy target | a local, two remotes of the stub, about 50 requests below 1 KiB | about 3 s, 9 s with the installation's start [I] |
| e2e, set `maven` (`e2e (maven)`) | four cases, one per client difference: Maven's deploy and strict-checksum resolve through a virtual; a snapshot deployed twice and resolved; a release redeployed with other bytes and what Maven prints; Gradle's publish with `.module` and a `1.+` resolve | the stub's 5 POMs, 4 JARs and a document, the test's JARs of about 400 bytes; under 10 KB | the go test about 42 s, the step 80 to 108 s [measured]; the leg about 9 runner minutes in CI [I] |

The client image `quader-e2e-mavenclients` carries Eclipse Temurin's JDK 21, Maven 3.10.3, Gradle 9.9.4 and the two Maven plugins the cases
run: 674 MB, 387 MB as `docker save` through `gzip -1`, built in 24 s without the build cache [measured 2026-12-13] (Q-MVN-23 estimated about 365 MB compressed). With 25 formats the cost stays a constant of the format's own: the leg starts on the format's own
files, loads only its image, and the nightly's `format-maven` goes into the lane that ends first.

## sbt

sbt reads and publishes through the format's URL in the Maven 2 layout; it is a client of the format, as Gradle is
([Q-MVN-57](#q-mvn-57--sbt-is-a-client-of-the-format-maven-with-no-format-and-no-page-of-its-own)). The owner ordered on 2026-12-18 that
sbt comes now with the Maven layout alone and Ivy later ([Deferred](#deferred)). What sbt does that Maven and Gradle do not is four things: sbt 1
publishes a snapshot by its base-version names (R-MVN-028), Coursier asks an older plugin by a name outside the layout (R-MVN-029), the
credentials and the repositories live in files of sbt's own (R-MVN-030), and the client needs a case of its own (R-MVN-031).

```mermaid
flowchart TB
  CFG["~/.sbt/repositories: local, quader: &lt;repo&gt;; -Dsbt.override.build.repos=true in ~/.config/sbt/sbtopts<br/>~/.sbt/quader.credentials (realm Quader), named in global.sbt of sbt 1 and sbt 2"] --> R["sbt update: Coursier"]
  R --> B["GET &lt;a&gt;-&lt;base&gt;-SNAPSHOT.pom: 401, then with the credential"]
  B --> NB["the newest build's file (R-MVN-008)"]
  R --> PL["addSbtPlugin: GET &lt;a&gt;_2.12_1.0-&lt;v&gt;.pom"]
  PL -- "404" --> LG["GET &lt;a&gt;-&lt;v&gt;.pom in the same folder:<br/>a remote fetches it (R-MVN-029), a local answers 404"]
  P1["sbt 1 publish (Ivy)"] --> PB["PUT &lt;a&gt;-&lt;base&gt;-SNAPSHOT.pom, .sha1, .md5, the JARs"]
  PB --> ST["Quader stamps: the uploader's open build, else a new one (R-MVN-028)"]
  P2["sbt 2 publish"] --> TS["GET the snapshot's document, PUT stamped files and the document:<br/>Maven's deploy (R-MVN-006, R-MVN-008)"]
```

### R-MVN-027 · sbt, a client of the format
Priority: **P2** · Covers: PKG-JVM-012

Status: **Built** (SBT-1 to SBT-5): sbt 1's publish of a snapshot by its base-version names is stamped (R-MVN-028), a
remote reads an sbt plugin's legacy names (R-MVN-029), the setup and the guide name sbt (R-MVN-030), and sbt 1.13.2 publishes and resolves
through Quader in the e2e set `maven` (`TestR_MVN_031_Sbt`, R-MVN-031). sbt 2's resolve and publish ran against a stand-in that answers as
R-MVN-006, R-MVN-008, R-MVN-010 and R-MVN-018 do [V-run], not against Quader (Q-MVN-61).

- **Versions.** sbt 1.13 and 2.1 (the current 1.13.2 and 2.1.3) read and publish through `<repo>`, one URL for releases and snapshots, in
  every class. There is no format `sbt`, no layout to choose and no setting of its own.
- **Resolve.** Coursier asks a snapshot's base-version POM first: a local and a virtual answer the newest build that holds the kind, a
  remote the build its upstream's document names (R-MVN-008, Q-MVN-31). Versions, a range and `latest.integration` come from the computed
  artifact document (R-MVN-010), a file's `.sha1` from R-MVN-012. A file answers with its stored `Last-Modified`, so Coursier's `HEAD`
  after its TTL (24 h by default) fetches a newer build; a document carries none and is fetched again after each TTL. Nothing of this
  changes for sbt.
- **Cross-built names.** A Scala library's artifact ID carries its Scala version (`lib_2.13`, `lib_3`): a plain artifact ID to the
  layout, the package `org.acme:lib_2.13`, each Scala version a package of its own.
- **Publish.** sbt 2 deploys timestamped builds and the snapshot's document as Maven does (R-MVN-006, R-MVN-008). sbt 1 deploys a snapshot
  by its base-version names, which Quader stamps (R-MVN-028). A release is deployed once (Q-MVN-6); sbt asks a `HEAD` of each file first
  and stops by itself on a `200`.
- **Plugins.** `addSbtPlugin` resolves through the same URL: a plugin's Maven-valid names (`sbt-x_2.12_1.0-<v>.pom`) are ordinary files,
  and a remote also fetches the older names Coursier asks after them (R-MVN-029). sbt 2's one default plugin repository is Maven Central,
  which a remote of the preset `maven-central` serves. sbt 1's Ivy plugin repositories are not served ([Deferred](#deferred)).
- **sbt itself.** With the repositories file and its override, the launcher reads sbt and Scala from the file's repositories too: a
  remote or a virtual over `maven-central` serves `org.scala-sbt:sbt` and every dependency; the file replaces the launcher's defaults
  (Maven Central and the Ivy repositories at `repo.scala-sbt.org` and `repo.typesafe.com`). [V-e2e: the case boots sbt 1.13.2 with an
  empty boot folder from the file's first Maven repository, the image's; not through a remote of Maven Central, which the set has not.]
- **Credentials.** Basic with any user name and the token as the password, as R-MVN-018: Coursier sends them after the `401` whose realm
  is `Quader`, Ivy on the first `PUT` after the `401`, sbt 2 at once.

### R-MVN-028 · A base-version deploy is stamped by Quader
Priority: **P2** · Covers: PKG-JVM-016

Status: **Built** (SBT-2), and with it H-3412 closed: `deployStamped`, `openBuild`, `checkStamp` and `declareStamped` of
[stamp.go](../../../internal/formats/maven/stamp.go), `deploy`, `admit` and `commit` of [upload.go](../../../internal/formats/maven/upload.go),
the choice made again and the mark written in `OnCommit` of [hooks.go](../../../internal/formats/maven/hooks.go), a copied build unmarked
in `putCopied` of [copy.go](../../../internal/formats/maven/copy.go); the column in
[00311_maven_builds_stamped.sql](../../../internal/meta/postgres/migrations/00311_maven_builds_stamped.sql), the queries `MavenPutBuild`
and `MavenNewestBuild` of [maven.sql](../../../internal/meta/postgres/queries/maven.sql), the port's `NewestBuild` and
`NewestStampedBuild` ([store.go](../../../internal/formatdata/maven/store.go)); the code `snapshot_checksum_without_file` in
[codes.go](../../../internal/errs/codes.go). Unit `TestR_MVN_028_*` ([stamp_test.go](../../../internal/formats/maven/stamp_test.go)): sbt's
publish as one build and the next, builds never joined, a copied build, the checksum's file, the choice made again under the lock and a
stamped path taken meanwhile, `/files/`. Integration `TestR_MVN_002_ALocalRepositoryOnOneInstallation` (its case R-MVN-028,
[stamp_test.go](../../../test/integration/mavenlocal/stamp_test.go)): sbt 1.13.2's publish replayed twice, a Maven build after it, a
second principal, a checksum without its file, a publish's four files and four JARs of one name at once.

```mermaid
flowchart LR
  P["PUT …/&lt;a&gt;-&lt;base&gt;-SNAPSHOT[-&lt;c&gt;].&lt;ext&gt;"] --> O{"the uploader's open build<br/>lacks the kind?"}
  O -- "yes" --> J["joins it"]
  O -- "no" --> N["a new build: the highest number + 1,<br/>Quader's clock in UTC, marked stamped"]
  J & N --> S["stored as &lt;a&gt;-&lt;base&gt;-&lt;build&gt;[-&lt;c&gt;].&lt;ext&gt; by R-MVN-006: 201"]
  C["PUT …-SNAPSHOT[-&lt;c&gt;].&lt;ext&gt;.sha1"] --> F{"the uploader's newest stamped<br/>file of the kind?"}
  F -- "yes" --> D["declared on it (R-STOR-010):<br/>201 or 409 checksum_mismatch"]
  F -- "no" --> X["409 snapshot_checksum_without_file"]
```

- **What is stamped.** A `PUT` of `<a>-<base>-SNAPSHOT[-<c>].<ext>[.asc]` on the format's route, through `/files/` (Q-MVN-52) or through a
  virtual to its deploy target is a file of a snapshot build that Quader stamps (Q-MVN-54). Everything R-MVN-006 and R-MVN-007 check of
  a build's file applies before it is stored: `deploy` on the name's path and on the stamped one, the version policy, the POM's
  coordinates (`<base>-SNAPSHOT`), the ownership, the gate and the quota. The file is stored under the stamped name
  `<a>-<base>-<yyyyMMdd.HHmmss>-<n>[-<c>].<ext>`; nothing is stored under the base-version name.
- **The open build** (Q-MVN-55) is the snapshot version's newest build (the highest number, then the latest stamp) when a base-version
  deploy opened it and the same principal opened it. The file joins it when the build has no file of its classifier and extension (`jar.asc`
  is a kind of its own); otherwise the file opens a new build: its number one above the version's highest, its time Quader's clock in UTC to
  the second, its row (R-MVN-008) marked `stamped` with the uploader. sbt 1 sends the POM first and each file once [V-run], so one publish
  is one build and the next publish's POM opens the next.
- **Never open**: a build Maven, Gradle or sbt 2 stamped, a copied build (R-MVN-025 writes the mark `false`), a build of another
  principal. A base-version file after one of them opens a new build above it.
- **Two deploys at once.** The choice is made again in the commit, under the snapshot version's package lock that R-MVN-009's sweep takes:
  when a deploy meanwhile opened a build or filled the kind, or stored its file under the same stamped name, the file is placed by the
  rule once more. A deploy that loses five such rounds answers `503` with `Retry-After`. Two deploys never collide on a stamped name,
  and no file is lost or stored twice.
- **Two publishes at once** of one snapshot version can mix. With one principal the files of both fall into one build and the next, each
  holding files of both. With two principals a file after the other's opens a new build, so each publish spreads over several builds, and a
  base-version read, which answers each kind from the newest build that holds it (R-MVN-008), can mix the two. One publishing job per
  snapshot version avoids both.
- **A base-version checksum file** (`.sha1`, `.md5`, `.sha256`, `.sha512`, of a file or of its `.asc`) is declared on the file of its
  classifier and extension in the newest build the same principal opened by a base-version deploy (Q-MVN-56): R-STOR-010's `201` or
  `409 checksum_mismatch`. Without such a file it answers `409 snapshot_checksum_without_file`; no sbt sends a checksum before its file
  [V-run].
- **After the deploy** a stamped build is a build as every other: the snapshot's document names it (R-MVN-010), a base-version read
  answers its files (R-MVN-008), it is an earlier build once a newer one exists and the sweep and the cleanup treat it as such (R-MVN-009,
  Q-MVN-14). Maven 3 deploying next reads that document and numbers its build above it.
- **Data:** the column `maven_builds.stamped` (`boolean NOT NULL DEFAULT false`, migration 00311); `rows.Build.Stamped`; the query of the
  open build reads the version's newest build by the primary key, and whether the build holds the file's kind is the row of the file's
  stamped path in `maven_files`, live or the tombstone of a removed file, so a removed file's kind is not filled again in its build.

### R-MVN-029 · A remote reads an sbt plugin's legacy file names
Priority: **P2** · Covers: quader-only

Status: **Built** (SBT-1): `KindLegacyPluginName`, `File.Legacy` and `pluginName` of
[layout/layout.go](../../../internal/formats/maven2/layout/layout.go); `versionFile` of [routes.go](../../../internal/formats/maven/routes.go)
takes the name into a remote's and a virtual's file route, `Classify`, the fill and the removal; a local's `deploy` of
[upload.go](../../../internal/formats/maven/upload.go) answers it `400 invalid_path` and `handleFile` of
[handlers_local.go](../../../internal/formats/maven/handlers_local.go) `404`. Unit `TestR_MVN_029_*`: the parse and its inverse, the
remote's fetch, the SHA-1 announced and the rows on the twin, a local's refusal. Integration
`TestR_MVN_014_ARemoteProxiesAnUpstreamInTheMaven2Layout` (its case R-MVN-029, [remote_test.go](../../../test/integration/mavenremote/remote_test.go)):
the stub's plugin fetched once with its `.sha1` by a remote and again by a virtual's remote member, the valid name `404`, a local's `PUT`
`400`.

```mermaid
flowchart LR
  P["GET g/n_2.12_1.0/v/n-v.jar"] --> K{"layout.Parse:<br/>KindLegacyPluginName"}
  K -- "remote" --> R["BeforeArtifact: upstream's .sha1<br/>→ fetched, checked, stored, rows"]
  K -- "virtual" --> V["the tiers: a remote member fetches it"]
  K -- "local" --> L["GET 404, PUT 400 invalid_path"]
```

- **The name.** In an artifact folder whose name ends in `_2.12_1.0` (sbt 1's plugins) or `_2.10_0.13` (sbt 0.13's), a release's file named
  by the artifact ID without that suffix, `<g>/<n>_2.12_1.0/<v>/<n>-<v>[-<c>].<ext>[.asc][.<sha1|md5|sha256|sha512>]`, is a file of the
  layout of the kind *legacy plugin name* (Q-MVN-58). Its package is `<g>:<n>_2.12_1.0`, its version `<v>`. A snapshot version has no such
  names, and every other name outside the layout stays outside it (Q-MVN-3).
- **A remote** fetches it from its upstream, checks it against the upstream's `.sha1` and stores it as any version file (R-MVN-014); its
  POM names `<n>`, not the folder's artifact ID, and a remote's POM is not checked (R-MVN-007). A virtual serves it from its remote members.
  Coursier asks it after the valid name's `404` [V-run], so a plugin version that Maven Central holds under legacy names alone, such as
  sbt-assembly 2.3.1 [V-live], resolves through Quader. A version's download and a mirror pass look for the valid names alone (Q-MVN-34,
  R-MVN-015), so a remote stores a legacy file only when a client asks for it.
- **A local** refuses a `PUT` of such a name with `400 invalid_path` and answers a read of it `404`: sbt 1.13 publishes the valid names
  unless `sbtPluginPublishLegacyMavenStyle := true`, so a local holds no plugin published in the legacy style.

### R-MVN-030 · sbt's setup and guide
Priority: **P2** · Covers: PKG-JVM-014

Status: **Built** (SBT-2, SBT-3, SBT-4): the client and its five templates in [setup.go](../../../internal/formats/maven/setup.go), the
guide's sbt parts of [configure.md](../../../internal/formats/maven/guide/configure.md), [authenticate.md](../../../internal/formats/maven/guide/authenticate.md),
[install.md](../../../internal/formats/maven/guide/install.md), [publish.md](../../../internal/formats/maven/guide/publish.md) and
[troubleshooting.md](../../../internal/formats/maven/guide/troubleshooting.md) (SBT-2), the contract's `<package-head>` (SBT-3); the tab
and its captions in `FORMAT_CLIENTS` and `snippetText` ([clients.ts](../../../web/src/app/features/setup/clients.ts)). Unit
`TestR_MVN_030_TheSbtSnippetsOfEveryClass`, `TestR_MVN_030_TheSbtShellSnippetsWriteTheirFilesOnce` (the two shell snippets run twice in
`sh` against an empty home, [setup_test.go](../../../internal/formats/maven/setup_test.go)), `TestR_MVN_030_TheSbtSnippetsInEveryCredentialMode`
([setup_marks_test.go](../../../internal/api/v1/setup_marks_test.go)), kit check 8 over the five templates and the guide; web unit
`clients.spec.ts`; renders `setup-maven-sbt`, `setup-maven-sbt-local`.

The client `sbt` (display name `sbt`, the tested major `1`, R-MVN-031) joins `maven` and `gradle`. Its snippets, with the URL, the user
name `quader` and the token's variable filled in:

| Template | Section, classes | Form | Content |
|---|---|---|---|
| `sbt.credentials.configure` | configure; every class, none for an anonymous reader | shell | `~/.sbt/quader.credentials`, mode `600`, written whole by a here-document from `${QUADER_TOKEN}`: `realm=Quader`, `host=<host>` (the URL's host without scheme and port), `user=quader`, `password=<token>`; the line `credentials += Credentials(Path.userHome / ".sbt" / "quader.credentials")` added once to `~/.sbt/1.0/global.sbt` and `~/.config/sbt/2/global.sbt` |
| `sbt.repositories.configure` | configure; remote, virtual | shell | `~/.sbt/repositories` with `local` and `quader: <repo>`; `-Dsbt.override.build.repos=true` added once to `~/.config/sbt/sbtopts` |
| `sbt.resolvers.configure` | configure; local | text, `build.sbt` | `resolvers += "quader" at "<repo>"` |
| `sbt.install` | install; every class | text, `build.sbt` | `libraryDependencies += "<package-head>" % "<package-leaf>" % "<version>"`, the example `org.acme:http-client` |
| `sbt.publish` | publish; local, virtual | text, `build.sbt` | `publishTo := Some("quader" at "<repo>")`; a virtual's goes to its deploy target (R-MVN-016) |

- **The credential** (Q-MVN-59): a file of its own, so a user's `~/.sbt/.credentials` stays theirs, named in the `global.sbt` of both
  majors, which reaches the meta-build (`project/`) as no `build.sbt` does [V-run]. The realm is the one R-MVN-018 announces, `Quader`,
  printed exactly so: Ivy picks a credential by realm and host, Coursier by host and a matching realm [V-doc]. The token is in the file as
  Gradle's is in `gradle.properties`, readable by its owner alone.
- **The override** (Q-MVN-60): a remote and a virtual read for sbt itself, its plugins and every build, as Maven's mirror of `*` does; a
  local stands beside the build's own resolvers.
- **The install line** writes the coordinates apart, by the core's placeholders `<package-head>` (the package before its last `:` or
  `/`) and `<package-leaf>` (after it) ([Q-ARCH-1380](../architecture.md#q-arch-1380--a-setup-template-can-write-a-packages-head-and-its-leaf-apart),
  [ADR-745](../../decisions.md#adr-745--the-setup-contract-writes-a-packages-head-and-its-leaf-apart)); `%` with the artifact ID as
  stored, Scala suffix included, so no `%%`.
- **The guide** (R-UI-049) gains sbt's parts in its sections: configure (the two files, why the meta-build needs `global.sbt`, a CI job
  running the same two commands from its secret variable `QUADER_TOKEN`; Coursier's `COURSIER_CREDENTIALS` is not read); install (the
  dependency, `addSbtPlugin` for a plugin, a snapshot read again after `COURSIER_TTL`, `COURSIER_TTL=0s` to read it at once); publish
  (sbt 1's base-version names become Quader's builds, sbt 2 stamps them itself, a release once, `sbtPluginPublishLegacyMavenStyle` left
  `false`); troubleshooting: sbt 1 prints a refusal's status alone (the guide's table says each code's cause), `unauthorized: <url>
  (Quader)` is a credential missing for the meta-build or of another realm, `409 snapshot_checksum_without_file`, sbt's own `PUT
  operation failed because the destination file exists` on a release's second publish, a plugin found only in an Ivy repository (Deferred),
  and hidden existence (R-MVN-018).
- **Screens.** The setup page shows the tab **sbt** beside **Maven** and **Gradle** with a caption per snippet; renders
  `setup-maven-sbt` (a virtual) and `setup-maven-sbt-local`, both schemes, wide and narrow.

### R-MVN-031 · sbt's tests and what they cost
Priority: **P2** · Covers: quader-only

Status: **Built** (SBT-1 to SBT-5): SBT-2's rows, unit `TestR_MVN_028_*` (under 10 ms together) and the integration case R-MVN-028 of `mavenlocal`
(0.9 to 2.6 s measured, about 50 requests of files below 1.1 KiB); SBT-3's rows, unit `TestR_API_030_APackagesHeadAndLeafAreWrittenApart`
and the kit's cases of check 8 (strings, under 0.1 s); SBT-1's rows, unit `TestR_MVN_029_*` (under 10 ms together) and the integration
case R-MVN-029 of `mavenremote` (0.27 s measured, seven requests of a POM and a JAR of bytes); SBT-4's rows, the three unit tests of
R-MVN-030 (the snippets as strings, the two shell snippets run twice in `sh`, 0.1 s measured together), kit check 8 over sbt's templates
and guide, web unit `clients.spec.ts` and two renders; SBT-5's rows: e2e `TestR_MVN_031_Sbt` ([maven_sbt_test.go](../../../test/e2e/maven_sbt_test.go))
and sbt in the client image ([Dockerfile](../../../test/e2e/mavenclients/Dockerfile), [sbt-repository.sh](../../../test/e2e/mavenclients/sbt-repository.sh)),
`TestR_MVN_026_MavenClients` comparing the runner's version with `E2E_MAVENCLIENTS_SBT_VERSION`, the stub's sbt plugin by its legacy names
(`E2EPlugin` of [corpus.go](../../../test/mavenstub/corpus.go)) [measured 2026-12-19, see the table]. Each step of the case failed first: a
second publish of the first's bytes (builds of one SHA-256, the run printed build 1) and the override's line removed from `sbtopts` (the
build's own resolver gave build 1, Coursier's cache held no JAR from Quader).

Each behaviour once, at the cheapest tier; sbt adds a case to the set `maven` and no leg
([Q-MVN-61](#q-mvn-61--sbts-case-runs-in-the-set-maven-with-sbt-in-the-maven-client-image)):

| Tier | What | Data | Run time [I] |
|---|---|---|---|
| Unit | the legacy plugin name's parse and its refusal on a `PUT` (SBT-1); the open build, a new build's number and stamp, another principal, a client-stamped build, a copied build and the checksum's file on the format's twin (SBT-2); the placeholders and kit check 8 (SBT-3); the snippets of every class (SBT-4) | strings, POMs and JARs of bytes | under 1 s together |
| Integration `mavenlocal` | sbt 1.13.2's publish as it was logged (the `401` first, the POM, the JARs, each with `.sha1` and `.md5`) replayed twice: two builds, the document names the second, a base-version read answers it; a Maven deploy after them is build 3; a second principal's file opens its own build; a checksum without its file; two deploys of one name at once (SBT-2) | about 30 files under 1 KiB | about 2 s |
| Integration `mavenremote` | a plugin under its legacy name through the counting stub: fetched once, checked against its `.sha1`, the valid name `404`; a local's `PUT` of it `400` (SBT-1) | one POM and one JAR of bytes | under 1 s |
| e2e, set `maven`, `TestR_MVN_031_Sbt` | sbt 1.13.2 publishes a snapshot twice, the second with other bytes, through a virtual to its local deploy target: builds 1 and 2; a second project, whose own resolver holds build 1, resolves it with the repositories file (the image's read-only repository of sbt and Scala, then Quader), the override and the credentials file, runs build 2, and its meta-build gets the stub's sbt plugin by its legacy names through the remote member (SBT-5) | two projects of one class each; per publish a POM, a JAR, a sources and an empty javadoc JAR of 3.1 KB together with their `.sha1` and `.md5` (Scaladoc is left out: its files would make the javadoc JAR 1.1 MB); the plugin's POM and JAR of about 750 bytes; about 12 KB of bodies on the wire | the case 48.0 to 63.2 s in four green runs (the first publish about 20 s: sbt boots from the image's repository and compiles the compiler bridge; the second about 8 s; the second project 10 to 18 s); the set's go test 85.6 to 118.3 s, the step 127 to 171 s on a running cluster and 207 s with the client image rebuilt and loaded, on a machine under a load of 20 to 35 [measured 2026-12-19] |
| Client image | sbt 1.13.2's release archive from GitHub (checked against its pinned SHA-256, Q-MVN-62): the runner script and the launcher in `quader-e2e-mavenclients`, with what sbt, Scala 2.12 and the compiler bridge need, fetched at the build into `/opt/sbt/repository`, read-only, which the case names before Quader | 738 MB, 446 MB as `docker save` through `gzip -1`, against 674 and 387 MB before: the repository 59.1 MB, the runner and the launcher 4.9 MB; its two layers built in 48 s [measured 2026-12-19] | built only when the key of the set `maven` changes |

sbt 2 has no case: its publish is Maven's deploy and its resolve is Coursier's as in sbt 1, and its caches would add about 390 MB to the
image [V-run: the volume after one build of two Scala 3 projects]; its snippets are the same and were run against the stand-in
[V-run]. With 25 formats the cost stays the format's own: about one runner minute more in `e2e (maven)`, which runs only on Maven's own
paths and in the nightly, and nothing in any other leg.

## Changes to other pages

Made by the packages that build F7 (the plan's checklist): the product Java of R-VULN-056's table (MVN-P1); R-ARCH-003's tree, R-API-079's
row, R-REPO-006's layout and R-SIG-002's row, marked not built (MVN-2; R-ARCH-005's table needs no row: its row of `/api/<id>/…` mounts
every format, and the kit's registry test asks for the signature row once the format is registered); R-MAL-016's row, R-STOR-010's
list of formats that opt in and R-SIG-002's row marked built (MVN-3);
R-REPO-065's probe row, R-OPS-049's row and R-REPO-041's list of formats without `require` (made by MVN-4); R-REPO-062's presets with a
preset's own probe, R-REPO-065's row and R-REPO-066's preset repositories (made by MVN-5); R-STOR-038's row, R-VULN-056's format list,
R-API-086's and R-API-087's rows and the lists of R-VULN-003, R-VULN-010, R-VULN-025 and R-VULN-039 (made by MVN-7); R-EP-018's row
(made by MVN-8); R-OPS-019's row of `maven-sweep` (made by MVN-9); the page's rows in [spec/README.md](../README.md) (made in this change).
[storage.md](../storage.md) Q-STOR-643 left the unit of a snapshot to this page (Q-MVN-14) and Q-STOR-640 the revisit of a client that
needs its own checksums trusted (Q-MVN-13); both are answered here and change nothing there.

For sbt (made in this change): [architecture.md](../architecture.md) Q-ARCH-1380 decides the placeholder `<package-head>`, recorded in
ADR-745; R-ARCH-008's contract block takes it, built by SBT-3. No preset changes (R-REPO-062): sbt reads Maven Central through
`maven-central`, and `repo.scala-sbt.org`'s plugin repositories are Ivy ([Deferred](#deferred)). R-SIG-002's row is unchanged. `.github/scripts/e2e-legs.sh`
needs no pattern: sbt's test and image live under `test/e2e/maven_` and `test/e2e/mavenclients/`, its pins are named `E2E_MAVENCLIENTS_*`.

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-MAVEN-009 | P2 | A POM generated for a JAR alone, and coordinates typed or read from a file name (PKG-MAVEN-008's other options): the screen's upload takes a POM and its files (R-MVN-006, Q-MVN-50); a JAR alone is deployed with `mvn deploy:deploy-file`, which writes its POM. |
| PKG-MAVEN-019, PKG-MAVEN-020 | P2 | Fetching a JAR when its POM is read, sources ahead, and browsing an upstream's folders: a probe's download and a mirror pass store a version's POM and main file (R-MVN-015). |
| PKG-MAVEN-021 | P2 | An upstream that needs cookies and credentials on another host (H-3419). |
| PKG-MAVEN-026 | P2 | Signing JARs on download: it would change bytes whose checksums and `.asc` a client checks. |
| PKG-MAVEN-030 | P2 | A personalised settings file: the setup already fills the caller's URL and user. |
| PKG-MAVEN-031 to PKG-MAVEN-033, PKG-MAVEN-039 in part | P2 | The Maven Indexer's `.index/` and `.meta/` (H-3415). |
| PKG-MAVEN-034, PKG-MAVEN-035 | P2, Later | A wrapper of the companion CLI and a build-tool plugin: Quader has neither. |
| PKG-JVM-013 | P2 | sbt's layouts: the Maven 2 layout is the one served, with no choice at creation (Q-MVN-57); the default sbt layout and the sbt Ivy layout wait for Ivy (below). |
| PKG-JVM-015 | P2 | Separate Maven and Ivy proxies for sbt: an Ivy remote of `repo.scala-sbt.org` waits for Ivy (below); sbt 2 needs none, sbt 1 only for a plugin found there alone. |

**Ivy** is not served (Q-MVN-1); the owner kept it for later on 2026-12-18. That leaves out Ivy itself, sbt with
`publishMavenStyle := false`, Gradle's `ivy { }` repositories and the Ivy plugin repositories of `repo.scala-sbt.org`. An sbt 1 plugin
published there alone does not resolve with the override of R-MVN-030, with which sbt reads only Quader; without the override sbt 1's
meta-build reaches those repositories past Quader.

## Security notes

- **A release never changes** (R-MVN-006): a dependency pinned to a version gets the bytes it was tested with, and a removed release
  cannot come back with other bytes: its tombstone stays (R-MVN-013).
- **Dependency confusion.** A virtual repository over a local and Maven Central resolves locals first; a claim of the local's group keeps
  every remote away from it (R-MVN-016, R-REPO-023), and the first publish of a name a remote serves is a `manage` holder's decision
  (R-REPO-048).
- **The repositories a POM names** reach their hosts directly unless the client mirrors `*` through Quader; the setup does (R-MVN-017,
  H-3425).
- **Checksums are transport integrity**: Quader computes them; `.asc` signatures are what a publisher's identity rests on (R-MVN-022).
- **A token stays out of the POM**: the snippets read it from the environment (R-MVN-018). sbt's snippet writes it to
  `~/.sbt/quader.credentials`, readable by its owner alone, and names the file in `global.sbt`, never in `build.sbt` (R-MVN-030).
- **A stamped build is its principal's** (R-MVN-028): a base-version file joins only a build the same principal opened by a base-version
  deploy, so a deploy never adds a file to another principal's build or to a build a client stamped.

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-MVN-1 · A format of its own at `/api/maven/`, the Maven 2 layout only

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The format `maven` at `/api/maven/<p>/<r>/` with the one layout `maven`; Gradle uses it; Ivy and sbt are no F7 clients (chosen) | The dispatcher's mount as for every format [V]; Maven 3, Maven 4 and Gradle speak exactly this layout; R-REPO-006 anticipated one layout per format | An Ivy or sbt user needs another format later (Deferred) |
| (b) The format with configurable layouts (Maven 1, Ivy, custom patterns) | One format for the whole family | Every rule, document and screen depends on the layout; nobody of F7's clients needs it |
| (c) Maven content as generic files | No format | No metadata, no snapshot builds, no remote that understands documents |

**Choice:** (a). **Applied in the spec:** R-MVN-001, R-MVN-002, R-MVN-019.

### Q-MVN-2 · The package is `groupId:artifactId`, case kept

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `groupId:artifactId` as written (chosen) | The coordinates every Maven user reads; OSV's Maven names have this form; Maven's paths are case-sensitive | Two names differing in case are two packages |
| (b) The artifact ID alone, the group a namespace | Shorter names | Artifact IDs repeat across groups (`core`, `api`) |
| (c) Case-folded names | One package per spelling | Maven itself would see two paths |

**Choice:** (a). **Applied in the spec:** R-MVN-003.

### Q-MVN-3 · A path outside the layout is refused; the root's auxiliary files answer `404`

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `400 invalid_path` on a `PUT` outside the layout; `404` for `archetype-catalog.xml`, `.index/`, `.meta/` (chosen) | Every stored file has coordinates, so documents, rules and screens see all of it; F7's clients write nothing else | A hand-made file needs a generic repository |
| (b) Accept and leave unindexed | Any file fits | Files no document, rule or screen sees |

**Choice:** (a). Q-MVN-5720 replaces it for the read of `archetype-catalog.xml`; `.index/`, `.meta/` and every `PUT` keep it. **Applied in
the spec:** R-MVN-002, R-MVN-003.

### Q-MVN-4 · Versions in Maven Resolver's generic order; equal strings by their text

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Maven Resolver's generic scheme, which Maven 3 and 4 use for ranges and metadata; a tie broken by the string (chosen) | The order the clients resolve by; `1.0` and `1` stay two folders | A tie order Maven does not define |
| (b) `maven-artifact`'s ComparableVersion | The older class | It differs from the resolver's in 5 of the 655 pairs of its own tests, each a hyphen before a number (`2-1` and `2.1.0`) [V, both run on 2026-12-13] |
| (c) SemVer | Shared code | Most Maven versions are not SemVer |

**Choice:** (a). **Applied in the spec:** R-MVN-004.

### Q-MVN-5 · One repository takes releases and snapshots

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Both by default; `maven.versionPolicy` behind the advanced settings (chosen) | The plain path: one repository, one URL in `distributionManagement`; the split stays for those who want it | A team that wants two repositories sets one field twice |
| (b) Two repositories created together | The classic split | Two repositories for a plain user who asked for one |
| (c) A required choice at creation | Explicit | A step in the creation flow nobody needs (the plain path of [api-and-ui.md](../api-and-ui.md) R-UI-067) |

**Choice:** (a). **Applied in the spec:** R-MVN-005, R-MVN-021.

### Q-MVN-6 · A release file never changes

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The same bytes `200`, other bytes `409 maven_file_exists` for everyone (chosen) | Maven caches a release in `~/.m2` forever and never fetches it again, so another file under the name splits the world in two; a retried deploy passes; Helm and PyPI refuse alike | A broken release needs a new version |
| (b) `overwrite` allows it | The catalog's rule | Clients that fetched it keep the old bytes silently |
| (c) A per-repository switch | Choice | A setting whose one effect is inconsistent caches |

**Choice:** (a). **Applied in the spec:** R-MVN-006, R-MVN-013.

### Q-MVN-7 · Snapshots only as timestamped builds

Status: **Superseded by [Q-MVN-54](#q-mvn-54--a-base-version-deploy-is-stamped-by-quader)** on 2026-12-18: Quader stamps a base-version
deploy. It was decided by the development agent on 2026-12-13.

| Option | For | Against |
|---|---|---|
| (a) A deploy of a base-version name answers `400 snapshot_not_timestamped`; a read of it answers the newest build (chosen) | Maven 3, Maven 4 and Gradle deploy timestamped builds; Quader never invents a stamp; old readers still find the newest file | sbt's and Maven 2's base-version deploys are refused (H-3412) |
| (b) Quader stamps a base-version deploy itself | sbt deploys | Files of one deploy arrive in separate requests; which belong to one build is a guess |
| (c) Store base-version files as they come, overwritten | Old clients | A path whose bytes change, outside the documents |

**Choice:** (a). **Applied in the spec:** R-MVN-006, R-MVN-008.

### Q-MVN-8 · The POM check is always on, with the parent applied

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Always on, `groupId` and `version` from `<parent>` when the POM has none, `${…}` of its own properties resolved; remotes unchecked (chosen) | A mismatch would list a version under the wrong coordinates; inheritance is the common case; a remote serves the upstream | A legacy POM with wrong coordinates cannot be deployed (R-MVN-007) |
| (b) A switch to turn it off | The catalog's switch | A setting whose one effect is inconsistent metadata |
| (c) Only the POM's own elements | Simple | Refuses valid POMs that inherit |

**Choice:** (a). **Applied in the spec:** R-MVN-007.

### Q-MVN-9 · `maven-metadata.xml` is computed at each read; a client's is discarded

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Rendered from rows at each read, never stored; a client's `PUT` of it and its checksums answers `201` and stores nothing (chosen) | Concurrent deploys lose nothing; removals, copies and sweeps need no recalculation; a virtual merges rows; Helm's index is built alike [V] | The document's checksums and the document can differ across a deploy between two reads (R-MVN-010) |
| (b) Store the client's document | What a plain file server does | The last deployer wins and versions vanish; removals leave stale documents |
| (c) Compute and store after each deploy | A file to serve | A second truth to keep in step |

**Choice:** (a). **Applied in the spec:** R-MVN-006, R-MVN-010, R-MVN-011.

### Q-MVN-10 · A snapshot's document names, per file kind, the newest build that has it

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `snapshotVersions` per classifier and extension point at the newest build holding that file; `snapshot` at the newest build (chosen) | A client mid-deploy reads a file that exists, never a `404`: the JAR of build 7 may be named while build 8's POM already is; no timer, no transaction across `PUT`s | For a few seconds a POM and a JAR may come from adjacent builds |
| (b) A build listed only after the client's metadata `PUT` names it | Exactly what a plain file server shows | A deploy through `curl` or `/files/` sends no document and would never be listed |
| (c) A build listed at its first file | Simple | A resolve mid-deploy reads a file the build does not have yet |

**Choice:** (a). **Applied in the spec:** R-MVN-010.

### Q-MVN-11 · `latest` and `release` are the highest versions, not the last deployed

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The highest version and the highest release in Maven's order (chosen) | A deterministic answer from rows; the same as Quader's latest version of a package (R-STOR-038); a hotfix of an old line does not become `release` | Differs from a repository that records the last deploy |
| (b) The last deployed | What Maven's deploy writes | A backport of 1.2.9 after 2.0.0 would make `RELEASE` resolve to 1.2.9 |

**Choice:** (a). **Applied in the spec:** R-MVN-010, R-MVN-016.

### Q-MVN-12 · A group's plugin prefixes are read from the plugin's descriptor

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `goalPrefix` of `META-INF/maven/plugin.xml` in the JAR of a version of packaging `maven-plugin`, the newest version's (chosen) | The prefix Maven's plugin tools write; bounded by R-ARCH-028's zip reader [V] | A JAR read at the upload |
| (b) Derived from the artifact ID (`foo-maven-plugin` is `foo`) | No read | Wrong for plugins that set their own prefix |
| (c) No group document | Nothing to build | `mvn foo:goal` fails for an internal plugin |

**Choice:** (a). **Applied in the spec:** R-MVN-010. Built by MVN-3 with one difference: the descriptor of every main JAR is read,
whatever the packaging, because the JAR may arrive before its POM; a JAR that holds a `plugin.xml` with a `goalPrefix` is a plugin.

### Q-MVN-13 · Checksum files are Quader's, with no policy and no header

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) R-STOR-010's sidecars: Quader's digests answered, an uploaded one compared; no per-repository policy; no checksum response header (chosen) | Quader hashes every byte, so its answer is right; Maven and Gradle read the files; no client of F7 needs its own checksum trusted, which answers Q-STOR-640's revisit with no | A client that never uploads checksums is not refused |
| (b) A policy "verify against client checksums" | The catalog's default | A file the client sent without a checksum would be unreadable by its checksum |
| (c) Checksum headers on every file | One request fewer per file | A header no Maven document defines |

**Choice:** (a). **Applied in the spec:** R-MVN-012.

### Q-MVN-14 · The cleanup engine's unit is the version; a snapshot version is one

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: [storage.md](../storage.md) Q-STOR-643 (the owner, 2026-12-06) made a cleanup rule's `keepNewest` the one way to bound versions and
left the unit of a snapshot to Maven's planner.

| Option | For | Against |
|---|---|---|
| (a) The version: `4.3-SNAPSHOT` with all its builds is one version, a pre-release; its superseded builds go by R-MVN-009 (chosen) | The engine, its conditions and its screen stay as built; `prereleasesOnly` and `keepNewest` read snapshot versions as a person does; one finding and one grade per snapshot | Builds are bounded by R-MVN-009, not by a rule |
| (b) A build is a version | `keepNewest` counts builds | A snapshot deployed per commit floods the version list, the findings and the grades; `keepNewest` would then count builds against releases |
| (c) A second unit, builds, in the engine | One engine for both | A platform change for one format, and a second condition to explain |

**Choice:** (a). **Applied in the spec:** R-MVN-008, R-MVN-009, R-MVN-025.

### Q-MVN-15 · A remote's presets, periods and check

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Maven Central (default), Google's Maven repository, Gradle's plugin portal; documents 600 s, a `404` 300 s; a file checked against the upstream's `.sha1` (chosen) | The three upstreams a JVM build meets; Central sends no `Cache-Control` [V-live], so the period is Quader's, as Debian's, Terraform's and Ansible's 600 s and 300 s [V]; Central's `.sha1` is required of every file [V-live] | A just-published version can wait up to 300 s behind a `404` |
| (b) npm's 7,200 s for documents | The catalog's period | A new upstream version unseen for two hours |
| (c) No check of fetched files | One request fewer | A corrupted transfer stored for good |

**Choice:** (a). **Applied in the spec:** R-MVN-001, R-MVN-014, R-MVN-015.

### Q-MVN-16 · A virtual's snapshot document comes whole from one member

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The artifact's and the group's documents merged; a snapshot version's from the member resolution picks for it (chosen) | The files a snapshot document names are in the member that serves them; R-REPO-020 picks per version | A newer build in a later member is not seen while an earlier member has the version |
| (b) Merge builds across members | The newest build anywhere | A document naming a file another member serves, resolved to a member that lacks it |

**Choice:** (a). **Applied in the spec:** R-MVN-016.

### Q-MVN-17 · POMs are served as stored

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) No rewriting; the setup's `mirrorOf *` routes the repositories a POM names (chosen) | A POM keeps its checksums and its `.asc` signature; nothing to cache or clean | A client without the mirror reaches those hosts (H-3425) |
| (b) Strip `<repositories>` in virtual repositories | The catalog's default | Breaks the POM's signature; needs rewritten checksums and a cache |

**Choice:** (a). **Applied in the spec:** R-MVN-014, R-MVN-017.

### Q-MVN-18 · No forced authentication and no existence check before it

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Neither setting: an anonymous caller who may read is served, one who may not gets `401` (chosen) | Visibility and members decide access (the plain path of [api-and-ui.md](../api-and-ui.md) R-UI-067); a `401` already makes Maven send its credentials | A repository that hides its existence gets no credentials (R-MVN-018) |
| (b) "Force authentication" per virtual repository | The catalog's switch | A second access concept beside visibility |
| (c) `404` before `401` for absent paths | Fewer round trips | Tells an anonymous caller which paths exist |

**Choice:** (a). **Applied in the spec:** R-MVN-018.

### Q-MVN-19 · `.asc` is the signature; a Sigstore bundle is a file

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `.asc` declared and detected; `.sigstore.json` stored as a plain file (chosen) | Maven Central requires `.asc` and names no Sigstore bundle [V-live]; the OpenPGP reader exists [V] | A Sigstore bundle is not verified (H-3414) |
| (b) Both declared | Ready for Sigstore | A kind no Maven tool of F7 writes or reads |

**Choice:** (a). **Applied in the spec:** R-MVN-022.

### Q-MVN-20 · Java is declared by the main JAR's class-file version

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The highest class-file version of the main JAR's first 64 classes, as a target; the product `eclipse-temurin`, shown as "Java" (chosen) | What the JVM itself enforces; read from bytes Quader holds; Temurin is the vendor-neutral free build whose lines endoflife.date lists | One vendor's dates stand for Java's; a JAR without classes declares nothing |
| (b) `maven.compiler.release` of the POM | No JAR read | Often inherited or absent |
| (c) Nothing | No work | A Maven version cannot show that its Java has ended |

**Choice:** (a). **Applied in the spec:** R-MVN-023.

### Q-MVN-21 · Maven is exposable

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `Exposure` with packages, paths, versions with Maven ranges and pre-releases (chosen) | A public endpoint for an open-source group is a common Maven setup; the documents filter by version | One more adapter |
| (b) Not exposable (`422 format_not_exposable`), as Helm and PyPI [V] | Nothing to build | A Maven repository cannot be published on a public endpoint |

**Choice:** (a). **Applied in the spec:** R-MVN-024.

### Q-MVN-22 · An error is one line of plain text

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `text/plain`, `<code>: <text>`, as PyPI's (`catalog.ShapeText`) (chosen) | Maven prints the status line only; `curl` and a browser show the text | — |
| (b) A problem document | Shared shape | Nothing of Maven reads it |

**Choice:** (a). **Applied in the spec:** R-MVN-022, R-MVN-023.

### Q-MVN-23 · One client image for Maven and Gradle

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) One image: Temurin JDK 21 (213.6 MB) with Maven 3.10.3 (9.3 MB) and Gradle 9.9.4 (135.1 MB), about 365 MB (chosen) | One pod and one image per format, as PyPI's four clients share 323 MB [V]; the JDK is shared | Gradle's 135 MB are loaded for Maven's cases too |
| (b) Two images (`maven:3.10.2-eclipse-temurin-21-noble` 245.5 MB, `gradle:9.9.4-jdk21-noble` 412.5 MB) | Upstream images | 658 MB, two pods, the JDK twice |

Sizes are the compressed sizes Docker Hub and the distribution sites list [V-live].

**Choice:** (a). **Applied in the spec:** R-MVN-026. Extended on 2026-12-18 by
[Q-MVN-61](#q-mvn-61--sbts-case-runs-in-the-set-maven-with-sbt-in-the-maven-client-image): the same image carries sbt 1.

### Q-MVN-24 · The POM is the version's lead file; a version is one download

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `FetchLeadFile` on the POM, `DownloadUnitVersion` (chosen) | Every resolve reads the POM, a `pom` packaging has nothing else; a build's POM, JAR and sources are one fetch | A JAR fetched without its POM counts nothing |
| (b) `FetchAnyFile` | Any file counts | A POM and its JAR would count twice |

**Choice:** (a). **Applied in the spec:** R-MVN-001.

### Q-MVN-25 · `module-info.class` does not declare Java

Status: **Decided by the development agent** on 2026-12-13 while building MVN-1 — selected from the options below; it stands until the
owner objects.

Context: a library built for Java 8 that names a module carries a `module-info.class` built for Java 9 or later, which Java 8 never loads:
`maven-resolver-api` 2.0.27 has 167 classes of major version 52 and a `module-info.class` of 53 [V, read on 2026-12-13].

| Option | For | Against |
|---|---|---|
| (a) `module-info.class`, at the root or in a folder, is not read (chosen) | The Java a library runs on, not the one its module descriptor needs | A JAR whose only class is its module descriptor declares nothing |
| (b) Read like any class | One rule | A Java 8 library declared as needing Java 9 wherever its descriptor comes first |

**Choice:** (a). **Applied in the spec:** R-MVN-023.

### Q-MVN-26 · A POM in ISO-8859-1 or US-ASCII is read

Status: **Decided by the development agent** on 2026-12-13 while building MVN-1 — selected from the options below; it stands until the
owner objects.

Context: untrusted's XML reader takes UTF-8 only [V] [xml.go](../../../internal/formats/untrusted/xml.go); older POMs on Maven Central
declare another encoding, `org.apache.commons:commons-parent:22` among them `encoding="ISO-8859-1"` [V-live].

```mermaid
flowchart LR
  D["declaration's encoding"] -->|"ISO-8859-1, latin1"| C["each byte its code point in UTF-8;<br/>the declaration names UTF-8"]
  D -->|"US-ASCII"| A["no byte above 0x7F, else refused;<br/>the declaration names UTF-8"]
  D -->|"UTF-8, none"| U["as it is"]
  D -->|"another"| R["refused by untrusted's reader"]
  C --> X["untrusted.UnmarshalXML"]
  A --> X
  U --> X
```

| Option | For | Against |
|---|---|---|
| (a) ISO-8859-1 and US-ASCII converted before the reader; any other encoding refused (chosen) | Each byte of ISO-8859-1 is its code point, so the conversion is exact and needs no new module; a migrated old artifact or a remote's POM is read | A POM in another charset is `400 invalid_pom` |
| (b) UTF-8 only | Nothing to convert | An old Apache POM cannot be deployed or read for its facts |
| (c) Every charset by a charset library | Any POM | A new module dependency for a handful of charsets |

**Choice:** (a). **Applied in the spec:** R-MVN-007.

### Q-MVN-27 · A superseded snapshot build is removed only where the repository turns it on

Status: **Decided by the owner on 2026-12-13**: "Es soll schon eine automatisiertere Entfernung geben. Aber der Default dafür ist off".
He first chose "(b) 7 Tage" of the options below; asked whether a `pom.xml` can pin a concrete snapshot build, he was shown that a pin
read only from clients' caches never reaches Quader, so any window can remove a build still in use, and chose "Kein automatisches
Entfernen"; then the sweep with its default off.

Context: Q-STOR-643 (the owner, 2026-12-06) made cleanup rules the one bound of versions, and a snapshot version is one version
(Q-MVN-14). A tag's earlier images keep 90 days (oci.md R-OCI-018).

| Option | For | Against |
|---|---|---|
| (a) A window of 90 days after the last read, on | The same default as a tag's earlier images | A build pinned by its stamp and read only from caches goes after 90 days; about 2.7 GB per artifact at 20 deploys a day |
| (b) A window of 7 days after the last read, on | About 210 MB per artifact | The same gap after a week; the next machine without a cache gets `404` |
| (c) No removal of single builds | A pinned build resolves as long as its version is stored | A per-commit CI grows the version until a cleanup rule removes it |
| (d) The sweep of (b), off by default (chosen) | A pinned build is safe unless its repository turns the sweep on; a repository of per-commit builds bounds them with one switch | Off, a per-commit CI grows the version (H-3421) |

**Choice:** (d): `maven.snapshotBuildSweep` off, its window's field holding `7` (the owner's first answer) for when it is turned on.
**Applied in the spec:** R-MVN-009, the screens' advanced settings, H-3421.

### Q-MVN-28 · A deploy refuses a POM that repeats an element of its identity, not every repeated element

Status: **Decided by the development agent** on 2026-12-13 while building MVN-2 — selected from the options below; it stands until the
owner objects.

Context: Maven 3.10.3's reader refuses a duplicated tag, strict or not [V, run on 2026-12-13]. MVN-1's reader refuses a repeated element of
the identity (`groupId`, `artifactId`, `version`, `packaging`, `parent` and the parent's three) and takes the last value of any other
element it reads ([pom/pom.go](../../../internal/formats/maven/pom/pom.go) [V]). The POM is stored as sent and served as stored (Q-MVN-17).

```mermaid
flowchart LR
  P["PUT …/lib-1.0.pom"] --> I{"an identity element<br/>given twice?"}
  I -- "yes" --> E["400 invalid_pom"]
  I -- "no" --> C["the check of R-MVN-007;<br/>another repeated element: its last value is a fact"]
```

| Option | For | Against |
|---|---|---|
| (a) Only a repeated identity element is refused (chosen) | The coordinates the check compares and the version is listed under are never ambiguous; the reader needs no table of Maven's model; the facts a screen shows come from the last value | A POM Maven refuses for another repeated element is stored; a client that reads it fails as it would with any registry |
| (b) Every repeated element Maven's model allows once is refused | The deploy refuses what Maven refuses | A table of every single-valued element of the 4.0.0 model to keep in step with Maven; free-form parts such as a plugin's `<configuration>` repeat elements legitimately [I] and must be told apart |

**Choice:** (a). **Applied in the spec:** R-MVN-007.

### Q-MVN-29 · A checksum file on the format's own route is taken by the format host

Status: **Decided by the development agent** on 2026-12-13 while building MVN-2 — selected from the options below; it stands until the
owner objects.

Context: storage.md R-STOR-010 answers a checksum file's upload on `/files/` and leaves the format's own route to the format; a deploy by
`mvn deploy` sends `.sha1` and `.md5` on that route, before or after their file. The pending declarations, their table `pending_sidecars`
and the commit that binds them live in the platform [V].

```mermaid
sequenceDiagram
  participant M as mvn deploy
  participant F as format maven
  participant H as format host
  M->>F: PUT lib-1.0.jar.sha1
  F->>H: Ingest().DeclareChecksum
  H-->>F: pending (no file yet)
  F-->>M: 202
  M->>F: PUT lib-1.0.jar
  F->>H: Commit
  H->>H: the uploader's declarations checked in the commit
  H-->>F: stored, or 409 checksum_mismatch
```

| Option | For | Against |
|---|---|---|
| (a) `Ingestor.DeclareChecksum` on the contract: the host decides `deploy`, parses the body, checks the live file or keeps the declaration, and its `Commit` takes the uploader's declarations (chosen) | One implementation of R-STOR-010's rules for `/files/` and every format's route; a format adds one call; the contract grows by a method and keeps its version | The contract changes for the first format that needs it |
| (b) The format keeps its own pending table | No contract change | A second copy of the rules, the expiry, the per-uploader bound and the sweep |
| (c) A checksum file before its file is taken and dropped | Nothing to keep | A `.sha1` sent first is never checked; Maven sends them after their file, other tools need not |

**Choice:** (a), recorded as [ADR-470](../../decisions.md#adr-470--the-format-host-takes-a-checksum-file-sent-on-a-formats-own-route): `202` for a pending declaration, `201` after the file, `409 checksum_mismatch` for other digests.
**Applied in the spec:** R-MVN-006, R-MVN-012.

### Q-MVN-30 · A snapshot version's folder is read as the snapshot's level first

Status: **Decided by the development agent** on 2026-12-13 while building MVN-3 — selected from the options below; it stands until the
owner objects.

Context: the path `org/acme/lib/4.3-SNAPSHOT/maven-metadata.xml` names two levels at once: the snapshot version `4.3-SNAPSHOT` of
`org.acme:lib`, and the artifact `org.acme.lib:4.3-SNAPSHOT`, whose artifact ID is a legal one. Both levels fill the model's one
`versioning` element, so one document cannot carry both, unlike a group and an artifact (R-MVN-010). A snapshot's resolve reads this
path to find its newest build (R-MVN-008).

| Option | For | Against |
|---|---|---|
| (a) The snapshot's level; the artifact's only when the snapshot version lists nothing the caller may read (chosen) | Every snapshot resolve gets its document; an artifact so named still gets one while no such snapshot exists | Where both exist, the artifact's document is not reachable (R-MVN-010) |
| (b) The snapshot's level only | Simplest | An artifact whose ID looks like a snapshot version never gets a document |
| (c) The artifact's level first | — | Breaks the common case for a rare one |
| (d) Both merged into one `versioning` | One answer | A document no client reads correctly: the versions and the snapshot's builds mixed |

**Choice:** (a). The group's plugin prefixes join either level, as the model allows. **Applied in the spec:** R-MVN-010.

### Q-MVN-31 · A remote renders an artifact's document from the upstream's; a base-version name is its build's file

Status: **Decided by the development agent** on 2026-12-13 while building MVN-4 — selected from the options below; it stands until the
owner objects.

Context: R-MVN-014 said the upstream's documents are served as the upstream wrote them. A remote's document must also leave out a version
the delivery rules refuse (remote-curation.md R-CUR-003), keep a version the remote holds that the upstream no longer lists (Q-REPO-494),
and name only what the caller may read (R-AUTHZ-016). A base-version name (`lib-4.3-SNAPSHOT.jar`) is a JAR whose bytes change with every
build.

| Option | For | Against |
|---|---|---|
| (a) The artifact's and the group's level rendered with Quader's writer from the upstream's versions and plugins and the held ones; a snapshot version's level as written; a base-version name read through the snapshot's document and answered by the build's file (chosen) | One filter for every rule (the view of R-EP-018 and R-CUR-003, the versions held, `versionPolicy`, the caller's reads); the build's file is fetched once and kept, checked against its `.sha1` | The bytes differ from the upstream's: a client's checksum is of Quader's document, as on a local |
| (b) Every document as the upstream wrote it | Byte for byte | A refused version stays listed (kit check 23 fails); a held version the upstream dropped is not listed |
| (c) The base-version name as a document of the metadata period | One request | A JAR held as a document within `MaxDocumentBytes`, unchecked, stored again per build |

**Choice:** (a). A snapshot version's level lists the builds of one version, which the rules decide whole, so it needs no filter.
**Applied in the spec:** R-MVN-002, R-MVN-008, R-MVN-014.

### Q-MVN-32 · `checksumPolicy: require` is not applicable to the format

Status: **Decided by the development agent** on 2026-12-13 while building MVN-4 — selected from the options below; it stands until the
owner objects.

Context: `require` refuses an artifact without an announced SHA-256 or stronger digest (repositories-and-proxy.md R-REPO-041). The checksum
file a remote reads of every upstream file is its `.sha1` (Q-MVN-15), so it announces a SHA-1 alone.

| Option | For | Against |
|---|---|---|
| (a) `ChecksumRequireUnsupported`: a remote with `require` answers `422 not_applicable` (chosen) | The same answer as Hugging Face's (Q-HF-34): the setting says it cannot apply instead of refusing every file | No stronger check for an upstream that does serve `.sha256` |
| (b) Read `.sha256` where the upstream has one | Stronger where it exists | A second request per file, and `require` would still refuse every file of an upstream without one |
| (c) Leave `require` on | — | Every file refused |

**Choice:** (a). The SHA-1 check of R-MVN-014 runs whatever the policy says (`checksumAlwaysVerified`). **Applied in the spec:** R-MVN-001,
R-MVN-014; repositories-and-proxy.md R-REPO-041.

### Q-MVN-33 · Google's preset asks a probe of its own; the hosts a preset redirects to are its extra hosts

Status: **Decided by the development agent** on 2026-12-13 while building MVN-5 — selected from the options below; it stands until the
owner objects.

Context: the connection test asks `probePath`, Maven's own artifact document, which every repository that mirrors Maven Central holds.
Google's repository holds none of Central's artifacts and answers it `404` [V-live], so the one-click preset would fail its own test. Google's
repository answers every path with a redirect to `dl.google.com`, Gradle's portal a plugin's file with one to `plugins-artifacts.gradle.org`
and every other path with one to Maven Central [V-live]; a remote follows a redirect only to its origin and its extra hosts (R-REPO-024).

| Option | For | Against |
|---|---|---|
| (a) A preset may name its own probe (`UpstreamPreset.ProbePath`), asked where the URL is the preset's: Google's asks the Android Gradle plugin's document; each preset carries the hosts it redirects to, without the credential (chosen) | Each preset passes its test; the documented URLs stay (`maven.google.com`, Gradle's `/m2/`); one field of the catalog, every format may use it | A platform addition for one preset |
| (b) One `probePath` both hold (an artifact Google mirrors from Central) | No platform change | Tied to what Google happens to mirror; a reader cannot tell why that artifact |
| (c) The format's probe for every URL | Nothing to add | Google's preset shows `upstream_error` on its first test |

**Choice:** (a). `dl.google.com` as the URL instead would save the redirect but is not the address Google documents. **Applied in the
spec:** R-MVN-015; repositories-and-proxy.md R-REPO-062; the platform's part is
[ADR-472](../../decisions.md#adr-472--a-well-known-upstream-can-name-the-file-its-connection-test-asks-for).

### Q-MVN-34 · A version's download is its POM, its packaging's main file and Gradle's module

Status: **Decided by the development agent** on 2026-12-13 while building MVN-5 — selected from the options below; it stands until the
owner objects.

Context: a probe's download ahead and a mirror pass store a version (R-REPO-065, R-REPO-051). MVN-4 stored the POM alone. A version's
file names follow from its POM's `<packaging>`, which only the POM tells; Gradle reads a `.module` only where the POM carries its marker.

| Option | For | Against |
|---|---|---|
| (a) The POM, then the main file its packaging names and the `.module` where the POM carries Gradle's marker (chosen) | What Maven and Gradle fetch to build against the version; one POM read per version, which the download stores anyway | A mirror reads one POM per version it keeps before it plans the rest |
| (b) The POM and a `.jar` for every version | No POM read | A `404` counted for every `pom`, `war` and `aar` version |
| (c) The POM, the main file, sources and javadoc | An IDE finds them stored | Twice the bytes for what no build fetches; `404`s where a publisher has none |

**Choice:** (a). The packaging maps as Maven's artifact handlers do; one no handler names is its own extension, as Maven's default handler.
**Applied in the spec:** R-MVN-015.

### Q-MVN-35 · A dependency's plain version holds that version alone

Status: **Decided by the development agent** on 2026-12-13 while building MVN-7 — selected from the options below; it stands until the
owner objects.

Context: R-API-086 lists the packages whose range holds the version on the page, read as the format's client reads it (Q-API-490). Maven
reads a plain `<version>2.0.17</version>` as a soft requirement: it fetches the folder `2.0.17` unless the build's mediation picks another
version, which only the whole build's graph decides.

| Option | For | Against |
|---|---|---|
| (a) The version folder of the same text alone; ranges by Maven's order (chosen) | What Maven fetches when nothing else in the build names the artifact; `1.0` and `1` are different folders, as on disk | A build whose mediation picks another version is not shown as using it |
| (b) Every version | Mediation can pick any | Every dependent holds every version: the list says nothing |
| (c) Every version Maven's order makes equal (`1` for `1.0`) | Follows the order | Maven fetches by the folder's text; `1` is another path that may not exist |

**Choice:** (a). **Applied in the spec:** R-MVN-023.

### Q-MVN-37 · A virtual's group document is assembled from its members at each read

Status: **Decided by the development agent** on 2026-12-13 while building MVN-6 — selected from the options below; it stands until the
owner objects.

Context: the core's merged-metadata cache (R-REPO-020) keeps a merge until a local member's `rev_seq` of the document's package moves. A
group's document (`<g>/maven-metadata.xml`) names no package: its plugins come from every artifact of the group, whose deploys move their
own `rev_seq`, not the group's.

| Option | For | Against |
|---|---|---|
| (a) The members of the plan in their order, at each read: a local's plugins from its rows, a remote's from its upstream's document as the remote keeps it; per prefix the first member's (chosen) | Never stale: a plugin deployed a second ago is named; a remote's document is its own cache's | Each read asks every member; a member that could not be asked leaves its plugins out; the answer carries the partial mark `Cache-Status: quader; detail=partial` |
| (b) Through the merged-metadata cache | One merge per TTL | A plugin deployed to a local is unseen until the TTL ends, since no `rev_seq` of the group moves |

**Choice:** (a). Debian's indexes and Go's lists plan their members the same way. **Applied in the spec:** R-MVN-016.

### Q-MVN-41 · A rule's range is Maven's ranges; a plain version is none

Status: **Decided by the development agent** on 2026-12-13 while building MVN-8 — selected from the options below; it stands until the
owner objects.

Context: R-EP-012 asks one range in the format's native syntax. Maven writes a dependency's range as one range or a union of several
(`[1.0,2.0),[3.0,)`); a plain version (`1.2`) is no range to Maven but the one version a dependency names (Q-MVN-35). NuGet reads a plain
version as a minimum.

| Option | For | Against |
|---|---|---|
| (a) One or more ranges joined by commas, each bound a version; a plain version refused (chosen) | What a Maven user writes in a POM; one reader (`version.ParseConstraint`) and one holder (`RangeHolds`) with the dependencies' | A minimum is written `[1.2,)` |
| (b) One range only | Matches R-EP-012's word | A union needs two rules |
| (c) A plain version as a minimum, as NuGet | Short | Means another thing in a POM |

**Choice:** (a). **Applied in the spec:** R-MVN-024.

### Q-MVN-42 · On an endpoint, a group's document is decided as its folder's artifact

Status: **Decided by the development agent** on 2026-12-13 while building MVN-8 — selected from the options below; it stands until the
owner objects.

Context: every folder `<g>/<a>` is both the artifact `g:a` and the group `g.a` (R-MVN-010), and `Classify` names the artifact, so a read
of `org/acme/maven-metadata.xml` is decided as the package `org:acme`, for grants (Q-AUTHZ-250) and for the exposure ceiling alike. A
rule that names packages (`org.acme:*`) does not admit `org:acme`; a rule by paths (`org/acme/**`) or without package includes does.

| Option | For | Against |
|---|---|---|
| (a) As `Classify` names it; the plugins then filtered one by one (chosen) | One coordinate for grants, scopes and rules; nothing changes outside the format | A rule by package names would hide the group's document; Q-MVN-53 serves the group's level there |
| (b) The group's document decided at the repository level | Every rule with the repository admits it | A grant's path patterns would no longer decide it, against Q-AUTHZ-250 and kit check 13 |
| (c) A group's document always `404` on an endpoint with rules | Nothing to decide | Plugin prefixes never resolve there |

**Choice:** (a). **Applied in the spec:** R-MVN-024.

### Q-MVN-39 · A build is superseded from the first storing of a live build above it

Status: **Decided by the development agent** on 2026-12-13 while building MVN-9 — selected from the options below; it stands until the
owner objects.

Context: R-MVN-009 counts the window from the later of a build's superseding and its last download, and leaves the moment of superseding
open. A build's files arrive one `PUT` each, builds may arrive out of their order (a CI's two jobs), and a person may remove the newest.

| Option | For | Against |
|---|---|---|
| (a) The first storing of a file of any live build above it (a higher number, then stamp) (chosen) | The moment a client resolving the base version stopped getting it; a removed newer build no longer supersedes, so the newest live build is never swept; read from `maven_files` alone, under the package's lock | A build above that is removed and deployed again starts the count anew |
| (b) The storing of the next build above it | Names the build that replaced it | Two builds of a CI's parallel jobs supersede each other at different moments for no reason a person sees |
| (c) The build row's own storing (`maven_builds.stored_at`) | One column | Counts from when the build arrived, not from when it was replaced: an old build replaced yesterday goes at once |

**Choice:** (a). **Applied in the spec:** R-MVN-009.

### Q-MVN-40 · A version's page lists at most 100 earlier builds and counts them all

Status: **Decided by the development agent** on 2026-12-13 while building MVN-9 — selected from the options below; it stands until the
owner objects.

Context: with the sweep off (Q-MVN-27), a CI that deploys on every commit gives a snapshot version thousands of builds (H-3421); the
version page's data is one answer (R-MVN-021), and a list opened on a page is bounded ([R-UI-215](../api-and-ui.md#r-ui-215--one-scrollbar-per-page)).

| Option | For | Against |
|---|---|---|
| (a) Every earlier build | Nothing hidden | 20 builds a day make a page's answer of thousands of rows within a year |
| (b) At most 100, newest first, and `earlierBuildCount` (chosen) | The answer stays small; the screen's ten rows and **Show all** fit; the count says how many more there are; OCI's earlier images of a tag do the same (R-OCI-058) | A build below the hundredth is reached by its folder (`/files/`), not by the page |
| (c) A paged endpoint of builds | Every build reachable on the page | An endpoint for one format's detail, before a screen asks for it |

**Choice:** (b). **Applied in the spec:** R-MVN-009, R-MVN-021.

### Q-MVN-38 · A remote member's version counts as stored by its POM, not by a JAR stored without it

Status: **Decided by the development agent** on 2026-12-13 while fixing MVN-6 on MVN-7's fill — selected from the options below; it
stands until the owner objects.

Context: for a caller who may not fill a remote member, the core lists only the versions the member has cached (R-AUTHZ-008), and counts
a version as cached by a cached artifact the format's fill hook inspects. MVN-7's hook reads the main JAR for its Java (R-MVN-023) beside
the POM, so a member that had stored only a snapshot build's JAR listed that version to such a caller, whose resolve then fails on the
POM it may not fetch. Every resolve reads the POM, the version's lead file (Q-MVN-24).

| Option | For | Against |
|---|---|---|
| (a) The POM alone: the contract gains `LeadFillInspector` (`LeadsFill`, `RemoteCaps.FillLead`), by which a format whose hook reads more than its lead files names them; Maven names the POM (chosen) | A listed version resolves for the caller; the core keeps one notion of a cached version, which the kit's check 5 holds | One more optional interface of the frozen contract |
| (b) The POM or the main JAR | No contract change | A listed version whose POM the caller cannot read: Maven fails or builds without the dependencies |
| (c) A filter of Maven's own merge over its rows | No contract change | Two notions of a cached version; the kit's check 5 holds the core's, and the format's merge would contradict it |

**Choice:** (a). The snapshot version's document still names the builds' files the member stored, a JAR alone included: that document
lists files, not versions. **Applied in the spec:** R-MVN-016; [architecture.md](../architecture.md) R-ARCH-008; the platform's part is
[ADR-474](../../decisions.md#adr-474--a-fill-hook-can-name-its-versions-lead-files).

### Q-MVN-43 · The dev edge answers a handshake without SNI with its own certificate

Status: **Decided by the development agent** on 2026-12-13 while building MVN-11 — selected from the options below; it stands until the
owner objects.

Context: the clients of the e2e sets reach the edge as `https://localhost:<edge port>`. Maven's and Gradle's HTTP transports open Java's
TLS socket, which sends no SNI for a host without a dot [V-e2e]; HAProxy Ingress then answers with its self-signed fallback certificate
and both clients fail on `PKIX path building failed`. `java.net.http` sends the name and was answered with the edge's certificate. A real
installation's host has a dot, so this is the dev cluster's alone.

| Option | For | Against |
|---|---|---|
| (a) `--default-ssl-certificate=<namespace>/quader-edge-tls` on the dev cluster's HAProxy Ingress (chosen) | One argument in [up.sh](../../../deploy/dev/up.sh); the clients keep the URL every other set uses; a client with SNI gets what it got | The fallback certificate is gone from the dev edge; until the Secret exists the controller keeps its own |
| (b) A dotted name for the set (`maven.quader.localhost`) in the edge's certificate, its hosts and the additional base URLs, resolved to the pod's loopback | Exercises SNI as production does | Four lists of values-dev.yaml and the profiles that repeat them; a forwarder on 443 or a base URL with the edge port |
| (c) Maven's `jdk` transport (`-Dmaven.resolver.transport=jdk`) | No change to the cluster | Not the transport Maven uses by default; Gradle has no such switch |

**Choice:** (a). **Applied in the spec:** R-MVN-026.

### Q-MVN-45 · One credential named `quader`, the token from the environment

Status: **Decided by the development agent** on 2026-12-13 while building MVN-10 — selected from the options below; it stands until the
owner objects.

Context: R-MVN-020 named the `<server>` by the repository's key and the token `${env.QUADER_TOKEN}`. The API rewrites the setup's token
reference for each credential mode (R-API-030). A virtual's reader deploys to its deploy target, another key.

| Option | For | Against |
|---|---|---|
| (a) The id `quader` in the server, the mirror, the profile and `distributionManagement`; the token from the environment in `settings.xml` (spelled `${env.QUADER_TOKEN}`, [Q-MVN-49](#q-mvn-49--settingsxml-names-the-token-as-the-property-envquader_token)); Gradle's `quaderPassword` in `~/.gradle/gradle.properties` (chosen) | One server block serves a read through a virtual and a deploy to its member; the API's credential modes work unchanged | Two Quader installations in one `settings.xml` need a second id by hand |
| (b) The repository's key as the id, `${env.QUADER_TOKEN}` | The spec's first wording | A virtual's reader needs two server blocks |
| (c) The token typed into `settings.xml` | Works with every Maven | A token in a file a person shares and commits |

**Choice:** (a). **Applied in the spec:** R-MVN-018, R-MVN-020.

### Q-MVN-46 · A file is named by its coordinates, a build by its number and time

Status: **Decided by the development agent** on 2026-12-13 while building MVN-10 — selected from the options below; it stands until the
owner objects.

Context: a snapshot build's files are stored under stamped names (`http-client-4.3-20261212.093011-12.jar`); a person recognises the
version, and Maven resolves the base name. A stamp is a build's hash-like detail ([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail)).

| Option | For | Against |
|---|---|---|
| (a) A file by `<artifactId>-<version>[-<classifier>].<extension>`, its kind in words (POM, JAR, Sources, Javadoc, Gradle module metadata); a build as "Build 12, built …"; the stamp, the stored name and the SHA-256 in the details with a copy action (chosen) | What a POM names and a person reads; the pinned version `4.3-20261212.093011-12` is one copy away | Two builds' files read alike; the details tell them apart |
| (b) The stored name | The file as `/files/` lists it | A stamp names every row of a snapshot |
| (c) The path | Unique | Long, the coordinates repeated |

**Choice:** (a). **Applied in the spec:** R-MVN-021.

### Q-MVN-47 · A copy into a version the target holds adds the files it lacks

Status: **Decided by the development agent** on 2026-12-14 while building M8-5 — selected from the options below; it stands until the
owner objects.

Context: a snapshot version is promoted again after a new build, a release is copied twice, two sources hold builds of one snapshot.
R-STOR-019 links each item the target does not hold with the same bytes; the format decides what a held version answers.

| Option | For | Against |
|---|---|---|
| (a) The files the target lacks join its version as a deploy of them joins it; the same files again change nothing; a path with other bytes refuses the version with `maven_file_exists` (chosen) | The deploy's own rules (R-MVN-006, Q-MVN-6); a snapshot promoted again brings only its new builds; a repeated copy is `unchanged` | A target's snapshot version can hold builds of two sources |
| (b) A version the target holds refuses the copy | Simple | A snapshot cannot be promoted twice; a retried copy fails |
| (c) The source's version replaces the held one | The target mirrors the source | Removes files clients cached; contradicts Q-MVN-6 |

**Choice:** (a). **Applied in the spec:** R-MVN-025.

### Q-MVN-48 · A copied build is the copy's caller's

Status: **Decided by the development agent** on 2026-12-14 while building M8-5 — selected from the options below; it stands until the
owner objects.

Context: a build's row names who stored its first file (the version page's "Build 12, built …"). A copy stores files in the target that
the source's uploader never wrote there.

| Option | For | Against |
|---|---|---|
| (a) The copy's caller, the stamp's time unchanged (chosen) | Who wrote to the target, as the claim (Q-STOR-762) and the audit's actor name it; the source's uploader stays in the source; `package.published` carries `copiedFrom` | The target's page does not show who built it |
| (b) The source build's uploader | The build's history | Names a person who may not be a member of the target and did nothing there |

**Choice:** (a). **Applied in the spec:** R-MVN-025.

### Q-MVN-49 · `settings.xml` names the token as the property `env.QUADER_TOKEN`

Status: **Decided by the development agent** on 2026-12-14 while building FC-37 — selected from the options below; it stands until the
owner objects.

Context: the snippet wrote `<password>${QUADER_TOKEN}</password>`. Read on 2026-12-14 in Maven's source [V-code]: Maven 3.9's settings
builder adds plexus' `EnvarBasedValueSource`, which resolves a name with or without `env.`; Maven 4 (`maven-4.0.0-rc-7` and `master`)
interpolates `settings.xml` in `org.apache.maven.impl.DefaultSettingsBuilder` from the CLI's effective properties alone, where
`EnvironmentUtils.addEnvVars` puts each variable under `env.<name>`, and leaves a placeholder it cannot resolve as text. A bare
`${QUADER_TOKEN}` reaches the server literally and is answered `401`.

| Option | For | Against |
|---|---|---|
| (a) A fourth spelling of the token reference, `SetupTokenRefProp` = `${env.QUADER_TOKEN}`, which the API rewrites by the credential mode like the others (chosen) | Maven 3 and 4 expand it; `credentials=env` with another variable, `placeholder` and `none` work unchanged; the kit reads it as a reference | One more literal in the format contract |
| (b) The template writes `${env.QUADER_TOKEN}` as plain text | No contract change | The API would not rewrite it: another variable's name, the placeholder and `none` would leave a reference the reader did not ask for |
| (c) Keep `${QUADER_TOKEN}` and tell a Maven 4 user to edit the file | Nothing changes | Every Maven 4 build gets `401` from the snippet as shown |

**Choice:** (a). **Applied in the spec:** R-MVN-018, R-MVN-020, R-API-030 ([Q-API-187](../api-and-ui.md#q-api-187--the-token-reference-has-one-spelling-per-shell)).
Code: `SetupTokenRefProp` of [setup.go](../../../internal/formats/setup.go), `applyCredentials` of [setup_snippets.go](../../../internal/api/v1/setup_snippets.go);
units `TestR_MVN_020_TheSnippetsOfEveryClass`, `TestR_API_030_EachShellGetsTheTokenReferenceItExpands`.

### Q-MVN-50 · The screen's upload reads the POM and takes a release version

Status: **Decided by the development agent** on 2026-12-14 while building FC-36 — selected from the options below; it stands until the
owner objects.

Context: every other format with a local class has a screen upload (R-UI-067's plain path); a Maven version is several files whose paths
follow from coordinates, and a snapshot build is named by a number the snapshot's document counts (Q-MVN-7).

| Option | For | Against |
|---|---|---|
| (a) The screen reads the coordinates from the POM, lists each file's path, sends each through `/files/`; a release version only, a snapshot refused with the reason (chosen) | Nothing to type: the POM is what Maven deploys and what the server checks (R-MVN-007); the server's checks stay the only ones | A snapshot from the screen needs `mvn deploy` |
| (b) As (a), and a snapshot stamped by the screen: the time now, the number one above the newest build of the folder's listing | Snapshots from the screen too | The number comes from the snapshot's document, which the screens do not read (they build no protocol address); a virtual's listing is not its target's; a hand-made build becomes the one every `-SNAPSHOT` consumer resolves next |
| (c) Coordinates typed or read from a file name, a POM generated where none is chosen (PKG-MAVEN-008, PKG-MAVEN-009) | A JAR alone can be uploaded | A form of four fields against R-UI-067; a generated POM declares no dependencies, so a build that resolves it misses them |

**Choice:** (a). **Applied in the spec:** R-MVN-006, the Deferred row of PKG-MAVEN-009.
Code: `planUpload` and `readPom` of [maven-upload-plan.ts](../../../web/src/app/features/repositories/content/maven-upload-plan.ts),
[maven-upload-dialog.ts](../../../web/src/app/features/repositories/content/maven-upload-dialog.ts).

### Q-MVN-51 · Matrix parameters are read on Maven's own address: a PUT takes them, a read ignores them

Status: **Decided by the development agent** on 2026-12-15 while building LO-90 — selected from the options below; it stands until the
owner objects.

Context: R-STOR-009 reads a deploy's properties from matrix parameters after the repository key of `/files/`, and answers a read of such
an address `404`. A Maven CI puts them into its deploy URL, which is the format's own address (`<url>…/api/maven/web/maven-local;build.number=17</url>`
*(example)*), and `mvn deploy` and Gradle read the artifact's and the snapshot version's `maven-metadata.xml` from that URL before they
write theirs, which numbers the next snapshot build.

| Option | For | Against |
|---|---|---|
| (a) The dispatcher cuts them from the key segment of Maven's address: a `PUT` stores them as properties (`annotate` besides `deploy`, malformed `400`), every other method is served without them (chosen) | A templated deploy URL works for the whole deploy; one reader of properties in the host for every format (ADR-665) | A read with parameters is served where `/files/` answers `404` |
| (b) As `/files/`: a `PUT` reads them, a read answers `404` | One rule for both addresses | Maven reads no document during the deploy: each snapshot build is number 1 again, and a release's document is rebuilt from nothing |
| (c) Keep the header alone | Nothing to build | A CI that cannot set a header on `mvn deploy` sets no property |

**Choice:** (a). Every other format's address keeps a key with `;` as no key ([storage.md](../storage.md) R-STOR-009). **Applied in the
spec:** R-MVN-006, [storage.md](../storage.md) R-STOR-009.

### Q-MVN-52 · Through /files/ a checksum file and a maven-metadata.xml are taken as the Maven route takes them

Status: **Decided by the development agent** on 2026-12-15 while building LO-90 — selected from the options below; it stands until the
owner objects.

Context: a deploy through `/files/` into a Maven repository is the format's deploy (R-MVN-006). Its answer is the files API's, which
describes the item stored; a checksum file stores no item (R-MVN-012) and a client's `maven-metadata.xml` is discarded (Q-MVN-9), so both
were refused with `400 invalid_path`. A script that uploads a local `~/.m2` folder with `curl -T` sends both.

| Option | For | Against |
|---|---|---|
| (a) The same checks as the Maven route, answered in the files API's shape: a checksum file as `/files/` answers one (R-STOR-010: `201` with its file's description, `202` pending, `409 checksum_mismatch`), a document and its checksum files `201` without a body or a `Location` (chosen) | A folder uploads whole; a checksum file means the same on both addresses | A `201` that created nothing for the document, as on the Maven route |
| (b) A document `204` | Says that nothing was created | A second answer for the same request on the two addresses |
| (c) Keep `400 invalid_path` | Nothing to build | A whole folder cannot be uploaded |

**Choice:** (a). **Applied in the spec:** R-MVN-006.

### Q-MVN-53 · On an endpoint that hides a folder's artifact, its group's document lists the plugins it exposes

Status: **Decided by the development agent** on 2026-12-15 while building LO-91 — selected from the options below; it stands until the
owner objects.

Context: Q-MVN-42 decides `org/acme/maven-metadata.xml` as the artifact `org:acme`. An endpoint rule that names packages (`org.acme:*`)
does not expose `org:acme`, so the exposure ceiling refused the document and `mvn <prefix>:<goal>` found no prefix there.

| Option | For | Against |
|---|---|---|
| (a) Decided as `org:acme` as before; where the endpoint's exposure hides that artifact, the document lists the group's level alone: the plugins the endpoint exposes, each decided on its own coordinate, `404` when none (chosen) | Grants, scopes and an endpoint without rules decide as before; a prefix of an exposed plugin resolves; the document names nothing the caller could not read | On such an endpoint the grants on `org:acme` are not asked for the document, only those of each plugin it lists |
| (b) The core decides the document's grants and its exposure on two coordinates | One rule in the decision point | A new question of the Host for one format |
| (c) Keep the refusal | Nothing changes | Plugin prefixes do not resolve through a rule by package names |

**Choice:** (a). **Applied in the spec:** R-MVN-024. Code: `groupAlone` and `authorizeDocument` of
[exposure.go](../../../internal/formats/maven/exposure.go).

### Q-MVN-54 · A base-version deploy is stamped by Quader

Status: **Decided by the development agent** on 2026-12-18 in planning sbt (package SBT-2) — selected from the options below; it stands
until the owner objects. It reopens Q-MVN-7 after the owner's order of 2026-12-18 that sbt comes now.

Context: sbt 1.13.2 publishes a snapshot by its base-version names alone, through Ivy, with no document; sbt 2.1.3 stamps its builds as
Maven does [V-run]. Q-MVN-7 refused the former, so no sbt 1 project could publish a snapshot to Quader. The same repository holds the
timestamped builds of Maven and Gradle (Q-MVN-5), the sweep removes superseded builds (R-MVN-009), the cleanup removes versions
(Q-MVN-14), and a virtual reads the newest build of the member R-MVN-016 picks.

| Option | For | Against |
|---|---|---|
| (a) Refuse as today, `400 snapshot_not_timestamped` | Quader never names a build; nothing to build | sbt 1's snapshots cannot be published at all, the most used sbt's plain path ends there |
| (b) Quader stamps each base-version file as a file of a build it numbers and times (chosen) | A snapshot stays builds as rows, so the document, the base-version read, the sweep, the earlier builds, the cleanup, a copy and a virtual's newest build work unchanged; Maven and sbt 2 deploying next number above it; no path changes its bytes (Q-MVN-6) | Which files make one build is a rule's (Q-MVN-55), and a column marks such builds; the client never sees the stamped name its file is stored under |
| (c) Store base-version files under their name, each publish overwriting | What a file server does; sbt 1 unchanged | A path whose bytes change, which Q-MVN-6 rules out; beside timestamped builds of the same version a second "newest" for the document, the read and the virtual; no earlier builds; the sweep and the screens see nothing |
| (d) A setting per repository among (a) to (c) | Choice | No case needs another behaviour than (b), which takes every client's deploy while (a) and (c) only lose something; a setting nobody needs (R-UI-067) |

**Choice:** (b). **Applied in the spec:** R-MVN-006, R-MVN-008, R-MVN-028; H-3412 closed when SBT-2 was built.

### Q-MVN-55 · A base-version file joins its principal's open build, else opens one

Status: **Decided by the development agent** on 2026-12-18 in planning sbt (package SBT-2) — selected from the options below; it stands
until the owner objects.

Context: Ivy sends one `PUT` per file, the POM first, and nothing in a request names the publish it belongs to [V-run].

| Option | For | Against |
|---|---|---|
| (a) The open build: the newest build, when a base-version deploy of the same principal opened it and it lacks the file's kind; else a new build (chosen) | Each publish sends each kind once, so one publish is one build [V-run]; no clock window; another principal's build and a client-stamped one are never touched; a publish run again after a failure starts a build of its own, which is then the newest | Two publishes of one principal at once can share builds (R-MVN-028); a file sent twice in one publish opens a build of its own |
| (b) A window: files within some seconds of a build's first file join it | Simple | A slow upload of a large JAR outlasts any window; two quick publishes merge |
| (c) A POM opens a build, every other file joins the newest | sbt sends the POM first | A publish without a POM joins a stale build; two principals interleave |
| (d) A matrix parameter or a header names the publish, as the catalog's `publishTo …;<time>=…` | Exact | Every build's snippet must carry it, and a plain `publishTo` still needs a rule |

**Choice:** (a). **Applied in the spec:** R-MVN-028.

### Q-MVN-56 · A base-version checksum file declares the checksum of its principal's stamped file

Status: **Decided by the development agent** on 2026-12-18 in planning sbt (package SBT-2) — selected from the options below; it stands
until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Declared on the file of that kind in the newest build the same principal opened by a base-version deploy; `409 snapshot_checksum_without_file` without one (chosen) | R-STOR-010 checks sbt's `.sha1` and `.md5` against what was stored, and a mismatch is refused as Maven's is | A checksum sent before its file fails; no sbt does that [V-run] |
| (b) Discarded with `201`, as a client's document is (Q-MVN-9) | Never fails | sbt's checksums go unchecked, a damaged upload is not caught |
| (c) Pending (`202`) until a file of the kind arrives | R-STOR-010's order kept | Binds a checksum to a build that does not exist yet; no client needs it |

**Choice:** (a). **Applied in the spec:** R-MVN-028.

### Q-MVN-57 · sbt is a client of the format `maven`, with no format and no page of its own

Status: **Decided by the development agent** on 2026-12-18 in planning sbt — selected from the options below; it stands until the owner
objects.

| Option | For | Against |
|---|---|---|
| (a) A client of `maven`, specified on this page (chosen) | sbt 1.13 and 2.1 read and publish the Maven 2 layout [V-run]; one URL serves an organization's Maven, Gradle and sbt builds, and a Maven project's dependency on an sbt one resolves in one repository; sbt 2 knows no other layout | The catalog's layout choice and Ivy proxies wait (PKG-JVM-013, PKG-JVM-015) |
| (b) A format `sbt` with the Maven layout | A name of its own in the format list | A copy of every rule of this page; an sbt and a Maven project could not share a repository; two names for one thing at creation |
| (c) A format `sbt` with sbt's Ivy layout | The catalog's default sbt layout | Ivy is later by the owner's order of 2026-12-18; sbt 2 has no Ivy at all |

**Choice:** (a). Everything sbt needs is a rule of this format, so this page holds it. **Applied in the spec:** R-MVN-019, R-MVN-027.

### Q-MVN-58 · A remote reads an sbt plugin's legacy file names; a local refuses them

Status: **Decided by the development agent** on 2026-12-18 in planning sbt (package SBT-1) — selected from the options below; it stands
until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A kind of the layout for the legacy names in a folder of the two plugin suffixes, fetched by a remote, refused by a local (chosen) | Plugin versions Maven Central holds under these names alone (sbt-assembly 2.3.1 [V-live]) resolve through Quader; a local holds the valid names sbt 1.13 publishes by default; the rule is bound to two suffixes | The layout gains a file name that is not `<a>-<v>`; a local cannot hold a plugin published in the legacy style (R-MVN-029) |
| (b) Leave it: such versions answer `404` | Nothing to build | Common older plugin versions fail through every remote; the user's way out is another plugin version |
| (c) A local takes the legacy names too | Every sbt 1 plugin publishes | Its POM names another artifact ID than its folder, so R-MVN-007's check needs an exception; sbt 1.13's default does not need it |

**Choice:** (a). **Applied in the spec:** R-MVN-003, R-MVN-029.

### Q-MVN-59 · sbt reads the token from a credentials file of its own, named in both majors' `global.sbt`

Status: **Decided by the development agent** on 2026-12-18 in planning sbt (package SBT-4) — selected from the options below; it stands
until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `~/.sbt/quader.credentials`, mode `600`, written from the token's variable, named in `~/.sbt/1.0/global.sbt` and `~/.config/sbt/2/global.sbt` (chosen) | Reaches the meta-build and every build, for Ivy and for Coursier [V-run]; the snippet's token line follows the setup's three credential modes as Gradle's `gradle.properties` does; a user's `~/.sbt/.credentials` is left alone | The token is on disk, readable by its owner alone |
| (b) `credentials += Credentials("Quader", <host>, "quader", sys.env.getOrElse("QUADER_TOKEN", ""))` in `global.sbt` | No token on disk; works for both [V-run] | The variable's name stands in Scala text, which the setup's credential modes (a configured variable, the browser's placeholder) cannot rewrite |
| (c) `credentials` in `build.sbt` | The catalog's form | The meta-build's resolve fails `unauthorized` [V-run]; a token beside a committed file |
| (d) Coursier's `COURSIER_CREDENTIALS` or `credentials.properties` | Coursier's own | sbt reads neither [V-doc, V-run] |

**Choice:** (a). **Applied in the spec:** R-MVN-030.

### Q-MVN-60 · A remote's and a virtual's sbt setup override every build's resolvers

Status: **Decided by the development agent** on 2026-12-18 in planning sbt (package SBT-4) — selected from the options below; it stands
until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) For a remote and a virtual `~/.sbt/repositories` with `local` and the repository and `-Dsbt.override.build.repos=true` in `~/.config/sbt/sbtopts`; for a local a resolver in `build.sbt` (chosen) | As Maven's mirror of `*` (Q-MVN-17): nothing is read past Quader, sbt and its plugins included; sbt 1's and sbt 2's runner read the user's options file [V-doc]; a local stands beside the build's resolvers as Maven's profile does | The override is the user's for every build: a plugin found only in an Ivy repository fails (Deferred) |
| (b) `resolvers +=` in every build, every class | Per project | The launcher, the meta-build and sbt 1's Ivy plugin repositories still reach their hosts past Quader |
| (c) The override in a project's `.sbtopts` | Per project | The repositories file is the user's anyway; two files in two places |

**Choice:** (a). **Applied in the spec:** R-MVN-030.

### Q-MVN-61 · sbt's case runs in the set `maven`, with sbt in the Maven client image

Status: **Decided by the development agent** on 2026-12-18 in planning sbt (package SBT-5) — selected from the options below; it stands
until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) One test `TestR_MVN_031_Sbt` in the set `maven`; sbt 1.13.2's launcher and what it needs in `quader-e2e-mavenclients` (chosen) | What a format does belongs to its set; no new leg, whose fixed steps cost about 596 s ([test-cost.md](../../developer/test-cost.md#5-the-largest-candidates)); the JDK is shared; about one runner minute more in `e2e (maven)` [I] | Maven's leg loads about 150 MB more and its step runs about 50 s longer; a move of sbt's pin rebuilds Maven's image |
| (b) A set and a leg `e2e (sbt)` with `sbtscala/scala-sbt` | Maven's leg unchanged | A second kind leg on Maven's own paths, about 10 runner minutes per push that changes them [I]; 533 MB compressed |
| (c) No e2e: the integration areas replay sbt's logged requests | Cheapest | Nothing runs sbt against Quader: TLS, Ivy's and Coursier's answer to the `401`, the meta-build's credential and the override are sbt's own |
| (d) (a) with sbt 2 besides | Both majors tested | About 390 MB more image [V-run]; sbt 2's publish is Maven's deploy, which the set runs already |

**Choice:** (a). The client's tested major is `1`; sbt 2's snippets are the same and ran against the stand-in [V-run]. **Applied in the
spec:** R-MVN-030, R-MVN-031. Refined on 2026-12-19 by
[Q-MVN-62](#q-mvn-62--sbt-enters-the-client-image-as-its-release-archive-its-version-read-from-maven-centrals-sbt-launch): sbt comes as its
release's archive, not the launcher alone; its repository is 59 MB, not the estimated 150 MB.

### Q-MVN-62 · sbt enters the client image as its release archive, its version read from Maven Central's sbt-launch

Status: **Decided by the development agent** on 2026-12-19 in building SBT-5 — selected from the options below; it stands until the owner
objects.

The setup writes the override into `~/.config/sbt/sbtopts` (Q-MVN-60), which only sbt's runner script reads; the launcher alone reads no
options file. Maven Central publishes the launcher with `.sha1` and `.md5`, no SHA-256 [V-live].

| Option | For | Against |
|---|---|---|
| (a) The release's archive `sbt-<v>.tgz` from GitHub, checked against the SHA-256 published beside it; the runner, the launcher and `conf/` kept, the native clients left out; the version pinned by Renovate's datasource `maven` on `org.scala-sbt:sbt-launch`, held on major 1 (chosen) | The case runs `sbt` as a user installs it, so the override's snippet is tested; the publisher's SHA-256, filled by `fill-checksums.mjs` as Maven's and Gradle's; the launcher's bytes are Maven Central's [V-live] | 46 MB fetched at the image's build for 5 MB kept |
| (b) The launcher alone from Maven Central, run with `java -jar` | 4.8 MB fetched | The override's snippet is not read: the case would pass the option itself and test less than the setup gives; no publisher's SHA-256 to pin |
| (c) The launcher from Maven Central and the runner script from sbt's repository at the release's tag | Both of (a)'s files without the archive | Two fetches and a second checksum pin of a file nobody publishes a checksum for |

**Choice:** (a). **Applied in the spec:** R-MVN-031.

### Q-MVN-63 · A remote's main JAR streams and is read whole before its last 64 KiB

Status: **Decided by the development agent** on 2026-12-22 in building package MAVEN-STREAM — selected from the options below; it stands
until the owner objects. Built.

Context: the fill hook reads a version's POM and its main JAR (R-MVN-014, R-MVN-023) and refuses neither. A hooked file without
`StreamsFill` is held whole (R-REPO-041), so the client that led the fetch of a main JAR got no byte before the upstream's last: measured
with the stub sending a JAR of 160 KiB but its last 32 KiB, no byte in 10 s, the whole JAR 0.1 s after the stub sent its tail. Nothing in
the hook or `commitFill` needs the JAR before the client: `readJAR` reads the spooled whole, and the commit reads only the hook's result.
Go's zip, Debian's package file and a `.vsix` stream the same way ([Q-GO-46](go.md#q-go-46--a-remotes-zip-streams-and-is-checked-whole-before-its-last-64-kib)).

| Option | For | Against |
|---|---|---|
| (a) `StreamsFill` for a main JAR; the POM held (chosen) | The read is unchanged; the client's first byte comes with the upstream's (measured: 0.12 s with the stub's tail held); the SHA-1, the gate of the digest (Q-REPO-726) and the commit still run before the last 64 KiB | The leader's client of a JAR whose `.sha1` differs, or whose digest is known infected, sees a cut answer, not the `502` or `403`; the requests that waited, and the next, get those |
| (b) (a) for a POM too | One rule for every hooked file | Nothing gained: most POMs fit in the withheld 64 KiB, which the engine holds anyway, and a build parses a POM only once it is whole, which streamed or held happens after the commit |
| (c) Hold every hooked file, as before | A refusal is always the `502` | A client waits for the whole fetch of a JAR of hundreds of MiB, and one whose read timeout is shorter fails |
| (d) No hook on a JAR: its Java and plugin prefix read later from the stored item | Nothing held, nothing read in the fill | A second read path for a remote, and a version shown without its Java until it ran |

**Choice:** (a). **Applied:** `StreamsFill` of [remote_fill.go](../../../internal/formats/maven/remote_fill.go). Tests:
`TestR_MVN_014_AMainJARStreamsToItsClientAndAPOMIsHeld` (unit, the declaration, milliseconds), the step of
`TestR_MVN_014_ARemoteProxiesAnUpstreamInTheMaven2Layout` whose stub holds a JAR's last 32 KiB (integration, `mavenremote`, a JAR of
160 KiB, 0.2 s alone, 2.0 s on a loaded host).

### Q-MVN-64 · A package's name has at most 1,024 bytes

Status: **Decided by the development agent on 2026-12-24** (package SRF-CLAIMLEN-1) — selected from the options below; it stands until the
owner objects. Built: `MaxPackageBytes`, `parseFile` and `parseDocument` of [layout.go](../../../internal/formats/maven2/layout/layout.go),
`refusal` of [errors.go](../../../internal/formats/maven/errors.go). Tests: `TestR_MVN_003_APackageNameHasAtMost1024Bytes`,
`TestR_MVN_003_ANameOver1024BytesIsRefusedWithTheReasonFirst` (unit), one case of `TestR_MVN_002_ALocalRepositoryOnOneInstallation`.

Context: the layout bounds a folder and a file name at 255 bytes, never the whole `groupId:artifactId`. A name longer than a claim may be
(Q-REPO-746) could not be claimed, and a group over 1,024 characters ended in the check of `maven_files`, a `500` with the first-publish
claim on or off.

| Option | For | Against |
|---|---|---|
| (a) The layout refuses a longer name, for a file and for each level of a document's folder (chosen) | One rule beside the layout's others, the same for every class and setting; every path then has at most 1,409 bytes | A name of 1,025 bytes and more, stored until now with the claim off, is refused; none is known |
| (b) The claim alone refuses it | No change of the format | The same name is taken or refused by a setting; the group's `500` stays |
| (c) No bound, a claim as long as the name | Refuses nothing | No pattern compiles over 1,024 bytes, so no list, grant or rule could name such a package |

**Choice:** (a). The longest name found on Maven Central has 221 bytes, a Gradle plugin's marker; by the 255 bytes of a file name a marker
reaches about 485 [I]. The refusal says the reason alone, not the path of over a thousand bytes. **Applied in the spec:** R-MVN-003.

### Q-MVN-850 · A copy asks the target's version policy as a deploy does

Status: **Decided by the development agent on 2026-12-25** (package SRL-MAVENPOLICY-1, SR-112 of the security review) — selected from the
options below; it stands until the owner objects. Built: `policyRefusal` of [upload.go](../../../internal/formats/maven/upload.go), called by
`deploy` and, before any row is read, by `OnItemsCopied` of [copy.go](../../../internal/formats/maven/copy.go). Tests:
`TestR_MVN_005_ACopyAsksTheTargetsVersionPolicy` (unit), a case of `copy-model.spec.ts` (web unit).

Context: a `PUT` of a snapshot into a repository of releases was refused; copying, moving or promoting the same version into it was not.

| Option | For | Against |
|---|---|---|
| (a) The copy asks the deploy's rule and answers its code, `version_policy` (chosen) | One rule, one sentence; [Q-STOR-741](../storage.md#q-stor-741--a-copied-items-format-rows-are-written-by-the-targets-format-from-the-sources-rows-decided-there-as-a-publish) decides a copy as a publish | None known |
| (b) The setting bounds deploys alone | No code | A repository "releases only" lists a version whose files move |

**Choice:** (a). The copy's report names the version with the code; its other versions are copied. `version_policy` joins the API's list
`CopyCode`, and the dialog says it in the reader's words. **Applied in the spec:** R-MVN-005, R-MVN-025.

### Q-MVN-5720 · A repository's `archetype-catalog.xml` is computed from what the caller can fetch, in every class

Status: **Decided by the development agent on 2026-12-26** — selected from the options below; it stands until the owner objects. It replaces
Q-MVN-3 for the catalogue's read. Built: R-MVN-4900 names the files and tests.

Context: Q-MVN-3 answered what a deploy writes: no client uploads a catalogue. It did not weigh the read. The mirror of Quader's own setup
(R-MVN-020) sends `mvn archetype:generate` to a remote or virtual repository for its catalogue, which answered `404`.

| Option | For | Against |
|---|---|---|
| (a) Computed from the versions of packaging `maven-archetype`, for a local alone | Small | Archetypes of packaging `jar` are missing, `maven-archetype-quickstart` 1.0 among them; the client's request goes to a remote or a virtual |
| (b) Computed in every class, an archetype known by the descriptor in its JAR (chosen) | Answered where the setup sends the client; true by construction, also after a removal, a rule or a claim | One column of `maven_files`; a remote keeps its upstream's catalogue as a stored document, 17 MB in a copy of Maven Central's of 2025-08-16 |
| (c) As (b) for a local, `404` for a remote and a virtual | No bound of a document changes | The client's request stays unanswered |
| (d) An uploaded catalogue served as a file, an upstream's passed through | Smallest | A list kept by hand goes stale and names what the repository lacks or the caller may not read; a stored path never changes (Q-MVN-6), a catalogue must |
| (e) A `PUT` answered `201` and stored nowhere, as a `maven-metadata.xml`'s (Q-MVN-9) | A script that uploads one does not fail | No client uploads one; the person is told that their list is served, and it is not |

**Choice:** (b). The mark is a column of `maven_files` with a partial index, read where the JAR is read already: the POM's attributes would
need a scan of the repository's versions. A remote whose upstream's catalogue can be had lists that one alone (H-5109). A `PUT` stays
`400 invalid_path` and says that the catalogue is computed. **Applied in the spec:** R-MVN-001, R-MVN-002, R-MVN-014, R-MVN-016, R-MVN-4900.

### Q-MVN-13650 · Moved to links to the new coordinates wherever the project holds them

Status: **Decided by the development agent on 2026-12-28** (package GAP-71a) — selected from the options below; it stands until the owner
objects. **Built:** `mavenRelocation` of [maven-facts.ts](../../../web/src/app/views/packages/maven-facts.ts),
[package-moved.ts](../../../web/src/app/views/packages/package-moved.ts). Tests: `maven-facts.spec.ts`, `package-moved.spec.ts` (web unit).

Context: the version page named a relocated artifact's new coordinates as text. The dependencies' names link where a repository that holds
the version holds them too, since a client resolves them there ([api-and-ui.md](../api-and-ui.md) R-UI-221).

| Option | For | Against |
|---|---|---|
| **(a) The package list asked for the new name in the whole project, the package's page linked (chosen)** | A move often leads to another team's repository; the page a link opens is the project's and says which repository holds it | One read of a page that names a relocation |
| (b) The dependencies' lookup, in the repositories that hold the version | No read of its own | No link where the new artifact lies in another repository of the project |
| (c) A link to the named version | One click less | The version is often not held while a later one is |

**Choice:** (a). The list answers only what the reader may read, so an artifact they may not read looks as one nobody holds. A
part the relocation leaves out (group, name, version) is the artifact's own, as the POM's rule says; a relocation that changes the version
alone links nothing, since it leads to the same page. **Applied in the spec:** R-MVN-021.

### Q-MVN-27750 · A JAR's facts are read up to 200,000 entries

Status: **Decided by the development agent** on 2027-01-01 (package SRF-MAVENENTRIES-1) — selected from the options below; it stands until
the owner objects. Built: `MaxEntries`, `MaxNameBytes` and `Limits` of [jar.go](../../../internal/formats/maven/jar/jar.go), `readJAR` of
[facts.go](../../../internal/formats/maven/facts.go); tests `TestR_MVN_010_AJAROfManyEntriesHasItsFactsRead`, `TestR_MVN_010_AJARsReadHasATimeOfItsOwn`,
`TestR_MVN_023_AHostileJARIsRefusedByTheBounds`.

Context: a main JAR is read for its plugin prefix, its Java line, its annotation processors and an archetype's descriptor. A JAR that bundles
its dependencies holds their entries too, and public ones pass the 10,000 entries of R-ARCH-028. A JAR past a bound is stored without its
facts; no build is refused.

| Option | For | Against |
|---|---|---|
| (a) 10,000 entries | The shared default | A JAR with bundled dependencies has no Java line and names no plugin |
| (b) 200,000 entries and 32 MiB of names (chosen) | The bounds of a Go module zip, read in a request by the same reader at a measured cost ([Q-GO-350](go.md#q-go-350--a-module-zip-holds-at-most-200000-entries), [Q-GO-781](go.md#q-go-781--the-names-of-a-module-zips-entries-may-take-32-mib)) | More memory for a read, bounded by both figures |
| (c) A figure of its own from a survey of public JARs | Maven's own figure | The bound guards memory, not content; a survey would not change what a read may cost |
| (d) No bound of entries | No figure to hold | The directory is held in memory |

**Choice:** (b). Every other bound stays: 2 GiB declared in all, a ratio of 100:1, a descriptor of 1 MiB, 64 classes, the read's deadline.
What the reader keeps of the entries is charged to the work memory of the request, as for a module zip, so that reads beside one another
share one bound. The reader held at most 73 MiB for 200,000 entries of short names and 128 MiB for 32 MiB of names
([Q-GO-781](go.md#q-go-781--the-names-of-a-module-zips-entries-may-take-32-mib)). A JAR that is not read within the deadline is stored
without its facts, as one past a bound is. A JAR stored before keeps no facts until it is stored again. **Applied in the spec:** R-MVN-010,
[R-ARCH-028](../architecture.md#r-arch-028--resource-limits-for-untrusted-package-content).

## What this does not cover

### H-3414 · A Sigstore bundle beside a file is not verified

Component: signatures (R-MVN-022). Subject: `<file>.sigstore.json`. Live since MVN-3; stored and served as a plain file. What makes
it real: Maven Central or Maven's tools adopting Sigstore bundles.

### H-3415 · No Maven index

Component: the routes (R-MVN-002). Subject: IDEs that search a repository's `.index/`. Live: `404`. What makes it real: a team that relies on
IDE search of internal artifacts.

### H-3418 · A remote's file without an upstream `.sha1` is stored unchecked

Component: the remote's check (R-MVN-014). Subject: an upstream that serves no checksum files, or a `.sha1` that names no SHA-1 (an HTML
page answered with `200`, another algorithm's length). Live since MVN-4. The file is stored with Quader's digests; the verified TLS
connection to the upstream is the remaining protection.

### H-3419 · An upstream that needs cookies or credentials on another host is not reachable

Component: the remote (R-MVN-014). Subject: upstreams that redirect to a login host and keep a session cookie. Live for every format; the
Deferred table's PKG-MAVEN-021.

### H-3421 · Superseded builds count against the quota until their version or the sweep removes them

Component: R-MVN-009. Subject: a CI that deploys a snapshot on every commit. Live since MVN-2. The sweep is off by default
(Q-MVN-27), so the version grows with every deploy until a cleanup rule removes it or the repository turns the sweep on, and a quota can
refuse a deploy in the meantime; with the sweep on, superseded builds wait for their window.

### H-3425 · The repositories a POM names are reached directly by a client without the mirror

Component: R-MVN-017. Subject: a build whose settings have no `mirrorOf *`. Live for any such client; Quader never sees those requests.

### H-3454 · A release the upstream replaced goes unnoticed

Component: the remote's check (R-MVN-014). Subject: an upstream that serves other bytes, with a matching `.sha1`, for a release a remote
holds. Live since MVN-4: the `.sha1` is read only before a file is fetched, so the stored file is served and no
`proxy.upstream_digest_changed` is recorded; a release never changes on Maven Central, which refuses a redeploy. A mirror pass does not see
it either (MVN-5): the engine counts a stored file of a plan as present without asking the format's check, and seeing it would cost a
`.sha1` request per stored file on every pass. What makes it real: an upstream that lets a release be redeployed. Accepted by the owner
on 2026-12-15 ("(a) So lassen").

### H-3455 · A remote's snapshot document names builds the caller may not read

Component: the remote's documents ([Q-MVN-31](#q-mvn-31--a-remote-renders-an-artifacts-document-from-the-upstreams-a-base-version-name-is-its-builds-file)).
Subject: a grant whose path pattern admits some builds of a snapshot version and not others. Live since MVN-4: a snapshot version's
document is served as the upstream wrote it, so it names every build; the files themselves are authorized one by one, so a build the caller
may not read answers `403` or `404`. What makes it real: a path pattern below a snapshot version's folder, which no setup writes. Kept
as a stated limit by the owner on 2026-12-15 ("(a) Als Grenze lassen").

### H-4254 · Coursier asks every file of a private repository twice

Component: authentication (R-MVN-018). Subject: sbt's resolves, of sbt 1 and 2, on a repository an anonymous caller may not read. Live: Coursier
sends a credential only after a `401`, for each file again, so a resolve costs twice the requests (254 `401` beside 254 `200` in one sbt 1
build [V-run]). Quader cannot change it without forcing authentication, which Q-MVN-18 decided against. What makes it real: large sbt
builds on a private repository, every resolve that misses Coursier's cache.

### H-5109 · An archetype stored before the mark, or one its upstream no longer lists, is missing from the catalogue

Component: the archetype catalogue (R-MVN-4900). Subject: a JAR stored before Quader read the mark, a JAR past the bounds of the JAR's reads
(R-MVN-010), and a version a remote holds that its upstream's catalogue no longer lists. Live since the first release with the catalogue. The
files are served as before; only the list lacks them. What makes it real: a team whose archetype is not offered although the repository
serves it. `-DarchetypeGroupId`, `-DarchetypeArtifactId` and `-DarchetypeVersion` never need the catalogue. A new version is marked, and so is
a JAR removed and stored again; the same bytes deployed over a stored JAR are answered `200` without being read (R-MVN-006), so they mark nothing.
