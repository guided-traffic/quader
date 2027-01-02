# The pub format

Status: the Bastion's error shape `pub` (package PUB-1 of [pub-plan.md](../projektplan/plans/pub-plan.md)), the leaves (PUB-2, PUB-3),
the format with its class `local` (PUB-4), the class `remote` (PUB-6, PUB-7), the writes beside the publish (PUB-5), the advisories,
view data, dependencies, cleanup lines and exposure (PUB-8), the class `virtual` (PUB-9), the client setup with the screens (PUB-10) and the e2e set `pub` (PUB-11) are built: the listing, the archives, the errors, the credentials and the
three requests of `dart pub publish`; the deploy by path, retraction, discontinuation, delete, restore, copy, move and the receipt
attestation; a remote's listings and archives, the probe, the preset, the connection test, the catalogue's lookup and search, and the
mirror; a virtual's merge by version and its deploy target; the advisories from Quader's data on every class; the snippets, the guide and
the package's pages. The requirements are in [spec/formats/pub.md](../spec/formats/pub.md).

## The local class

```mermaid
flowchart LR
  new["GET api/packages/versions/new"] --> n["publish.go handleNew<br/>the upload's address"]
  up["POST api/packages/versions/upload<br/>multipart, part file"] --> p["publish.go<br/>spool, archive.Read, deploy, admissible,<br/>ownership, shadowing"]
  p -- "Commit" --> hook["hooks.go OnCommit<br/>package locked by its fold, admissible again"]
  hook --> rows[("pub_packages<br/>pub_versions")]
  fin["GET api/packages/versions/finalize/&lt;n&gt;/&lt;v&gt;"] --> f["publish.go handleFinalize"]
  dep["PUT /files/…/packages/&lt;n&gt;/versions/&lt;v&gt;.tar.gz"] --> d["deploy.go RawDeploy<br/>the pubspec's own path"] --> p
  op["PUT, DELETE …/packages/&lt;n&gt;/yank, /deprecation"] --> yd["yank.go, discontinue.go<br/>deploy, ownership, lock"] --> rows
  rm["delete, trash, purge, move"] --> dl["delete.go OnItemsRemoved<br/>trashed or the tombstone; OnItemsRestored"] --> rows
  cp["copy, move into a local"] --> c["copy.go OnItemsCopied<br/>admissible in the target"] --> rows
  rows --> l["handlers_local.go, listing.go<br/>the listing rendered from the rows"]
  l --> filter["filter.go<br/>readable"]
  l --> v["version.go<br/>a version's object of the listing"]
  arc["GET packages/&lt;n&gt;/versions/&lt;v&gt;.tar.gz"] --> items[("items")]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/pub/format.go) | The descriptor (R-PUB-001), the class `local` here, `remoteFacts` and `virtualFacts` beside their adapters: `FetchLeadFile`, the name rule of patterns, the properties `pub.name`, `pub.version`, `pub.sdk`, `pub.flutter`; `Inspect` of an archive that reaches the repository by its path |
| [routes.go](../../internal/formats/pub/routes.go) | The seven routes of R-PUB-002, each with its own matcher; the listing `Metadata` for every class (Q-PUB-39); the three of a publish on the classes `local` and `virtual`, all of the kind `Upload`, so that they are decided on the deploy target (Q-PUB-52); `Classify`, an archive content, a listing the package's document |
| [listing.go](../../internal/formats/pub/listing.go) | `renderListing` in the specification's order (R-PUB-007), `latest` by `pubver.Primary`, `writeDoc` with the strong `ETag` of the bytes, `304` and `Cache-Control` (Q-PUB-40); every class renders through it; a shared cache keeps the listing every caller without a credential gets, not a partial one (`Partial`) nor one cut to what a remote member stores (`Restricted`; `keptPublic`, Q-PUB-59100) |
| [handlers_local.go](../../internal/formats/pub/handlers_local.go) | The listing and a version's document of every class: `servedListing` chooses the listing by the class, `renderServed` adds the advisories' time; a local's (`localListingOf`): the read decided, the platform's live versions through `readable`, joined with the format's rows |
| [version.go](../../internal/formats/pub/version.go) | A version's object cut from the listing the caller reads (R-PUB-008, Q-PUB-16) |
| [archive_route.go](../../internal/formats/pub/archive_route.go) | `handleArchive` chooses by the class; a local's archive through `Items().Serve`, immutable for every class; the route declares `ClientDigest.Checks` (R-STOR-071) |
| [publish.go](../../internal/formats/pub/publish.go) | `versions/new`, the upload and the finalize (R-PUB-009): the form read within its bounds, the archive spooled and read by `archive`, the version in its canonical form (`recorded` of `routes.go`, Q-PUB-61), `deploy` on the name, `admissible` (the spelling, a version once, an equal version, the trash, the tombstone's 90 days; R-PUB-003, R-PUB-010), the ownership and shadowing checks of a first version, the commit |
| [hooks.go](../../internal/formats/pub/hooks.go) | `OnCommit`: the package locked by its folded name, `admissible` again, the version linked to its archive with its attributes (description and topics for the search, the build hooks), the revision, the properties, the version's row with the pubspec, README, CHANGELOG and license, the dependencies (`PutVersionFacts`), `package.published` |
| [deploy.go](../../internal/formats/pub/deploy.go) | `RawDeploy` of `/files/` (R-PUB-011): decided before the body where the path names a package (Q-PUB-100); the archive read as an upload's, taken at the path of its pubspec's name and canonical version only, else `422 content_refused` with `canonicalPath`, then `publish`; `ScreenPublish` sends the screen's upload there |
| [yank.go](../../internal/formats/pub/yank.go), [discontinue.go](../../internal/formats/pub/discontinue.go) | The retraction as the `Yanker` and the discontinuation as the `Deprecator` of the package with its `DeprecationFinder` (R-PUB-012): deploy on the package, `formats.AuthorizeMark` for the retraction, its ownership, the package's lock, the row, the revision; what pub's listing cannot carry `422`; a discontinuation the last version left behind ends with the first version 90 days later (R-PUB-013) |
| [delete.go](../../internal/formats/pub/delete.go) | `LockRemoval`, `OnItemsRemoved` (the row to the trash or its tombstone, the platform's version with it, local and remote alike) and `OnItemsRestored` (R-PUB-013) |
| [copy.go](../../internal/formats/pub/copy.go) | `OnItemsCopied` (R-PUB-013): the source's live row checked against the copied archive, `admissible` in the target, ownership and the auto claim, the version with the source's attributes, the dependencies (`PutVersionFacts`), the row copied with its texts and retraction, `package.published` with `copiedFrom`; an archive marked `pub.unread` never gets here, the host refuses it (Q-STOR-2210) until a second read takes it (Q-STOR-8750) |
| [filter.go](../../internal/formats/pub/filter.go) | `readable`, the one filter of every list: the endpoint's exposure and the repository's delivery rules, then the read of each version's archive |
| [errors.go](../../internal/formats/pub/errors.go) | Every refusal as pub's JSON, the upload's as XML, the challenge `Bearer realm="pub"` on `401` and `403` with the sentence, the `406` of another API version (R-PUB-005, Q-PUB-38) |
| [store.go](../../internal/formats/pub/store.go) | The data port `Store`, implemented by [formatdata/pub](../../internal/formatdata/pub/store.go) over [pub.sql](../../internal/meta/postgres/queries/pub.sql); its row types in [rows](../../internal/formats/pub/rows/rows.go) |
| [view.go](../../internal/formats/pub/view.go) | The package screens' adapter: the order by `pubver`, the search by description and topic, a version's summary, details, facts and README (below) |
| [signatures.go](../../internal/formats/pub/signatures.go), [bastion.go](../../internal/formats/pub/bastion.go) | No signature (Q-PUB-31), the gate judges nothing, the receipt attestation of every archive under its name and version (R-SIG-044); the Bastion's facts, the error shape `pub` |
| [pubtest](../../internal/formats/pub/pubtest/pubtest.go) | A deterministic archive of about a kilobyte as `dart pub publish` packs one, and the upload's form, for the tests of the format and of the integration tier |

The migration [00319_pub.sql](../../internal/meta/postgres/migrations/00319_pub.sql) holds two tables:

| Table | Column | What it holds |
|---|---|---|
| `pub_packages` | `repo_id`, `name_fold` | the key: one spelling per name in a repository, ignoring case (R-PUB-003) |
| | `name` | the spelling held |
| | `discontinued`, `replaced_by`, `discontinued_at` | the package's discontinuation (R-PUB-012): a local's set by the operation, a remote's by each fill |
| `pub_versions` | `repo_id`, `name_fold`, `version_canon` | the key: one version per value in pub's equality (`1.0.0-01` is `1.0.0-1`) |
| | `version`, `sort_key` | the version as recorded: a publish in its canonical form (Q-PUB-61), a remote as its listing spells it (Q-PUB-60), a copy as its source holds it; its place in pub's order, by which the listing is read |
| | `sha256`, `size` | the archive's checksum, the listing's `archive_sha256` |
| | `pubspec` | the pubspec as JSON, the bytes the listing writes: `text`, not `jsonb`, which would reorder its keys |
| | `sdk`, `flutter` | the constraints of `environment`, for the properties and the screens |
| | `readme`, `changelog`, `license` with their names, sizes and cut marks | the three files at the archive's root, each cut at 512 KiB (Q-PUB-34), for the version's page (PUB-8, PUB-10) |
| | `retracted`, `retract_reason` | the version's retraction (R-PUB-012): a local's set by the operation, a remote's by each fill |
| | `published_at` | the commit's time, the listing's `published` |
| | `state`, `removed_at` | `live`, `trashed` or `deleted`: a deleted version stays a tombstone that keeps its `sha256` for 90 days from its delete or the purge of its trash (R-PUB-010, R-PUB-013) |

`pub_versions` cascades from `pub_packages`, which `upstream_repository_purge` names; the migration recreates the function.

A listing joins two sources: the platform's live versions of the name, which `readable` filters, and the format's rows. Every removal of
an archive takes its row in the same transaction (`delete.go`); a row still live without the platform's version is left out of the
listing and counts as a tombstone of unknown age at the next publish.

## The remote class

```mermaid
flowchart LR
  l["GET api/packages/&lt;n&gt;"] --> hl["held.go remoteListingOf<br/>read, rules, exposure"]
  hl -- "Metadata, 120 s, absence 600 s" --> eng["remote engine"]
  eng -- "GET, Accept vnd.pub.v2+json" --> up[("upstream")]
  eng --> pf["remote.go PrepareFill<br/>rewrite.go readUpstreamListing,<br/>the URL map from archive_url"]
  pf --> of["OnFill: retraction and<br/>discontinuation into the rows"]
  hl --> rw["rewrite.go rewriteListing<br/>+ held rows, readable"] --> render["listing.go renderListing, writeDoc"]
  a["GET packages/&lt;n&gt;/versions/&lt;v&gt;.tar.gz"] --> ha["held.go handleRemoteArchive"]
  ha -- "Artifact" --> eng
  eng -- "BeforeArtifact: archive_sha256" --> ba["remote.go"]
  eng -- "the archive_url of the URL map" --> up
  eng --> fi["fill.go InspectFill: archive.Read,<br/>the pubspec names the path's<br/>package and version"] --> cf["fill.go commitFill (OnCommit)<br/>version, properties, row"]
  cf --> rows[("pub_packages<br/>pub_versions")]
  rows --> rw
```

| File | Responsibility |
|---|---|
| [remote.go](../../internal/formats/pub/remote.go) | The remote's facts of the descriptor (120 s and 600 s, 16 MiB, `ChecksumAlwaysVerified`, the probe, the catalogue's declaration, `VersionCanon`, pub's canonical form (Q-PUB-2380), `DownloadUnitVersion`); the adapter: `UpstreamRequest` with the API's `Accept`, `PrepareFill` (the listing read, the URL map of each `archive_url`), `OnFill` (the upstream's retraction and discontinuation mirrored, Q-PUB-43), `Rewrite`, `BeforeArtifact` (the stored SHA-256 or the listing's), `NamingDocument`, `ListedVersions` and `DeletedVersions` (R-REPO-079) |
| [rewrite.go](../../internal/formats/pub/rewrite.go) | `readUpstreamListing`: the listing of the package asked, its versions read one at a time (at most `maxListedVersions`, Q-ARCH-1588), charged and indexed by name, each object Quader cannot read or whose pubspec states another package or version (`statesItself`, Q-PUB-310) left out; `entry` finds a version by its text, for paths and rows, `asked` also by pub's equality, for a question; `rewriteListing`: the kept members, `archive_url` on Quader, the stored archives' SHA-256, the held versions appended, the upstream's `advisoriesUpdated` dropped |
| [held.go](../../internal/formats/pub/held.go) | The remote's listing for the caller (`remoteListingOf`: the stored listing through the engine, the held rows, `readable`); `storedVersions`, the rows of the live versions a local or a remote holds; the archive through the engine with a `HEAD` a probe |
| [fill.go](../../internal/formats/pub/fill.go) | `InspectFill`: the archive read as a publish reads it, a pubspec of another package or of a version not equal to the path's (`pubver.Equal`, recorded as the path spells it, Q-PUB-60) `502`, and so an archive of another spelling of a name than the remote holds; an archive the reader refuses `502` as Quader's own refusal, `content_refused` for a rule and `upstream_item_too_large` for a bound (`refusedArchive`, Q-PUB-62, Q-PUB-63), but one read to its end whose pubspec alone it does not take (`archive.ErrPubspec`, or `identity`) stored with the path's name and version and the refusal's code (Q-PUB-44); `commitFill`: the version with the search's attributes and the dependencies of the pubspec the row keeps (the listing's where the archive's was not read), the properties (`pub.unchecked` where nothing held the archive to a SHA-256, `pub.unread` where its pubspec was not read), the row with the time and retraction of the stored listing (read by `InspectFill`, its digest compared in the commit, [Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it), which holds the listing's row before the package's, [Q-ARCH-150140](../spec/architecture.md#q-arch-150140--a-file-fill-holds-the-row-of-the-document-its-facts-came-from)), without texts where the pubspec was not read, and no row where the listing does not name the version of such an archive either (`putFilled`, Q-PUB-29510) |
| [presets.go](../../internal/formats/pub/presets.go) | The preset `pub-dev`, the default (Q-PUB-21), and so the repository `upstream/pub-dev` |
| [probe_hint.go](../../internal/formats/pub/probe_hint.go) | The probe path `api/packages/meta` (Q-PUB-22); `ProbeHint`: the four hints of R-PUB-017, the archive host judged by `ProbeAnswer.MayReach` (Q-ARCH-1384); `ProbeFacts`: `latest`, `versions`, `archiveHost`; `readProbeListing` reads a listing cut at 64 KiB as far as it goes (Q-PUB-45) |
| [catalogue.go](../../internal/formats/pub/catalogue.go) | The lookup by exact name, each version once in its canonical form, and `VersionProbe` over the listing (Q-PUB-2380); `Search` through `api/search`, its first page, a package the text names exactly first, the hint `pubSearch`, an upstream without the search `noSearch` (Q-PUB-23); the guide `pub` (Q-PUB-42) |
| [mirror.go](../../internal/formats/pub/mirror.go) | `discover.Lister`: the method `names` from the literal include patterns (Q-PUB-24), the plan of every version's archive newest first, for the engine's bounds, which mark the pre-releases (Q-PUB-46) |
| [formatdata/pub/remote.go](../../internal/formatdata/pub/remote.go) | `StoredListing` (the stored listing read through the blob store, outside any transaction), its digest for the commit, `MirrorListing` over [pub_remote.sql](../../internal/meta/postgres/queries/pub_remote.sql), `PurgeRemoteCaches` for the restore's purger `pub-remote` ([fixup/pub.go](../../internal/backup/fixup/pub.go)) |

A remote writes its rows into the local's tables: `pub_versions` holds a remote's version once its archive is stored, so the held
versions, the screens and the cleanup rules read a remote's archives as a local's; no migration was needed. What a fill does with an archive:

```mermaid
flowchart LR
  a["the upstream's archive"] --> w{"read to its end<br/>within every rule and bound?"}
  w -- no --> r["502 content_refused or<br/>upstream_item_too_large, nothing stored"]
  w -- yes --> p{"its pubspec"}
  p -- "names the path" --> s["stored with its facts"]
  w -- "yes, and the remote holds<br/>another spelling of the name" --> m
  p -- "names another package or version" --> m["502 upstream_package_mismatch, nothing stored"]
  p -- "not one Quader takes" --> u{"the stored listing<br/>names the version?"}
  u -- yes --> ur["stored, the listing's row, pub.unread"]
  u -- no --> uv["stored, the version without a row, pub.unread"]
```

A new rule or bound of `untrusted`'s tar reader refuses at a remote without a change here. One in `pubspec.Parse` marks. `archive.Read`
holds the compression ratio over the whole archive (`Stream` of the shared reader, Q-PUB-64), for a publish and a fill alike.

What a person meets before the first fill:

```mermaid
flowchart LR
  t["connection test, stage Format"] -- "GET api/packages/meta, 64 KiB" --> ph["probe_hint.go ProbeHint<br/>web page, 404, unreadable,<br/>archive host via MayReach"]
  ph -- "no hint, 2xx" --> pf["ProbeFacts<br/>latest, versions, archiveHost"]
  s["catalogue search"] -- "GET api/search?q=" --> cs["catalogue.go Search<br/>exact name first, ten a page"]
  m["mirror pass"] --> mn["mirror.go MirrorNames<br/>literal include patterns"] --> mp["MirrorPlan<br/>every version, newest first"]
```

## The virtual class

```mermaid
flowchart LR
  l["GET api/packages/&lt;n&gt;"] --> sl["virtual.go virtualListingOf"]
  sl -- "Resolver().Metadata" --> eng["virtual engine<br/>plan: pins, claims, rights"]
  eng --> ld["LocalDocument<br/>a local's rows"]
  eng --> rd["a remote's stored listing"]
  ld --> mg["Merge<br/>firstPerVersion"]
  rd --> rp["remotePart<br/>+ held rows, rules, fill right"] --> mg
  mg -- "cached by the engine" --> sl
  sl --> mr["memberReadable<br/>readable on each member"] --> render["renderServed, writeDoc"]
  a["GET packages/&lt;n&gt;/versions/&lt;v&gt;.tar.gz"] --> ha["handleVirtualArchive"] -- "Resolver().Artifact" --> eng
  p["versions/new, upload, finalize"] --> wt["writeTarget<br/>the deploy target, else 405"] --> pb["publish.go"]
```

| Step | What to know |
|---|---|
| The merged document | `vdoc` of [virtual.go](../../internal/formats/pub/virtual.go): the members that hold the package with their discontinuation and versions and whether a local one holds it only as copies (`vholder.Copies`, whose discontinuation `virtualListingOf` passes over), and each version once with its member. It names no caller and no address, so the engine shares it between the callers of one plan; addresses, `latest`, the advisories and what a caller may not read are the handler's |
| The order | (tier, position): a local's version, then a version a remote stores, then a remote's other versions; the engine walks an archive in the same order, so the archive is the one whose SHA-256 is listed (H-4382 names the exception). Versions are one when pub holds them equal (`Canonical`) |
| A member that fails | Left out of the merge with the versions it holds still listed; without any the answer is marked `detail=partial`, and `502` where nothing is left |
| A publish | The request is made for the deploy target; `url`, `Location` and the finalize's sentence keep the virtual's address (R-PUB-019). The retraction and the discontinuation are set in the local (Q-PUB-53) |

## Advisories, the view data, dependencies and exposure

```mermaid
flowchart LR
  l["GET api/packages/&lt;n&gt;"] --> lo["servedListing, by the class<br/>readable: exposure, rules, read"]
  lo --> rs["advisories.go renderServed"]
  rs --> ao["advisoriesOf<br/>LocalByDefault, Pub complete,<br/>InternalNames, UpstreamVersions,<br/>ForNames"]
  ao --> data[("vuln_advisory<br/>vuln_affected")]
  rs --> render["listing.go renderListing<br/>advisoriesUpdated"]
  a["GET api/packages/&lt;n&gt;/advisories"] --> ha["handleAdvisories"] --> lo
  ha --> ao
  ha --> ra["renderAdvisories<br/>versions joined (Q-PUB-27)"]
  pub["publish, fill or copy commit"] --> facts["formatdata/pub/facts.go<br/>PutVersionFacts: dependencies"]
  pub --> attrs["versionAttributes<br/>description, topics"]
  scr["package screens"] --> view["view.go Describe, Find"] --> vv[("pub_versions<br/>pub_packages")]
```

| File | Responsibility |
|---|---|
| [advisories.go](../../internal/formats/pub/advisories.go) | `renderServed`: a listing the caller reads with `advisoriesUpdated`, the start of the current hour where the name has an advisory (Q-PUB-43620; `Format.now` is the clock a test sets); `advisoriesOf`: none while the installation does not answer from its data or `Pub` is not complete, and for a name a claim the repository reaches covers only those that affect an upstream's copy, with these versions alone (`ofCopies`, R-VULN-010); `handleAdvisories`: the answer of every class, from the listing the caller reads, each affected entry's versions joined with the served versions its ranges affect, in their canonical form, counted in `quader_vuln_audit_requests_total` (R-PUB-020) |
| [vulnerability.go](../../internal/formats/pub/vulnerability.go) | The scanning's adapter: the ecosystem `Pub`, the name as written, a version in its canonical form and the order of `pubver` (R-PUB-021); a change of what it makes of a record raises `pubAdapterVersion` of [adapter_version.go](../../internal/vuln/match/adapter_version.go) |
| [dependencies.go](../../internal/formats/pub/dependencies.go) | `RangeHolds`: a dependent's constraint against a version in pub's grammar, an empty one any version |
| [cleanup.go](../../internal/formats/pub/cleanup.go) | `VersionLine`: one line per name, the three numbers, a pre-release in its release's line |
| [exposure.go](../../internal/formats/pub/exposure.go) | `Exposure()`: names, versions and a constraint of pub's grammar (R-PUB-022, Q-PUB-29); `readable` of [filter.go](../../internal/formats/pub/filter.go) applies it to every list |
| [view.go](../../internal/formats/pub/view.go) | `Describe`: the summary (description, topics, the retraction and discontinuation of the rows), the details (links, constraints, every dependency with kind and source, the SHA-256 as a detail, the build hooks as what it runs), the facts (CHANGELOG, license) and the README, which is wiki content (Q-PUB-48); `Find` over the attributes a version carries; `versionAttributes` writes them |
| [pubspec/facts.go](../../internal/formats/pub/pubspec/facts.go) | `ReadFacts`: what the screens, the search and the dependencies read of the pubspec's JSON, the dependencies in the pubspec's order with their source (hosted, Git, path, SDK, other) |
| [formatdata/pub/facts.go](../../internal/formatdata/pub/facts.go) | `Dependencies`, the extractor of R-API-086 (the entries of `dependencies` on the default host), `PutVersionFacts`, `ViewVersions` and `ViewFind` over [pub_view.sql](../../internal/meta/postgres/queries/pub_view.sql) |

A local claims every name published to it, so its own packages are internal (R-VULN-010) and get advisories only where the repository sets
`matchPublicAdvisories: always`; a remote's names always get them. The quota's refusal is a `403` with the sentence in the challenge
(errors.go, Q-PUB-47), since the client retries a `5xx` upload seven times.

## The client setup and the screens

```mermaid
flowchart LR
  t["setup.go SetupTemplates<br/>dart and flutter, per class"] --> c["clients.ts<br/>captions"]
  g["guide/*.md"] --> gt["guide-titles.ts"]
  a["the .tar.gz chosen"] --> r["pub-api.ts readPubspec<br/>name and version"] --> u["HttpPubApi.publish<br/>/files/…/packages/n/versions/v.tar.gz"]
  u -- "422 content_refused" --> cp["once more at canonicalPath"]
  v["view.go Describe"] --> f["pub-facts.ts"] --> p["package-version-view.html"]
```

| File | Responsibility |
|---|---|
| [setup.go](../../internal/formats/pub/setup.go) | The clients `dart` and `flutter`, one set of templates for both: `PUB_HOSTED_URL` for a remote and a virtual, `hosted:` first for a local, `pub token add` with `--env-var` where the snippets name a variable (`SetupData.TokenVariable`, Q-PUB-55), `pub add`, `publish_to` and `pub publish`. No snippet holds a token |
| [guide.go](../../internal/formats/pub/guide.go), [guide/](../../internal/formats/pub/guide/) | The guide's sections: each class, the two ways to name the repository, the token and CI's lines, `pubspec.lock`, the publish, retract, discontinue and delete, the troubleshooting codes |
| [catalogue_read.go](../../internal/formats/pub/catalogue_read.go) | `ReadLookup`, the texts a lookup reads: `dart` and `flutter` `pub add`, `global activate`, `unpack`, `cache add`, a pub.dev address, a pubspec's line |
| [pub-api.ts](../../web/src/app/api/pub-api.ts) | `readPubspec`: the gzipped tar unpacked in slices up to `pubspec.yaml`, at most 64 MiB walked, its `name` and `version`; the upload with an upload token to the archive's path, an unread archive to `packages/upload.tar.gz`, a `content_refused` path followed once |
| [pub-upload-dialog.ts](../../web/src/app/features/repositories/content/pub-upload-dialog.ts) | **Upload package**; [repository-content.ts](../../web/src/app/features/repositories/content/repository-content.ts) shows it above the pubspec's line and `dart pub publish` |
| [pub-facts.ts](../../web/src/app/views/packages/pub-facts.ts), [kept-text.ts](../../web/src/app/views/packages/kept-text.ts) | A version's **Requires**, the dependencies by the pubspec's two lists with their source, the links, the SHA-256 among the details; the CHANGELOG and the license as the plain text kept |
| [act-words.ts](../../web/src/app/features/packages/act-words.ts), [deprecation-mark.ts](../../web/src/app/shared/ui/deprecation-mark.ts) | pub's words: **Retract version**, **Retracted**, **Mark as discontinued**, **Discontinued** (Q-UI-2424) |
| [package-version.ts](../../web/src/app/features/packages/package-version.ts) | No act for one who may publish through the virtual alone: one sentence names the repository that holds the version (Q-UI-2425) |

## The pubspec's reader

```mermaid
flowchart LR
  d["pubspec.yaml<br/>at most 256 KiB"] --> s["yamlscan<br/>indicators, charge"] --> m["YAML module<br/>node tree"] --> w["yaml.go walk<br/>bounds, keys, aliases"] --> j["JSON of the listing"]
  src["the source"] -- "tags.go: tags<br/>scanner.go: scalars" --> w
  r["dart.go<br/>numbers, strings"] --> w
```

The reference is Dart's YAML reader at the revision the pinned SDK builds its `pub` with ([Q-PUB-2420](../spec/formats/pub.md#q-pub-2420--the-pubspec-is-read-as-the-yaml-reader-of-the-pinned-sdk-reads-it)).
[dartyaml.json](../../internal/formats/pub/pubspec/testdata/dartyaml.json) holds documents with what that reader and `jsonEncode` write of
them; `TestR_PUB_004_ThePubspecAsDartReadsIt` holds Quader's reader to it, and names the documents Quader refuses.

When the pin of the Dart image (`E2E_PUBCLIENTS_IMAGE` in [versions.env](../../tools/versions.env)) moves:

1. Read `tools_rev` in the `DEPS` of dart-lang/sdk at the new tag, and in dart-lang/tools at that revision the version and the change log
   of `pkgs/yaml`. The same revision holds `pkgs/pub_semver`.
2. Run the program of the [test data's README](../../internal/formats/pub/pubspec/testdata/README.md) in the new image over the documents
   and over a few hundred real pubspecs, once with the old revision and once with the new one, and compare.
3. For a change, add one minimal document, write the test data again from the new revision, and let the reader follow it, or refuse where
   the YAML module cannot give the JSON.
4. Name the revision and the version in the head of the [spec page](../spec/formats/pub.md), the one place that does.

Measured on 2026-12-26 in `dart:3.14.4`: of 437 pubspecs of 149 packages of pub.dev, each is read to the same JSON by yaml 3.1.3, by the
SDK's revision and by Quader. To look for other differences, generate short documents of YAML's indicators, quotes, blanks and line ends,
read them with both, and add a minimal document for each kind found; the SDK's own reader answers thousands of them in one run, offline, as
the JSON a build hook gets of `hooks.user_defines` ([how](../../internal/formats/pub/pubspec/testdata/README.md#flow-collections)).

## Tests

| Tier | Where | Seconds | Data |
|---|---|---|---|
| Unit, the leaves | `TestR_PUB_003_*`, `TestR_PUB_004_*` in `names`, `pubver`, `pubspec`, `archive` | under 2 | archives of about a kilobyte in `testdata` |
| Unit and kit, the format | [internal/formats/pub](../../internal/formats/pub): the kit (`TestR_PUB_001_Conformance`) over an in-memory twin of the data port ([mem_test.go](../../internal/formats/pub/mem_test.go)); the errors and the `406` ([errors_test.go](../../internal/formats/pub/errors_test.go)); the listing byte for byte, `latest`, `304`, a hidden version, a version's document ([listing_test.go](../../internal/formats/pub/listing_test.go)); a version once and the name's spelling ([publish_test.go](../../internal/formats/pub/publish_test.go)); the deploy at the archive's own path only and the screen's empty upload ([deploy_test.go](../../internal/formats/pub/deploy_test.go)); the discontinuation as the package's deprecation, what it carries and its 90 days after the last version ([discontinue_test.go](../../internal/formats/pub/discontinue_test.go)); the kit's check 9 with the retraction as the yank and the delete, trash and restore as changes, check 18 with the attested archive | under 1, most of it the kit; each test of the writes a few milliseconds | `pubtest` archives of about a kilobyte |
| Unit and kit, the remote | the kit with the class `remote` over [remote_conformance_test.go](../../internal/formats/pub/remote_conformance_test.go); the upstream request, the listing read before it is stored, the rewrite with held versions, the gate's SHA-256, the archive's identity and its listing's spelling, the unchecked mark and the row of an archive not read ([remote_test.go](../../internal/formats/pub/remote_test.go)); the probe ([probe_test.go](../../internal/formats/pub/probe_test.go)); the hint and the stage's facts ([probe_hint_test.go](../../internal/formats/pub/probe_hint_test.go)); the kit's catalogue cases, a search and an upstream without one | under 0.1: the kit's remote checks about 0.04, each unit test a few milliseconds | `pubtest` archives of about a kilobyte; listings of `meta` below 5 KB |
| Integration, the remote | [test/integration/pubremote](../../test/integration/pubremote) against the counting stub [test/pubstub](../../test/pubstub/stub.go): a listing asked once with the API's `Accept`, an archive once from the stub's second host, a version the listing does not name, a mismatch and a foreign host storing nothing, an unchecked archive marked, an absence remembered, a `304` refresh, a version retracted and dropped held, the purge; the catalogue's cases ([catalogue_test.go](../../test/integration/pubremote/catalogue_test.go)): the search, a mirror pass, the shadowing check over a virtual written as data, the connection test with and without the archive host and without `meta`, an archive not read held when dropped; Quader's `advisoriesUpdated` in a remote's listing ([advisories_test.go](../../test/integration/pubremote/advisories_test.go), about 2 of its own) | 5.0 to 9.4 for the area in three runs (the last on a loaded machine), of which about 0.6 the catalogue's cases | archives of about a kilobyte, listings below 2 KB, a search page of two names |
| Unit, PUB-8 | the advisories' rendering and their absence ([advisories_test.go](../../internal/formats/pub/advisories_test.go)), a record's range in pub's order and the quota's `403` ([vulnerability_test.go](../../internal/formats/pub/vulnerability_test.go)), the view data and the search ([view_test.go](../../internal/formats/pub/view_test.go), the twin's view in [view_mem_test.go](../../internal/formats/pub/view_mem_test.go)), the four kinds of dependency (`pubspec`, `formatdata/pub`); the kit's view, wiki, ranges, lines and exposure checks | under 0.5 | `pubtest` archives of about a kilobyte, records built in the test |
| Unit and kit, the virtual | the merge's order, a stored version, a member the caller may not fill and one whose listing does not read, the served listing, the partial merge, the publish without a target ([virtual_test.go](../../internal/formats/pub/virtual_test.go)); a `HEAD` through a virtual ([probe_test.go](../../internal/formats/pub/probe_test.go)); the kit's check 5 and its exposure check over the merged listing, a version's document and the advisories | each test below 10 ms, the two checks about 0.02 | listings of the kit's package, a few kilobytes |
| Integration, the virtual | [test/integration/pubvirtual](../../test/integration/pubvirtual) over two locals and a remote of the stub: each version from its first member and its archive, what each of three callers reads, a publish into the deploy target and the `405` without one, a claimed package with the stub never asked, a member that does not answer, the advisories, an endpoint's range | 5.9 and 6.5 for the area in two runs on a loaded machine | eight archives of about a kilobyte |
| Unit, the setup | every class's snippets for both clients, private, public and with the token pasted; what the guide says ([setup_test.go](../../internal/formats/pub/setup_test.go)); the texts the lookup reads ([catalogue_read_test.go](../../internal/formats/pub/catalogue_read_test.go)) | under 0.1 | strings |
| Web unit | [pub-api.spec.ts](../../web/src/app/api/pub-api.spec.ts), [pub-upload-dialog.spec.ts](../../web/src/app/features/repositories/content/pub-upload-dialog.spec.ts), [pub-facts.spec.ts](../../web/src/app/views/packages/pub-facts.spec.ts), the pub cases of [package-version.spec.ts](../../web/src/app/features/packages/package-version.spec.ts), the dialogs' and the mark's specs | under 2 | an archive of a few hundred bytes |
| Integration | [test/integration/publocal](../../test/integration/publocal): the routes and the paths that are none, `dart pub publish`'s three requests, the listing byte for byte with a retraction and a discontinuation and `304`, a version's document, the archive with a range, its digest and a signed link, the errors with the challenge and the `406`, a personal, a service-account and a CI token, an anonymous read of a public repository ([local_test.go](../../test/integration/publocal/local_test.go)); the publish's refusals as the client prints them, the deploy by path, the retraction and the discontinuation through the management API ([publish_test.go](../../test/integration/publocal/publish_test.go)); the delete with the restore and the tombstone, the copy (found in the target by its description and by what it depends on) and the move ([delete_test.go](../../test/integration/publocal/delete_test.go)); the advisories of two records of the scanning's test source, a claimed name and the data off, a version's page, the search and a dependent, and an endpoint's range ([advisories_test.go](../../test/integration/publocal/advisories_test.go), about 3.5 of its own) | 9.4 and 12.2 for the area on a loaded machine, of which 8.3 and 10.9 the cases | archives of about a kilobyte; the oversized upload declares 103 MiB and sends none of it |
| Unit, the test upstream | [stub_test.go](../../test/pubstub/stub_test.go): the e2e stub's one package on one host, its archive's address without a port and its SHA-256 | under 0.1 | one archive below a kilobyte |
| e2e | [pub_test.go](../../test/e2e/pub_test.go), the set `pub` ([e2e.md](e2e.md#the-pub-tests)): `dart pub` 3.14.4 runs the setup snippets as the setup API answers them against a local, a remote of the stub and a virtual, and refuses an altered archive behind a signed link | 6.3 for the set, 40 for the step with the client image in the cluster | archives below a kilobyte |

Run the integration areas with `make integration-run ARGS="./test/integration/publocal/ ./test/integration/pubremote/
./test/integration/pubvirtual/"`, the e2e set with `make image-e2e && make dev-up && make e2e SET=pub`. A change of the format's files runs
its own leg `e2e (pub)` and renders all its screens, any other change of the
screens the list of pub in `BUDGET` of [selection.ts](../../web/e2e/renders/selection.ts): the forms, the repositories (`repository-pub-*`), the package's pages (`package-version-pub*`,
`package-pub-versions`), the setup (`setup-pub-*`) and the guide, `cleanup-editor-pub` and `repository-pub-upstream` (the tab Upstream: a search, a version's lookup and a name the upstream does not hold); the
repositories they show are seeded by [web/e2e/renders/pub.ts](../../web/e2e/renders/pub.ts), the upstream's answers come from the
browser ([upstream.ts](../../web/e2e/renders/upstream.ts) `upstreamPubWalk`).
