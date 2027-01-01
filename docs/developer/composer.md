# The Composer format

Status: the leaves (package COMPOSER-1 of [composer-plan.md](../projektplan/plans/composer-plan.md)) and the format with its class
`local` (COMPOSER-2) are built: `packages.json`, a package's two metadata documents rendered from rows, the archives and their upload;
COMPOSER-3 added `abandoned`, the delete with the trash can and the tombstone, the restore, copy and move, and the receipt attestation;
COMPOSER-4 the class `remote`: the upstream's documents, the rewrite, the archives with their `shasum`, the held versions, the filter
lists, the presets, the probe and the catalogue's lookup; COMPOSER-5 the search, the versions in display form, the connection test's
hint and facts, the shadowing check and the mirror; COMPOSER-6 [the advisories](#the-advisories); COMPOSER-7
[the view, the dependencies, the runtime and the exposure](#the-view-the-dependencies-the-runtime-and-the-exposure); COMPOSER-8
[the virtual class](#the-virtual-class); COMPOSER-9 [the setup and the screens](#the-setup-and-the-screens); COMPOSER-10 the e2e set
`composer` ([the Composer tests](e2e.md#the-composer-tests)). The requirements are in [spec/formats/composer.md](../spec/formats/composer.md).

## The local class

```mermaid
flowchart LR
  put["PUT &lt;name&gt;/&lt;version&gt;.zip<br/>PUT /files/…/&lt;name&gt;/&lt;version&gt;.zip"] --> upload["upload.go<br/>path, deploy, ownership, spool,<br/>composer.json, admit, shadowing"]
  upload -- "Commit" --> hook["hooks.go OnCommit<br/>lock, admit again, bound,<br/>claim, package version"]
  hook --> rows[("composer_versions<br/>entry, SHA-1, SHA-256, sort key")]
  root["GET packages.json"] --> r["root.go<br/>metadata-url"]
  doc["GET p2/&lt;name&gt;.json<br/>p2/&lt;name&gt;~dev.json"] --> d["documents.go<br/>readable, rendition, minified"]
  d --> filter["filter.go<br/>readable"]
  rows --> d
  d --> w["writeDoc<br/>gzip, Last-Modified, ETag, 304"]
  r --> w
  zip["GET &lt;name&gt;/&lt;version&gt;.zip"] --> a["handlers_local.go<br/>immutable"]
  a --> items[("items")]
```

What the core's item operations do to the rows (R-COMPOSER-011, R-COMPOSER-013), each in the transaction that changes the archive's item:

```mermaid
flowchart LR
  del["delete, purge, move away<br/>OnItemsRemoved"] --> dl["delete.go<br/>lock, state, revision"]
  trash["to the trash can<br/>OnItemsRemoved"] --> dl
  restore["restore<br/>OnItemsRestored"] --> dl
  dl --> rows[("composer_versions<br/>live · trashed · deleted")]
  copy["copy, move here<br/>OnItemsCopied"] --> c["copy.go<br/>digest, admit, bound,<br/>claim, the source's row"]
  c --> rows
  ab["PUT/DELETE …/deprecation<br/>Deprecate"] --> dp["deprecate.go<br/>deploy, lock, revision"]
  dp --> abd[("composer_abandoned<br/>replacement")]
  abd --> docs["documents.go<br/>abandoned in every entry"]
  rows --> docs
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/composer/format.go) | The descriptor (R-COMPOSER-001), the remote's rows from `remoteFacts` of [remote.go](../../internal/formats/composer/remote.go): `protocolBasePath`, the subject `name` of patterns and claims, the ownership check, `FetchLeadFile`, the data port; `Inspect` of an archive, the name rule of patterns (`packageNames`) |
| [routes.go](../../internal/formats/composer/routes.go) | The seven routes of R-COMPOSER-002, each told apart by its path's shape: `packages.json`, `p2/<name>.json` and `~dev.json` (`Computed`), the archive (`Download`) and its `PUT` (`Upload`, a local and a virtual), a remote's `dist/<name>/<version>/<token>.<type>` and `dist/<name>~dev/<version>/<token>.<type>` (`distAddr`), the advisories' `POST` and `GET` (`Volatile`); `Classify` |
| [root.go](../../internal/formats/composer/root.go) | `packages.json`: `packages: []`, the absolute `metadata-url`, the member `security-advisories` ([the advisories](#the-advisories)), the member `filter` with the lists of a remote's upstream (none on a local) |
| [documents.go](../../internal/formats/composer/documents.go) | A package's documents (R-COMPOSER-005): the core's live versions, filtered, split by stability, rendered from the rows one at a time into the minified list through the rendition cache, once per revision, base URL, endpoint and exposure; `writeDoc`, the answer every document shares, dated for every replica by the table `document_stamps` through [docstamp](../../internal/formats/docstamp/docstamp.go), a second after the bytes served before at the earliest (Q-COMPOSER-4, Q-COMPOSER-15390) |
| [document_text.go](../../internal/formats/composer/document_text.go) | `documentText`, the text every class's document is written to: its head, each entry minified, bounded (64 MiB) and charged before it is written, its `filter` and its end; `rowsMeter`, the charge of what is written while rows are read (Q-COMPOSER-28910) |
| [dates.go](../../internal/formats/composer/dates.go) | `If-None-Match` before `If-Modified-Since`; whether a request takes gzip |
| [dist.go](../../internal/formats/composer/dist.go) | A local's `dist`: the archive's address, `zip`, the SHA-1 as `reference` and `shasum` (R-COMPOSER-006); a remote's token (`tokenOf`) and version's segment (`versionSegment`, Q-COMPOSER-55). The local archive's route declares `ClientDigest` in [routes.go](../../internal/formats/composer/routes.go), so a signed link may serve it (R-STOR-071); a remote's does not |
| [handlers_local.go](../../internal/formats/composer/handlers_local.go) | An archive as stored, `private, max-age=31536000, immutable` |
| [upload.go](../../internal/formats/composer/upload.go) | The upload by `PUT` and the raw deploy (R-COMPOSER-009), through a virtual to its deploy target (`writeTarget`): the path's name and version, `deploy` and the ownership check before the body is read, the archive spooled and its `composer.json` read and checked (R-COMPOSER-010), name and version against the path, `admit` and `admitVersion` (a version once, a trashed version and the tombstone of a deleted one, R-COMPOSER-011), the bound of 20,000 versions, the shadowing check of a first version; a raw path that is no archive's answers `422` naming the path |
| [hooks.go](../../internal/formats/composer/hooks.go) | `OnCommit`: the package locked, the admission and the bound again, the claim, the package version, the properties, the version row, `package.published` |
| [delete.go](../../internal/formats/composer/delete.go) | `LockRemoval`, `OnItemsRemoved` and `OnItemsRestored` (R-COMPOSER-013): the packages locked in name order, the row `trashed` (the trash can) or `deleted` (a delete, a purge, a move away: the tombstone), back to `live` at a restore, the package's revision; a remote's archive takes the row of its SHA-256 whose version its address names (`VersionsBySHA256`, Q-COMPOSER-55), an earlier archive of a dev version none |
| [copy.go](../../internal/formats/composer/copy.go) | `OnItemsCopied`: the archive the lead, its SHA-256 against the source's row, the target's `admitVersion`, the bound, the claim, the source's row with its entry and dates (Q-COMPOSER-35), `package.published` with `copiedFrom`; a remote's version promoted into a local keeps its entry less `source`, `notification-url` and what a local writes itself (`promotedEntry`); its archive is not opened (H-5049) |
| [deprecate.go](../../internal/formats/composer/deprecate.go) | `Deprecator` and `DeprecationFinder` with the subject `package` (R-COMPOSER-012): what `abandoned` can carry, `deploy` on the package, the row of `composer_abandoned`, `package.metadata_changed`, the revision; the package list's filter |
| [filter.go](../../internal/formats/composer/filter.go) | `readable`, the one filter of every list: the endpoint's and the delivery rules' view by the normalized version (`visibleVersion`) and the caller's read of each version's archive; `listedName` for the advisories |
| [errors.go](../../internal/formats/composer/errors.go) | `{"error", "code"}` as `application/json`, the shape `npm` (R-COMPOSER-008); the absent package's `404` without a body; `composer_archive_mismatch`, `composer_version_exists`, `composer_too_many_versions` |
| [store.go](../../internal/formats/composer/store.go) | The data port `Store`, implemented by [formatdata/composer](../../internal/formatdata/composer/store.go) over [composer.sql](../../internal/meta/postgres/queries/composer.sql); the documents' read streams through `q.ComposerEntriesSQL`; its row types in [rows](../../internal/formats/composer/rows/rows.go) |
| [view.go](../../internal/formats/composer/view.go) | The version screens' order by the sort key, the stored versions, the deprecation of an abandoned package's versions, a remote's as its upstream's documents state it; the view data ([below](#the-view-the-dependencies-the-runtime-and-the-exposure)) |
| [signatures.go](../../internal/formats/composer/signatures.go), [bastion.go](../../internal/formats/composer/bastion.go) | No signature, the receipt attestation of every archive under its name and version (R-COMPOSER-028); the Bastion's facts: the shape `npm` and the advisories' `POST` as a read with a body |
| [composertest](../../internal/formats/composer/composertest/composertest.go) | A deterministic archive of a few hundred bytes for the tests of the format and of the integration tier |

The leaves: [names](../../internal/formats/composer/names/names.go) (Composer's name rule), [semver](../../internal/formats/composer/semver/version.go)
(versions, constraints, stability and the sort key `Key`, whose byte order is Composer's order), [minify](../../internal/formats/composer/minify/minify.go)
(the minifier and the expander), [archive](../../internal/formats/composer/archive/archive.go) (`composer.json` and the README in the zip) and
[entry](../../internal/formats/composer/entry/entry.go) (the entry and its check).

The migration [00312_composer.sql](../../internal/meta/postgres/migrations/00312_composer.sql) holds the versions:

| Column | What it holds |
|---|---|
| `repo_id`, `name`, `version_normalized` | the key: a version once per repository, the name in lower case, the normalized version, so `1.2.0` and `v1.2.0` meet one row |
| `version` | the version as uploaded, the archive's path |
| `sort_key` | `semver.Key`: the documents list `ORDER BY sort_key DESC` |
| `sha1`, `sha256` | the archive's digests: the `dist`'s `reference` and `shasum`, and the repeat's comparison |
| `entry` | the members of `composer.json` the documents keep (Q-COMPOSER-15), `time` in UTC |
| `readme`, `readme_file` | the README read out of the archive, at most 64 KiB, and its name below the package's directory (Q-COMPOSER-7450, [00385_composer_readme.sql](../../internal/meta/postgres/migrations/00385_composer_readme.sql)); both empty for none |
| `published_at`, `changed_at` | the second the upload was stored, the entry's `published-time` |
| `state`, `removed_at` | `live`; `trashed` while the archive is in the trash can, `deleted` (the tombstone that keeps `sha256`) after a delete, a purge or a move away |

The migration [00314_composer_abandoned.sql](../../internal/meta/postgres/migrations/00314_composer_abandoned.sql) holds the abandoned
packages, one row per package: `repo_id`, `name`, `replacement` (the package to use instead, or none for `true`), `abandoned_by` and
`abandoned_at`.

Both tables are purged with a retired well-known upstream's repository (`purged` of
[conventions_test.go](../../test/integration/conventions/conventions_test.go)): a remote holds the versions it stored and the abandoned
marks its upstream's documents state, and the migration
[00316_composer_remote.sql](../../internal/meta/postgres/migrations/00316_composer_remote.sql) adds both to `upstream_repository_purge`.

A document's bytes and its date:

| Request | Answer |
|---|---|
| the first read of a revision | rendered from the rows, cached as identity and gzip (`RenditionKey` with `Encoding`), dated now |
| the same bytes again | the cached rendition on a replica that rendered them, on every replica the same `Last-Modified` and weak `ETag` |
| a change within the same second | a date one second after the previous different bytes |
| `If-Modified-Since` at or after the date, or a matching `If-None-Match` | `304` |

## The remote class

A remote reads a Composer 2 repository: the upstream URL is the one before its `packages.json` (Q-COMPOSER-17). The remote engine owns
the freshness, the collapsing of fetches, the negative cache, the URL map and the circuit; the format adds what Composer needs.

```mermaid
flowchart LR
  root["GET packages.json"] --> rr["root.go<br/>the remote's own, filter lists"]
  disc[("upstream/packages.json<br/>discovery.go: metadata-url, filter")] --> rr
  doc["GET p2/&lt;name&gt;.json<br/>p2/&lt;name&gt;~dev.json"] --> hm["handlers_remote.go<br/>Metadata, rendition per caller"]
  hm --> eng["remote engine<br/>600 s, 404 remembered 600 s"]
  eng -- "PrepareFill" --> rw["rewrite.go<br/>entries read, left out and counted,<br/>a URL map row per archive"]
  eng -- "OnFill" --> ab[("composer_abandoned<br/>the upstream's mark")]
  hm --> render["rewrite.go<br/>dist on Quader, no source,<br/>held rows appended, rules, grants"]
  dist["GET dist/&lt;name&gt;[~dev]/&lt;version&gt;/&lt;token&gt;.&lt;type&gt;"] --> hd["handlers_remote.go<br/>the address's version, rules, 403 before a request"]
  hd --> eng2["remote engine<br/>BeforeArtifact: the entry's shasum"]
  eng2 -- "the archive" --> rf["remote_fill.go InspectFill<br/>the stored document's entry,<br/>a zip's README"]
  rf --> hr
  eng2 -- "OnCommit, Verified" --> hr["hooks_remote.go<br/>the entry that names the held SHA-1:<br/>version, properties, row"]
  hr --> rows[("composer_versions<br/>the entry as it came, the README")]
  rows --> render
```

| File | Responsibility |
|---|---|
| [remote.go](../../internal/formats/composer/remote.go) | `remoteFacts` (the presets, the probe path `packages.json`, the periods 600 s, `ChecksumRequireUnsupported`, the probe, the catalogue, the download unit); the adapter: `UpstreamRequest` (the documents at the `metadata-url`), `PrepareFill` (the URL map's rows of a document's archives), `OnFill` (the abandoned mark), `BeforeArtifact` (the entry's `shasum` as the expected SHA-1), `NamingDocument` (the one document an archive's address names, Q-COMPOSER-36), `ListedVersions` and `DeletedStoredVersions` (R-REPO-079), the version canon |
| [discovery.go](../../internal/formats/composer/discovery.go) | The upstream's `packages.json` as the discovery document at `upstream/packages.json`: `metadata-url` required (a Composer 1 repository is `502`), absolute or host-relative; the filter lists; the `search` template, read leniently |
| [rewrite.go](../../internal/formats/composer/rewrite.go) | `readDocument`: the upstream's document read entry by entry, bounded as sent and as expanded and charged to the reader's meter (Q-COMPOSER-56, [below](#memory-of-a-document)), each entry kept or left out by its reason (`name`, `version`, `stability`, `no_dist`, `dist_type`, `dist_url`); an entry rewritten: `dist` on Quader, the stored SHA-1 as `shasum`, `source` and `notification-url` gone; the held versions' entries from their rows |
| [handlers_remote.go](../../internal/formats/composer/handlers_remote.go) | A document: read scope, delivery rules, the engine's document, the held rows, the rendition cache for a caller who reads everything; an archive: the version its address names (Q-COMPOSER-55), its entry from the stored item, the stored document or the fetched one, the rules (`403` without an upstream request), the engine's `Artifact`, a `HEAD` a probe |
| [remote_fill.go](../../internal/formats/composer/remote_fill.go) | `FillInspector` and `FillStreamer` of an archive (Q-COMPOSER-7450): its entry read from the stored document (`storedEntry`), a zip's README (a tar's bytes are not read, so a large one is staged and one passed through streams once the upstream announced its checksum, `StagedFillInspector`); one the reader refuses is stored and marked `composer.unread`, one without a `composer.json` is not (`archive.ErrNoComposerJSON`, Q-COMPOSER-7451); `rereadFill`, the commit of a second read (Q-STOR-8750), which leaves the row of a dev version's later archive |
| [hooks_remote.go](../../internal/formats/composer/hooks_remote.go) | `OnCommit` of a fill: the version its address names with the archive as its lead, its properties, the row with the upstream's entry and the stored digests; a later archive of the same dev version updates the row. The entry is the one the inspection read, while the stored document has the same digest ([Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)), and only where it names the SHA-1 the fill was held to (`namesHeld` on `CommitEvent.Verified`, Q-COMPOSER-54), else `502` |
| [catalogue.go](../../internal/formats/composer/catalogue.go) | The lookup by exact name over both documents, `VersionProbe`; the search through the `search` template, a text shaped as a name read from its documents and named first, `next` followed on the same address up to 100 hits, a cursor of page, skip and offset (Q-COMPOSER-40); the guide `composer` where the upstream has no search; versions named by `semver.Display` (Q-COMPOSER-41) |
| [probe_hint.go](../../internal/formats/composer/probe_hint.go) | The connection test's hint of a web page, a Composer 1 repository and another answer, and the facts `metadataUrl` and `searchUrl` of a `packages.json` it passes (Q-COMPOSER-42, ADR-761) |
| [mirror.go](../../internal/formats/composer/mirror.go) | The mirror's `names` (the include patterns' literal names) and a package's plan: every version of both documents, newest first, its archive |
| [presets.go](../../internal/formats/composer/presets.go) | Packagist and Drupal with the hosts their archives are on (Q-COMPOSER-22); Packagist `AsksContact` (R-REPO-11280) |
| [metrics.go](../../internal/formats/composer/metrics.go) | `quader_composer_remote_entries_left_out_total{repo, reason}`, bound per data port by `Bind` |
| [formatdata/composer/remote.go](../../internal/formatdata/composer/remote.go) | The port's remote side: a stored document read whole from the blob store, outside any transaction, its digest read and its row held in one (`HoldDocumentDigest`, before the package's row), the remote's row upserted (`PutRemoteVersion`), the row of an archive's SHA-256, the mirrored abandoned mark; `PurgeRemoteCaches`, the purger of [fixup/composer.go](../../internal/backup/fixup/composer.go) after a restore that left the remote caches out (R-BAK-008) |

A remote's row is the version's as a local's is: the screens, the cleanup rules and the held entries read it. Its `entry` is the
upstream's entry as it came (`source` included), so a promotion into a local (`promotedEntry`) and the held entries write what Composer
needs from it. A remote's delete is permanent (R-STOR-018): the archive's row becomes the tombstone, and the next request fetches and
stores the archive again, the row live (`ComposerPutRemoteVersion`).

### Memory of a document

`readDocument` returns the entries of the whole document. Its caller owns the meter (`newMeter`, `defer mem.Release()`) and passes the same one
to `withHeld`, so the charge lasts as long as the entries are used ([Q-COMPOSER-56](../spec/formats/composer.md#q-composer-56--what-a-minified-document-expands-to-is-bounded-as-a-whole-and-charged)).

| Charged | By | When |
|---|---|---|
| three copies of the document's text (the `packages` member, the list, the values) | `readDocument` | before the decode |
| 512 bytes and 40 per member of each expanded entry | `minify.Bounds.Grow` | before the entry is built |
| the held versions' entries | `withHeld` | after the walk of the rows: a wait within it would hold a database connection |
| three times the text of each entry of a merge (the entry, the encoder's buffer, the merged document) | `memberPart` | as each is written |
| the decoded merge of a request | `virtualDocument` | before the decode |
| a local member's part: twice the text of each entry (the entry, the encoded part) and 512 bytes | `LocalDocument` | as each is written, by a `rowsMeter` |
| the document Quader writes, until it is sent | `documentText`, on the handler's meter; a local's on a `rowsMeter` | as each entry is written |

A charge waits for room, except within a walk of the rows, which holds a database connection: a `rowsMeter` charges 256 KiB before the walk
and takes each further step at once or answers `503` ([Q-COMPOSER-28910](../spec/formats/composer.md#q-composer-28910--what-is-written-while-rows-are-read-is-charged-without-a-wait)).

An error of `readDocument` that is no `502` is the guard's refusal or the end of the request and is returned as it is. The commit of an archive
reads no document: `InspectFill` read the entry before it, charged as every other read.

## The view, the dependencies, the runtime and the exposure

Every write of a version (the upload's `OnCommit`, a fill's `commitFill`, a copy's `storeCopied`) writes the version's attributes
(description and keywords, which the search reads, without a NUL character, which `jsonb` refuses) and, through `PutVersionFacts`, its rows of `package_runtimes` and
`package_dependencies`; the task `describe` writes them for what a restore left without (`RuntimeSource`, `DependencySource`). The
screens read the entry and, for a version's page, the README of the row, which the upload (`readArchive`) or the fill read out of the
archive and a copy takes along (Q-COMPOSER-7450).

```mermaid
flowchart LR
  w["OnCommit · commitFill · storeCopied"] --> a[("package_versions.attributes<br/>description, keywords")]
  w --> f["facts.go PutVersionFacts"]
  f --> rt[("package_runtimes<br/>php: require.php")]
  f --> dp[("package_dependencies<br/>require, no platform")]
  page["a version's page"] --> v["view.go Describe"]
  v --> rows[("composer_versions<br/>entry, readme")]
```

| File | Responsibility |
|---|---|
| [view.go](../../internal/formats/composer/view.go) | `Describe`: description and keywords; the licences and the metadata `composer-package` (the package's facts, require and require-dev with the platform packages marked, provide, replace, conflict, suggest, reference and shasum); `HasReadme` and the README; `Find` over the attributes |
| [entry/facts.go](../../internal/formats/composer/entry/facts.go) | `ReadFacts`: what the screens and the extractors read of an entry, tolerant of a member of the wrong type; `IsPlatform` |
| [archive.go](../../internal/formats/composer/archive/archive.go) | `ReadReadme`: the file `readme` names beside `composer.json`, else `README.md` in any case, through the untrusted zip reader |
| [dependencies.go](../../internal/formats/composer/dependencies.go), [cleanup.go](../../internal/formats/composer/cleanup.go) | `RangeHolds` by composer/semver's constraints; `VersionLine`: one line of the normalized numbers, a dev branch its own (Q-COMPOSER-46) |
| [exposure.go](../../internal/formats/composer/exposure.go) | `Exposure()`: names and versions; a range is a constraint of at most 256 bytes |
| [formatdata/composer/facts.go](../../internal/formatdata/composer/facts.go) | The extractors `Dependencies` and `Runtimes`, the sources of the task `describe`, `PutVersionFacts` and the view's statements |
| [runtimeeol.go](../../internal/vuln/runtimeeol/runtimeeol.go) | The product `php` and `composerReader`: a line runs a version when its first or newest version meets the constraint; `semver.Below` says a constraint's ceiling is under the oldest line |
| [composer-facts.ts](../../web/src/app/views/packages/composer-facts.ts) | The page's blocks **Package**, the dependencies with **Platform** apart, provides, replaces, conflicts and suggests; the links of `homepage` and `support` |

## The virtual class

A virtual merges its members' documents through the core's merge (strategy `Merge`, R-REPO-019): claims first, then each normalized
version from the first member in the resolution order (Q-COMPOSER-24); the archive comes from that member
([R-COMPOSER-019](../spec/formats/composer.md#r-composer-019--virtual-merged-documents-the-first-member-wins-a-version-claims)).

```mermaid
flowchart LR
  doc["GET virtual p2/&lt;name&gt;.json"] --> hv["handleVirtualMetadata<br/>Resolver().Metadata"]
  hv --> plan["core merge<br/>claims, members' order, cache"]
  plan -- "local member" --> ld["LocalDocument<br/>rows as entries, path by version"]
  plan -- "remote member" --> mp["memberPart<br/>stored document, held rows,<br/>delivery rules, filter"]
  ld --> mg["Merge<br/>first member per version"]
  mp --> mg
  mg --> rv["renderVirtual<br/>caller's reads, dist on the virtual,<br/>filter of the served members"]
  dist["GET virtual dist/… or &lt;name&gt;/&lt;v&gt;.zip"] --> chk["virtualEntry (dist/ only)<br/>named in the document? else 404"]
  chk --> art["Resolver().Artifact<br/>the member by path"]
  put["PUT virtual &lt;name&gt;/&lt;v&gt;.zip"] --> wt["writeTarget<br/>the deploy target, else 405"]
```

| File | Responsibility |
|---|---|
| [virtual.go](../../internal/formats/composer/virtual.go) | `virtualFacts`; the adapter: `Strategy` (`Merge` for a document), `LocalDocument` (a local member's live rows of the stability as entries, each with its path), `Merge` (parts by tier and position, a remote member's stored document with its held rows, `CachedVersions` ranked as the cached tier, a caller who may not fill sees the stored versions only, the first entry of each normalized version, newest first; the text it writes charged to the memory guard); the routes: the document rendered per caller's reads through the rendition cache, an archive through the resolver, a remote's `dist/` only where the document names it (Q-COMPOSER-48), `writeTarget`; `unionFilters` |
| [discovery.go](../../internal/formats/composer/discovery.go) | `memberLists`: the virtual's root `filter`, the union of its remote members' stored lists (Q-COMPOSER-49) |

The merged part is the adapter's own JSON (`vdoc`): each entry with its member, tier, position, normalized version, archive path and the
entry as Composer reads it with a relative `dist`; the virtual's address is put in when the document is rendered, so one merge serves every
base URL.

## The advisories

Composer posts the names of a tree to the `api-url` of `packages.json`; Quader answers from its OSV data of `Packagist` and sends nothing out
([R-COMPOSER-021](../spec/formats/composer.md#r-composer-021--security-advisories-answered-by-quader)).

```mermaid
flowchart LR
  c["composer update / audit"] -->|"POST packages[0]=…"| h["handleAdvisories<br/>mode, data complete, bounds"]
  h --> w["InternalNames<br/>claims withheld (R-VULN-010)"]
  w --> q["ForNames(Packagist)<br/>one query"]
  q --> r["renderAdvisories<br/>constraints, newest first"]
  r -->|"advisories: {name: […]}"| c
```

| File | Responsibility |
|---|---|
| [vulnerability.go](../../internal/formats/composer/vulnerability.go) | The adapter (R-COMPOSER-026): `Packagist`, the name in lower case, Drupal's qualifier `https://packages.drupal.org/8` and no other, versions in R-COMPOSER-004's order |
| [settings.go](../../internal/formats/composer/settings.go), [settings.schema.json](../../internal/formats/composer/settings.schema.json) | `composer.securityAdvisories`: `local` or `off` |
| [advisories.go](../../internal/formats/composer/advisories.go) | The mode (`advisoriesModeOf`), the root document's member, the route: 1,000 names in 256 KiB, `503` before the data is complete, `404` for `off`; a claimed name withheld but for the upstream's copies (`affectedCopies`, Q-VULN-41140), one an endpoint hides whole; the rendering in Packagist's key order, `affectedVersions` from the ranges (Q-COMPOSER-44), no cache (Q-COMPOSER-43) |

## The setup and the screens

Composer reads; an upload is curl's `PUT` of the zip `composer archive` writes
([R-COMPOSER-024](../spec/formats/composer.md#r-composer-024--setup-snippets-and-guide)). The token goes through Composer's own prompt,
`COMPOSER_AUTH` in CI, or curl's standard input; no snippet writes it.

```mermaid
flowchart LR
  f["SetupFacts<br/>keepsPackagist"] --> t["templates<br/>setup.go"]
  t -->|"composer.configure.repo*"| c["clients.ts<br/>captions"]
  z["the zip chosen"] --> r["readComposerManifest<br/>composer-archive.ts"]
  r -->|"name, version or the field"| a["ComposerApi.publish<br/>/files/…/name/version.zip"]
```

| File | Responsibility |
|---|---|
| [setup.go](../../internal/formats/composer/setup.go) | The client `composer` and its templates: `composer repo add` named by `registryname`, `repo disable packagist.org` for a virtual and a remote of Packagist, `composer require`, `composer archive` and curl with `--config -`; `SetupFacts` sets `keepsPackagist` for a remote of another upstream (Q-COMPOSER-51) |
| [guide.go](../../internal/formats/composer/guide.go), [guide/](../../internal/formats/composer/guide/) | The guide's sections: what each class is, `composer.json`, where the token is kept and CI's `COMPOSER_AUTH`, the upload from a tag, abandon and delete, the advisories, `composer.lock`, the troubleshooting codes |
| [clients.ts](../../web/src/app/features/setup/clients.ts), [guide-titles.ts](../../web/src/app/features/guides/guide-titles.ts) | The tab **Composer**, each snippet's caption, the guide's titles |
| [composer-archive.ts](../../web/src/app/api/composer-archive.ts) | `readComposerManifest`: the zip's central directory, `composer.json` at the root or in the one top folder, stored or deflated, at most 1 MiB; null for what it cannot read (Q-COMPOSER-52) |
| [composer-api.ts](../../web/src/app/api/composer-api.ts) | The upload with an upload token to `<name>/<version>.zip` below `/files/`, an unread archive to `package.zip`, a `content_refused` path followed once |
| [composer-upload-dialog.ts](../../web/src/app/features/repositories/content/composer-upload-dialog.ts) | **Upload package**: the archive, the package it names, **Version** only where it names none |
| [package-version.ts](../../web/src/app/features/packages/package-version.ts), [deprecation-dialog.ts](../../web/src/app/features/packages/deprecation-dialog.ts) | Composer's word: **Mark as abandoned**, **Change abandonment**, **Undo abandonment**; the package to use instead and no message |

## Tests

| Tier | Where | What | Time, data |
|---|---|---|---|
| Kit | [conformance_test.go](../../internal/formats/composer/conformance_test.go), [remote_conformance_test.go](../../internal/formats/composer/remote_conformance_test.go) | `TestR_COMPOSER_001_Conformance` for the classes `local` and `remote`: with the revision's delete, trash and restore cases, the copy and the attestation; the remote's discovery, delivery, held versions, catalogue, probes and documents over the kit's upstream; a remote's archive answered by the integration tier (the kit's upstream bypasses `Host.Serve`); the view's lines and ranges, the exposure (checks 29 and 35) and the README as wiki content (check 15); the merge (`mergeFixture` of [virtual_test.go](../../internal/formats/composer/virtual_test.go)); the setup's templates and guide (check 8) | about 0.3 s, archives under 1 KB |
| Unit | [documents_test.go](../../internal/formats/composer/documents_test.go), [document_text_test.go](../../internal/formats/composer/document_text_test.go), [errors_test.go](../../internal/formats/composer/errors_test.go), [upload_test.go](../../internal/formats/composer/upload_test.go), [deprecate_test.go](../../internal/formats/composer/deprecate_test.go), [delete_test.go](../../internal/formats/composer/delete_test.go) | the renderer's order and split, minified output expanded back, the date rule, gzip, every status's body, the kept `time` in UTC, `abandoned` in every entry and what it cannot carry, a trashed and a deleted version uploaded again | under 1 s |
| Unit, the remote | [remote_test.go](../../internal/formats/composer/remote_test.go), [probe_test.go](../../internal/formats/composer/probe_test.go), [metrics_test.go](../../internal/formats/composer/metrics_test.go), [catalogue_test.go](../../internal/formats/composer/catalogue_test.go), [probe_hint_test.go](../../internal/formats/composer/probe_hint_test.go) | the rewrite over a stub document and its left-out counts and their series leaving with the repository, the tokens and the `~dev` address, a name outside the rule asked of no upstream, the upstream addresses, `shasum` announced and the stored one stated, the fill's row and a moved dev branch, the entry a refresh between the gate and the commit leaves, two tags on one commit decided, recorded and removed each at its own address, the permanent delete and the next fill, an absent document, the filter lists, the upstream's `abandoned`, a promotion, the probe; the search's pinned name, pages and forged cursor, the lookup's display versions, the hint and the facts | under 0.1 s, archives of a few hundred bytes |
| Unit, the advisories | [advisories_test.go](../../internal/formats/composer/advisories_test.go) | the mode, the adapter over two of Drupal's OSV records, four kinds of record rendered and their constraints against the matcher, the key order of Packagist's recorded answer ([testdata](../../internal/formats/composer/testdata/)), the routes over a fake of the data | 0.3 s, records of 2 KB |
| Unit, the view | [view_test.go](../../internal/formats/composer/view_test.go), [exposure_test.go](../../internal/formats/composer/exposure_test.go), [archive_test.go](../../internal/formats/composer/archive/archive_test.go), [facts_test.go](../../internal/formatdata/composer/facts_test.go), [runtimeeol_test.go](../../internal/vuln/runtimeeol/runtimeeol_test.go) | a version described with its README, the range's edges, the README beside `composer.json` and its cut, the extractors, PHP's verdicts | under 0.5 s a package, zips of a few hundred bytes and one of 64 KiB |
| Unit, the virtual | [virtual_test.go](../../internal/formats/composer/virtual_test.go), the kit's merge (`mergeFixture`) | the first member per version over parts in any order, a local over a remote, a cached version over an earlier remote's entry, a held version, a caller who may not fill, the rendered document's `dist` and `filter`, an unnamed `dist` `404`, the filter lists joined | under 0.1 s, parts of a few kilobytes |
| Unit, the setup | [setup_test.go](../../internal/formats/composer/setup_test.go) | every class's snippets, private and public, the token only on curl's standard input, the name `composer-all`, a remote of Drupal keeping Packagist, the guide's CI lines | 0.01 s, strings |
| Web unit | [composer-archive.spec.ts](../../web/src/app/api/composer-archive.spec.ts), [composer-upload-dialog.spec.ts](../../web/src/app/features/repositories/content/composer-upload-dialog.spec.ts), the Composer cases of [package-version.spec.ts](../../web/src/app/features/packages/package-version.spec.ts) and [deprecation-dialog.spec.ts](../../web/src/app/features/packages/deprecation-dialog.spec.ts) | `composer.json` read stored and deflated, at the root and in a folder; the field Version only where it names none; the abandoned banner and the acts | under 1 s, zips of a few hundred bytes |
| Integration | [composerlocal](../../test/integration/composerlocal/) | the routes, the documents with gzip and `304`, the `dist` and the archive, both credentials, the public repository, uploads and their refusals, a version once; `abandoned` set and cleared, delete and restore, the tombstone, a copy and a move ([delete_test.go](../../test/integration/composerlocal/delete_test.go)); the advisories over three seeded records ([advisories_test.go](../../test/integration/composerlocal/advisories_test.go), 2.5 s with a second replica); a version's page, its README and dependents, and an endpoint with a range ([view_test.go](../../test/integration/composerlocal/view_test.go), 4.5 s with the stack) | about 15 s, archives of 300 to 600 bytes |
| Integration | [composervirtual](../../test/integration/composervirtual/) over the counting stub and two locals | the merge and each archive from its member, a caller who may not fill, an upload through the virtual and without a target, a claim that keeps the stub unasked, the root's lists and advisories, a claimed name withheld | 4.1 s measured, archives of a few hundred bytes, two advisory records |
| Integration | [composerremote](../../test/integration/composerremote/) over the counting stub [composerstub](../../test/composerstub/stub.go) | each document asked once per period, the rendered document, an archive once through the API host's `302` to the files host without the credential, a `shasum` mismatch, a delivery rule, a `dist` and a `metadata-url` outside `extraHosts`, a `404` remembered, `500` and `429`, a dropped package, `abandoned`, the filter lists, `require` refused, the permanent delete, a promotion, the purge; the search over two pages and a full name first, a mirror pass, the shadowing check ([catalogue_test.go](../../test/integration/composerremote/catalogue_test.go)) | 6.5 to 8.9 s measured, archives of a few hundred bytes, search pages of two hits |
| Unit, the stub in the cluster | [stub_test.go](../../test/composerstub/stub_test.go) | `NewE2E` behind Services on 443 names its configured hosts without a port, states its package's SHA-1 and answers the archive's address with a `302` to the files host | 0.2 s, an archive of a few hundred bytes |
| e2e, set `composer` | [composer_test.go](../../test/e2e/composer_test.go) | the client pod's release and edge; an upload by curl, a require, the lock's `dist` and SHA-1, `304` on an update, a locked install through `composer-all`; a revoked token; an archive through a signed link and its altered bytes refused ([the Composer tests](e2e.md#the-composer-tests)) | go test about 11 s, the step about 76 s with the client image loaded; archives under 1 KB |

The in-memory port `twin` of [mem_test.go](../../internal/formats/composer/mem_test.go) stands in for PostgreSQL in the kit and the unit
tests. Run the e2e set with `make e2e SET=composer` on a running `make dev-up`; CI runs it as `e2e (composer)` when Composer's own files
change ([e2e-legs.sh](../../.github/scripts/e2e-legs.sh)) and as `format-composer` in lane 3 of the nightly.
