# The search field: what it shows across projects

The search field of the UI (R-UI-095 to R-UI-099 in [api-and-ui.md](../spec/api-and-ui.md)), its operation
`GET /api/v1/search/suggestions` (R-API-060 to R-API-064, [search_api.go](../../internal/api/v1/search_api.go)) and the file search
`GET /api/v1/search/items` (R-API-028, [search_items_api.go](../../internal/api/v1/search_items_api.go)) read across every project. This page says what a suggestion may show, what a request can make the database do, how the admin-area rule works, and
what the browser keeps.

## What a suggestion shows

- Each kind follows its list, on the one index of the request ([search_api.go](../../internal/api/v1/search_api.go) `suggest`):
  - a repository is suggested when the caller may read it, or when the request's endpoint exposes it to a holder of
    `repositories:read-config` or to an Owner of its project, as `GET /api/v1/repositories` decides its rows
    (`suggestRepositories`, `visibleRepositories`); a repository being deleted is not in the index;
  - a package when the read scope of the package list admits it: a repository read whole admits every name, one read in part
    (path-scoped grants, a narrowing token scope, exposure rules) admits a name when the caller may read the package's document
    and the repository's include and exclude patterns admit it ([suggest.go](../../internal/packages/view/suggest.go), Q-API-275). What a
    request's examination stored is suggested only to who decides the remote's requests
    ([remote-curation.md](remote-curation.md), Q-API-632);
  - a project by the rule of the project list: a member, a holder of `projects:read`, or a level that admits the caller
    (`projectListed` in [projects_api.go](../../internal/api/v1/projects_api.go));
  - users, groups and service accounts only to a holder of `identities:read`. A user suggestion carries the path of its uploaded
    avatar, which every authenticated caller may read anyway; a service account its description and project. These three kinds are
    also the source of every field of the admin area that names a principal (R-UI-150, R-API-078): that field reads nothing its
    caller could not list through `GET /api/v1/users`, `/groups` and `/service-accounts`, and less of each (no e-mail address).
- T-18's rules hold as on the lists: `internal` admits an internal subject, every authenticated caller but a user flagged external
  (a person, a service account's technical token, a CI token, through a Bastion as at the main door; R-AUTHZ-030), so a user flagged
  external gets what grants, roles and `public` give it; a token's scope narrows grants and `internal`, not `public`; an endpoint's
  exposure rules narrow every caller on it.
- A name only like the text (R-API-062) is decided as one that holds it. For repositories, projects, users, groups, service accounts and
  tokens the text is compared with each name itself, so no other name decides what is found (Q-API-7500). A token's hint is never
  compared, so a mistyped token value finds nothing by likeness. A field that names a principal, and the audit log's search, never take
  such a match by a bare Enter: a policy or a filter names who was typed or chosen.
- The suggestions are filtered before they are ranked and cut ([search_match.go](../../internal/api/v1/search_match.go)
  `cutRanked` receives readable matches only), and `more` reports only a readable match the answer left out. A repository the
  caller does not read at all contributes no row to any statement, so a name added to it or removed from it changes neither the
  entries nor `more` (`TestR_API_061_ASuggestionNamesOnlyWhatTheCallerMayRead`). Within a repository read in part, the names it
  holds share the bound of the package statements before they are decided (H-985).
- An entry of a collection's documentation (the kind `documentation`, and the list `GET /api/v1/search/documentation`, R-ANS-058) comes
  from the newest version of a collection the read scope of the package list admits, and only when the caller may read that version's
  wiki (`Scope.MayReadWiki`, R-AUTHZ-034): the versions are decided before any entry is read, so a collection whose documentation the
  caller may not read gives no hit, adds nothing to `more` and is counted nowhere
  ([docs_search_api.go](../../internal/api/v1/docs_search_api.go) `readableDocs`, `TestR_ANS_058_TheDocumentationIsSearchedAcrossCollections`).
- `hideExistence: false` changes the status of a refused read, never a listing: a repository the caller cannot read is not
  suggested, whatever its setting.
- An unlisted repository (R-GENERIC-018) is suggested by its name to whoever reads it by its level, as a repository it may read; its
  files never are, by the suggestions or by the file search ([below](#the-file-search)).
- A repository's or a package's project is named by its key, which is part of the qualified name the caller reads; the display
  name appears only in a project entry the project rule admits (Q-API-277).
- The parameters are checked first (400), then the anonymous gate (401 while nothing is `public`), then `identities:read` for
  `kind` `user`, `group` or `service_account` (403); each answer is the same for every text, and the 403 comes before any lookup.

## What a request can make the database do

- One request per settled text, in the `read` class of its principal or the `anonymous` class of its client address (R-API-016,
  Q-API-281); `q` holds 2 to 100 characters.
- At most a fixed number of statements per request, whatever the number of matches: the projects, the users, the groups and the
  service accounts one statement each, and for packages the withheld query of each format the caller reads, the reads of what examinations withhold
  (two, and one per remote with a pending name; none for a caller who decides every remote it reads), a plan setting, statement A and, while A
  leaves room, statement B and statement C; for files the settings and at most one statement per rung of the ladder
  ([search.sql](../../internal/meta/postgres/queries/search.sql), [file_search.sql](../../internal/meta/postgres/queries/file_search.sql);
  `TestR_API_064_ASuggestionCostsAFixedNumberOfStatements` counts them with 10 and with 10,000 matches). Each package statement
  reads at most 200 rows, and each row one served-version check. The repositories are matched over the grant index in memory.
- No character of the text is an operator: the name prefix is two bound values (`low <= name_fold < high`), not a pattern, and the
  tsquery is built of the folded words of the text only: letters, marks and digits ([textfold.go](../../internal/textfold/textfold.go)
  `PrefixQuery`). A filter over a column that is not stored folded gets `textfold.Pattern`: every code point an escape in a bracket of
  its case variants, so the regular expression holds no operator, no repetition and no alternation, and its work grows with the
  length of the text and of the column only (Q-HA-511). The trigram statements take a `LIKE` pattern whose `%`, `_` and escape
  character are escaped (`textfold.Contains`), a word's start as a fixed bracket of separators followed by the text's code points as
  escapes (`textfold.WordStart`), the text of the similarity operator `%` over the vocabulary as a value, and the similar words as
  escapes between fixed separators (`textfold.WholeWords`).
- A glob of the file search becomes an anchored expression whose only operators are the glob's own (`(?:.*/)?`, `.*`, `[^/]*`, `[^/]`),
  every literal an escape. It holds at most 1,024 bytes and 32 repetitions, one per `**/`, `**` or `*`; more is refused before any
  statement (`compileGlob` in [search_items_api.go](../../internal/api/v1/search_items_api.go), `TestR_API_028_AGlobCompiles`, Q-API-631).
  What such an expression costs is under [H-5027](#h-5027--a-long-path-glob-still-costs-up-to-ninety-times-a-usual-one).
- The package statements are planned for their text (`SET LOCAL plan_cache_mode = force_custom_plan` in their transaction): a
  generic plan of a prepared statement walked every package for a rare word.

## The file search

`GET /api/v1/search/items` (R-API-028) and the suggestions' kind `file` read the files of every repository the caller may read, every
format. Subject: the names, paths, sizes, digests and times of files, which the Files pages already show to who may list them.

- **Decided as the listing, not as a fetch.** The repositories are decided on the request's index by the read scope of a listing
  (`ReadScopeOn`): a repository read whole contributes every file; one read in part (a path-scoped grant, a narrowing token scope, an
  endpoint's exposure rule) contributes the files the caller may list, each decided by `PathsAllowed` on `KindMetadata` with
  `Listing: true` and the coordinate its format gives the path, exactly as a folder's entry ([files/search.go](../../internal/files/search.go),
  `visibleRows` in [children.go](../../internal/files/children.go)). It is never decided as a read of the artifact at the path
  (`MayReadPath`): `unlistedReads` admits every artifact read on an unlisted repository to a reader of its level, who may fetch a file
  whose path he knows but must not learn the others; the search would have listed them (Q-API-502,
  `TestR_API_028_TheFileSearch`).
- **A virtual repository** named in `repository` stands for its members only when the caller may read the virtual repository itself,
  and each member's files are decided as reads through it (the addressed repository of R-AUTHZ-009). The package list, a version list
  and the images of a package read the filter by the same rule (`Topology.ExpandFor`,
  [Q-API-125340](../spec/api-and-ui.md#q-api-125340--a-filter-by-a-virtual-repository-asks-for-the-right-to-read-it)).
- **Nothing depends on an unreadable file.** No total is answered; a file the caller may not list is skipped before the page is cut,
  and adding one leaves the answer byte for byte the same (tested), but for the words the similar rung follows (below). `more` of the
  suggestions is true only when a listable file was left out.
- **The cursor names no hidden row.** A page may end on a row the caller may not list, at its bound of 10,000 rows read. The whole
  cursor is sealed as every list's ([api-edge.md](api-edge.md#the-cursors-of-the-lists)) and opens only for the same filters and sort,
  so a hidden row's position cannot be carried into another search. It is not bound to the caller: passed on, it gives another caller
  only the place to continue its own list.
- **The vocabulary is not answered.** The similar rung of files, packages and the documentation across collections picks its words from the words of every name (`search_words`, readable or
  not) and answers only the caller's rows that hold them, whether the word is like the text by its trigrams or one edit away; no word is in the answer, and which 8 words are followed depends on names
  outside the caller's reach
  ([Q-API-500](../spec/api-and-ui.md#q-api-500--every-search-of-names-matches-on-one-ladder-equal-prefix-word-start-part-similar)).
  NuGet's protocol search and autocomplete follow the same words into one repository's IDs (Q-NUGET-180 of
  [formats/nuget.md](../spec/formats/nuget.md)): the answer holds the packages the caller may read there, as without the rung.
- **A property selects like a name.** `property=key=value` (Q-API-559) matches the live files whose properties hold every pair
  exactly; the rows go through the same listing decision, so a property of a file the caller
  may not list neither shows nor counts.
- **Bounded work.** A page reads at most 10,000 rows while it skips files the caller may not list, one statement per rung until the
  page is full, in the `read` or `anonymous` rate class. The repositories of the request are a list of ids in the statement, so a
  repository the caller does not read is not read at all.

## Who depends on a package

"Used by" of a version's page (`GET /api/v1/packages/{packageId}/versions/{version}/dependents`) and the package list's filter `dependsOn` read across
every project too ([api-and-ui.md](../spec/api-and-ui.md) R-API-086, Q-API-458). Subject: which packages depend on a name, with the range
and the kind each asks for, all of it a publisher's text in a version the caller may read.

- The repositories are decided before a row is read: the package list's scope (the endpoint's exposure included) names the
  repositories of the format the caller reads whole or row by row, and the statement walks the index `package_dependencies_by_name
  (repo_id, name)` for those alone. A dependent in a repository the caller may not read is not listed, not counted (`total`) and not
  read, so it adds nothing to the time either (measured: 5,000 hidden dependents beside 5,000 readable ones, 23 ms against 31 ms for a
  reader of both).
- The version on the page is read as every read of a version: one the caller may not read answers `404`, the same answer as a version
  that does not exist, so the read tells no more than the version's own page. The marks (Q-API-490) hold each dependent's ranges against
  that version and against the names its visible rows provide, and choose among the dependent's versions in the repositories the caller
  reads, by the same visibility as the list: neither the version shown nor a mark depends on a version the caller may not read. The
  planner may find the ≤ 50 shown dependents by the index on the name alone and test the repository on the package row (measured with
  50,000 packages): a package of the same name in a repository the caller may not read is then probed, one row per name and repository,
  never its versions or relations. The names a Debian package provides are read from its visible versions only.
- `whole` says whether the caller reads every repository of the format whole. It is the same for every package and says nothing of a
  dependent; what it tells is that a repository of the format exists that the caller reads only in part or not at all.
- The texts (names, ranges, kinds) are shown as text, never as markup; a name is a link only to the dependent's page in Quader.

## Which of a chart's images are held here

The page of a Helm chart leads to its images (`GET /api/v1/packages/{packageId}/versions/{version}/images`,
[formats/helm.md](../spec/formats/helm.md) R-HELM-022). Subject: whether this installation holds an image a chart names, and what is known
of it. The names are a publisher's text.

- The chart's version is read as every read of a version: one the caller may not read answers `404`.
- The repositories an image is looked for in are those of the caller's own scope, decided before a row is read. An image in a repository the
  caller may not read is answered like one no repository holds, and a virtual repository leads to its members only for a caller who may
  read it.
- A name is looked for where it points alone (an address of this installation, or a remote of that registry). A chart therefore cannot make
  its page show the grade of an image of the same name from another registry.
- The malware state and the grade follow the rules of the package list for the repository that holds the image. An anonymous caller gets
  the public ones.
- No upstream is asked, so opening a chart's page tells no registry anything. At most 64 images are read of a chart.

## The admin area

The owner's rule (R-UI-099) is a rule of navigation: the field opens a route under `/admin` only for a suggestion marked **Admin
area**, shown to a holder of the system role `admin` and picked explicitly, through one gate function of the UI. It is not access
control: the admin area's screens are decided by the API as before, and the operation answers users and groups to every holder of
`identities:read`, whatever the UI shows.

## What the browser keeps

The frequently visited repositories and projects are kept in `localStorage` under `quader.frequent.<principal ID>` (R-UI-096):
qualified names, keys, visit counts and times, no secret (R-UI-043). A stored repository is shown only after the repository list has
confirmed that the caller still sees it (`GET /api/v1/repositories?name=…`, R-API-063), which answers a name that does not exist and
one the caller may not see alike.

## What this does not cover

### H-2615 · The time of a file search grows with files the caller may not list in a repository it reads in part

Stage: the file search (R-API-028), for a caller who reads a repository in part. The statements read the matching rows of that
repository in order and the decision drops those it may not list, at most 10,000 per page; so the time of a page, and whether it ends
short with a cursor, depends on how many hidden files sort before the next listable one. The answer's rows do not. Live wherever such
a grant exists; the same kind of gap as H-985. What makes it real: a caller who times many searches against a repository he reads in
part, which tells him roughly how many files there match a name he may not list.

### H-5027 · A long path glob still costs up to ninety times a usual one

Stage: the file search (R-API-028), for any caller of it, without a credential where a public repository exists. The bound of 32 star
wildcards (Q-API-631) leaves the other characters to the 1,024 bytes, and each `?` or literal behind a `**` is one more state the
expression can be in. Measured once on 2026-12-24 (PostgreSQL 18.7 of the integration stack's image, the expression alone over 100,000
paths of 59 characters on average, one process, best of three, other builds beside it):

| Glob | Time for 100,000 paths |
|---|---|
| `**/*.msi` | 0.05 s |
| 32 star wildcards and a short literal | 0.4 to 0.7 s |
| The dearest found that is accepted: 32 `**/` or `**?`, then `?` or literals up to 1,024 bytes | 3.7 to 4.2 s |
| 340 `**/`, refused since Q-API-631 (one run) | 38 to 42 s |

Over paths with a name of about 245 characters it took 2.5 s for 10,000. Live wherever the file search is. What bounds it:
`database.request_statement_timeout` (5 s) per statement and the `read` or `anonymous` rate class. What makes it real: many such searches
at once on an installation where the caller reads hundreds of thousands of files.

### H-985 · The time of a suggestion, and which names fit its bound, depend on names the caller cannot read

Component: the package statements of R-API-064 ([search.sql](../../internal/meta/postgres/queries/search.sql)) and the in-process
match over the grant index ([search_api.go](../../internal/api/v1/search_api.go)).

Subject: a caller who times many suggestion requests, and a caller who reads a repository in part. The B-tree and GIN scans meet the
matching names of every repository before the filter on the repositories the caller reads, and the in-process match runs over every
repository of the index before the decision, so the time of an answer grows with matching names the caller cannot read; the answer
of a caller who reads its repositories whole does not. In a repository the caller reads in part, the 200 candidate rows of a
statement are cut before each is decided, so many unreadable names that sort before a readable one can keep it out of the answer
and out of `more`. Live since the suggestions are built; the same kind of gap as
[H-299](permissions.md#h-299--the-cost-of-a-package-list-for-a-caller-with-row-level-grants-depends-on-versions-the-caller-cannot-read).
What bounds it: the rate classes, the noise of the network against a difference of milliseconds, and the results page, whose
package list decides every candidate version. What makes it real: a very large repository the caller cannot read and a caller that
can measure many requests from close by, or a repository with thousands of names that sort before the one a caller with a
path-scoped grant looks for.

### H-986 · Search texts are in the request log with the principal

Component: the request log of R-OPS-010 in [operations-and-observability.md](../spec/operations-and-observability.md) (`path` with
its query string, `log.request.redact_query_params`).

Subject: every user of the field. Each settled text is one request, so the log holds a trail of what a person typed, with its
principal ID. Live since the suggestions are built. An operator can add `q` to `log.request.redact_query_params`, which redacts the
`q` of every list as well. What makes it real: a reader of the logs who should not learn what users search, such as the name of an
unreleased product.

### H-987 · The frequently visited names stay in the browser profile

Component: the store `quader.frequent.<principal ID>` of R-UI-096.

Subject: a user on a shared operating-system account or browser profile. Sign-out does not clear the store
([frequent-places.ts](../../web/src/app/core/frequent-places.ts)), so whoever can read the profile's storage reads the qualified names of
the repositories and the keys of the projects the user opened, and how often. Live. What makes it real: a shared workstation.

*Kept on 2026-12-02 by the development agent (decision #27):* the browser's own history holds the same repository and project names, so
clearing the store at sign-out would end the feature for every user without closing what a shared profile shows.

### H-2220 · In a repository read row by row, the rows the reader may not read are walked

Stage: "Used by" and the filter `dependsOn` (R-API-086), for a repository the caller may read only in part (a grant narrowed to package
patterns, or include or exclude patterns of the repository). The index walk reads every row of that repository on the name, and the
list's visibility then drops those the caller may not read: they are neither listed nor counted, but their number adds a row's time each.
Live wherever such a grant exists; what makes it real is a caller who times the read of a name against a repository he reads in part,
which tells him roughly how many packages there depend on it.
