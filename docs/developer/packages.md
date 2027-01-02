# The package screens' API: read model, README, client setup

R-API-029 (packages, versions, README) and R-API-030 (client setup snippets) are the API behind the package list, the package page, the install panel and
the client setup page of the admin UI ([web-ui.md](web-ui.md#package-screens-and-client-setup)). The contract is the block `M2 packages` of
[api/openapi.yaml](../../api/openapi.yaml); the handlers are [packages_api.go](../../internal/api/v1/packages_api.go) and
[setup_snippets.go](../../internal/api/v1/setup_snippets.go). The decisions are Q-API-164 to Q-API-168 and Q-UI-75 to Q-UI-77 in
[api-and-ui.md](../spec/api-and-ui.md).

## What has to be in your head first

- **A package of the API is a format and a normalized name, across repositories.** The generic rows are per repository (`packages (repo_id, name)`); the
  view aggregates them. Its id is derived, not stored (`view.ID`, Q-API-164).
- **Every aggregate counts only what the caller may read, and the filter is in the statement that counts** (Q-API-165). The decision point classifies each
  repository for the request; the statements take the result as arrays.
- **The core knows no format.** What the generic rows do not hold (description, keywords, licenses, metadata, README) and the order of versions come from the
  format's `ViewAdapter` over its data port (Q-API-166). The order is also stored: every version row carries the format's sort key
  (`ViewAdapter.SortKey`, bytewise the order of `Compare`) and its pre-release answer (`ViewAdapter.Prerelease`, Q-API-433), which the host's package writer writes, so that
  PostgreSQL orders the versions by an index ([Q-API-429](../spec/api-and-ui.md#q-api-429--the-order-of-a-formats-versions-is-a-sort-key-stored-with-every-version-row)).
  Both columns are `NOT NULL`: the writer refuses a version without its key
  ([Q-API-430](../spec/api-and-ui.md#q-api-430--every-version-row-carries-its-sort-key)).
- **The server never builds an address from the `Host` of a request**, and never puts a token into a snippet (Q-API-168).
- **A hidden thing and a missing thing look the same**: `404`, the same problem body.

## Files

| Path | Responsibility |
|---|---|
| [internal/api/v1/packages_api.go](../../internal/api/v1/packages_api.go) | The seven handlers; `PackageServices`; the request's scope (`packageScope`); `writeTagged`; the download URL; `GetClientSetup` and `publishTarget` |
| [internal/api/v1/setup_snippets.go](../../internal/api/v1/setup_snippets.go) | Runs a format's `SetupTemplate`s: the credential modes, the package substitution, `shellQuote`, the snippet ids, the token-shape check |
| [internal/api/v1/setup_upstream.go](../../internal/api/v1/setup_upstream.go) | `SetupData.UpstreamOn` for a format whose templates or guide name it: the format's preset repositories of the project upstream that are on and that the snippets' client may read (the reader with a credential, an anonymous caller without), none at a Bastion (formats/conda.md Q-CONDA-73) |
| [internal/packages/view/](../../internal/packages/view) | The read model (domain layer): `Service` (`Scope`, `List`, `Package`, `Versions`, `Version`, `ReadmeOf`), `Topology` (the repositories by database ID, which virtual repository contains which, the name of an ID), `ID`/`ParseID`, the `Adapter` interface and the value types |
| [internal/packages/readme/](../../internal/packages/readme) | The README renderer: goldmark, bluemonday, the finishing pass, `HeadingSlug`, `Version`, `PolicyHash` |
| [internal/legaltext/](../../internal/legaltext) | The imprint and the privacy notice (R-UI-225): `Build` renders each text once over a renderer the caller hands in, `Pages.For` chooses a locale's text or the other language's; standard library only, shared by the main installation ([wire_legal.go](../../internal/app/wire_legal.go), [legal_api.go](../../internal/api/v1/legal_api.go)) and the Bastion ([internal/bastion/legal](../../internal/bastion/legal)) |
| [internal/authz/visible.go](../../internal/authz/visible.go) | `ReadScoper`, `ReadScope`, `ReadShape` (`ReadAll`, `ReadNone`, `ReadRows`): the classification of a repository for a listing |
| [internal/formats/view.go](../../internal/formats/view.go) | The contract: `ViewAdapter`, `ViewVersion`, `ViewFields`, `ViewData`, `ViewFind`, `DataPorts`, `Base.View()`, and `StoredQuery`/`Stored` (the stored versions and tags of one package in one repository, for the exposure check; `ViewAdapter.Stored`) |
| [internal/formathost/view.go](../../internal/formathost/view.go) | `NewViewAdapters`: bridges the registered formats' adapters to `view.Adapters` (the domain package imports no format) |
| [internal/formats/npm/view.go](../../internal/formats/npm/view.go), [internal/formatdata/npm/view.go](../../internal/formatdata/npm/view.go) | npm's adapter and its reads ([npm.md](npm.md#the-package-view)) |
| [internal/meta/postgres/queries/package_view.sql](../../internal/meta/postgres/queries/package_view.sql), [npm_view.sql](../../internal/meta/postgres/queries/npm_view.sql) | The statements |
| [internal/config/ui.go](../../internal/config/ui.go) | `ui.readme.*` and `ui.client_setup.*` ([configuration.md](configuration.md)) |
| [internal/app/wire_packages.go](../../internal/app/wire_packages.go) | The step `packages-api` (`wirePackagesAPI`, a role with a listener): the view over the registered adapters, the engine as classifier, the renderer with the operator's origins. A part that cannot be built (the renderer under `ui.readme.*`) stops the start-up; the operations are never served as `503` by a replica that is ready (Q-ARCH-230). `requireServing` names the package services |

## The request path of a list

1. `ParseList` reads the filters, the sort and the cursor; an unknown parameter is `400`, an unknown sort `422`, a cursor of other filters `400 invalid_cursor`.
2. `packageScope`: the anonymous gate (401 while no `public` level opens anything), the snapshot of the repositories (`Reader.List`) for the `Topology`, the request's
   index (`requestHolder`, so every question of the request is answered on one index), `ReadScopeOn` for the physical repositories (no addressed repository: a
   listing across repositories decides each on its own, Q-AUTHZ-168), `Readable` for the
   virtual ones, then `view.Service.Scope`.
3. `Scope` takes the repositories that are `ReadAll` and have no include or exclude patterns (`Repository.Restricts`, R-REPO-005) as a list of repository IDs (`Topology.Physical` is keyed by ID; the statements compare `packages.repo_id`, see [Repositories as IDs in the statements](vulnerabilities.md#repositories-as-ids-in-the-statements-r-vuln-028)). Every other repository that is not `ReadNone` gets its compiled decision (`compiledRows`: `authz.RowCompiler.CompileRows` for `ReadRows`, everything for `ReadAll`, and the repository's patterns as one more factor, `Topology.NameRegexps`), passed to every statement as the JSON `readable` that `readable_packages` (per package) or `row_readable` (per version, a filter with a version expression) applies (Q-API-489); a statement of one package of one repository takes the holder's filter only when it is versioned, else `Scope.packageRead` reads the package whole or not at all: the patterns, what an examination withholds (Q-CUR-123680), the claims and the read scope decide its name. Only where that fails (the forms of Q-API-489 left to Go) it reads their version triples (`PackageViewCandidates`, which returns `repo_id`,
   at most 200 000, narrowed by format and name prefix), keeps the ones the repository's patterns admit (`Topology.Admits`) and the caller may read (`ReadScope.MayRead` with `Topology.Name(id)`, a map lookup; skipped for a `ReadAll` repository) as `repositoryId US name US version` strings (`rowKey`).
   What the caller may not see of a remote it does not manage joins the decision here: the versions examinations withhold (`withhold`,
   Q-CUR-283) and the names global claims refuse (`refuse`, [claimed.go](../../internal/packages/view/claimed.go), Q-REPO-18850:
   `Routing.RefusedNames` states them as factors, `PackageViewStoresRefused` says which remotes store any).
4. `Service.List` asks the adapters for the versions that match `q` (`FindRanked` of `view.Ranker`, which the host's bridge answers with the format's
   `formats.ViewRanker` where it has one and rank 0 otherwise, R-ANS-057) and `keyword` (`Find`) and for the withheld versions (`Withheld`); a format
   with a `formats.ViewWikiFinder` also names the versions whose wiki text holds `q` (`findWiki`: at most `maxMatches`, one `PackageViewVersionsByID`
   for their triples, kept only where `Scope.MayReadWiki` allows, rank `WikiRank` −1, Q-API-568); then it runs
   `PackageViewList`: the CTE `vis` holds the versions that are live, not withheld, in the scope and inside the filters (a text `q` first
   takes the packages whose name or display name holds it or has a word like it, through `packages_name_trgm` (00214), and those of the
   versions the format matched, so `vis` reads the matching packages' versions only, [search.md](search.md#the-package-searches); the filter `namespace` is
   the name prefix the format's `catalog.NamespaceRule` makes, R-UI-220), one cheap row each; `qr` zips the matched ids with their ranks; `grouped`
   counts and dates them per format and name and computes `relevance` (5000 to 1000 by the name's rung of the ladder, equal, prefix, word
   start, part, similar; plus the best rank that is not negative; a package found only by its wiki text has the rank −1) and, only while
   `signed` is asked, the latest version by the stored key; `page` keeps a package whose latest version carries a verified signature (the
   badge's rule of R-SIG-009 in SQL) when `signed` is asked, applies the keyset condition and the order of the sort (`relevance`: the
   highest first) and the limit; `dl` sums the downloads of the
   page's packages alone (the lead file or any file of a visible version by a join with `item_download_stats`; the document of an OCI version from the
   package's downloaded files, each counted once per visible version or tag that holds its bytes). Names are compared with collation `C`.
   In the order of the name without a filter that needs every package's versions (`walks`: no `q`, `keyword`, `deprecated`, `signed`,
   `dependsOn`, `createdFrom`, `createdTo`, name prefix or `name`; H-1683) the statement first walks `packages_name_bytes` (00162) from the cursor in
   the direction of the sort (`walk`, one branch per direction): the names of at most `limit + 1` packages of the repositories the scope, the
   filters and the formats leave (`walk_repos`), each with a visible version by the rule of `vis`, checked per package row (an `EXISTS` with
   `OFFSET 0`). `vis` then holds the versions of those names alone (`= ANY(ARRAY(SELECT … FROM walk))`, an index condition; written as `IN`
   the planner walked the whole index and filtered it), a superset of the page that `page` cuts to it, so the counts and times are those of
   the page's packages. The service plans the statement for its values while the walk is asked or packages are named (`exact_name`,
   `names` of the filter `name`).
   Every other sort and filter aggregates every visible version of the scope.
5. For the packages of the page it reads the candidates of their latest version (`PackageViewLatest`, Q-API-429): per package row its highest visible release
   by the stored sort key, its highest pre-release when it has no visible release, and a remote OCI repository's highest tag that is no pre-release and its
   highest pre-release tag (the generated column `tag_prerelease`, migration 00126, Q-API-435), each the first visible entry of an index
   (`package_versions_latest_release`, `package_versions_latest_prerelease`, `remote_cache_entries_tag_latest_release`,
   `remote_cache_entries_tag_latest_prerelease`; the package rows themselves by their names in `packages_repo_id_name_key`), and the newest visible version the format does not rank, by its time, of the version rows and of a
   remote's tags (`package_versions_unranked`, `remote_cache_entries_tag_unranked`, Q-API-431). `latestOf` takes the latest among them: a release before a
   pre-release before an unranked version, the adapter's order within the first two, the time within the third; it names the
   repositories whose rows gave a candidate. A format that names its latest itself (`view.LatestNamer`, the bridge's answer from
   `formats.ViewLatestNamer`, ADR-370; Hugging Face's commit of `main`) is asked once for the page's picks of that format, and
   `namedLatest` ([latest.go](../../internal/packages/view/latest.go)) reads the rows of every named version in one `PackageViewVersions`
   through the scope and takes the first the caller may read in the picked row. Then it asks the adapter for the description and
   keywords of the chosen version. `NewestOf`, the version a package's page opens on, takes the same step.
6. On an installation that verifies signatures the API reads the badge of the page's latest versions in one statement (`PackageViewVerified`,
   `addVerifiedBadges`): `signature` of an entry is `verified_internal` or `verified_public`, absent otherwise.

The page of a name (`GET /api/v1/packages/namespace`, [namespace_api.go](../../internal/api/v1/namespace_api.go), R-UI-220) reads the format's
`catalog.NamespaceRule`, and for a reader of a repository's configuration (`configScope`) the active local repositories of the format with
their package ownership, whether a first publish claims, and the claims that cover the namespace's prefix (`repository.Service.ClaimsWithin`,
one statement, `ListClaimsWithin`): the manual ones (`ClaimPattern.Within` says all or some) and the number of the automatic ones, which the
database counts. Its packages are the list with the filter `namespace`.

The documentation searched across collections (`GET /api/v1/search/documentation` and the suggestions' kind `documentation`,
[docs_search_api.go](../../internal/api/v1/docs_search_api.go), R-ANS-058) starts at the index of the entries: the versions with a matching
entry in the scope's repositories (`AnsibleDocsCandidates` through `ansible_doc_entries_search`, the data port's `DocCandidates`, at most
20,000), the newest version of each of their package rows (`view.Service.NewestOf`: `PackageViewLatestOfPackages`, each row by its key, and
`latestOf`, the version the package's page opens on), kept where it is a candidate and `Scope.MayReadWiki` allows it, then one statement over
their entries (`AnsibleDocsSearch` through `SearchDocs`). A page with room runs the same statements once more for the names with a word like the text
(`similarDocs`, Q-ANS-20240). `querybudget`'s `TestR_ANS_058_TheDocumentationSearchCostsAFixedNumberOfStatements`
holds the count, `search`'s `TestR_ANS_057_R_ANS_058_TheSearchOfCollectionsAndOfTheirDocumentationUsesItsIndexes` the indexes.

The find of collections (`AnsibleViewFind`, R-ANS-057) reads the index `ansible_collection_versions_search` on the stored vector `search`
(migration 00172: folded words, `CollectionSearch`, Q-HA-511) first, in a `MATERIALIZED` step, and joins the matches to the repositories
asked. The roles a remote read (`AnsibleRoleViewFind`, R-ANS-056) follow with the rows the limit leaves, by the same rule over owner and
name, tags and description; they have no index and read each role's stored vector (`RoleSearch`), since a remote holds only the roles a
client looked up. A role's display name `<owner>.<name>` is matched by the list's substring and counts for the relevance like the
name (`PackageViewList`).

**Measured once** (2026-11-26, `TestMeasureTheSearchOfCollections` in `querybudget`, run with `QUADER_TEST_MEASURE_FIND=1`; tiny rows, one
version per collection):

| Collections | Find, a word of 1 % | Find, a word of every row | List without a text | List, 1 % | List, every row | Package suggestions |
|---|---|---|---|---|---|---|
| 1,000 | 0.4 ms | 14 ms | 21 ms | 24 ms | 88 ms | 13 ms |
| 10,000 | 2.5 ms | 153 ms | 45 ms | 55 ms | 156 ms | 23 ms |
| 50,000 | 8.1 ms (447 ms with the vector built per row) | 391 ms | 132 ms | 150 ms | 717 ms | 75 ms |

The documentation with 200,000 entries of 2,000 collections among 50,000: the candidates 4.5 ms (a word of 200 entries, bitmap scan of
`ansible_doc_entries_search`) and 31 ms (a word of every entry); the list 22 ms; the suggestions 31 ms (`do`), 41 ms (`doc`), 44 ms (`docker`),
350 to 370 ms for a word of every entry (H-2157). The first build read the newest version of every collection and every entry of those with
documentation: 770 ms. The package suggestions' 75 ms with 50,000 collections and the list without a text were not changed here; their
causes were read and removed on 2026-11-28 ([below](#the-package-list-and-the-suggestions-with-50000-packages-h-1683-measured)).

Every transaction of the service runs with the server's JIT compilation off (`Service.read`, Q-API-428).

The version list (`Service.Versions`, [Q-API-417](../spec/api-and-ui.md#q-api-417--the-version-list-of-a-package-is-read-a-page-at-a-time-by-a-keyset-query-in-the-order-of-publication))
first reads the packages of the name in the scope's repositories (`PackageViewHolders`). For a package that one repository holds, in the order of
publication, `keysetPage` reads a page by keyset: `PackageViewVersionPageDesc`/`Asc` over `package_versions` (index `package_versions_listing`) and, for a
remote repository, `PackageViewTagPageDesc`/`Asc` over its OCI tag entries (index `remote_cache_entries_tag_time`, Q-OCI-267); the two ordered lists of a
batch are merged, the pre-release filter (the format's rule; for a format that declares `catalog.Facts.PrereleaseFlag` the stored flag, read once per list by `PackageViewFlaggedVersions` in `prereleaseOf` of [prerelease.go](../../internal/packages/view/prerelease.go), Q-ARCH-1507) is applied in the service and the next batch starts after the last version read until the
page holds `limit + 1`. The cursor is `[publishedAt, version]`: the version's creation time and its name, compared bytewise, the statements' order. A
package several repositories hold, in the order of publication, goes through `sortedPage`: every visible version's name and creation time
(`PackageViewVersionNames`), grouped, filtered and sorted in the service (H-1683). The order of the format's versions (`sort=-version`, the default,
and `version`) goes through the `walk` of [order.go](../../internal/packages/view/order.go) (`orderPage`), in two parts (Q-API-431): the versions the
format ranks (a key of the class `versionkey.Version`) by their key, then those it does not rank (`NotVersion`, an OCI tag such as `latest`) newest
first by their time; oldest first the other way round. The first part, for one holder or several (Q-API-429): `PackageViewVersionKeyDesc`/`Asc` over `package_versions` (index `package_versions_by_key`) and, for
a remote repository, `PackageViewTagKeyDesc`/`Asc` over its tag entries (index `remote_cache_entries_tag_key`), at least 64 versions of each holder after the
cursor's key, merged by the key (`keyBatch`: a version two holders hold has one key, so its rows meet and it is taken once; the first `n` distinct versions
of the merge are complete); the statements read keys of the class `Version` alone. The second part: for one holder a keyset on the time and the
version, `PackageViewVersionUnrankedDesc`/`Asc` (index `package_versions_unranked`) and `PackageViewTagUnrankedDesc`/`Asc` (index
`remote_cache_entries_tag_unranked`), merged as `keysetPage` merges (`unrankedRows`); for several holders every unranked visible version of the package
(`PackageViewUnrankedNames`), each by its oldest row, sorted in the service (`loadUnranked`, H-1901). The cursor of the first part is `[version]`, its key
`Adapter.SortKey(version)`, the bytes the rows store; that of the second `[publishedAt, version]` (`orderKey`, from `VersionSummary.Unranked`). A version's `publishedAt` is its
oldest visible row's in every order. Either way `PackageViewVersions` then reads the rows of the
page's versions alone, by the holders' package ids and the versions, with sizes and downloads. Each row carries the downloads and the `last_download_at` of the items that are a fetch of the version by its format's rule
(`Descriptor.VersionFetch`: the lead file, any file of the version, or an image's manifest by tag and by digest), read from `item_download_stats` in a
lateral subquery of `PackageViewVersions`; a version's `DownloadCount` sums its rows and its `LastDownloadedAt` is the latest of them (`versionGroup.lastDownload`,
R-API-065, [Q-API-295](../spec/api-and-ui.md#q-api-295--a-versions-last-download-and-its-downloads-are-the-fetches-of-it-by-the-formats-rule-read-with-the-version-rows)).
The details (`Service.Version`) read the visible rows of the one version (`oneVersion`: the holders, then `PackageViewVersions` for that version), take the
oldest copy as the primary one, ask the adapter for summary and details, and read the files of the primary version; the visible set of versions the adapter
may ask about (npm's dist-tags) is read only when it asks. `ReadmeOf` asks for details and README. Where the format names the primary copy's content
(`ContentKey`) and the copy is `Incomplete` or holds a README the caller may not read (`lacks`), both ask the other copies whose wiki the caller may
read, oldest first, in one `Describe`, and take the first of the same content that gives what is lacking (`lenderCopy`, `firstLender`); the details fill
from it what the primary lacks (`fillFromCopy`), the README answer links that copy's files (Q-UI-2411, Q-UI-2413). Every version handed to an adapter is
built by `Topology.Version` with its repository's ID and class, which a format reads its rows by (Cargo's yank, a local model's `main`). The repositories of a version are the physical
repositories that hold it plus the virtual repositories that contain one of them, that the caller may read and whose route asks that member for the name
(`Through` of [claimed.go](../../internal/packages/view/claimed.go) over the routing's `RoutedMembers`, which the finding's page of the
vulnerability report asks too), local first. Each entry
carries the marks of its own copy (`holderEntries`): a format with the hook `ViewHolderMarks` (`formats.ViewHolderMarker`) is asked once
with every visible row, not only the primary one, and a virtual repository's entry carries its members' marks (Terraform's
`unencryptedSource`, Q-UI-2184).

A version's `state` (`include=state`) is a member of its metadata (ClamAV), or follows its copies for a format with the hook `ViewCurrent`
(`formats.ViewCurrenter`, CRAN): `fillCurrent` of [current.go](../../internal/packages/view/current.go) asks the hook once per page which
version each remote's stored index lists as current, reads the highest version of each local repository in one statement, and derives
`current`, `archived` or none from the copies of each version; a list narrowed to a virtual repository reads the member that answers it
alone (`answering`, Q-CRAN-120).

## Who depends on a package

R-API-086, Q-API-455 to Q-API-459, Q-API-490, Q-UI-1709, ADR-333. The rows are kept in `package_dependencies` (migration 00139,
[database.md](database.md#who-depends-on-what-00139)); the read and the filter are the view's, the reading of a range is the format's.

| Path | Responsibility |
|---|---|
| [internal/formats/dependencies.go](../../internal/formats/dependencies.go) | `DependencyRanges`, the optional interface by which a format declares that its versions name dependencies and reads a range as its client does (`RangeHolds`: `RangeHolds`, `RangeOutside`, `RangeUnknown`); the implementations are the `dependencies.go` of the formats with **Dependency ranges** in [format-capabilities.md](format-capabilities.md#packages-and-versions), below [internal/formats](../../internal/formats) |
| [internal/packages/dependents/](../../internal/packages/dependents) | `Dependency`, `Put` (marks a version read by the extractor's version `Reader`, 3 since a name of up to 1,024 bytes, `MaxName`, is kept, then replaces its rows), `PutFrom` (the same, reading a `Source` after the mark), `VersionOfItem`, and `Fill`, the entry of the task `describe` over each format's `Source` |
| [internal/packages/scripts/](../../internal/packages/scripts/scripts.go) | `Put` (replaces the scripts of a stored file and the state of their reading; writes nothing for bytes the file no longer holds, and waits for a transaction that replaces them), `Beside` (the same for a job, with the format's own row: it holds the file's item first), `Files` and `Of` (what `GET …/scripts` answers), `Names` (what a version runs, only once every file is read): the tables `item_scripts` and `item_script_reads` of every format ([formats.md](formats.md#the-scripts-of-a-package-file)) |
| `Dependencies` and `DependencySource` in `internal/formatdata/<format>/`: `dependencies.go` of [npm](../../internal/formatdata/npm/dependencies.go), [nuget](../../internal/formatdata/nuget/dependencies.go), [deb](../../internal/formatdata/deb/dependencies.go), [ansible](../../internal/formatdata/ansible/dependencies.go); `facts.go` of Cargo, Composer, Conan, Conda, CRAN, Go, Helm, Hex, Maven, pub, PyPI and RubyGems; [dependencies.go](../../internal/formatdata/oci/dependencies.go) of OCI, whose `DependencySource` takes the installation's addresses (`Registry`); the map `dependencySources` of [wire_remote_describe.go](../../internal/app/wire_remote_describe.go) names them all | Each format's extractor over its own stored row, with the format's name rule, and the read of its rows for the task |
| [internal/packages/view/dependents.go](../../internal/packages/view/dependents.go) | `Service.Dependents` (the version on the page by `oneVersionHeld`, the repositories of the format the scope reads, the names the package provides, `PackageViewDependents` for the page of 50 and `total`, `PackageViewProvidedBy` and `PackageViewDependentRanges` for the marks; `marker.pick` chooses the newest version one of whose relations holds the version, each distinct relation read once through the adapter's `RangeReader`) and the filter `dependsOn` of `List` (`PackageViewDependentVersions`) |
| [internal/api/v1/dependents_api.go](../../internal/api/v1/dependents_api.go) | `GET /api/v1/packages/{packageId}/versions/{version}/dependents`, and the reading of `dependsOn` for the list; both ask `formats.CapabilitiesFor(id).DependencyRanges` |
| [web/src/app/views/packages/used-by.ts](../../web/src/app/views/packages/used-by.ts) | The section **Used by** of a version's page |
| [internal/packages/view/references.go](../../internal/packages/view/references.go) | `Service.Referenced`: the texts that name another format's artifacts (a chart's images) read by that format's `formats.ReferenceReader` through the adapter ([formathost/view.go](../../internal/formathost/view.go)), the repositories each may stand in (`places`: an own address to the repository it names, any other to the remotes of that registry), and one statement for them all (`PackageViewReferenced`); OCI's reader is [references.go](../../internal/formats/oci/references.go) |
| [internal/api/v1/version_images_api.go](../../internal/api/v1/version_images_api.go) | `GET /api/v1/packages/{packageId}/versions/{version}/images` (formats/helm.md R-HELM-022): the chart's version in the caller's scope, the images it names, the versions held in the scope of `oci`, then the malware states and the grades (`report.HeldGrades`) as the package list adds them |
| [web/src/app/views/packages/chart-images.ts](../../web/src/app/views/packages/chart-images.ts) | The block **Images** of a chart's version; a Bastion shows the names alone |

**Where the rows are written.** In the transaction that writes the format's own row: npm's `Store.Publish` and `DescribeCached`, NuGet's
`Store.InsertVersion` (a push and a fill), Debian's `RecordUpload` and `DescribeCached` (from the control paragraphs of every file of the
version, by the item's version), Ansible Galaxy's `PutVersion`, `PutCachedVersion` and the reindex's `rebuildOne`; every later format
in the write of its `facts.go`; OCI's `PutDependencies`, which the hooks of a tag, a chart's manifest and a copy call and the job
`oci-describe` runs inside ([oci.md](oci.md#who-depends-on-a-helm-chart-r-api-086)). A new writer of one of
those rows calls the format's `Dependencies` and `dependents.Put` beside it; a format that gains dependencies implements
`formats.DependencyRanges` with its kit cases and adds an extractor, a `Source` in `dependencySources` and a unit case (the checklist of
[formats.md](formats.md#how-to-add-a-format)).

**The mark is the lock.** A version's row of `package_dependency_reads` serialises its writers: `Put` upserts it first, `Fill` claims it
(`PackageDependenciesClaim`) only where no mark of the current `Reader` is there, and both clear and write the rows after it. A writer
whose facts other transactions write too (Debian's files of a version) reads them after the mark (`PutFrom`). `package_runtimes` works
the same way with `package_runtime_reads`. A writer `W` with the facts and the task's entry `F` on one version:

| Order | What happens | Rows left |
|---|---|---|
| `W` commits before `F` selects | `F` does not select the version | `W`'s |
| `W` commits between `F`'s select and its claim | the claim sees `W`'s mark and leaves the version | `W`'s |
| `W` holds the mark when `F` claims | the claim waits for `W`'s commit, then leaves the version | `W`'s |
| `F` claims before `W` marks | `W` waits for `F`'s commit, then clears `F`'s rows and writes | `W`'s |

`F` claims its batch in version order and a writer marks one version, so the two never wait for each other in a circle.

**Text the database refuses** is cleaned by the writers, not by an extractor or a format: `attributes` and `properties` of
[writer.go](../../internal/packages/writer.go), `clean` of `dependents` and of `runtimes`. A format that keeps such text in a column of its
own cleans it in its store's `Put`, or where it reads the text when the column has a bound ([architecture.md](../spec/architecture.md)
Q-ARCH-1596).

**The marks** (Q-API-456 as revised, Q-API-490). The first statement chooses the page of at most 50 dependents by name and counts them,
as before. The second reads, for those dependents alone, each distinct relation `(kind, via, range)` with the newest visible version that
carries it, and every relation of those versions: the newest version whose range holds the version on the page is among them, because a
newer one with the same relation would hold it as well. Go reads each distinct range once and takes, per dependent, the newest such version
one of whose relations holds, else the newest that depends. A relation on a name the version provides is held against the version that
the page version's own `Provides` names (`PackageViewProvidedBy`, by the primary key); "" stands for a name provided without one, and
the format decides what that holds.

**The runtimes a version declares** follow the same path ([vulnerabilities.md](vulnerabilities.md#the-end-of-life-of-a-runtime-r-vuln-038-r-vuln-056),
R-VULN-038): [internal/packages/runtimes](../../internal/packages/runtimes) keeps `package_runtimes` (migration 00209) with `Put`, `Reader`
and `Fill`; each writer above calls the format's `Runtimes` and `runtimes.Put` beside `dependents.Put`: npm `engines.node`, NuGet's target
frameworks, Ansible's `requires_ansible`, PyPI's `Requires-Python`, Conda's `python`, Maven's Java, Helm's `kubeVersion`, Terraform's
`required_version`, RubyGems' `required_ruby_version`, Composer's `require.php` (the `RuntimeSource`s of `runtimeSources` in
[wire_remote_describe.go](../../internal/app/wire_remote_describe.go)).

**Privacy and time.** The read takes the repositories of the format the scope reads, whole or row by row, and walks
`package_dependencies_by_name (repo_id, name)` for those alone; the list's visibility (`whole`, `rows`, `withheld`) applies to each row
read. A repository the caller may not read is never walked.

**Measured** (2026-12-17, `TestMeasureUsedBy` of [test/integration/querybudget](../../test/integration/querybudget/dependents_measure_test.go),
`QUADER_TEST_MEASURE_DEPENDENTS=1`, three runs on a quiet host: macOS arm64 of 20 cores at a load of 7 to 13, the run capped at 6 cores).
The data: 50,000 npm packages of one version each, 5,000 of them depending on `lib`, a second repository of 5,000 more that depend on it,
the package `lib` at 1.0.0 whose page is read, and one dependent with 300 versions in three ranges (`^0.9.0`, `^1.0.0`, `^2.0.0`, the
newest outside). Each cell is the median of the three runs' medians of twelve requests through a replica after a first, then the slowest
of the 36; "Used by" is `GET …/versions/1.0.0/dependents` with the version's own lookup and the marks:

| Caller | Used by | List `dependsOn=lib` | List without the filter |
|---|---|---|---|
| reads both repositories (10,000 dependents) | 64.8 ms, 77.9 ms | 171.4 ms, 189.2 ms | 33.8 ms, 65.0 ms |
| reads the first only (5,000 dependents, 5,000 hidden) | 60.9 ms, 100.5 ms | 155.2 ms, 175.2 ms | 34.0 ms, 39.0 ms |

The list without the filter took 269 to 288 ms on 2026-11-26: since `b0fba5f1d` (2026-11-28) a list in the order of the name without a
filter on versions walks the page's names in `packages_name_bytes` (migration 00162) and reads the versions of those alone, instead of
aggregating every visible version first (the `walk` above).

The statements alone (`EXPLAIN ANALYZE`, median of the three runs):

| Caller | `PackageViewList` with the ids | `PackageViewDependentVersions` | `PackageViewDependents` | `PackageViewDependentRanges` (the marks) |
|---|---|---|---|---|
| reads both repositories | 132.8 ms | 34.0 ms | 44.3 ms | 1.8 ms |
| reads the first only | 122.9 ms | 23.6 ms | 34.9 ms | 1.8 ms |

The marks' statement reads the versions of the 50 shown dependents (the one with 300 versions among them) and parses each distinct range
once. Before the list was planned for its values when it carries ids (Q-API-459), the same list took 1.5 s from the sixth request on (the
cached generic plan compared every row with every id), and a hashed join tried in its place ran into the statement timeout under the
generic plan.

## The list by content (Q-API-432)

`GET …/versions?group=content` (`Service.Images` in [images.go](../../internal/packages/view/images.go), the handler's `versionListQuery` in
[packages_api.go](../../internal/api/v1/packages_api.go)) lists one entry per content for a format whose fetch rule is the document
(`Adapter.Fetch() == FetchDocument`: OCI); every other format answers its plain list in the order of the versions with empty `aliases`.

1. The content of a version is `package_versions.document_sha256` (written by the host's package writer with `packages.WithDocuments`, kept by
   the trigger `items_document_follow` when a tag's item is overwritten in place, migration 00124, ADR-280) and a remote tag's `blob_sha256`.
   The walk's statements return it (`digest`); `pageKey.digests` holds a version's contents over its holders, each once (`keyBatch` merges
   them when two holders hold one version).
2. `imageWalk` reads the walk of the order of the versions (`order.go`) in batches of 64 and turns each into `(version, content)` pairs
   (`candidatesOf`). `imagesSeen` asks of every admitted holder which pairs an earlier visible version names (`PackageViewImageSeen`, one
   statement per holder and batch; a ranked candidate is seen by a sibling of a higher key, an unranked one by a ranked sibling or, for one
   holder, by an unranked sibling of a later time; each a probe of `package_versions_by_document`, `package_versions_document_unranked`,
   `remote_cache_entries_tag_digest` or `…_unranked`, kept a check per candidate by `OFFSET 0`; the candidates come as rows of the joined
   ordinalities of four arrays, a `MATERIALIZED` CTE). The measurement of four shapes of 100,000 tags is in
   [oci.md](oci.md#the-list-by-content-of-an-image-with-100000-tags-q-api-432-h-1900-measured). For several holders the unranked part is read
   whole (H-1901), and its candidates are ordered among themselves by their place in it (`walk.firstOf`).
3. A pair nobody earlier names leads an entry. The walk stops when the page holds `limit + 1` entries (`cutAtVersion` then keeps whole versions
   up to `limit`, at least the first), when the walk ends, or when it read `imageBudget` (1,024) versions: then the page is what it found and
   the cursor the walk's position (`positionOf`), a short or empty page with a cursor (R-API-010, H-1900).
4. `imageSummaries` builds the page: the leading versions' rows (`PackageViewVersions`) and sizes (`adapterSizes`), and `imageFacts`: per
   holder `PackageViewImageTags` (`imageTags`: each content's visible versions, at most 101 ranked and 101 unranked per holder, ordered by
   `earlier` into `aliases`, at most 100, `aliasesMore` past them) and `PackageViewImageDownloads` (the package's files holding the content's
   bytes, a tag item only while its version is visible, H-1902). A content with more is asked once more with `names_only`, and its names
   come before its hashes (Q-API-51940). The handler adds the leading version's `signatures`.
5. With `q` (`VersionFilter.Text`, Q-API-51940) `imagesHolding` asks `PackageViewImageTags` with the text as `needle` (`textfold.Pattern`) for the leads of each
   batch and keeps those with a version that holds it; these stand first in `aliases`. The order, the cursor and the budget stay the same.
6. With `tags` (`VersionFilter.Tags`, Q-API-432) `imagesOfPart` asks the same statement with `names_only` for the leads of each batch, and
   `ofPart` keeps those whose content has a name (`named`, the names then first in `aliases`) or has none (`commit`). A format whose versions
   name no content has no such list (`IsNoContents`, the handler's `422`).

Tests: `TestR_API_029_TheListByContentGroupsAndCutsAtAVersion` (unit, microseconds), `TestR_API_029_TheListByContentIsTheGroupingOfTheListByTag`
(area `ociremote`, about 7 s, 2,206 tiny tag entries and 1,103 manifests by SQL: the grouped pages equal the grouping of the per-tag list, the
budget cuts the trailing commit tags into a short page, and the lead check of 64 candidates reads at most three entries each),
`TestR_API_029_AMovedTagMovesBetweenImagesOfTheListByContent` (area `oci`, about 3 s, three pushes),
`TestR_API_029_AnImageIsFoundByATagPastTheHundredItsEntryNames` (area `oci`, 1.5 s, one push and 150 tags by SQL), the `group=content`
subtest of `TestR_API_029_VersionList` (area `packages`).

Measured once, one manifest and the whole list read to its end with a limit of 500, on the development machine [V]:

| Tags on the manifest | Requests | Without `q` | With `q`, one match | With `q`, no match |
|---|---|---|---|---|
| 1,000 | 1 | 0.17 s | 0.16 s | 0.12 s |
| 10,000 | 10 | 1.19 s | 1.04 s | 0.95 s |
| 100,000 | 98 | 12.6 s | 14.0 s | 12.6 s |

The walk makes the requests, not the text: each reads its 1,024 versions. At 100,000 tags the first request with a text took 0.16 to 0.43 s.

## The suggestion read (R-API-061, R-API-064)

`Service.Suggest` in [suggest.go](../../internal/packages/view/suggest.go) answers the package suggestions of the search field
([http-api.md](http-api.md#the-suggestions-of-the-search-field-r-api-060-to-r-api-064)) without the list's aggregation and without
`PackageViewCandidates`: it classifies the physical repositories of formats with an adapter as the list's `Scope` does (`ReadAll` without
patterns is read whole, every other shape but `ReadNone` in part), asks the adapters for their withheld versions and, for the remotes the
caller does not decide (`SuggestQuery.Decides`), the requests' service for the versions examinations withhold (`examinedOf`, whose
`Withheld.IDs` join the same list; `suggestReadable` checks the names again, Q-API-632, and leaves out those `refusedOf` names), and in one transaction
runs `SearchCustomPlans` (each statement planned for its text), statement A `SearchPackagesByPrefix` (the folded names in `[low, high)` of
`packages_name_fold`) and, while A found no more than `limit` readable packages, statement B `SearchPackagesByWords` (the word prefixes
on `packages_name_words`, without A's rows), each at most `SuggestCandidates` (200) rows with a live, served version
([search.sql](../../internal/meta/postgres/queries/search.sql)). While the statements found no more than `limit`, rung D (`suggestWiki`) asks each
format's `WikiFinder` for at most `SuggestCandidates` versions whose wiki text holds the text, the ones it stored last, reads them with `PackageViewVersionsByID` and keeps
one only where `ReadScope.MayReadWiki` allows it, rank 5 (Q-API-569). A row of a repository read in part is decided on the package's
document, `ReadScope.MayRead(repo, name, "")`, and the repository's patterns, `Topology.Admits` (Q-API-275). A package held by several
repositories is one `Suggestion`, in the first readable repository by qualified name; its rank is computed on the name
(`suggestionRank`), and the API builds the query (`SuggestQuery`: the text, the bounds, the tsquery) from
[search_match.go](../../internal/api/v1/search_match.go). `markDeprecated` then marks the shown suggestions placed in a repository read whole
whose latest version is deprecated, the latest as the list chooses it (`latestOf`, then `namedLatest`): one `PackageViewLatest` for them,
one `PackageViewVersions` when a format names another version, and one summary read per format (R-API-085, Q-API-443).

**Deprecation** (R-API-085). The summary of a version (`Data.Deprecation`, `Data.Unlisted`) carries it, so the list's rows (their latest
version's), every page of the version list (`fillFromMetadata` reads the summary always and the details only for `include=digest|state`)
and a version's details carry it at no read of their own. The filter `deprecated=true` asks the formats for their deprecated versions
(`Adapter.Deprecated`, the bridge of `formats.DeprecationFinder`, bounded as a search is) and `PackageViewList` keeps a package whose latest
visible version is among them, picked by an aggregate that runs only with the filter. The write is not the view's: the management operation
([deprecation_api.go](../../internal/api/v1/deprecation_api.go)) builds a request of the format and hands it to `formats.Deprecator`.
A yank (`Data.Yanked`) is read the same way, on the version list's pages and a version's details, and written through `formats.Yanker`
([yank_api.go](../../internal/api/v1/yank_api.go)); both operations share `localPackageRequest`.

Two facts that are easy to get wrong: a Go `nil` slice reaches the driver as `NULL`, and `x = ANY(NULL)` under a `NOT` drops every row, so `keys` and `ids` in
[service.go](../../internal/packages/view/service.go) turn them into empty arrays; and `ReadAll` is only returned when nothing narrows (no pattern in the
grant, no scope element, an endpoint in mode `all`), because a repository wrongly classified `ReadAll` is a leak, while one classified `ReadRows` costs time.

## The README

`readme.Renderer.Render` runs goldmark (CommonMark, tables, strikethrough, autolinks, task lists, raw HTML), bluemonday with the allowlist of R-UI-008, and
`finish`, a pass over the parsed fragment that applies what an allowlist cannot say: link targets and `rel`, the image policy, disabled checkboxes and
the `user-content-<slug>` heading anchors. A README whose format names a base (`ViewData.ReadmeBase`, a model card's commit) goes through
`RenderLinked` with an images resolver instead: `ReadmeOf` collects the version's stored files below the base that the reader may read
(`Readme.Linked`), `storedImages` of [packages_api.go](../../internal/api/v1/packages_api.go) gives a relative image the content route of
the one it names, and the finisher puts the alt text in the place of one it does not (Q-ARCH-1261). A card the remote does not hold (the
tab **Upstream**, `discover.Readme.RelativeImages`) goes through the same resolver over no stored file, so each image is its alt text
(Q-UI-2067). Such a rendering is not cached; the
README's tag covers the stored files. Every renderer of a replica shares one `readme.Work` (`App.markupWork`,
[wire_markup.go](../../internal/app/wire_markup.go)):

| Step | Where | What it bounds |
|---|---|---|
| The source is cut at its bound | `render` | the input |
| The answer of the same input is taken from the cache `readme_renderings`, or from the rendering of it in flight | `Work.bounded` | one rendering per input, policy and replica |
| A free slot is waited for, up to the time limit (two seconds); half the processors, at least one | `Work.bounded` | the processors renderings take, an abandoned one included |
| A source whose estimate of goldmark's quadratic work (`shapeCost`) is above a quarter second is not rendered | `passes`, [shape.go](../../internal/packages/readme/shape.go) | the known slow shapes |
| goldmark, bluemonday, `finish`; again from a shorter source while the HTML is over 1 MiB | `passes` | the HTML |

A caller who waits past the time limit gets the escaped text (`truncated`). The rendering runs on in its slot, its fallback is kept until
its own result replaces it. `SanitizeHTML` and `RenderHTML` are kept in the same cache and need no slot. The README operation's ETag is
computed from the source, `readme.Version` and `PolicyHash()` before rendering. Raise `Version` whenever a change of Quader's own code makes a source render
differently; a library upgrade changes `PolicyHash` by itself (the versions of `renderingModules` from the build information, held to the
package's dependencies by `TestR_UI_008_EveryLibraryOfTheRendererIsInTheKey`). `HeadingSlug` implements JavaScript's `trim`, `\s` and `toLowerCase` on purpose (Q-UI-76). What the renderer does against
hostile input is on [untrusted-markup.md](../security/untrusted-markup.md).

## Client setup

`renderSnippets` takes the format's templates of one client and runs each with `text/template` over `formats.SetupData` and the functions `shell`, `powershell`, `cmd` and
`xml`; then `applyCredentials` rewrites the spellings of the token reference (`formats.SetupTokenRefs()`) by the mode, and `substitutePackage`
fills the package and, as the template's `VersionSpec` says (default `@<version>`), the version, all placeholders in one pass (Q-API-635):

| The template writes them | `substitutePackage` |
|---|---|
| as a word of a command, or in XML | quotes them for the language (`quoterFor`) |
| in a string: `writesInString`, every other language and a shell template with `InString` | leaves a plain value as it is (`plainValue`) and refuses any other with `422` naming the parameter (`checkPlain`, Q-API-634) |

Publish templates are rendered only for a caller who may deploy to the target. `GetClientSetup` refuses an unknown client (the error lists the clients of
the format), what `setupValues` refuses (a value above 256 bytes, with a control character or a bidirectional control, in the shape of a
token or with `{{token}}`, a `package` or `version` that starts with `-`, Q-NPM-50, Q-API-638) and a `package` the format's name rule
(`Descriptor().Names`) does not take. That rule lets any text with a pattern character pass, so it is no check of the name; the snippet holds
the normalized name. It answers `503` without a configured base URL. The registry URL is
the base URL plus the format's `protocolBasePath`; `endpointPath` is the same without its scheme.

`scope` is accepted only for a client that has a scoped variant (Q-API-235). A configure template has one exactly when it reads `.Variant`: `hasScopedVariant`
walks the template's parse tree for the reference, so a format declares a scoped variant by using it and has no second field to keep in step. `renderSnippets`
adds the `-scoped` copy only for such a template; `GetClientSetup` answers `422 validation_failed` (the detail names `scope`) when no configure template of the client has one
(`clientHasScopedVariant`), or when it holds more than letters, digits and `. _ ~ + -` after its `@` (`setupScope`, Q-API-637): the templates write
it without quotes. Today that is the four npm clients, and APT, whose suite it is. A new format whose client has a scope-like variant reads `.Variant` in its configure template and
the ids, the refusal and the UI fixture follow; `TestR_API_030_RenderedSnippetIdsMatchTheUIFixture` renders every format with a scope.

With `bastion=<name>` (R-BAS-007, Q-BAS-97, R-BAS-135) the base URL is one of the registration's addresses: the base URLs its deployments reported within the
last 24 hours, read through `PackageServices.Bastions` (`bastionBaseURLs` in [bastion_baseurl.go](../../internal/app/bastion_baseurl.go): `BastionGet`, then
`BastionRecentBaseURLs`), that are entries of `PackageServices.AdditionalBaseURLs` (`server.additional_base_urls`; a trailing slash and the case of the host
are ignored, and the listed entry is what the snippets carry; `listedAddresses`, which is `catalogue.ListedBaseURLs`). `address=<base URL>` picks one,
without it the lexically first answers; `bastionBase` answers `404` for a name that is no registration, `409 bastion_base_url_unknown` for no reported
address, none listed or an `address` that is not one of them, `422` for `address` without `bastion`, and `503` without the reader. The operation then needs no base URL of the endpoint. The publish templates are not rendered and `publishTarget` is `null`; `SetupData.Bastion` is true,
which npm's `npm.npmrc.configure` template turns into `replace-registry-host=always`.

With `path` (R-GENERIC-017, ADR-290), for a format whose `PatternSubject` is a path, `setupFile` encodes each segment, holds the path to
`repository.CleanPath` (the rules and lengths of `/files/`) and reads a trailing slash as a folder and `/` as the root; `sha256` must be
64 hexadecimal digits and name a file. `substituteFile` then fills the install and publish templates: `<path>` with `escapeFilePath`
(every byte outside RFC 3986's unreserved characters percent-encoded, so nothing in the template's double quotes is read by a shell),
`<name>` with the last segment quoted by `quoteArgument` (a POSIX shell's `shellQuote`; PowerShell's `powershellLiteral` always) and `./`
before a leading `-` (`savedName`), `<sha256>` with the digest. A folder drops the install snippets and ends its address in `/<file>`.

## Tests

| Tier | Where | What |
|---|---|---|
| Unit | [render_test.go](../../internal/packages/readme/render_test.go) | The XSS corpus (26 vectors), raw HTML, GitHub-style Markdown, links, images by policy, origin validation, limits, the fallback, the heading corpus |
| Unit | [view_test.go](../../internal/packages/view/view_test.go), [visible_test.go](../../internal/authz/visible_test.go) | Ids, topology, latest version, cursors; the classification and its agreement with `DecideOn` over a matrix |
| Unit | [setup_scope_test.go](../../internal/api/v1/setup_scope_test.go) | `TestR_API_030_OnlyAConfigureTemplate…`, `…TheScopedVariantIsDetected…`: the scoped copy only where `.Variant` is read |
| Unit | [setup_snippets_test.go](../../internal/api/v1/setup_snippets_test.go), [packages_api_test.go](../../internal/api/v1/packages_api_test.go) | Modes, quoting, ids, publish gate, token refusal, `503` without the read model or a base URL, tags |
| Unit | [setup_files_test.go](../../internal/api/v1/setup_files_test.go) | A file's commands for hostile names, run by `sh` with the clients replaced by functions that print their arguments (curl, wget) and checked as quoted text (PowerShell); a folder's upload; the path rules; wget's and PowerShell's credential lines |
| Unit | [view_test.go](../../internal/formats/npm/view_test.go), [view_test.go](../../internal/formathost/view_test.go), [ui_test.go](../../internal/config/ui_test.go) | npm's metadata members, the bridge, the configuration |
| Unit | [bastion_setup_test.go](../../internal/api/v1/bastion_setup_test.go), [setup_test.go](../../internal/formats/npm/setup_test.go) | `TestR_BAS_007_…`: the Bastion's address and no publish snippet, the switch for npm only, the `404`, `409` and `503` answers, a lookup that fails |
| Integration | [test/integration/bastionsetup](../../test/integration/bastionsetup) | `TestR_BAS_007_ClientSetupForABastionThroughTheStack`: registrations and contacts in PostgreSQL, a replica with `server.additional_base_urls`, the four answers |
| Integration | [test/integration/packages](../../test/integration/packages) | The in-process harness with npm publishes as data: list, filters, every sort walked by cursor, visibility for six callers, a repository with exclude patterns, versions, details, tags, README, setup, an endpoint with rules; `TestR_API_010_APageOfVersionsReadsNoVersionPastItsLimit` bounds the rows a page reads in both orders and the latest version's rows by the plan, and the list's subplans, over 2,000 version rows written by SQL (`env.versions` writes them with the format's key, `testenv.VersionKey`) |
| Web | `server-address.spec.ts`, `package-readme.spec.ts` | The base URL from the formats answer; the heading corpus |

Run the area with `make test-integration` or, for this one area, the invocation of [build-and-test.md](build-and-test.md) with `./test/integration/packages/...`.

## Extension checklists

**A format gets package screens.** (1) `View()` returning an adapter, in `internal/formats/<id>/view.go` ([formats.md](formats.md#the-package-view)); (2) the reads in
`internal/formatdata/<id>/view.go` and the statements in `queries/<id>_view.sql`, behind the format's port; (3) `Descriptor.Names` (the view refuses a format without
package names) and, for the lookup, the normalization the format's name rule gives; (4) setup templates (`SetupTemplates`) with `SetupTokenRef` and `SetupPackageRef`, and
the clients in the UI table (`web/src/app/features/setup/clients.ts`) under the format's own ids; (5) tests in the format's package and a publish-based case in
`test/integration/packages`.

**A field is added to a package or version answer.** Edit the schema in `api/openapi.yaml` (both copies: `make generate` refreshes `internal/api/v1/openapi.yaml`
and the generated server), then `view.Package`/`VersionDetail`, the statement, the handler mapping, `npm run generate:api`, the UI fake and the specs.

## A package with 100,000 versions (H-1683), measured

Measured on 2026-11-24, a measurement and not a test (it is not in the repository): the integration stack (instance 1), one replica, the
installation of [test/integration/packages](../../test/integration/packages) after `seed`, and 100,000 more versions of `left-pad` in `npm-local`
(`0.<g/1000>.<g%1000>`, every tenth `-rc.1`, one second apart) written by SQL with the format's key, then `ANALYZE`; "two holders" is the same
after a publish of `left-pad@1.0.0` into `npm-team`. As `erin`, who reads both repositories; the median of three requests. The machine has 20 cores
and runs other builders beside it; the load average stands beside each set. The numbers of a remote image with 100,000 tags are in
[oci.md](oci.md#the-listing-of-a-remote-with-very-many-tags-h-829-measured).

| Request (`GET`) | Before (03:05, load 19 to 22) | After Q-API-429 (03:52, load 11 to 16) |
|---|---|---|
| `/api/v1/packages?limit=50&repository=it/npm-local` (the package list) | 663 ms | 190 ms |
| `/api/v1/packages?limit=50&sort=-updatedAt` | 630 ms | 189 ms |
| `/api/v1/packages/{id}` (the package) | 594 ms | 152 ms |
| `/api/v1/packages/{id}/versions?limit=50` (first page, one holder) | 27 ms | 23 ms |
| the same with the cursor of the 50,000th version | 24 ms | 24 ms |
| `…&sort=version`, `…&sort=-version` | 404 ms, 387 ms | 29 ms, 27 ms |
| `…&sort=version`, two holders | 376 ms | 27 ms |
| `…&limit=50`, two holders (order of publication, `sortedPage`) | 157 ms | 211 ms (unchanged code; load) |
| `/api/v1/packages/{id}/versions/0.50.1` (one version) | 24 ms | 23 ms |

The plans of `PackageViewList` (`EXPLAIN (ANALYZE, BUFFERS)` with JIT off, as the service runs it): before, 441 ms, of which about 200 ms were the
downloads' subplan once per version of the scope (100,004 loops) and 146 ms the sort for `count(DISTINCT version)` (an external merge of 8.8 MB);
after, 236 ms, the sort for the count still the most of it, and the downloads a join that reads the statistics of the page's packages. The
package list's `PackageViewVersionNames` (61 ms and every version to the service) is replaced by `PackageViewLatest`, which reads at most two
version rows of a package (the bound `TestR_API_010_APageOfVersionsReadsNoVersionPastItsLimit` holds; 0.1 ms for a remote image's latest tag).
The version list in the order of the versions reads 51 rows a page (`PackageViewVersionKeyDesc`) instead of every name and a sort in the service.
What is left is H-1683: the count over every visible version of the scope, and a package several repositories hold in the order of publication.
The count is read for the page's packages alone in the order of the name since 2026-11-28 (next section).

## The package list and the suggestions with 50,000 packages (H-1683), measured

Measured on 2026-11-28, a measurement and not a test (its harness is not in the repository): the integration stack, one replica of the role
web, one local npm repository with 1,000, 10,000 and 50,000 packages of one version each written by SQL (`<word>-w<n % 300>-plugin-<n>`, seven
first words; no blobs, no format rows), `ANALYZE` after each step. The median of nine requests after a first, as an administrator; a reader
with a policy on the repository answered within a few milliseconds of it. The statements' times are the medians of the replica's own runs (a
query tracer on its pool). The machine runs other builders beside it.

| Request (`GET`) | 1,000 before, after | 10,000 before, after | 50,000 before, after |
|---|---|---|---|
| `/api/v1/packages?limit=50` (the list without a text, sorted by name) | 28 ms, 31 ms | 66 ms, 31 ms | 153 ms, 28 ms |
| the same, its second page | 24 ms, 26 ms | 67 ms, 26 ms | 162 ms, 33 ms |
| `…&sort=-name` | 24 ms, 26 ms | 62 ms, 31 ms | 160 ms, 34 ms |
| `…&sort=-updatedAt` (not changed: the order is the aggregate) | 24 ms, 25 ms | 60 ms, 42 ms | 165 ms, 124 ms |
| `/api/v1/search/suggestions?q=react&kind=package&limit=5` (7,143 names start with it) | 11 ms, 11 ms | 19 ms, 13 ms | 132 ms, 12 ms |
| the same with `q=plugin` (a word of every name; statement B) | 17 ms, 12 ms | 35 ms, 12 ms | 122 ms, 14 ms |
| the same with `q=zzz` (no name) | 11 ms, 12 ms | 9 ms, 11 ms | 110 ms, 11 ms |
| the same with `q=react-plugin-7` (no name starts with it; B with three words, 161 matches) | 13 ms, 14 ms | 18 ms, 13 ms | 139 ms, 20 ms |
| `…?q=react&kind=repository,package,project,documentation&limit=5` (the top bar) | 14 ms, 13 ms | 21 ms, 13 ms | 130 ms, 16 ms |

The causes, read from the plans (`EXPLAIN (ANALYZE, BUFFERS)` of the statements with the values the replica sent):

- **The list** (`PackageViewList` 86 ms of 153 at 50,000): `vis` read every visible version of the scope, `grouped` sorted them for
  `count(DISTINCT version)` (an external merge of 3.4 MB) and aggregated all 50,000 packages, and `page` took the first 51 by a top-N sort
  over them; `holders` read every package once more, by a hash join (no index of collation `C` served the page's names; it reads
  `packages_name_bytes` now). Now the walk reads about 65 package rows and their version checks, `vis` the versions of 51 names: 6 ms at every size.
- **`PackageViewLatest`** (41 ms at 50,000, for the list and for the deprecation mark of the suggestions): its package rows were chosen by
  `concat_ws(chr(31), format, name) = ANY(…)`, which no index serves, so every package of the scope was read and compared with every entry.
  Now the names are taken out of the list and found in `packages_repo_id_name_key`: 1.2 ms at every size.
- **Statements A and B of the suggestions** (90 to 100 ms at 50,000, whatever the text): the check of a served version, an `EXISTS` over the
  view `package_version_listing`, was flattened into a semi-join; the planner took the distinct package ids of every version (it estimated
  200 for the view's `UNION ALL`) and looked each package up by its id before the text's filter, so A and B read every version and every
  package. With `OFFSET 0` the check stays one per candidate: A 1.5 to 2.4 ms, B 1.7 to 9.6 ms (B reads every package whose words match,
  in a bitmap, and sorts them: `react-plugin-7` matches 161 of 50,000, a plan of 1 ms under `EXPLAIN`; the replica's median was 9.6 ms, not
  read further).
- **B for a word of nearly every name** reads the index of the names in order and stops at 200 candidates when the statistics know the word:
  with the first measurement's names, seven words and a number, PostgreSQL kept too few words in `most_common_elems` and estimated every
  prefix query at 2 % of the table, and B read and sorted all 50,000 matches (76 ms). With 300 more words in the names the estimate of
  `'plugin':*` is the whole table and B walks `packages_name_lower` (since 00172 `packages_name_fold`) and reads 201 rows (2.5 ms). The names of a public registry have many thousand words.

`sort=createdAt`, `sort=updatedAt`, `sort=relevance` and the filters that are decided on a package's versions (`q`, `keyword`, `deprecated`,
`signed`, `dependsOn`, `createdFrom`, `createdTo`) and a name prefix (`namespace`) still aggregate every visible version of the scope, and so does
a caller who reads a repository in part through the candidates of `Scope` (H-299). The tests `TestR_API_029_ThePackageListInTheOrderOfTheNameReadsItsPageAlone`
and `TestR_API_064_APackageStatementChecksAServedVersionPerCandidate` of [test/integration/search](../../test/integration/search/page_reads_test.go) hold
the reads.

## What is not built

- The README cache table of R-API-029; the replica's cache of renderings stands in (Q-API-167, [H-298](../security/untrusted-markup.md#h-298--a-rendering-over-its-time-limit-runs-to-its-end-in-its-slot)).
- Images of files embedded in a package (P1, R-ARCH-029).
- CI snippets: no format supplies one; the npm templates are configure, install and publish, and the API renders the publish template only
  for a caller who may publish.
- A count of a package's versions kept by the commit and the fill: the list sorted by time or relevance or filtered by what a package's versions
  decide counts every visible version of the scope (in the order of the name without such a filter it counts the page's packages), and a package several repositories
  hold is listed in the order of publication by reading every visible version's name ([H-1683](../spec/api-and-ui.md#h-1683--the-version-list-of-a-package-several-repositories-hold-in-the-order-of-publication-reads-every-version-and-the-package-list-counts-every-version)).
- A decision per row in Go for the forms Q-API-489 cannot compile, and per version in the database for an exposure rule with version globs ([H-299](../security/permissions.md#h-299--the-cost-of-a-package-list-for-a-caller-with-row-level-grants-depends-on-versions-the-caller-cannot-read)).
- Verified in the integration area: the visibility of six callers, the sorts, filters, cursors, tags and setup answers of npm. Not verified: another format, a virtual
  repository with remote members holding cached versions, and a list above the bound of 200 000 rows decided in Go (a unit test checks the refusal's building blocks only).
