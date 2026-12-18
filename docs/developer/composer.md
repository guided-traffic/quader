# The Composer format

Status: the leaves (package COMPOSER-1 of [composer-plan.md](../projektplan/plans/composer-plan.md)) and the format with its class
`local` (COMPOSER-2) are built: `packages.json`, a package's two metadata documents rendered from rows, the archives and their upload;
COMPOSER-3 added `abandoned`, the delete with the trash can and the tombstone, the restore, copy and move, and the receipt attestation.
The remote (COMPOSER-4, COMPOSER-5), the advisories (COMPOSER-6), the view data
(COMPOSER-7), the virtual (COMPOSER-8), the setup and the screens (COMPOSER-9) and the e2e set (COMPOSER-10) are not. The requirements
are in [spec/formats/composer.md](../spec/formats/composer.md).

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
| [format.go](../../internal/formats/composer/format.go) | The descriptor of the class `local` (R-COMPOSER-001): `protocolBasePath`, the subject `name` of patterns and claims, the ownership check, `FetchLeadFile`, the data port; `Inspect` of an archive, the name rule of patterns (`packageNames`) |
| [routes.go](../../internal/formats/composer/routes.go) | The seven routes of R-COMPOSER-002, each told apart by its path's shape: `packages.json`, `p2/<name>.json` and `~dev.json` (`Computed`), the archive (`Download`) and its `PUT` (`Upload`, local only), a remote's `dist/<name>/<token>.<type>`, the advisories' `POST` and `GET` (`Volatile`); `Classify` |
| [root.go](../../internal/formats/composer/root.go) | `packages.json`: `packages: []`, the absolute `metadata-url`, the member `filter` of [discovery.go](../../internal/formats/composer/discovery.go) (none on a local); the advisories' routes answer `404` until COMPOSER-6 |
| [documents.go](../../internal/formats/composer/documents.go) | A package's documents (R-COMPOSER-005): the core's live versions, filtered, split by stability, rendered from the rows one at a time into the minified list through the rendition cache, once per revision, base URL, endpoint and exposure; `writeDoc`, the answer every document shares |
| [dates.go](../../internal/formats/composer/dates.go) | `Last-Modified` per replica, a second after the previous different bytes of a document (Q-COMPOSER-4); `If-None-Match` before `If-Modified-Since`; whether a request takes gzip |
| [dist.go](../../internal/formats/composer/dist.go) | A local's `dist`: the archive's address, `zip`, the SHA-1 as `reference` and `shasum` (R-COMPOSER-006); the remote's archive route answers `404` until COMPOSER-4. The archive's route declares `ClientDigest` in [routes.go](../../internal/formats/composer/routes.go), so a signed link may serve it (R-STOR-071) |
| [handlers_local.go](../../internal/formats/composer/handlers_local.go) | An archive as stored, `private, max-age=31536000, immutable` |
| [upload.go](../../internal/formats/composer/upload.go) | The upload by `PUT` and the raw deploy (R-COMPOSER-009): the path's name and version, `deploy` and the ownership check before the body is read, the archive spooled and its `composer.json` read and checked (R-COMPOSER-010), name and version against the path, `admit` and `admitVersion` (a version once, a trashed version and the tombstone of a deleted one, R-COMPOSER-011), the bound of 20,000 versions, the shadowing check of a first version; a raw path that is no archive's answers `422` naming the path |
| [hooks.go](../../internal/formats/composer/hooks.go) | `OnCommit`: the package locked, the admission and the bound again, the claim, the package version, the properties, the version row, `package.published` |
| [delete.go](../../internal/formats/composer/delete.go) | `LockRemoval`, `OnItemsRemoved` and `OnItemsRestored` (R-COMPOSER-013): the packages locked in name order, the row `trashed` (the trash can) or `deleted` (a delete, a purge, a move away: the tombstone), back to `live` at a restore, the package's revision |
| [copy.go](../../internal/formats/composer/copy.go) | `OnItemsCopied`: the archive the lead, its SHA-256 against the source's row, the target's `admitVersion`, the bound, the claim, the source's row with its entry and dates (Q-COMPOSER-35), `package.published` with `copiedFrom` |
| [deprecate.go](../../internal/formats/composer/deprecate.go) | `Deprecator` and `DeprecationFinder` with the subject `package` (R-COMPOSER-012): what `abandoned` can carry, `deploy` on the package, the row of `composer_abandoned`, `package.metadata_changed`, the revision; the package list's filter |
| [filter.go](../../internal/formats/composer/filter.go) | `readable`, the one filter of every list: the endpoint's and the delivery rules' view and the caller's read of each version's archive |
| [errors.go](../../internal/formats/composer/errors.go) | `{"error", "code"}` as `application/json`, the shape `npm` (R-COMPOSER-008); the absent package's `404` without a body; `composer_archive_mismatch`, `composer_version_exists`, `composer_too_many_versions` |
| [store.go](../../internal/formats/composer/store.go) | The data port `Store`, implemented by [formatdata/composer](../../internal/formatdata/composer/store.go) over [composer.sql](../../internal/meta/postgres/queries/composer.sql); the documents' read streams through `q.ComposerEntriesSQL`; its row types in [rows](../../internal/formats/composer/rows/rows.go) |
| [view.go](../../internal/formats/composer/view.go) | The version screens' order by the sort key, the stored versions, the deprecation of an abandoned package's versions; the view data is COMPOSER-7's |
| [signatures.go](../../internal/formats/composer/signatures.go), [bastion.go](../../internal/formats/composer/bastion.go) | No signature, the receipt attestation of every archive under its name and version (R-COMPOSER-028); the Bastion's facts: the shape `npm` and the advisories' `POST` as a read with a body |
| [composertest](../../internal/formats/composer/composertest/composertest.go) | A deterministic archive of a few hundred bytes for the tests of the format and of the integration tier |

The leaves: [names](../../internal/formats/composer/names/names.go) (Composer's name rule), [semver](../../internal/formats/composer/semver/version.go)
(versions, constraints, stability and the sort key `Key`, whose byte order is Composer's order), [minify](../../internal/formats/composer/minify/minify.go)
(the minifier and the expander), [archive](../../internal/formats/composer/archive/archive.go) (`composer.json` in the zip) and
[entry](../../internal/formats/composer/entry/entry.go) (the entry and its check).

The migration [00312_composer.sql](../../internal/meta/postgres/migrations/00312_composer.sql) holds the versions:

| Column | What it holds |
|---|---|
| `repo_id`, `name`, `version_normalized` | the key: a version once per repository, the name in lower case, the normalized version, so `1.2.0` and `v1.2.0` meet one row |
| `version` | the version as uploaded, the archive's path |
| `sort_key` | `semver.Key`: the documents list `ORDER BY sort_key DESC` |
| `sha1`, `sha256` | the archive's digests: the `dist`'s `reference` and `shasum`, and the repeat's comparison |
| `entry` | the members of `composer.json` the documents keep (Q-COMPOSER-15), `time` in UTC |
| `published_at`, `changed_at` | the second the upload was stored, the entry's `published-time` |
| `state`, `removed_at` | `live`; `trashed` while the archive is in the trash can, `deleted` (the tombstone that keeps `sha256`) after a delete, a purge or a move away |

The migration [00314_composer_abandoned.sql](../../internal/meta/postgres/migrations/00314_composer_abandoned.sql) holds the abandoned
packages, one row per package: `repo_id`, `name`, `replacement` (the package to use instead, or none for `true`), `abandoned_by` and
`abandoned_at`.

Both tables are kept, not purged, when a retired well-known upstream's repository is removed (`kept` of
[conventions_test.go](../../test/integration/conventions/conventions_test.go)): only a local holds rows until the remote stores versions
(COMPOSER-4).

A document's bytes and its date:

| Request | Answer |
|---|---|
| the first read of a revision | rendered from the rows, cached as identity and gzip (`RenditionKey` with `Encoding`), dated now |
| the same bytes again on this replica | the cached rendition, the same `Last-Modified` and weak `ETag` |
| a change within the same second | a date one second after the previous different bytes |
| `If-Modified-Since` at or after the date, or a matching `If-None-Match` | `304` |

## Tests

| Tier | Where | What | Time, data |
|---|---|---|---|
| Kit | [conformance_test.go](../../internal/formats/composer/conformance_test.go) | `TestR_COMPOSER_001_Conformance` for the class `local`: with the revision's delete, trash and restore cases, the copy and the attestation; the checks of the remote, the virtual and the screens are skipped with their package | about 0.3 s, archives under 1 KB |
| Unit | [documents_test.go](../../internal/formats/composer/documents_test.go), [errors_test.go](../../internal/formats/composer/errors_test.go), [upload_test.go](../../internal/formats/composer/upload_test.go), [deprecate_test.go](../../internal/formats/composer/deprecate_test.go), [delete_test.go](../../internal/formats/composer/delete_test.go) | the renderer's order and split, minified output expanded back, the date rule, gzip, every status's body, the kept `time` in UTC, `abandoned` in every entry and what it cannot carry, a trashed and a deleted version uploaded again | under 1 s |
| Integration | [composerlocal](../../test/integration/composerlocal/) | the routes, the documents with gzip and `304`, the `dist` and the archive, both credentials, the public repository, uploads and their refusals, a version once; `abandoned` set and cleared, delete and restore, the tombstone, a copy and a move ([delete_test.go](../../test/integration/composerlocal/delete_test.go)) | about 7 s, archives of 300 to 400 bytes |

The in-memory port `twin` of [mem_test.go](../../internal/formats/composer/mem_test.go) stands in for PostgreSQL in the kit and the unit
tests. Composer itself runs nowhere yet: the e2e set `composer` is COMPOSER-10's, and until then a change of the format's files renders
its screens as a format without a leg does ([e2e-legs.sh](../../.github/scripts/e2e-legs.sh) rule 3).
