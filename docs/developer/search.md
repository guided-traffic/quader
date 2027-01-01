# Searching names

The searches of names. On the trigram indexes: the file search (`GET /api/v1/search/items`, R-API-028), the suggestions' kinds `file` and
`package` (R-API-060 to R-API-064), the package list's text (`GET /api/v1/packages?q=`, R-API-029), and the similar rung of NuGet's
protocol search and autocomplete ([nuget.md](nuget.md#search), Q-NUGET-180). The other kinds of the suggestions and the documentation
across collections match in their own way ([below](#the-other-searches)). The rules are in
[api-and-ui.md](../spec/api-and-ui.md) (R-API-028, Q-API-274, Q-API-500 to Q-API-503); what a caller may learn through them is in
[security/search.md](../security/search.md).

## The ladder

Every search on the trigram indexes matches a folded name ([textfold](../../internal/textfold/textfold.go), Q-HA-511) on one ladder, best first
([match.go](../../internal/textfold/match.go), `textfold.Match`):

| Rung | The name … | Read through | From |
|---|---|---|---|
| `exact` | equals the text | B-tree of the folded name, the range `[low, high)` (`PrefixBounds`) | 2 characters |
| `prefix` | starts with it | the same range, in the name's order | 2 |
| `word` | has a word that starts with it: the text follows a character of ASCII that is no letter or digit (`WordStart`, a fixed bracket of separators, so pg_trgm reads the word's start from it) | trigram GIN (`~`) | 2 |
| `part` | holds it anywhere else (`Contains`, `LIKE` with `%`, `_`, `\` escaped) | trigram GIN (`LIKE`) | 3 |
| `similar` | holds as a whole word one of the 8 words of all names most like the text (`SearchSimilarWords`: first those one edit away, `NearOf`, then those of pg_trgm's `similarity` ≥ 0.4, `SimilarityThreshold`, set in every search's transaction; words that hold the text are left out, their names are parts) | the vocabulary's trigram GIN (`%`), its primary key and `search_words_reverse`, then per word the name's trigram GIN or the name's order (`WholeWords`) | one word of 4 |

`MatchOf` is the same ladder in Go, for the rung a row reports (`match`) and the rank of a package suggestion.

**One edit away** ([near.go](../../internal/textfold/near.go), [Q-API-13410](../spec/api-and-ui.md#q-api-13410--a-word-one-edit-away-is-found-by-an-edit-distance-beside-the-trigrams)): a letter missing, one too many or another, or two
neighbours swapped, in a text of one word of 4 to 41 characters. Such a word starts with the first half of the text (a range of the primary key)
or ends with the second (a range of `search_words_reverse`), and `search_one_edit` checks what the ranges hold; the texts with two neighbours
swapped are looked up as they are, because `levenshtein` counts a swap as two edits. Among the 8 words a swap comes first (score 2: it keeps
every letter), then the other edits (1 + the similarity), then the words that are only similar.

## The file search

```text
GET /api/v1/search/items?name=setup
  │
  ├─ parseFileSearch           parameters, at_least_one, glob → bounds + anchored regex + LIKE of the last segment
  ├─ fileSearchScope           snapshot of the repositories; the request's index; per addressed repository ReadScopeOn:
  │                            ReadAll → whole, ReadRows → decided per row, ReadNone → left out
  ├─ files.Service.Search      the rows of repositories read in part: PathsAllowed(KindMetadata, Listing: true), as a folder's entry
  │    └─ items.Store.Search   one transaction: FileSearchSettings, then one statement per rung until the page is full
  └─ fileHits → fileHit        package and version (SearchFileVersions, one read for the page), the repository's disabled, malware
```

A hit read through a virtual repository carries it (`items.Hit.Addressed`). On an endpoint with exposure rules the row, its addresses and
the filters `project`, `format` and `class` read that repository (`Subject.Shown`, [endpoints.md](endpoints.md)); the malware state and
the label read the one that holds the file.

| File | Responsibility |
|---|---|
| [search_items_api.go](../../internal/api/v1/search_items_api.go) | Parameters, checksums, globs, the scope of repositories, the rows of the answer, the suggestions' kind `file` |
| [files/search.go](../../internal/files/search.go) | The read rule of a row of a repository read in part (the Files listing's, never `MayReadPath`); `ItemVersion`, a file's package for its description, as a hit names it |
| [items/search.go](../../internal/items/search.go) | The steps of an order, the keyset per step, the scan bound, the cursor (sealed for a hidden row), `FillFolds` |
| [file_search.sql](../../internal/meta/postgres/queries/file_search.sql) | `SearchFilesByName` (tiers 0 to 3 and 9), `SearchFilesSimilar`, `SearchFilesByModified`, the position of a sealed cursor, the fill |
| [00214_file_search.sql](../../internal/meta/postgres/migrations/00214_file_search.sql) | `pg_trgm`, `items.name_fold` and the indexes ([database.md](database.md#the-file-search-and-the-trigram-indexes-00214)) |

- **Steps.** `relevance` with a name reads tier 1 (equal and prefix: the exact name sorts first in byte order), tier 2 (word start),
  tier 3 (part, from 3 characters), then the similar rung (a text of one word from 4), each ordered by `(name_fold, id)` and each run
  only while the page has room. The similar rung first reads the words like the text from the vocabulary (`SearchSimilarWords`, under a
  millisecond), then `SearchFilesSimilar`: one `UNION ALL` branch per word, at most 8, each planned for its word (a rare word reads
  `items_name_trgm`, a common one walks `items_name_fold` to the page), in the order of the word's similarity, then of the name; a row of a
  later word that holds an earlier one is dropped in Go (`Hit.dup`), since a filter for it would make a walk read every name. `name` and `modifiedAt` read one statement with every rung (tier 9). Each statement
  is planned for its values (`plan_cache_mode = force_custom_plan`): the `CASE` on the tier and every empty filter fold to constants,
  and the planner chooses between a walk of `items_name_fold` that stops at the page (a common text) and the trigram index (a rare one).
- **Property.** Each statement keeps the files whose id is in an array of the pairs' rows (`prop_keys`, `prop_values`, one row per
  pair, grouped by item, every pair required) read by `item_properties_lookup`; the files are read by `items_pkey`, so a rare or absent
  pair costs its rows, not a walk of every item ([measured](../spec/api-and-ui.md#r-api-028--artifact-search)); with no pair the
  condition folds away. A search by property alone reads one statement without a tier (0), in the order of the name (Q-API-559).
- **Cursor.** `["v", step, score, name_fold, id, modified_at, word]` after a row the caller sees (the similar word for the last rung); `["h", step, seal]` after a row it may not
  list (the id sealed by the ring's cursor key, read back with `SearchFilePosition`); `["s", step]` at the start of a step. A page reads
  at most 10,000 rows while it skips hidden ones, in chunks that double from `limit + 1` to 5,000.
- **No per-format code.** A file's package comes from `items.version_id`; a format adds nothing to the search or its tests.

## The screens

The top bar's field and the results page are the web UI's ([R-UI-095 to R-UI-099](../spec/api-and-ui.md#r-ui-095--one-search-field-in-the-top-bar-for-every-caller),
[R-UI-015](../spec/api-and-ui.md#r-ui-015--search)); files are one more kind of both, with nothing per format.

| File | Responsibility |
|---|---|
| [search-model.ts](../../web/src/app/features/search/search-model.ts) | The kinds of a filter (`kindsOf`: under **All** `file` after `package`), the group **Files** and its entries, `gate` |
| [search-files.ts](../../web/src/app/features/search/search-files.ts) | The tab Files: its list head and drawer, the rows (the size under the name, one act for every format, Q-UI-1764), the empty and `at_least_one` states, the sort, `live()` every 30 s |
| [file-search.ts](../../web/src/app/features/search/file-search.ts) | The address's filters to the API's parameters: `isChecksum` (the server's `parseChecksum` forms), days to RFC 3339 (`To` included, `[from, to)`), `fileSortOf` |
| [search-results.ts](../../web/src/app/features/search/search-results.ts) | The tabs; the filters of the tab Files as inputs of the address; `live()` of the other tabs' shown list |
| [folder-view.ts](../../web/src/app/views/files/folder-view.ts) | `searchFiles`: the filter's note links to the tab Files for this repository and folder (the main application only) |

- **Checksum or name.** The tab sends the top bar's text as `checksum` when `isChecksum` says it is one, else as `name` (from 2
  characters); with neither and no path it sends nothing and says what to type. A `422` with the field error `invalid_value` and the reason `at_least_one` (an
  unselective glob) is that same state, not an error notice (`filterRequired`).
- **What matched.** A row's name is bold where it holds the text (`highlight`, the suggestions' function), except a row whose `match` is
  `similar`, which carries **Similar name** instead. The field's entries do the same for every kind but the pages (`SearchEntry.similar`).
- **Live.** Each tab reads its shown rows again in place every `LIVE_SLOW_MS` while seen (`PagedResource.refresh`); a tab not shown is
  not rendered (`<quader-tab-group>`), so it reads nothing.
- **Tests.** `search-files.spec.ts` (the tab, the forms of a checksum, the days, the chips, the sort, live), the kind in
  `search-field.spec.ts` and `search-gate.spec.ts` (every way out of the field, the filter **Files** among them), the folder's link in
  `repository-files.spec.ts`; renders `search-results-files*` and `search-field-files` over the seed of
  [search-files.ts](../../web/e2e/renders/search-files.ts).

## The package searches

- **Suggestions** ([suggest.go](../../internal/packages/view/suggest.go) `suggestStatements`): statement A (prefix), B (words), and C
  (`SearchPackagesByTrigram`: a part or a similar name over `packages_name_trgm`, the parts first, then those one edit away, then the most similar), each only
  while the readable packages found leave room. A row of C is ranked by `ladderRank`, the better of its name and display name.
- **The list's text** (`PackageViewList`): `vis` keeps the versions of the packages whose name or display name holds `q` or a similar
  word (`q_similar`, `view.SimilarRe`: one statement for the words before the list), and of the versions the format matched (`q_ids`), as
  `p.id = ANY(ARRAY(…))` over a `UNION` whose parts each read `packages_name_trgm`, so the aggregation reads the matching packages only;
  the relevance is 5000 to 1000 by the rung, plus the format's rank. `Service.read` sets the similarity threshold with the JIT switch.
- **The length of the text**: 256 characters in a list (`edge.CheckFilter`), 100 in the suggestions; `textfold.Pattern`, which the formats'
  own texts are searched with, matches nothing above 1,024 code points (Q-API-640).
- **What a format's own index serves.** `deb_binaries_control_trgm`: the text of a search in the control data of Debian packages
  (`DebFindVersions`, [Q-DEB-73950](../spec/formats/debian.md#q-deb-73950--the-search-in-the-control-data-of-debian-packages-reads-a-trigram-index)).
- **The vocabulary** (`search_words`, 00214): the words of every file's and package's folded names, added by triggers on `items` and
  `packages` (`search_words_of`), and of the documentation entries' names, added by `PutDocs`; 9,894 words for the 1,020,000 names below. It is what keeps the similar rung's cost independent of
  how many names hold a word.

## The other searches

| Search | A name that holds the text | A name like it (one word of 4 characters or more) | Cost |
|---|---|---|---|
| Suggested repositories and projects ([search_match.go](../../internal/api/v1/search_match.go) `orSimilar`) | `repositoryRank`, `projectRank`: 0 to 3 | rank 4: `textfold.Likeness`, pg_trgm's `strict_word_similarity` and one edit in Go | every row, in memory |
| Suggested users, groups, service accounts, tokens ([search.sql](../../internal/meta/postgres/queries/search.sql)) | `m.score` 3 | `m.score`: `strict_word_similarity`, 1 more with a word one edit away (`search_words_near`), ≥ `least` (`textfold.LeastSimilarity`: 0.4, or 3 for a text without the rung) | every row of the kind, once (`OFFSET 0`) |
| The lists `GET /api/v1/repositories?q=`, `GET /api/v1/projects?q=` | `queryMatches`, `projectMatches` | a second pass over the rows, only when the first found nothing the caller sees (Q-API-7501) | every row, in memory |
| A project's members `GET /api/v1/projects/{projectKey}/members?q=` ([project.sql](../../internal/meta/postgres/queries/project.sql) `ProjectMemberPage`) | `m.rank`: 0 to 3 | none ([Q-API-44100](../spec/api-and-ui.md#q-api-44100--a-projects-members-are-a-paged-list-with-a-search-the-best-match-first)) | every member of the project |
| The documentation across collections ([docs_search_api.go](../../internal/api/v1/docs_search_api.go) `docSearch`) | tiers 0 to 3, through the index of the words | tiers 4 to 11, `3 +` the place of the similar word: `SearchSimilarWords`, then the same statements with any of the 8 words, only when the page has room (Q-ANS-20240) | the versions with such an entry |
| A Bastion's packages and documentation ([catalogue](../../internal/bastion/catalogue/reader.go) `Search`, `SearchDocs`) | `rung` 0 to 2, its texts 3; tiers 0 to 3 | `rung` 40 to 47, tiers 4 to 11: the 8 words of the names the search shows (`textfold.Vocabulary`), then the names that hold one ([Q-BAS-137430](../spec/bastion.md#q-bas-137430--a-bastion-finds-a-misspelled-name-by-the-words-of-the-names-it-holds)) | in memory: the words that share a trigram with the text, or, outside ASCII, its start or its end; the names, descriptions and keywords are kept folded |

- **Two measures, one threshold.** `strict_word_similarity` compares the text with the closest run of whole words of a name, `similarity`
  with one word of the vocabulary. They agree where one word is meant; the first also finds `npmlocal` for `npm-local`. The integration test
  `TestR_API_062_AMisspelledNameIsFoundInEveryKind` holds `Likeness` to PostgreSQL's number, one edit included.
- **Measured once** (2026-12-26, a throwaway PostgreSQL 18.7, 50,000 rows like users', the machine loaded): `strict_word_similarity` 206 ms,
  each word of the name by `similarity` 346 ms, by `search_words_of` 576 to 636 ms.
- **Who takes a similar name.** `holdsText` of [search-text.ts](../../web/src/app/shared/ui/search-text.ts) marks a suggestion whose names do
  not hold the text, so that Enter alone never takes it in the principal fields and the audit log's search.
- **Which name is similar.** `similarNames` of [search_match.go](../../internal/api/v1/search_match.go) compares each name of an answered
  repository, project and user by itself (`Likeness`, in memory) and names those that are like the text; all of them when only their run
  together is. The top bar's field (`SearchEntry.similar`) and the tabs of the results page
  ([similar-mark.ts](../../web/src/app/features/search/similar-mark.ts)) put **Similar name** beside that name, once where the two
  stand in one line or cell. A package's and a documentation
  entry's answer carry `similar`, a file's `match`; a group has one name (`holdsText`)
  ([Q-UI-13410](../spec/api-and-ui.md#q-ui-13410--every-suggestion-that-only-resembles-the-text-says-similar-name)).

## Measured at 1,000,000 files

A measurement, not a test (`TestMeasureTheFileSearch` in [files_measure_test.go](../../test/integration/querybudget/files_measure_test.go),
run with `QUADER_TEST_MEASURE_FILES=1`), on 2026-12-06: the integration stack (PostgreSQL 18.6), 1,000,000 tiny file rows in 100 generic
repositories written by SQL, one blob for every ten files, names of the development data's shapes built of 61 words ("plugin" a word of
about a fifth of them, "setup" of a few percent, `QuaderSetup-<n>.msi` ten files), and 100,000 npm packages; an administrator, one
replica; the median of five requests after a first. Other builders ran on the machine beside it.

The machine ran other builders beside it (load average 30 to 39 on 20 cores during the run of the numbers below); a statement's time
under `EXPLAIN ANALYZE` is the steadier figure.

| Request (`GET`) | Before the vocabulary | After |
|---|---|---|
| `/api/v1/search/items?name=quadersetup` (10 files: part) | 76 ms | 48 ms |
| `…?name=quadrsetup` (a letter missing in a long word: similar) | 91 ms | 77 ms |
| `…?name=plugin` (a word of a fifth of the files: prefix and word start fill the page) | 26 ms | 52 ms |
| `…?name=plugn` (a letter of `plugin` missing: similar at 0.4) | 891 ms, not found at 0.5 | 63 ms, 50 rows |
| `…?name=pluginn` (a letter added: similar) | 923 ms | 64 ms |
| `…?name=pluign` (two letters swapped: no similar word before 00376) | 63 ms | 31 ms |
| `…?name=setup` (word start, part) | 42 ms | 23 ms |
| `…?name=re`, `…?name=qz` (two letters, common and absent) | 31 ms, 12 ms | 19 ms, 8 ms |
| `…?name=zzzzzz` (nothing holds it: every rung runs) | 37 ms | 22 ms |
| `…?checksum=<sha256>` (10 copies), `…?pathGlob=**/*.msi` | 24 ms, 45 ms | 12 ms, 11 ms |
| `…?name=plugin&sort=name`, `&sort=-modifiedAt`, the second page | 56, 71, 42 ms | 32, 41, 25 ms |
| `/api/v1/search/suggestions?q=quadrsetup&kind=file`, `q=plugin&kind=file`, the top bar with files | 29, 14, 72 ms | 28, 20, 46 ms |
| `/api/v1/packages?q=plugin&sort=relevance&limit=50` (100,000 packages, 3,260 hold it) | 251 ms | 114 ms |
| `…?q=plugn`, `…?q=pluign`, `…?q=quadrsetup` | not measured, 141 ms, 285 ms | 162 ms (50 rows), 70 ms, 101 ms |
| `/api/v1/search/suggestions?q=plugn&kind=package`, `q=pluign`, `q=uadersetu` | not measured, 120 ms, 173 ms | 92 ms, 43 ms, 59 ms |

The statements under `EXPLAIN (ANALYZE, BUFFERS)` with the values the service sends: the similar rung for `pluginn` 29 ms (4,972 ms in
the first build of the slots, whose branches filtered the earlier words and walked every name), for `plugn` 6 ms, for `quadrsetup` 0.5
ms; tier 1 for `plugin` 0.1 ms, tier 2 for `plugin` 3.4 ms and for `re` 12 ms (the trigram index reads the word's start from the
expression; with a negated bracket of separators it read every row, 370 ms for `qz` in the first run), tier 3 for `setup` 103 ms and for
`quadersetup` 0.3 ms, the order of the name with every rung 5 ms, of the time 0.3 ms, a checksum 0.07 ms. The package list's statement:
32 ms for `q=plugin` and 47 ms for `q=plugn`, against 589 ms when every package passes the prefilter, which is what it read before
(every visible version, then the text per package, H-1683).

**The ways of the similar rung, measured on the same rows** (`QUADER_TEST_MEASURE_ALTERNATIVES=1`, SQL beside the product, the median of three
`EXPLAIN ANALYZE`): the trigram index over the names (the first build) took 0.29 to 1.77 s for the typos `pluginn`, `plugn`, `pluign`,
`plugen`, `setpu`, `dockr`; a GiST index read nearest first (`<<<->`, the 51 nearest, then the threshold) 0.5 to 2.3 s, a 139 MB index
built in 26 s, a file row's write 48 % dearer; the vocabulary 0.1 to 30 ms for those words once each word was planned as a constant
(2.1 s and 3.8 s while one statement looked the names up per word through a lateral join, planned without its word). The vocabulary
was built.

### The words one edit away, measured

The same measurement on 2026-12-27, with 50,000 users more, on PostgreSQL 18.7 and a machine with a load average of 26 to 36 on 20 cores. The
requests were timed twice, because the first run stopped before the plans; both medians stand here; their distance shows
how much the machine's load weighs. The plans are the second run's; a swap had the score of the other edits then.

| Request (`GET`) | Medians of the two runs | Rows |
|---|---|---|
| `/api/v1/search/items?name=pluign` (a swap; nothing found before) | 40 ms, 267 ms | 50 |
| `…?name=setpu`, `…?name=kbue` (swaps in words of five and four letters) | 40 and 53 ms, 221 and 97 ms | 50 |
| `…?name=plugn`, `…?name=plugin` (for comparison) | 51 and 26 ms, 197 and 136 ms | 50 |
| `/api/v1/packages?q=pluign&sort=relevance&limit=50` | 129 ms, 177 ms | 50 |
| `/api/v1/search/suggestions?q=pluign&kind=package`, `q=setpu` | 90 and 73 ms, 102 and 97 ms | 5 |
| `/api/v1/search/suggestions?q=praker&kind=user` (50,000 users), `q=parker` | 358 and 319 ms, 345 and 318 ms | 5 |

| Statement (`EXPLAIN ANALYZE`) | Time |
|---|---|
| `SearchSimilarWords`, 9,894 words | 12 to 15 ms, of which the ranges and the swaps about 0.1 ms: with so few words the planner reads the table for the trigrams |
| `SearchSimilarWords`, 983,357 words (random ones added) | 0.6 to 1.6 ms, every part through its index |
| `SearchFilesSimilar` for `pluign`, `setpu` | 19 ms, 16 ms |
| `SearchUsers` for `praker`, 50,000 users | 387 ms; 240 ms without the edit distance |

`search_words_reverse` takes 0.4 MB with 9,894 words and 34 MB with 983,357 (the primary key 45 MB, the trigram index 27 MB). 10,000 file rows by
one `INSERT` took 0.88 s, as before.

Writing a file row: 10,000 rows by one `INSERT` took 0.84 s with the indexes and the vocabulary's trigger of 00214 and 0.37 s without
them (84 and 37 µs a row); the trigger alone added about 12 % in the comparison of the alternatives. The sizes at 1,000,000 files:
`items` 208 MB, `items_live_path` 92 MB, `items_name_trgm` 62 MB, `items_name_fold` 53 MB, `items_modified` 31 MB, `blobs_sha512` 12 MB
(100,000 blobs), `search_words` with its index 2.8 MB.

## What is not built

- A similar name for a text of several words, in any search ([Q-API-13411](../spec/api-and-ui.md#q-api-13411--a-misspelled-word-is-found-only-when-it-is-the-whole-text),
  [H-5128](../spec/api-and-ui.md#h-5128--a-misspelled-word-in-a-text-of-several-words-finds-nothing)).
- A name wholly outside ASCII gets no trigrams under the C character type ([H-2612](../spec/api-and-ui.md#h-2612--a-name-of-letters-outside-ascii-is-matched-as-a-part-through-a-wider-read)):
  of its similar names only those one edit away are found.
- The similar rung follows the 8 words of all names most like the text, readable or not
  ([Q-API-500](../spec/api-and-ui.md#q-api-500--every-search-of-names-matches-on-one-ladder-equal-prefix-word-start-part-similar)).
- The file search on a Bastion (Q-API-503).
