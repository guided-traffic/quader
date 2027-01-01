# The Maven format

The format `maven` ([formats/maven.md](../spec/formats/maven.md)) serves Maven repositories in the Maven 2 layout. Built so far are the
class local, its deploy and file reads (MVN-2) and its documents, removal and signatures (MVN-3, [below](#the-local-class)), the class
remote with its presets and mirror (MVN-4, MVN-5, [below](#the-remote-class)), the class virtual (MVN-6,
[below](#the-virtual-class)), the view and the extractors (MVN-7, [below](#the-view-and-the-extractors)), the exposure on an
endpoint (MVN-8, [below](#exposure)), the sweep of superseded snapshot builds (MVN-9, [below](#the-sweep-of-superseded-snapshot-builds)),
the setup, the guide and the screens (MVN-10, [below](#setup-guide-and-screens)), and the rule
libraries (MVN-1): five leaves under `internal/formats/maven/` that read a path, a version, a POM and a JAR, and write the
`maven-metadata.xml` documents, the way Maven and Maven Resolver do, so that the format, its data port and its adapters read them one way.
They import `internal/formats/versionkey`, `internal/formats/untrusted`, the standard library and each other, no new module, and declare
themselves leaves in [layers.go](../../internal/archtest/layers.go).

```mermaid
flowchart LR
  P["PUT g/a/v/file"] --> L["layout.Parse:<br/>coordinates, build, classifier, extension"]
  L --> V["version.Check, Compare, SortKey"]
  L --> POM["pom.Read, Coordinates:<br/>the parent's, own properties"]
  L --> J["jar.Open: Plugin (goalPrefix),<br/>ClassVersion (Java), Processors"]
  V --> M["metadata.Render:<br/>artifact, snapshot version, group"]
  J --> M
```

| File | Responsibility |
|---|---|
| [version/version.go](../../internal/formats/maven2/version/version.go) | `Check` (1 to 128 bytes of `A-Za-z0-9._+-`, not ending in `.`); `Base`, `IsSnapshot`, `IsPrerelease`; `Order`, Maven Resolver's comparison; `Compare` and `Sort`, the order with a tie broken by the text (Q-MVN-4) (R-MVN-004) |
| [version/generic.go](../../internal/formats/maven2/version/generic.go) | The port of Resolver 2.0.27's `GenericVersion`: the tokenizer, the items (number, qualifier, string, `min`, `max`), the trimmed padding and the comparison |
| [version/sortkey.go](../../internal/formats/maven2/version/sortkey.go) | `SortKey`, the stored key of R-API-029: bytes whose order is `Compare`'s, the padding's sign read ahead per position |
| [version/ranges.go](../../internal/formats/maven2/version/ranges.go) | `ParseRange`, `ParseConstraint` and `Contains`: Resolver's ranges and their union, `[1.2.*]` included (R-MVN-023, R-MVN-024) |
| [layout/layout.go](../../internal/formats/maven2/layout/layout.go) | `Parse` of a path below the root and `Path.String`, its inverse: a file with `Coordinates`, `Build`, classifier and extension, a base-version name, a document by every level its folder can be, a signature and a checksum file, an sbt plugin's legacy name (`KindLegacyPluginName`, `File.Legacy`); the bound of a package's name (`MaxPackageBytes`, Q-MVN-64); `ParseBuild` of a stamp (R-MVN-003, R-MVN-008, R-MVN-029) |
| [pom/pom.go](../../internal/formats/maven/pom/pom.go) | `Read` within untrusted's XML bounds, ISO-8859-1 and US-ASCII read as UTF-8 (Q-MVN-26); `Coordinates`, the parent's applied; `Resolve`, `${…}` from the POM alone, bounded by steps, depth and length (R-MVN-007) |
| [metadata/metadata.go](../../internal/formats/maven/metadata/metadata.go) | `Render` of the three levels from what the rows hold, `latest` and `release` (Q-MVN-11), the newest build per file kind (Q-MVN-10), one plugin per prefix; `Newest`, the file a base-version name reads (R-MVN-008, R-MVN-010) |
| [archetypes/archetypes.go](../../internal/formats/maven/archetypes/archetypes.go) | `archetype-catalog.xml` (R-MVN-4900): `Read`, a stream that hands one entry at a time within `Limits` (bytes, entries, an entry's size); `Writer`, the four elements alone |
| [jar/jar.go](../../internal/formats/maven/jar/jar.go) | `Open` over untrusted's zip reader, within `Limits`: 200,000 entries and 32 MiB of names (Q-MVN-27750); `Plugin`, `META-INF/maven/plugin.xml`'s `goalPrefix` (Q-MVN-12); `ClassVersion`, the highest of the first 64 classes outside `META-INF/versions/` and without `module-info.class`, eight bytes inflated of each (Q-MVN-20, Q-MVN-25); `Processors`, the annotation processors its service entry names (R-UI-221) |

**What is Maven's and what is Quader's.** The order, the ranges, the stamp, the layout and the document's bytes are Maven's: the version
leaf is checked against Resolver 2.0.27 itself, and the golden documents are what Maven 3.10.3's `MetadataXpp3Writer` writes when its
strict reader has read them (both run once, on 2026-12-13, outside the tests). Quader's own: the tie of two strings Maven calls equal
(Q-MVN-4); a group folder without a dot and a build's version refused as a folder (R-MVN-003); `latest` and `release` from the rows
(Q-MVN-11); an element of a POM's identity given twice refused; `module-info.class` not read (Q-MVN-25).

**Errors.** Each leaf returns errors under its own `ErrInvalid` (`layout.ErrInvalidPath` for a path, `metadata.ErrEmpty` for a level with
nothing to list); a bound of untrusted's readers is in the chain too (`untrusted.IsTooLarge`, `untrusted.IsRefused`). The format maps them
to one line of `text/plain` (Q-MVN-22, `refusal` and `writeText` of [errors.go](../../internal/formats/maven/errors.go)).

## The local class

A local repository takes one `PUT` per file as `mvn deploy` and Gradle send them, or through `/files/` (`RawDeploy`), and serves each file
and its checksum files. A release file is stored once; a snapshot build's files are new by their stamp; a file sent by its base-version
name, as sbt 1 sends it, is stored under a stamp Quader gives it (R-MVN-028); a client's `maven-metadata.xml` is taken and dropped,
because the documents are computed from the live rows of `maven_files` at each read. A removal turns a row into a tombstone; the
documents follow in the same transaction.

```mermaid
flowchart LR
  P["PUT g/a/v/file<br/>PUT /files/… (RawDeploy)"] --> D["upload.go deploy: layout.Parse,<br/>versionPolicy"]
  D -->|"maven-metadata.xml(.sha1)"| X["201, drained, nothing stored<br/>(/files/: Deployed.Discarded)"]
  D -->|"file.sha1, .md5, …"| K["Ingest().DeclareChecksum:<br/>202 pending, 201, 409 checksum_mismatch<br/>(/files/: Deployed.Checksum)"]
  D -->|"a file"| S["admit: deploy, ownership, Spool;<br/>commit: checkPOM, held (200 / 409), shadowCheck"]
  D -->|"a-1.0-SNAPSHOT.jar(.sha1)"| B["stamp.go deployStamped: admit, openBuild,<br/>commit at the stamped path, again on errRestamp;<br/>a checksum: declareStamped or 409"]
  B --> S
  S --> C["Commit → hooks.go OnCommit:<br/>package lock, checkStamp, the file row again,<br/>claim, version (the POM its lead), maven_files,<br/>maven_builds, package.published"]
  G["GET g/a/v/file[.sha1]"] --> R["handlers_local.go: Stat, Serve,<br/>a checksum from the blob's digest, ETag → 304"]
  M["GET …/maven-metadata.xml[.sha1]<br/>GET …/a-1.0-SNAPSHOT.jar"] --> Q["documents.go: LiveFiles, PathsAllowed,<br/>metadata.Render or Newest, ETag → 304"]
  RM["delete, trash, restore"] --> H["hooks_remove.go: tombstone, build row,<br/>version, Cascade of .asc, revision"]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/maven/format.go) | The descriptor (class local, layout `maven`, `ChecksumSidecars`, `FetchLeadFile`, `MatrixParameters`, the data port, `maven.` properties), `Match` (a read no route serves is `404`), `Inspect`, the name rule `groupId:artifactId` |
| [routes.go](../../internal/formats/maven/routes.go) | The route table: `maven.file.get`, `maven.metadata.get`, `maven.archetypes.get`, `maven.put` for a file and `maven.step.put` for a checksum file and a `maven-metadata.xml`, marked `UploadStep` (one handler, `isStep` parts them); `Classify`, a checksum file the content of its file; `isMainJAR` |
| [upload.go](../../internal/formats/maven/upload.go) | The deploy: the refusals, `admit` (deploy on the path, ownership, the spool) and `commit` (`checkPOM`, the path's coordinates, Q-MVN-28; `held`, a file once, its tombstone; the shadowing check of a first version), `RawDeploy` (a checksum file and a document answered as on the route, Q-MVN-52; a base-version name answered with its stamped path), `ScreenPublish` |
| [stamp.go](../../internal/formats/maven/stamp.go) | A base-version deploy (R-MVN-028): `openBuild` (the principal's open build that lacks the kind, else a new one numbered above the newest at Quader's clock), `deployStamped` (the commit at the stamped path, chosen again at most five times on `errRestamp`, then `503`), `checkStamp` (the choice again in `OnCommit`), `declareStamped` (a checksum on the principal's newest stamped file, else `409 snapshot_checksum_without_file`) |
| [hooks.go](../../internal/formats/maven/hooks.go) | `OnCommit`: the file row again under the package lock, a base-version file's build chosen again (`checkStamp`), the claim, the version and which POM leads it, a main JAR's prefix, Java line and annotation processors into the version's facts and their rows (`PutVersionFacts`), the rows of the file and the build (marked stamped for a base-version file), the revision, `package.published` |
| [copy.go](../../internal/formats/maven/copy.go) | `OnItemsCopied`: a version copied into a local repository stored as its deploy: `versionPolicy` asked as a deploy asks it (`policyRefusal`), the coordinates checked, a path held or held with other bytes `maven_file_exists`, the claim, a new version from the source's row or the files a held version lacks (Q-MVN-47), the file and build rows with the caller as uploader (Q-MVN-48), a build never marked stamped, the revision, `package.published` with `copiedFrom` (R-MVN-025) |
| [hooks_remove.go](../../internal/formats/maven/hooks_remove.go) | `OnItemsRemoved`: each file's row a tombstone, a build's row with its last file and the file's `.asc` on a permanent removal, a version with its last live file (trashed while another file of it lies in the trash can, `ItemsEvent.ForGood`); `OnItemsRestored`: the tombstone live again |
| [facts.go](../../internal/formats/maven/facts.go) | A version's facts (`rows.Facts`): the POM's, its dependencies' properties resolved, and the goal prefix, Java line and annotation processors `readJAR` reads from a main JAR at a deploy and a fill (`withPOM`, `withJAR`: a newer build's wins) |
| [handlers_local.go](../../internal/formats/maven/handlers_local.go) | A file and its checksum files |
| [documents.go](../../internal/formats/maven/documents.go) | The three documents and their checksum files from the rows the request's view lets through and the caller may read, the level of a snapshot's folder first (Q-MVN-30), `ETag`, `304`, `Cache-Control: private`; the base-version name, decided on its own path and the build file's |
| [signatures.go](../../internal/formats/maven/signatures.go) | The `.asc` declaration, its detector, the gate's roles and the attestation's subjects (R-MVN-022) |
| [view.go](../../internal/formats/maven/view.go) | The view: the order, the sort key and the pre-release of a version, the stored versions of a package, `Describe` and `Find` ([below](#the-view-and-the-extractors)) |
| [settings.go](../../internal/formats/maven/settings.go), [settings.schema.json](../../internal/formats/maven/settings.schema.json) | `maven.versionPolicy` (R-MVN-005); a local's `maven.snapshotBuildSweep` and `maven.snapshotBuildRetentionDays` (R-MVN-009) |
| [errors.go](../../internal/formats/maven/errors.go) | Every error as one line of `text/plain`, the Basic challenge on a `401`; a missing path's `404` in the decision point's sentence, so a hidden one reads the same |
| [store.go](../../internal/formats/maven/store.go), [formatdata/maven](../../internal/formatdata/maven/store.go) | The data port over `maven_files` and `maven_builds` ([00256_maven.sql](../../internal/meta/postgres/migrations/00256_maven.sql), the mark `stamped` of [00311](../../internal/meta/postgres/migrations/00311_maven_builds_stamped.sql)): the rows of a deploy, a version's newest build and its principal's newest stamped one, the live files of an artifact or a version, a group's main JARs and their newest versions' facts in one statement, a tombstone and its restore, a build row without files; a repository's purge clears both |

**A base-version deploy and concurrency.** The path a file is stored at is fixed before the commit, so `OnCommit` cannot move a file into
another build: under the package's lock `checkStamp` runs `openBuild` again, and an answer other than the path's build refuses the commit
with `errRestamp` (as does a stamped path another deploy took meanwhile, `taken`), which `deployStamped` catches and commits the same
spool at the build chosen anew. Each round commits the blob again (`blob.CommitAll` puts the object once more); a round is lost only to
a deploy of the same version that committed meanwhile.

**A checksum file on the format's route.** `deploy` hands it to the format host (`Ingest().DeclareChecksum`, Q-MVN-29): the host decides
`deploy` on the file, parses the digest and either checks the live file or keeps the declaration in `pending_sidecars`, which the commit of
the same uploader's file then checks. The read answers the hex from the blob's digest through `internal/sidecar`.

**Matrix parameters.** The descriptor's `MatrixParameters` lets the dispatcher cut `;key=value` from the repository-key segment of
`/api/maven/…` (`address` of [dispatcher.go](../../internal/api/dispatch/dispatcher.go)): a `PUT` passes them as `Request.Matrix`, which
the format host merges with the header and decides `annotate` on; every other method drops them (Q-MVN-51). The format reads none of it. The readers of an address outside the dispatcher cut
them with the same `qname.CutAddressMatrix`: `ChallengedByLevels` of the rate limiter, `httplimit.Repo` of the limits, and a Bastion's
`cutMatrix`, which learns the fact from the handshake's format table.

## The remote class

A remote proxies one upstream in the Maven 2 layout through the engine's `Remote()` (R-MVN-014): a file through `Artifact` (a
`Download`, kept), a `maven-metadata.xml` and an upstream checksum file through `Metadata` (kept for the metadata period, revalidated,
`404` remembered). Before a file is fetched, `BeforeArtifact` reads the upstream's `.sha1` as a document and announces its SHA-1; the
engine compares and answers `502 upstream_integrity_mismatch`. The fill's commit writes the same `maven_files` and `maven_builds` rows
as a deploy, so the local's documents, removal and restore work on a remote's files unchanged. A version's download (a probe's, a mirror pass's) reads the version's POM
through `u.Artifact` and plans the main file its packaging names; the shadowing check of a local's first deploy needs only
`PackageDocumentPath`, the artifact's document. An sbt plugin's file by its legacy name (R-MVN-029) is a remote's and a virtual's alone:
`versionFile` of [routes.go](../../internal/formats/maven/routes.go) takes it into the file route, `Classify`, the fill and the removal;
a local's `deploy` answers it `400 invalid_path` and its read `404`.

```mermaid
flowchart LR
  G["GET g/a/v/file"] --> H["handlers_remote.go: Authorize,<br/>versionPolicy"]
  H --> B["remote.go BeforeArtifact:<br/>Metadata(file.sha1) → Digests{SHA1}"]
  B --> A["Remote().Artifact: fetch, a main JAR streamed<br/>but its last 64 KiB (StreamsFill)"]
  A --> I["remote_fill.go InspectFill: POM's facts,<br/>JAR's prefix and Java; SHA-1 compared"]
  I --> C["remote_fill.go commitFill:<br/>version, maven_files, maven_builds"]
  M["GET …/maven-metadata.xml"] --> D["Metadata(doc) → metadata.Read"]
  D --> R["renderRemote: upstream's versions<br/>+ held rows, filtered → metadata.Render"]
```

| File | Responsibility |
|---|---|
| [remote.go](../../internal/formats/maven/remote.go) | The descriptor's remote facts (`remoteFacts`: periods, `checksumAlwaysVerified`, `checksumRequireUnsupported`, probe, catalogue); the adapter: `UpstreamRequest` (layout paths only), `PrepareFill` (a document must read), `OnFill`, `BeforeArtifact` and `upstreamSum` (the `.sha1` read as Maven Resolver reads one), `ProbeContent` (the POM) |
| [remote_fill.go](../../internal/formats/maven/remote_fill.go) | `fillPOM` and `fillJAR`, the facts read from a fetched POM and main JAR (never a refusal; a POM a deploy would refuse is marked `maven.unread`, Q-STOR-2210, and read again by a later release, Q-STOR-8750); `StreamsFill`: a main JAR streams, a POM is held (Q-MVN-63); `commitFill`, the rows of a fetched file through `newVersion` and `joinLive` as a deploy's; no claim, no publish |
| [handlers_remote.go](../../internal/formats/maven/handlers_remote.go) | A file and its checksum files on a remote, which the delivery rules decide before the cache is read (`undelivered`); the rendered document (`renderRemote`); a snapshot level served as written; a base-version name through the snapshot document's build |
| [catalogue.go](../../internal/formats/maven/catalogue.go) | The catalogue's lookup of one package (its versions from the upstream's document, newest first) and `VersionProbe`, the POM a probe of a version downloads |
| [presets.go](../../internal/formats/maven/presets.go) | The presets `maven-central`, `google` (with its own probe) and `gradle-plugins`, each with the hosts it redirects to, and so the repositories `upstream/<id>` |
| [probe_hint.go](../../internal/formats/maven/probe_hint.go) | `ProbeHint`: `maven_repository_expected` for a web page, `maven_probe_absent` for a `404` of the probe |
| [mirror.go](../../internal/formats/maven/mirror.go) | `ProbeContent` and `versionItems`, a version's POM and the files it names (Q-MVN-34), where `ofThePOM` tells an answer about the POM from a failure that ends the plan; `MirrorLister`: the method `names` alone, a plan that reads the POM of the versions the engine keeps |
| [metadata/read.go](../../internal/formats/maven/metadata/read.go) | `Read` of an upstream's document within untrusted's bounds; `SnapshotBuild`, the build a base-version name answers |
| [formatdata/maven/remote_purge.go](../../internal/formatdata/maven/remote_purge.go), [backup/fixup/maven.go](../../internal/backup/fixup/maven.go) | A restore's purge of every remote's cache and its `maven_files` and `maven_builds` rows |
| [test/mavenstub](../../test/mavenstub/stub.go) | The counting upstream of the tests on `test/stubkit`: files with their `.sha1`, documents with an `ETag` and `304`, a path that answers `503` (`Fail`), a corpus of POMs, JARs and documents, an sbt plugin by its legacy names (`PutLegacyPlugin`) |
| [mavenstub/corpus.go](../../test/mavenstub/corpus.go), [control.go](../../test/mavenstub/control.go), [cmd/mavenstub](../../test/mavenstub/cmd/mavenstub/main.go) | The e2e set's corpus (`SetE2ECorpus`: a parent POM, a dependency that names it, three versions of an artifact for `1.+`, JARs built by `ZipJAR`); the counters and their reset below `/-/stub/` behind a token; the stub as its own process in the cluster ([deploy/dev/mavenstub.yaml](../../deploy/dev/mavenstub.yaml)) |

## The archetype catalogue

`archetype-catalog.xml` at the root (R-MVN-4900) is one handler for the three classes: a class only says which parts the catalogue has.
No part is held in memory. The rendering reads the parts twice, once for the digests and once to send, and breaks the answer off when the
two differ.

```mermaid
flowchart LR
  R["handleArchetypes"] --> P["localArchetypes / remoteArchetypes /<br/>virtualArchetypes → archetypeParts"]
  P --> A["archetypeParts.read:<br/>parts in order, a version once"]
  A --> H["archetypePart.held:<br/>marked rows, a page at a time"]
  A --> U["archetypePart.upstream:<br/>RemoteDocument.Open → archetypes.Read"]
  H --> F["archetypePart.fetchable"]
  U --> F
  F --> W["renderArchetypes: digests, then serve"]
```

| What | Where |
|---|---|
| The mark | `readJAR` of [facts.go](../../internal/formats/maven/facts.go) at a deploy and a fill, the row's column at a copy; `maven_files.archetype` with the partial index `maven_files_archetypes` ([00372](../../internal/meta/postgres/migrations/00372_maven_archetypes.sql)) |
| The answer: `ETag`, `304`, the checksum files, the refused `PUT` | [archetypes.go](../../internal/formats/maven/archetypes.go) |
| The parts and `fetchable`: the version policy, `searchguard.KeepsPackage`, `formats.DocumentView`, `PathsAllowed` on the POM and the JAR | [archetypes_parts.go](../../internal/formats/maven/archetypes_parts.go) |
| The upstream's document: `checkArchetypes` reads it once before it is stored | `PrepareFill` of [remote.go](../../internal/formats/maven/remote.go) |

- **The bound.** `Descriptor.MaxDocumentBytes` is the catalogue's 128 MiB. Every other document keeps 4 MiB through `documentBound`: refused
  as it arrives (`AcceptResponse`), before it is stored (`PrepareFill`) and before it is read (`documentBytes`). A new document of the format
  belongs in `documentBound`.
- **A caller of single names.** `Classify` marks the path `NameFiltered`, so a virtual plans its members anywhere in each, and
  `archetypeReader` decides the read on the repository; `fetchable` then decides each entry.
- **A stored copy that cannot be read** to its end in the first pass (`errUpstreamPartLost`) hands what the repository holds instead.

## The virtual class

A virtual repository merges its members (R-MVN-016). Only an artifact's document goes through the core's merged-metadata cache: its
validity is the local members' `rev_seq` of the artifact, which a deploy moves. A group's document names no package, so the handler walks
the plan's members itself at each read (Q-MVN-37), as it does for a snapshot version's document, which comes whole from the first member
that has the version (Q-MVN-16). A file goes through the engine's walk of the tiers; a `PUT` needs no code of the format, since the
dispatcher sends a write on a virtual to its deploy target.

```mermaid
flowchart LR
  A["GET g/a/maven-metadata.xml"] --> R["Resolver().Metadata:<br/>plan, claims, cache"]
  R --> LD["virtual.go LocalDocument:<br/>a local's versions from its rows"]
  R --> MG["virtual.go Merge: first member per version,<br/>versionPolicy, rules, cached only if restricted"]
  MG --> RV["readableVersions:<br/>what the caller reads in that member"]
  G["GET g/maven-metadata.xml"] --> VP["virtualPlugins: members in order,<br/>first plugin per artifact and prefix"]
  S["GET …/v-SNAPSHOT/maven-metadata.xml,<br/>a-v-SNAPSHOT.jar"] --> SS["snapshotSource: first member<br/>that has the version"]
  F["GET g/a/v/file"] --> T["Resolver().Artifact:<br/>tiers"]
```

| File | Responsibility |
|---|---|
| [virtual.go](../../internal/formats/maven/virtual.go) | The adapter: `Strategy` (an artifact's level merged, the rest the handlers'), `ArtifactPrefix`, `LocalDocument` (a local member's versions, each dated by its newest file), `Merge` (per version the first member in (tier, position); a remote member's part is its upstream's document with the versions it holds, less the kind its `versionPolicy` does not take, what its delivery rules hold back and, for a caller who may not fill it, what it did not cache) |
| [handlers_virtual.go](../../internal/formats/maven/handlers_virtual.go) | A file and its checksum file (from the member that stores the file and whose rules deliver it, then the remotes the caller may fill); the documents: the merged versions the caller may read, the group's plugins, a snapshot version's document and a base-version name from one member; a document a member that could not be asked is missing from carries `Cache-Status: quader; detail=partial` |

A caller who may not fill a remote member sees only what it stored: the core marks the member's part `Restricted` with the versions whose
POM it holds: the core's `CachedVersion` counts a hooked artifact only where `LeadsFill` of [remote_fill.go](../../internal/formats/maven/remote_fill.go) names it
the lead file, the POM and not the main JAR the hook reads for its Java (Q-MVN-38); the snapshot document and the group's plugins read its rows.

## The view and the extractors

A version's facts are one JSON (`rows.Facts`) in its attributes, written by the deploy's and the fill's commit; the same commit writes
the rows of its runtime and its dependencies from them. The screens read the facts and the live files in one query.

```mermaid
flowchart LR
  C["OnCommit / commitFill:<br/>POM facts, readJAR"] --> A["package_versions.attributes<br/>(rows.Facts)"]
  C --> P["PutVersionFacts"]
  P --> RT["package_runtimes:<br/>eclipse-temurin &lt;line&gt;"]
  P --> DP["package_dependencies:<br/>g:a, scope, range"]
  T["task describe"] -->|"RuntimeSource,<br/>DependencySource"| A
  V["Describe"] -->|"ViewVersions"| Q["maven_view.sql: attributes,<br/>newest live file per kind"]
```

| File | Responsibility |
|---|---|
| [view.go](../../internal/formats/maven/view.go) | `Describe`: the description, the licences and the metadata members `pom`, `licenses`, `dependencies` (by scope), `files` (POM, main, classified, each with its `.asc`), `java` and `plugin` as content of the main JAR's path; `Find` by the description (R-MVN-021); `earlierBuilds` gives the builds a second time without the uploader (`OutsideMetadata`, Q-SIG-2251) |
| [dependencies.go](../../internal/formats/maven/dependencies.go) | `RangeHolds`: a range by Maven's order, a plain version its own text alone (Q-MVN-35), the rest unknown (R-MVN-023) |
| [cleanup.go](../../internal/formats/maven/cleanup.go) | `VersionLine`: the leading numbers (R-MVN-004, R-MVN-025) |
| [vulnerability.go](../../internal/formats/maven/vulnerability.go) | The OSV ecosystem `Maven`, the name `groupId:artifactId` as written, Maven Resolver's order (R-MVN-023) |
| [formatdata/maven/facts.go](../../internal/formatdata/maven/facts.go), [maven_view.sql](../../internal/meta/postgres/queries/maven_view.sql) | `Runtimes`, `Dependencies`, their sources of the task describe; `PutVersionFacts`, `ViewVersions` (a snapshot version's earlier builds through `MavenViewBuilds`), `ViewFind` |

## The sweep of superseded snapshot builds

The task `maven-sweep` (R-MVN-009) runs hourly and touches only local repositories that set `maven.snapshotBuildSweep`. The decision is
`dueBuilds`, pure over one version's live files; the rest reads rows and removes through the item store, so the hook
`OnItemsRemoved` writes the tombstones, the build row and the `.asc` as for any removal.

```mermaid
flowchart LR
  T["maven-sweep"] --> R["MavenSweepRepositories"]
  R --> H{"servedHold:<br/>a Bastion's reports missing?"}
  H -->|yes| HE["held, nothing removed"]
  H -->|no| V["MavenSweepVersions<br/>(cursor, two or more builds)"]
  V --> F["per version, LockPackage:<br/>MavenSweepFiles, dueBuilds"]
  F --> S{"unchanged: settings' lock shared,<br/>MavenSweepSetting still the run's?"}
  S -->|yes| X["RemoveIn, actor removal"]
  S -->|no| LE["left: nothing more removed,<br/>named under held"]
```

| File | Responsibility |
|---|---|
| [formatdata/maven/sweep.go](../../internal/formatdata/maven/sweep.go) | The kind, its schedule `30 * * * *` and `SweepJobSpec`; `Sweeper.Run` with `dryRun`, a version that fails keeping no other from it (`jobs.Failures`); `Window`, the days or 7; `servedHold` (R-BAS-140); the deletion pause, asked per transaction; `dueBuilds`; `sweptRepo.unchanged`, the retention read again in every removing transaction (Q-ARCH-114060); a version's due builds in transactions of at most `SweepOptions.Builds`; at most 10,000 files a run |
| [maven_sweep.sql](../../internal/meta/postgres/queries/maven_sweep.sql) | The repositories that sweep, one repository's window again for a removal, the versions of more than one live build, one version's live build files with their last download; `MavenViewBuilds`, the earlier builds of the view (at most 100, and their count) |
| [wire_formats.go](../../internal/app/wire_formats.go) | `startMavenSweep`, the counter `quader_maven_sweep_builds_removed_total` (`SweepOptions.Removed`), the kind and the task in the registry |
| [config/maintenance.go](../../internal/config/maintenance.go) | The task's entry in the default `maintenance.tasks` |

## Exposure

On an endpoint with exposure rules (R-MVN-024) the decision point decides every request on its coordinate with the format's adapter
([exposure.go](../../internal/formats/maven/exposure.go)): the range of a rule, the view adapter's pre-release. The documents then keep what
the request's view (`formats.DocumentView`) lets through.

| What is asked | Decided by | A hidden one |
|---|---|---|
| A file, its `.asc`, a checksum file, a base-version name | `Authorize` on package, version and path | `404`, the bytes of a missing file (`notFound`) |
| An artifact's document | `Authorize` on the package; each version by `visible` (local), `readableVersions` (remote, virtual) | left out; nothing left is `404` |
| A snapshot version's document | `Authorize` on the package and the version | `404` |
| The archetype catalogue | `Authorize` on the repository (`archetypeReader`); each entry by the member's view and the paths of its POM and JAR (`fetchable`) | left out; nothing left is `404` |
| A group's document `<g>/maven-metadata.xml` | `Authorize` on the folder's artifact (`org/acme` is `org:acme`, Q-MVN-42); where the endpoint's exposure hides that artifact, the group's level alone (`authorizeDocument`, Q-MVN-53); each plugin by its JAR's version | a plugin left out |

A rule's range is one or more of Maven's ranges, read by `version.ParseConstraint` and held by `RangeHolds` (Q-MVN-41). A document's
`ETag` and checksum files are of its filtered bytes, so they change with what it lists.

## Setup, guide and screens

The clients `maven` and `gradle` (MVN-10, R-MVN-020) name one credential, `quader`, in every block (Q-MVN-45): Maven's `<server>`, the
mirror, the profile's repositories and `distributionManagement`; Gradle's repository, from which `credentials(PasswordCredentials)` reads
`quaderUsername` and `quaderPassword` out of `~/.gradle/gradle.properties`. The token is the setup's `${QUADER_TOKEN}`, which Maven 3
expands from the environment in `settings.xml`, so the API's credential modes apply unchanged and the format contract stays as it is.

| Class | `maven` configure | publish |
|---|---|---|
| local | `maven.settings.configure`: server and profile, Maven Central still read | `maven.pom.publish`, `gradle.publishing.publish` |
| remote | `maven.settings-mirror.configure`: server, mirror of `*`, profile with snapshots on | none |
| virtual | `maven.settings-mirror.configure` | to the deploy target |

| File | Responsibility |
|---|---|
| [setup.go](../../internal/formats/maven/setup.go) | The two clients, `optionNames` for kit check 8 (`<password>`, `PasswordCredentials`), the eight templates and their parts |
| [guide.go](../../internal/formats/maven/guide.go), [guide/](../../internal/formats/maven/guide/) | The guide's sections by class; the Kotlin DSL, the `<dependency>` block and `pluginManagement` stand here, not in a snippet |
| [maven-facts.ts](../../web/src/app/views/packages/maven-facts.ts) | The version page's facts, links, licence, dependencies by scope, the files named by coordinates (Q-MVN-46), the earlier builds, `buildOf` of a stamp, where the artifact moved (`mavenRelocation`) |
| [package-moved.ts](../../web/src/app/views/packages/package-moved.ts) | **Moved to**: the new coordinates, a link where the project holds them (Q-MVN-13650) |
| [maven-builds.ts](../../web/src/app/views/packages/maven-builds.ts) | **Earlier builds**: ten rows, then **Show all**; the stamp and the pinned version in a row's details |
| [maven-upload-plan.ts](../../web/src/app/features/repositories/content/maven-upload-plan.ts) | The screen's upload (R-MVN-006, Q-MVN-50): `readPom` reads the coordinates as `pom.Coordinates` does, `planUpload` names each file's path or why it is not sent |
| [maven-upload-dialog.ts](../../web/src/app/features/repositories/content/maven-upload-dialog.ts), [maven-api.ts](../../web/src/app/api/maven-api.ts) | **Upload package**: the plan's rows, then one `PUT` through `/files/` per file with an upload token of its own, the POM first, the first refusal holding back the rest |
| [maven.ts](../../web/e2e/renders/maven.ts) | The renders' seed: `maven-local` with a release of five files, a snapshot of twelve builds and an in-repo dependency; the remote `maven-central` that fetches nothing; the virtual `maven-all` |

The creation form is the generic one: the presets come from the descriptor (Maven Central the default), the format's settings from
[settings.schema.json](../../internal/formats/maven/settings.schema.json) under **Advanced settings**.

## Tests

| Tier | Package: what | Data | Package seconds (measured 2026-12-13; in parentheses as `make test` runs it, with `-race` and coverage) |
|---|---|---|---|
| Unit | `maven2/version`: 1,184 pairs of Resolver's and ComparableVersion's own tests both ways, with the sort key of each; 1,000 generated versions, their keys against `Compare`; ranges (`TestR_MVN_004_*`) | strings | 0.2 (1.6) |
| Unit | `maven2/layout`: paths of every kind, refused paths, a name of 1,024 and 1,025 bytes as a file and at each level of a document, stamps, an sbt plugin's legacy names (`TestR_MVN_003_*`, `TestR_MVN_008_*`, `TestR_MVN_029_*`) | strings | 0.1 (1.1) |
| Unit | `maven/pom`: a dozen POMs inline; an entity, 65 levels, a POM past 1 MiB, properties doubling 40 times (`TestR_MVN_007_*`) | POMs of under 2 KiB, one of 1 MiB | 0.1 (1.1) |
| Unit | `maven/metadata`: three golden documents in `testdata/` (`-update` writes them), the same rows in another order, Maven's model mirrored (`TestR_MVN_010_*`, `TestR_MVN_008_*`) | three documents of 0.5 to 1.2 KiB | 0.1 (1.1) |
| Unit | `maven/jar`: JARs built in the test, the plugin's 729 bytes; a ZIP bomb's declared 3 GiB, a ratio and a descriptor past their bounds (`TestR_MVN_023_*`, `TestR_MVN_010_*`) | JARs of 0.2 to 8.6 KiB | 0.1 (1.1) |
| Kit | `maven`: `TestR_MVN_001_R_MVN_022_Conformance` over the kit's in-memory host, checks 9, 10, 12, 13, 17, 18, 19, 21, 25 and 26 among them: the documents, the base-version name, a removal and a restore, an `.asc` and the gate's roles; for the remote checks 4, 22, 23, 24 and 28: the delivery rules, the probe, the catalogue's lookup, the policy of an upstream's version and the download ahead | a POM, JARs of a few dozen bytes, an `.asc` signed in the test | 0.03 |
| Unit | `maven/metadata`: `TestR_MVN_014_AnUpstreamsDocumentIsReadAsMavenReadsIt`, the writer's three levels read back, a Maven 2 snapshot document, bodies that are no document | documents of under 1 KiB | under 0.01 |
| Unit | `maven`, the remote over the kit's in-memory remote: the SHA-1 announced from the `.sha1` (sha1sum's form, BSD's, none), the rows of a fill, the rendered document with the held versions, a base-version name, the probe, an sbt plugin's legacy name fetched by a remote and refused by a local, a main JAR that streams and a POM held (`TestR_MVN_014_*`, `TestR_MVN_008_ARemotesBaseVersionNameIsTheBuildItsUpstreamNames`, `TestR_REPO_065_WhatAProbeOfMavenIs`, `TestR_MVN_029_*`) | POMs and JARs of bytes | under 0.01 each |
| Unit | `maven`: the hint, a version's files by its packaging, the mirror's names and the POMs its plan reads (`TestR_MVN_015_*`); kit check 28 holds the download ahead and the mirror pass to the same files | POMs of a few hundred bytes | under 0.01 each |
| Unit | [mavenstub](../../test/mavenstub/): `TestTheStubServesTheMaven2Layout`, the stub's files, `.sha1`, `ETag` and `304`, a file held before its tail | bytes, one file of 4 KiB | 0.01 |
| Unit | `maven`: a file once and its tombstone, a client's document dropped, the refusals, the POM check, a snapshot's builds, the version policy, Gradle's `.module`; the three documents through the route against `metadata/testdata/`, the level of a snapshot's folder, a group of twenty plugins read with the statements of one, the base-version name, removal and restore, the prefix's merge (`TestR_MVN_005_*` to `TestR_MVN_013_*`, `TestR_MVN_019_*`) | POMs of a few hundred bytes, files of bytes, one document of 4 MiB | 0.26 for the package with the kit (1.7) |
| Unit | `maven`: `TestR_MVN_006_ADeployThroughFilesTakesWhatTheMavenRouteTakes`, a checksum file (pending, taken) and a document through `RawDeploy`; `api/dispatch`: `TestR_STOR_009_AFormatsAddressTakesMatrixParametersWhereItDeclaresThem`; `properties`: `CutPathMatrix` in `TestR_STOR_009_MatrixParameters` | bodies of bytes, strings | under 0.01 each |
| Unit | `formathost`: `TestR_STOR_010_AFormatsRouteDeclaresAChecksumFileAsFilesDoes`, the host's `DeclareChecksum` over a fake item store: pending, taken, `409 checksum_mismatch` | three bodies of 40 bytes | under 0.01 |
| Unit | `maven`: the Java of a main JAR at a deploy, a newer build's, a fill's (`TestR_MVN_023_*`); `Describe` and `Find` over the twin (`TestR_MVN_021_*`); lines, ranges and the advisory's order (`TestR_MVN_004_AVersionLineIsItsLeadingNumbers`, `TestR_MVN_023_*`); kit check 11 over the local fixture; `formatdata/maven`: `TestR_MVN_023_TheExtractorsReadJavaAndTheDependenciesByScope` | JARs under 1 KiB built in the test, a POM of 1.4 KiB | under 0.01 each; the package 0.26 to 0.30 (1.9) |
| Integration | [mavenlocal](../../test/integration/mavenlocal/): one test, `TestR_MVN_002_ALocalRepositoryOnOneInstallation`, on one installation: the challenge, the deploy as `mvn deploy` sends it, a file once, `400 invalid_path` on both routes, checksum files before and after their file; matrix parameters on Maven's address and through `/files/`, a checksum file and a document through `/files/` (subtest `R-STOR-009 R-MVN-006`, 0.23 s, twelve requests); the documents of a release, two snapshot builds and a plugin with their checksum files and `304`, the base-version name; a removal, its `.asc`, its tombstone and a build's row; names of 257 and 1,024 bytes with their claims, the widest path copied, moved, deleted and restored (0.34 s, [long_names_test.go](../../test/integration/mavenlocal/long_names_test.go)) | about fifty requests of files below 1 KiB | 4.8 to 5.1 for the test over two runs, of it 0.5 the deploy, 0.7 to 0.8 the documents, 0.3 the removal, the rest the stack's start; shard a |
| Unit | `maven`: a rule's range by Maven's syntax and order, the pre-releases, the package globs (`TestR_MVN_024_ARulesRangeIsMavensSyntaxInMavensOrder`); the three documents and a base-version name under a view (`TestR_MVN_024_TheDocumentsListOnlyWhatTheViewExposes`); a group's document under a rule by package names (`TestR_MVN_024_ARuleByPackageNamesServesTheGroupsDocument`); kit checks 29 and 35 | strings; ten files of bytes | under 0.01 each |
| Integration | [mavenlocal](../../test/integration/mavenlocal/exposure_test.go), in the same installation: the subtest `R-MVN-024` on the endpoint `customers` with one rule by package names: an artifact's document of 2.0 alone, a hidden file's `404` byte for byte a missing one's, the hidden snapshot version and artifact, the group's one admitted plugin | 11 files below 400 bytes, about thirty requests | 0.8 to 1.0 over three runs; shard a |
| Integration | [mavenremote](../../test/integration/mavenremote/): one test, `TestR_MVN_014_ARemoteProxiesAnUpstreamInTheMaven2Layout`, on one installation over the counting stub: a file fetched once, a document revalidated with `304`, the negative cache, a `.sha1` mismatch refused, a snapshot upstream's base-version name, an sbt plugin's legacy names through the remote and the virtual and a local's `400` (subtest `R-MVN-029`, 0.27 s, seven requests), a main JAR whose first byte reaches its client while the stub holds its last 32 KiB (0.2 to 2.0 s, Q-MVN-63), a restore's purge and the fetch after it | 5 artifacts of bytes and one JAR of 160 KiB, about forty requests | 3.7 for the test, 4.7 for the package, of it one wait of 1.1 for the metadata period; shard a |
| Integration | [mavenremote](../../test/integration/mavenremote/catalogue_test.go), in the same installation: a mirror pass of one artifact and the shadowing check of a local's first deploy (`R-MVN-015` subtests) | the stub's files, 4 stored, about ten requests | 0.44 to 0.47 the mirror pass, 0.10 to 0.15 the shadowing check; the test 4.5 to 6.0, the package 5.5 to 7.0 over two runs; shard a |
| Unit | `maven`: the merge of an artifact's document over three members in any order, a remote of releases, a restricted member, a part that is no document; a local's part from its rows (`TestR_MVN_016_*`, the partial mark of a group's document `TestR_MVN_016_AGroupsDocumentSaysThatAMemberIsMissing`); a probe through the virtual (`TestR_REPO_065_WhatAProbeOfMavenIsThroughAVirtualRepository`); kit check 5 over a local and a remote and two remotes (`mergeFixture` of [virtual_test.go](../../internal/formats/maven/virtual_test.go)) | documents of a few hundred bytes | under 0.01 each; the kit 0.06 |
| Integration | [mavenvirtual](../../test/integration/mavenvirtual/): one test, `TestR_MVN_016_R_MVN_017_AVirtualRepositoryMergesItsMembersAndDeploysToItsTarget`, on one installation over a local, a remote of the stub and a remote of releases: a deploy to the target and `405 no_deploy_target`, the merge after a claim, the group's plugins, a snapshot from one member, a file and its checksum, the version policy, a caller who may not fill, a group's document marked partial while the stub answers `503` (0.10 s) | the stub's lib of 6 versions, about fifty requests below 1 KiB | 7.9 for the test, 9.0 for the package, of it 3.0 the subtests (2.3 the deploys), the rest the stack's start; shard b |
| Unit | `formatdata/maven`: `dueBuilds` over rows (out of order, one number with two stamps, one build), `Window`, `heldReason` (`TestR_MVN_009_*`); `maven`: the settings' defaults, the earlier builds over the twin (`TestR_MVN_009_*`) | rows in memory | 0.37 the package `formatdata/maven`; under 0.01 each in `maven` |
| Integration | [mavenlocal](../../test/integration/mavenlocal/sweep_test.go), in the same installation: the sweep of a repository with a one-day window under a test clock; the dry run through `POST /api/v1/system/tasks/maven-sweep/run`, the earlier builds, the tombstones, the actor `removal`, the counter's count, a second run, a window saved while a run removes, a re-deploy of a removed build (`R-MVN-009` subtest) | 11 files of bytes | 1.0 to 1.5 over three runs, the upper two on a loaded machine; shard a (`make integration-shards`, 2026-12-18) |
| Unit | [mavenstub](../../test/mavenstub/): `TestR_MVN_026_TheStubServesTheE2ECorpusOnItsOwnHost`, the e2e corpus on the stub's own host only, each file with its `.sha1`, the sbt plugin by its legacy names alone, the control API behind its token and out of the counters | the corpus, files under 1 KiB | 0.01 |
| e2e | set `maven` ([maven_test.go](../../test/e2e/maven_test.go), [e2e.md](e2e.md#the-maven-tests)): Maven 3.10.3 and Gradle 9.9.4 in one client pod on the kind cluster, through a virtual over a local and a remote of the stub: a deploy and a resolve with `--strict-checksums`, a snapshot deployed twice, a release deployed again with other bytes, Gradle's publish with its `.module` and a resolve of `1.+` (`TestR_MVN_026_MavenClients`, `TestR_MVN_026_MavenAndGradle`) | under 10 KB | 41.7 to 42.1 for the go test over two runs; the step 80 s on a running cluster, 108 s on a fresh one |
| e2e | set `maven`, sbt 1.13.2 in the same pod ([maven_sbt_test.go](../../test/e2e/maven_sbt_test.go)): two publishes of a snapshot through the virtual stamped as builds 1 and 2, a second project that resolves build 2 past a resolver of its own and an sbt plugin by its legacy names, all with the setup's snippets (`TestR_MVN_031_Sbt`) | two projects of one class, about 12 KB of bodies | 48.0 to 63.2 over four runs; the set's go test 85.6 to 118.3, the step 127 to 171 s on a running cluster (2026-12-19, a loaded machine) |
| Unit | `maven`: every snippet of the three classes signed in and anonymous, settings.xml read back by `encoding/xml` (`TestR_MVN_020_TheSnippetsOfEveryClass`); kit check 8 over the templates and the guide in `TestR_MVN_001_R_MVN_022_Conformance`; `api/v1`: settings.xml's `<repository>` element is no reader's part, a class guide's `<project>/<repository>` as written is (`TestR_MVN_020_AnElementOfSettingsXMLIsNoReadersPart`, Q-UI-2182) | strings | under 0.01 each; the kit 0.08 |
| Web unit | [maven-facts.spec.ts](../../web/src/app/views/packages/maven-facts.spec.ts): a file named by its coordinates, a stamp read, the facts without a stamp, the dependencies by scope, the earlier builds | the view's metadata of one snapshot version | 0.02 for the 5 cases |
| Web unit | [maven-upload-plan.spec.ts](../../web/src/app/features/repositories/content/maven-upload-plan.spec.ts), [maven-upload-dialog.spec.ts](../../web/src/app/features/repositories/content/maven-upload-dialog.spec.ts), [maven-api.spec.ts](../../web/src/app/api/maven-api.spec.ts): the coordinates with a parent and properties, ten refusals, the encodings, the paths and the files not sent; the dialog's rows before and after, a refusal holding back the rest, a POM refused; one token per file, the retry after no answer | POMs under 1 KiB, files of bytes to 2 KiB | 0.03 for the 9 cases (measured 2026-12-14) |
| Renders | `new-maven-*`, `setup-maven*`, `package-maven-versions`, `package-version-maven*` over [maven.ts](../../web/e2e/renders/maven.ts): a release of five files, a snapshot version of twelve builds, an in-repo dependency; the selection keeps nine pairs on a push | files of 0.2 to 2 KiB, about 40 `PUT`s | 56 of worker time for the 11 pairs of screen and kind; the push's 9 pairs 48 (`new-maven-virtual` 8.9, `package-version-maven` 8.1) |
| Renders | `repository-maven-upload` (power, English and German): the page, the dialog with a `pom.xml` and three files chosen, the outcome with the deploys answered by the walk, a POM refused | a POM of 200 bytes, files of 40 B to 48 KiB, three `PUT`s answered in the browser | 7.2 (English), 7.1 (German) of worker time, measured 2026-12-14 |
| Unit and kit | `maven`: kit check 31 over a snapshot version of two builds and a `.asc` copied into a second repository of the twin; `TestR_MVN_025_ACopiedVersionIsStoredAsItsDeploy`: the rows, the claim, `package.published` with `copiedFrom`, a copy again, a newer build joining, a tombstone's `maven_file_exists` | five files of bytes | under 0.01 each (measured 2026-12-14) |
| Integration | [mavenlocal](../../test/integration/mavenlocal/copy_test.go), in the same installation: the subtest `R-MVN-025`: a snapshot version of two builds copied by the version route into a second local repository, its snapshot document and a `.sha1`, the copy again `unchanged`, a release moved by its folder, the target's artifact document, the source's tombstone | 6 files of bytes, about fifteen requests | 0.98 (2026-12-14, loaded machine); shard a |
| Unit | `maven` ([stamp_test.go](../../internal/formats/maven/stamp_test.go)): sbt 1's publish by base-version names as one build Quader stamps and the next, builds never joined (Maven's, another principal's, a kind held or removed), a copied build, a base-version checksum on its stamped file or `409`, the choice made again in `OnCommit` and a stamped path taken meanwhile (`OnNextWrite`), `/files/` answering the stamped path (`TestR_MVN_028_*`) | POMs and files of bytes | under 0.01 each (measured 2026-12-18) |
| Integration | [mavenlocal](../../test/integration/mavenlocal/stamp_test.go), in the same installation: the subtest `R-MVN-028`: sbt 1.13.2's publish replayed twice (the `401`, the POM, three JARs, each with `.sha1` and `.md5`), the document and a base-version read of build 2, a Maven build 3 after it, a second principal's build and his `409 snapshot_checksum_without_file`, a publish's four files at once in one build, four JARs of one name at once in four builds, each read back | about fifty requests of files below 1.1 KiB | 0.9 to 2.6 over two runs (measured 2026-12-18); shard a by `make integration-shards` on that day |
| Unit | `maven`, `maven/archetypes`, `maven/jar`: the archetype catalogue of each class, its filter rule by rule, a failed upstream, the bounds at lowered values, the refused `PUT` (`TestR_MVN_4900_*`); kit check 35 over its three classes | JARs of about 150 bytes, catalogues of three entries, one of 3,000 rows | under 0.05 each, the large one 0.10 (measured 2026-12-26) |
| Integration | [mavenlocal](../../test/integration/mavenlocal/archetypes_test.go), mavenremote and mavenvirtual, in their installations: the subtests `R-MVN-4900`; `postgres`: the page's index | JARs of about 150 bytes, a catalogue of four entries | 0.3 to 0.5, 0.1, 0.1 and 0.3 (measured 2026-12-26) |
