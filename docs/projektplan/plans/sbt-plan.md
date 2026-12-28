# sbt · a client of the Maven format, in the Maven layout

> **State (2026-12-18):** specified, nothing built, no package in work. Specified in this change:
> [formats/maven.md](../../spec/formats/maven.md) (R-MVN-027 to R-MVN-031, Q-MVN-54 to Q-MVN-61, H-4250 to H-4254; R-MVN-003, R-MVN-006,
> R-MVN-008, R-MVN-019 and R-MVN-020 amended, Q-MVN-7 superseded, Q-MVN-23 extended, H-3412, H-3413 and H-3416 sharpened), on the owning page
> [architecture.md](../../spec/architecture.md) Q-ARCH-1380, and [ADR-745](../../decisions.md#adr-745--the-setup-contract-writes-a-packages-head-and-its-leaf-apart).
> Five packages, one of them a change of the platform (SBT-3, a placeholder of the setup contract). The owner's order of 2026-12-18: sbt
> now, with the Maven layout alone; Ivy layouts (Gradle's `ivy { }` among them; [Deferred](../../spec/formats/maven.md#deferred)) and Swift later. No question for the owner is open. A package
> that lands is deleted here in the same commit.

Written by the development agent on 2026-12-18 against `main` at `8433f3b44`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in the sources of sbt at `v1.13.2` and `v2.1.3`, sbt-coursier at `v2.1.16` and Coursier at `v2.1.27`, or in the
runner script and the launcher's boot properties inside the images below; **[V-live]** a request by hand to Maven Central or Docker Hub on
2026-12-18; **[V-run]** sbt 1.13.2 and 2.1.3 in `sbtscala/scala-sbt:eclipse-temurin-21.0.13.1_2_1.13.2_3.3.9` and
`sbtscala/scala-sbt:eclipse-temurin-21_2.x`, run offline on 2026-12-18 against a stand-in over TLS that answers as Quader does (the
layout's `400` and `404`, `401` with `realm="Quader"`, the computed documents and checksum files, a base-version name read as the newest
build's file) and logged every request; **[I]** computed or inferred. Builder-days and the seconds of tests to come are estimates [I].

## sbt in one flow

An sbt 1 build that resolves through a virtual repository over a local and a remote of Maven Central, a plugin among its dependencies, and
a snapshot it publishes:

```mermaid
flowchart TB
  S["~/.sbt/repositories: local, quader: …/api/maven/acme/maven-all/<br/>-Dsbt.override.build.repos=true in ~/.config/sbt/sbtopts<br/>~/.sbt/quader.credentials (realm Quader) named in ~/.sbt/1.0/global.sbt (SBT-4)"] --> L["launcher, meta-build and build read only the virtual"]
  L --> G["GET a file: 401 realm=Quader, then again with the credential (Coursier, every file)"]
  G --> SN{"a snapshot?"}
  SN -- "yes" --> BV["GET &lt;a&gt;-&lt;base&gt;-SNAPSHOT.pom: the newest build's file (R-MVN-008, built)"]
  SN -- "no" --> RF["GET &lt;a&gt;-&lt;v&gt;.pom, .jar, .sha1 (built)"]
  L --> PL["addSbtPlugin: GET &lt;a&gt;_2.12_1.0-&lt;v&gt;.pom"]
  PL -- "404" --> LG["GET &lt;a&gt;-&lt;v&gt;.pom in the same folder: the remote fetches it (SBT-1)"]
  P["sbt publish (sbt 1, Ivy)"] --> PB["PUT &lt;a&gt;-&lt;base&gt;-SNAPSHOT.pom, .sha1, .md5, then the JARs"]
  PB --> ST{"the principal's open build<br/>lacks the kind?"}
  ST -- "yes" --> J["joins it"]
  ST -- "no" --> N["a new build, Quader's stamp, marked stamped (SBT-2)"]
  J & N --> SV["stored under &lt;a&gt;-&lt;base&gt;-&lt;yyyyMMdd.HHmmss&gt;-&lt;n&gt;…; the checksum declared on it"]
  P2["sbt publish (sbt 2)"] --> M["Maven's deploy: stamped by the client, the document discarded (built)"]
```

## The platform, today and what sbt needs

| Topic | Today [V] | What sbt needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| A base-version deploy | `deploy` refuses `layout.KindSnapshotName` with `400 snapshot_not_timestamped`, before the checksum branch, so a base-version `.sha1` is `400` too ([upload.go](../../../internal/formats/maven/upload.go) `deploy`) | sbt 1.13.2 sends only base-version names, the POM first, each file once, no document [V-run] | choose the build, store under the stamped path, declare the checksum on the stamped file; remove the code | R-MVN-028, Q-MVN-54 to Q-MVN-56 (SBT-2) |
| Build rows | `maven_builds` (repository, coordinates, `number`, `built_at`, `stored_at`, `uploader`), written by `OnCommit` under the package's row lock (`EnsureLocked`) ([00256_maven.sql](../../../internal/meta/postgres/migrations/00256_maven.sql), [hooks.go](../../../internal/formats/maven/hooks.go)) | which builds a base-version deploy opened | the column `stamped`; the choice made again in `OnCommit` under that lock | R-MVN-028 (SBT-2) |
| A copy | `copy.go` writes the target's build rows ([copy.go](../../../internal/formats/maven/copy.go)) | a copied build is never open | `Stamped: false` | R-MVN-028 (SBT-2) |
| The base-version read | `snapshotName` answers the newest build that holds the kind, served from the item with `Last-Modified` ([documents.go](../../../internal/formats/maven/documents.go), [content.go](../../../internal/api/edge/content.go)); documents carry an `ETag` and no `Last-Modified` | Coursier asks the base-version POM first and revalidates by `HEAD` after its TTL [V-doc, V-run] | none | R-MVN-027 |
| The layout | a file's name starts with its folder's artifact ID; anything else is `400 invalid_path` on a `PUT` and `404` on a read, and a remote never asks its upstream for it ([layout.go](../../../internal/formats/maven2/layout/layout.go)) | a plugin's legacy names in `_2.12_1.0` and `_2.10_0.13` folders through a remote [V-run, V-live] | a kind of its own: fetched by a remote, refused by a local | R-MVN-029, Q-MVN-58 (SBT-1) |
| The challenge | `Basic realm="Quader"` on every Maven route ([errors.go](../../../internal/formats/maven/errors.go)) | Ivy picks a credential by realm and host, Coursier by host and realm [V-doc, V-run] | none: the snippets print `Quader` | R-MVN-018, R-MVN-030 |
| The setup's package | `<package>` and `<package-leaf>` (after the last `/`), substituted after the template ran ([setup_snippets.go](../../../internal/api/v1/setup_snippets.go) `substitutePackage`) | `"<group>" % "<artifact>" % "<version>"` [V-doc] | `<package-head>`; the leaf also after a `:` | Q-ARCH-1380, ADR-745 (SBT-3) |
| The clients | `maven` and `gradle`, eight templates, the guide's text branching on `.Client` ([setup.go](../../../internal/formats/maven/setup.go), [guide/](../../../internal/formats/maven/guide/)), `FORMAT_CLIENTS` ([clients.ts](../../../web/src/app/features/setup/clients.ts)) | a client `sbt` with five snippets and the guide's sbt parts | additions in the same files | R-MVN-030 (SBT-4) |
| The client image | Temurin's JDK 21, Maven 3.10.3, Gradle 9.9.4 and two plugins, 674 MB ([Dockerfile](../../../test/e2e/mavenclients/Dockerfile)) | sbt 1.13.2's launcher (4.8 MB on Maven Central [V-live]) and what it needs offline | one more step in the same image | R-MVN-031, Q-MVN-61 (SBT-5) |
| The leg | `maven`'s list holds `^test/e2e/maven_`, `^test/e2e/mavenclients/` and the pins `E2E_MAVENCLIENTS_*` ([e2e-legs.sh](../../../.github/scripts/e2e-legs.sh)) | sbt's test and pins start `e2e (maven)` | none: the names fit | R-MVN-031 (SBT-5) |

**Where FULL.md, the catalog and the spec differ from the code** (FULL.md is the orchestrator's to correct; the spec is corrected in this
change):

| FULL.md or the catalog said | Read on 2026-12-18 | Verdict |
|---|---|---|
| FULL.md block D: one row "Gradle (rest), Ivy, sbt" | sbt speaks the Maven 2 layout; Ivy is later by the owner's order | sbt is a client of `maven` (Q-MVN-57); Ivy and Gradle's `ivy { }` stay on that row |
| Catalog PKG-JVM-012: sbt is a format with the three classes | sbt 1.13 and 2.1 read and publish the Maven 2 layout [V-run] | a client of `maven`, no format and no page of its own (Q-MVN-57) |
| Catalog PKG-JVM-013: a default sbt layout, the Maven 2 layout and an sbt Ivy layout | sbt 2 has no Ivy [V-doc] | the Maven 2 layout alone; the rest deferred |
| Catalog PKG-JVM-014: `~/.sbt/repositories` with an Ivy pattern line beside the Maven line | with the override, sbt 1's meta-build reads only the file [V-doc]; an Ivy line has nothing to point at | the Maven line alone; a plugin only in an Ivy repository fails (R-MVN-030) |
| Catalog PKG-JVM-014: `credentials` in `build.sbt`; "which realm the system announces is unspecified" | the meta-build's resolve then fails `unauthorized: … (Quader)` [V-run]; the realm is `Quader` [V] | a credentials file named in `global.sbt` (Q-MVN-59), the realm printed as `Quader` |
| Catalog PKG-JVM-015: "even builds that never use Ivy need an Ivy proxy" | sbt 1 adds its Ivy plugin repositories only without the override; sbt 2 has none [V-doc] | no Ivy remote needed but for an Ivy-only plugin (Deferred of maven.md) |
| Catalog PKG-JVM-016: a matrix parameter with the publication's time on `publishTo` | sbt 1 sends base-version names [V-run]; Quader stamps the time itself | no parameter; matrix parameters stay possible as properties (Q-MVN-51) |
| Spec Q-MVN-7, H-3412: base-version deploys refused, "a format or a stamping rule for sbt closes it" | the current sbt 1 cannot publish a snapshot to Quader | Quader stamps (Q-MVN-54) |
| Catalog notes: "Announce one fixed realm and print exactly that string in the snippets" | `Basic realm="Quader"` [V] | kept (R-MVN-030) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| SBT-1 | The legacy plugin names: a kind of the layout for a release's file in a folder ending `_2.12_1.0` or `_2.10_0.13` named by the artifact ID without the suffix, with `.asc` and checksum files, `Path.String` its inverse; a local's `PUT` refuses it `400 invalid_path` and its read answers `404`; a remote fetches, checks against the upstream's `.sha1` and stores it; a virtual reads it from its remote members; the stub's corpus gains one legacy plugin | R-MVN-029, R-MVN-003's bullet; Q-MVN-58; H-4253 | `internal/formats/maven2/layout/layout.go`, `layout_test.go`; `internal/formats/maven/upload.go`, `upload_test.go`, `remote.go`, `handlers_remote.go`, `handlers_virtual.go`, `remote_test.go`; `test/mavenstub/`; `test/integration/mavenremote/` | unit: the parse and its inverse, the refusal, the remote's fetch on the twin (strings and bytes, under 0.1 s); integration `mavenremote`: the legacy POM and JAR fetched once and checked, the valid name `404`, a local's `PUT` `400` (one POM and one JAR of bytes, about 0.5 s) | 1.5 | SBT-2 (the same `upload.go` and `upload_test.go`) |
| SBT-2 | Quader stamps a base-version deploy: the migration of `maven_builds.stamped` (the next free number), `maven.sql` and its generated queries (the open build: the version's newest build with its uploader, its mark and its files' kinds), `rows.Build.Stamped`, the data port and the twin; in `deploy` the choice of the build and the stamped path before `store`, a base-version checksum declared on the principal's stamped file or `409 snapshot_checksum_without_file`; in `OnCommit` the choice made again under the package's lock and the mark written; `copy.go` writes `false`; `snapshot_not_timestamped` removed from `codes.go`, the troubleshooting table and the manual's error codes; the guide's troubleshooting rows of sbt (R-MVN-030's list) | R-MVN-028, R-MVN-006's and R-MVN-008's change; Q-MVN-54 to Q-MVN-56; closes H-3412; H-4250 | `internal/meta/postgres/migrations/<next>_maven_builds_stamped.sql`, `internal/meta/postgres/queries/maven.sql` and its generated code; `internal/formats/maven/rows/rows.go`, `store.go`, `upload.go`, `hooks.go`, `copy.go`, `mem_test.go`, `upload_test.go`; `internal/formatdata/maven/store.go`; `internal/errs/codes.go`; `internal/formats/maven/guide/troubleshooting.md`; `docs/manual/reference/error-codes.md`; `test/integration/mavenlocal/` | unit: the open build, a new build's number and stamp, another principal, a build a client stamped, a copied build, the checksum's file and its `409` (POMs and JARs of bytes on the twin, under 0.1 s); integration `mavenlocal`: sbt 1.13.2's publish as logged (the `401` first, the POM, the JARs, each with `.sha1` and `.md5`) replayed twice, the document names build 2 and a base-version read answers it, a Maven deploy after is build 3, a second principal's file opens its own build, a checksum without its file, two deploys of one name at once (about 30 files under 1 KiB, about 2 s) | 3 | none |
| SBT-3 | The setup contract's `<package-head>`: the constant `formats.SetupPackageHeadRef`, the leaf's rule extended to the last `:`, the API's substitution and quoting, kit check 8 taking `<package-head>` with `<package-leaf>` as a template that places the package, `contract.txt`, R-ARCH-008's contract block | Q-ARCH-1380, ADR-745 | `internal/formats/setup.go`, `internal/api/v1/setup_snippets.go` and its test, `internal/formats/formattest/checks.go`, `internal/formats/testdata/contract.txt`, `docs/spec/architecture.md` | unit: the parts of `org.acme:http-client`, `hashicorp/aws` and a `PackageExample`, quoted per language; a kit case of check 8 (strings, under 0.1 s) | 0.5 | none |
| SBT-4 | sbt's setup, guide and screens: the client `sbt` (tested major `1`), the templates `sbt.credentials.configure`, `sbt.repositories.configure`, `sbt.resolvers.configure`, `sbt.install`, `sbt.publish`; the guide's sbt parts of configure, authenticate, install and publish (CI included); the tab and captions of `FORMAT_CLIENTS` with their German texts; the renders `setup-maven-sbt` and `setup-maven-sbt-local`; the manual's Maven page | R-MVN-030; Q-MVN-59, Q-MVN-60 | `internal/formats/maven/setup.go`, `setup_test.go`, `guide/configure.md`, `authenticate.md`, `install.md`, `publish.md`; `web/src/app/features/setup/clients.ts` and its spec, `web/src/locale/messages.xlf`, `messages.de.xlf`; `web/e2e/renders/screens.ts`; `docs/manual/formats/maven.md` | unit: the snippets of every class and the anonymous reader (under 0.1 s); kit check 8 over the five templates (the kit about 0.1 s); web unit of the captions (under 0.1 s); renders: 2 pairs, both schemes, wide and narrow (about 10 s of worker time) | 2 | SBT-3 |
| SBT-5 | sbt's case in the set `maven`: the pins `E2E_MAVENCLIENTS_SBT_VERSION` (Renovate's datasource `maven`, `org.scala-sbt:sbt-launch`) and `E2E_MAVENCLIENTS_SBT_LAUNCH_SHA256`, filled by the checksum script; the image fetches the launcher from Maven Central, checks it, and fetches sbt 1.13.2, Scala 2.12 and the compiler bridge once into a read-only repository the case names before Quader; `TestR_MVN_026_MavenClients` compares sbt's printed version with its pin; `TestR_MVN_031_Sbt` publishes a snapshot twice through a virtual (the second with other bytes) and resolves it from a second project with the repositories file (the image's repository of sbt and Scala, then Quader), the override and the credentials file; the cost written down | R-MVN-031, Q-MVN-61 | `tools/versions.env`, `hack/pins/fill-checksums.mjs`; `test/e2e/mavenclients/Dockerfile`, `build.sh`, `check-pins.mjs`, `entrypoint.sh`; `test/e2e/maven_sbt_test.go`, `test/e2e/maven_test.go`; `docs/developer/e2e.md`, `docs/developer/test-cost.md` | e2e, set `maven`: the case about 45 s, the step about 50 s longer, the image's load into kind about 8 s longer; two projects of one class each, under 10 KB on the wire; the image about 150 MB larger | 2 | SBT-2 |

sbt: 9 builder-days [I]. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | SBT-2 (0 to 3), SBT-1 (3 to 4.5) |
| 2 | SBT-3 (0 to 0.5), SBT-4 (0.5 to 2.5) |
| 3 | SBT-5 (3 to 5) |

The longest chain is SBT-2 → SBT-5, about 5 days. SBT-1 follows SBT-2 on the same builder because both change `upload.go` and
`upload_test.go`; the guide's troubleshooting table is SBT-2's alone (it removes a code and adds sbt's rows), so SBT-4 writes the other
guide files and never `troubleshooting.md`. SBT-3 and SBT-4 touch the core's `formats/setup.go` and the format's `maven/setup.go`, two
files. Every package sets its own requirements' status lines in `maven.md`, distinct hunks of one file; the lander merges them.

What a builder should know first [V-run]: sbt 1's first `PUT` meets the `401` and Ivy then sends credentials at once; Coursier never
sends them before a `401`, so every resolve request is two; sbt 1.13.2's `enablePlugins(SbtPlugin)` needs `scripted-sbt`, while
`sbtPlugin := true` builds a plugin offline; the official image runs as root with `HOME=/home/sbtuser`, so a run as another user needs
its own home and truststore (the stand-in's runs used `--user sbtuser` and `USE_SYSTEM_CA_CERTS=1`).

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-MVN-031). Against [test-cost.md §45](../../developer/test-cost.md#45-what-the-maven-formats-e2e-leg-adds-mvn-11-2026-12-13)
(the Maven leg as measured [V]); sbt's numbers are estimates [I] that SBT-5 replaces by measured ones.

| Tier | sbt [I] | The Maven format today [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | under 1 (layout, format, API, kit) | the leaves 0.5, the format 0.26 to 0.37 (R-MVN-026) | under 1 s of the unit job |
| Integration, package seconds | about 2.5: `mavenlocal` 2, `mavenremote` 0.5 | `mavenlocal` 4.8 to 5.1, `mavenremote` 4.5 to 6.0 (R-MVN-026) | about 2.5 s in the shards that hold the areas |
| e2e, the step | about 50 s more (two sbt runs of about 15 to 20 s each, the checks) | 80 to 108 s | 0 on a push that does not change Maven's own files; about one runner minute on one that does |
| Client image | about 150 MB more: the launcher, the boot folder and Scala 2.12's artifacts (the sbt image's 76 MB boot folder and 99 MB cache, less Scala 3's 22 MB) | 674 MB, 387 MB compressed | its load into kind about 8 s longer; a rebuild only when the set's key changes |
| Renders, pairs | 2 | 11 | at most the selection's on a push that changes the setup |
| Nightly, `format-maven` | about 1 minute more | 13.8 min | 0 |

- **What the e2e case shows that no cheaper tier does**: sbt's own reading of Quader: Ivy's and Coursier's answers to the `401` over TLS,
  the meta-build reaching Quader through `global.sbt` and the credentials file, the override keeping the build's own resolvers out, the
  stamped builds as sbt 1 publishes them and the newest build as Coursier resolves it. The stamping rule, the checksum mapping and the
  legacy names are the unit tests' and the integration areas', with the requests as sbt sends them.
- **No size.** The projects hold one class each; the replayed publish sends files under 1 KiB.
- **sbt 2** has no case: its publish is Maven's deploy, which the set runs, and its caches would add about 390 MB [V-run] (Q-MVN-61).

**With 25 formats.** sbt adds to the Maven format's own constants and to nothing else: about 2.5 integration seconds, under a unit second,
about one runner minute in `e2e (maven)`, which only Maven's own paths start, and about a minute in a lane of the nightly. No new leg, no
image in any other leg.

## Screens

By the owner's "simple by default" (R-UI-067): nothing new in the creation flow; sbt uses the Maven repositories the user already has. The
setup page of a Maven repository shows the tab **sbt** beside **Maven** and **Gradle**: for a remote and a virtual the credentials file and
the repositories file with the override, for a local the credentials file and the resolver, then the dependency and, for a local or a
virtual, `publishTo`. A build Quader stamped appears under **Earlier builds** as every build, named by its number and time (Q-MVN-46); its
stamp is a detail like every hash (R-UI-283). Rendered before landing in both schemes, wide and narrow: `setup-maven-sbt` (a virtual) and
`setup-maven-sbt-local` (hard rule 11).

## Questions for the owner

None open. The owner set the scope on 2026-12-18 (sbt now, the Maven layout only, Ivy and Swift later); every question inside it is decided
on the spec pages (Q-MVN-54 to Q-MVN-61, Q-ARCH-1380).
