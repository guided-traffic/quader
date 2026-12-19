# The pub format

Status: the Bastion's error shape `pub` (package PUB-1 of [pub-plan.md](../projektplan/plans/pub-plan.md)), the leaves (PUB-2, PUB-3) and
the format with its class `local` (PUB-4) are built: the listing, the archives, the errors, the credentials and the three requests of
`dart pub publish`. The deploy by path, retraction, discontinuation, delete, restore and copy, the remote, the virtual, the advisories and
view data, the screens and the e2e set come with PUB-5 to PUB-11. The requirements are in
[spec/formats/pub.md](../spec/formats/pub.md).

## The local class

```mermaid
flowchart LR
  new["GET api/packages/versions/new"] --> n["publish.go handleNew<br/>the upload's address"]
  up["POST api/packages/versions/upload<br/>multipart, part file"] --> p["publish.go<br/>spool, archive.Read, deploy, admissible,<br/>ownership, shadowing"]
  p -- "Commit" --> hook["hooks.go OnCommit<br/>package locked by its fold, admissible again"]
  hook --> rows[("pub_packages<br/>pub_versions")]
  fin["GET api/packages/versions/finalize/&lt;n&gt;/&lt;v&gt;"] --> f["publish.go handleFinalize"]
  rows --> l["handlers_local.go, listing.go<br/>the listing rendered from the rows"]
  l --> filter["filter.go<br/>readable"]
  l --> v["version.go<br/>a version's object of the listing"]
  arc["GET packages/&lt;n&gt;/versions/&lt;v&gt;.tar.gz"] --> items[("items")]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/pub/format.go) | The descriptor of the class `local` (R-PUB-001): `FetchLeadFile`, the name rule of patterns, the properties `pub.name`, `pub.version`, `pub.sdk`, `pub.flutter`; `Inspect` of an archive that reaches the repository by its path |
| [routes.go](../../internal/formats/pub/routes.go) | The seven routes of R-PUB-002, each with its own matcher; the listing `Metadata` for every class (Q-PUB-39), the three of a publish on the class `local`; `Classify`, an archive content, a listing the package's document |
| [listing.go](../../internal/formats/pub/listing.go) | `renderListing` in the specification's order (R-PUB-007), `latest` by `pubver.Primary`, `writeDoc` with the strong `ETag` of the bytes, `304` and `Cache-Control` (Q-PUB-40); the remote's rewrite (PUB-6) and the virtual's merge (PUB-9) call it |
| [handlers_local.go](../../internal/formats/pub/handlers_local.go) | The listing, a version's document and the advisories' `404` of a local repository: the read decided, the platform's live versions through `readable`, joined with the format's rows |
| [version.go](../../internal/formats/pub/version.go) | A version's object cut from the listing the caller reads (R-PUB-008, Q-PUB-16) |
| [archive_route.go](../../internal/formats/pub/archive_route.go) | The archive through `Items().Serve`, immutable; the route declares `ClientDigest.Checks` (R-STOR-071) |
| [publish.go](../../internal/formats/pub/publish.go) | `versions/new`, the upload and the finalize (R-PUB-009): the form read within its bounds, the archive spooled and read by `archive`, `deploy` on the name, `admissible` (the spelling, a version once, an equal version, the trash, the tombstone's 90 days; R-PUB-003, R-PUB-010), the ownership and shadowing checks of a first version, the commit |
| [hooks.go](../../internal/formats/pub/hooks.go) | `OnCommit`: the package locked by its folded name, `admissible` again, the version linked to its archive, the revision, the properties, the version's row with the pubspec, README, CHANGELOG and license, `package.published` |
| [filter.go](../../internal/formats/pub/filter.go) | `readable`, the one filter of every list: the endpoint's exposure and the repository's delivery rules, then the read of each version's archive |
| [errors.go](../../internal/formats/pub/errors.go) | Every refusal as pub's JSON, the upload's as XML, the challenge `Bearer realm="pub"` on `401` and `403` with the sentence, the `406` of another API version (R-PUB-005, Q-PUB-38) |
| [store.go](../../internal/formats/pub/store.go) | The data port `Store`, implemented by [formatdata/pub](../../internal/formatdata/pub/store.go) over [pub.sql](../../internal/meta/postgres/queries/pub.sql); its row types in [rows](../../internal/formats/pub/rows/rows.go) |
| [view.go](../../internal/formats/pub/view.go) | The version screens' order by `pubver`; the view's facts are PUB-8's |
| [signatures.go](../../internal/formats/pub/signatures.go), [bastion.go](../../internal/formats/pub/bastion.go) | No signature (Q-PUB-31); the Bastion's facts, the error shape `pub` |
| [pubtest](../../internal/formats/pub/pubtest/pubtest.go) | A deterministic archive of about a kilobyte as `dart pub publish` packs one, and the upload's form, for the tests of the format and of the integration tier |

The migration [00319_pub.sql](../../internal/meta/postgres/migrations/00319_pub.sql) holds two tables:

| Table | Column | What it holds |
|---|---|---|
| `pub_packages` | `repo_id`, `name_fold` | the key: one spelling per name in a repository, ignoring case (R-PUB-003) |
| | `name` | the spelling held |
| | `discontinued`, `replaced_by`, `discontinued_at` | the package's discontinuation (R-PUB-012, written by PUB-5) |
| `pub_versions` | `repo_id`, `name_fold`, `version_canon` | the key: one version per value in pub's equality (`1.0.0-01` is `1.0.0-1`) |
| | `version`, `sort_key` | the version as written; its place in pub's order, by which the listing is read |
| | `sha256`, `size` | the archive's checksum, the listing's `archive_sha256` |
| | `pubspec` | the pubspec as JSON, the bytes the listing writes: `text`, not `jsonb`, which would reorder its keys |
| | `sdk`, `flutter` | the constraints of `environment`, for the properties and the screens |
| | `readme`, `changelog`, `license` with their names, sizes and cut marks | the three files at the archive's root, each cut at 512 KiB (Q-PUB-34), for the version's page (PUB-8, PUB-10) |
| | `retracted`, `retract_reason` | the version's retraction (R-PUB-012, written by PUB-5) |
| | `published_at` | the commit's time, the listing's `published` |
| | `state`, `removed_at` | `live`, `trashed` or `deleted`: a deleted version stays a tombstone that keeps its `sha256` for 90 days (R-PUB-010) |

`pub_versions` cascades from `pub_packages`, which `upstream_repository_purge` names; the migration recreates the function.

A listing joins two sources: the platform's live versions of the name, which `readable` filters, and the format's rows. A row that is live
while the platform no longer holds its archive (removed by a path, before PUB-5's delete writes the tombstone) is left out of the listing
and counts as a tombstone of unknown age at the next publish.

## Tests

| Tier | Where | Seconds | Data |
|---|---|---|---|
| Unit, the leaves | `TestR_PUB_003_*`, `TestR_PUB_004_*` in `names`, `pubver`, `pubspec`, `archive` | under 2 | archives of about a kilobyte in `testdata` |
| Unit and kit, the format | [internal/formats/pub](../../internal/formats/pub): the kit (`TestR_PUB_001_Conformance`) over an in-memory twin of the data port ([mem_test.go](../../internal/formats/pub/mem_test.go)); the errors and the `406` ([errors_test.go](../../internal/formats/pub/errors_test.go)); the listing byte for byte, `latest`, `304`, a hidden version, a version's document ([listing_test.go](../../internal/formats/pub/listing_test.go)); a version once and the name's spelling ([publish_test.go](../../internal/formats/pub/publish_test.go)) | under 1, most of it the kit | `pubtest` archives of about a kilobyte |
| Integration | [test/integration/publocal](../../test/integration/publocal): the routes and the paths that are none, `dart pub publish`'s three requests, the listing byte for byte with a retraction and a discontinuation and `304`, a version's document, the archive with a range, its digest and a signed link, the errors with the challenge and the `406`, a personal, a service-account and a CI token, an anonymous read of a public repository | about 5 for the area, of which about 4 the cases | archives of about a kilobyte |

Run the integration area with `make integration-run ARGS="./test/integration/publocal/"`. The format has no e2e leg yet (R-PUB-027,
PUB-11): a change of its files runs npm's reference leg as shared code and renders its screens, of which it has none yet.
