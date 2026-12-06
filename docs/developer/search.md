# Searching names

The searches of names that run on trigrams: the file search (`GET /api/v1/search/items`, R-API-028), the suggestions' kinds `file` and
`package` (R-API-060 to R-API-064) and the package list's text (`GET /api/v1/packages?q=`, R-API-029). The rules are in
[api-and-ui.md](../spec/api-and-ui.md) (R-API-028, Q-API-274, Q-API-500 to Q-API-503); what a caller may learn through them is in
[security/search.md](../security/search.md).

## The ladder

Every one of these searches matches a folded name ([textfold](../../internal/textfold/textfold.go), Q-HA-511) on one ladder, best first
([match.go](../../internal/textfold/match.go), `textfold.Match`):

| Rung | The name … | Read through | From |
|---|---|---|---|
| `exact` | equals the text | B-tree of the folded name, the range `[low, high)` (`PrefixBounds`) | 2 characters |
| `prefix` | starts with it | the same range, in the name's order | 2 |
| `word` | has a word that starts with it: the text follows a character of ASCII that is no letter or digit (`WordStart`, a fixed bracket of separators, so pg_trgm reads the word's start from it) | trigram GIN (`~`) | 2 |
| `part` | holds it anywhere else (`Contains`, `LIKE` with `%`, `_`, `\` escaped) | trigram GIN (`LIKE`) | 3 |
| `similar` | has a word like it: `strict_word_similarity` ≥ 0.5 (`<<%`, `SimilarityThreshold`, set in every search's transaction) | trigram GIN (`<<%`) | 4 |

`MatchOf` is the same ladder in Go, for the rung a row reports (`match`) and the rank of a package suggestion.

## The file search

```text
GET /api/v1/search/items?name=setup
  │
  ├─ parseFileSearch           parameters, filter_required, glob → bounds + anchored regex + LIKE of the last segment
  ├─ fileSearchScope           snapshot of the repositories; the request's index; per addressed repository ReadScopeOn:
  │                            ReadAll → whole, ReadRows → decided per row, ReadNone → left out
  ├─ files.Service.Search      the rows of repositories read in part: PathsAllowed(KindMetadata, Listing: true), as a folder's entry
  │    └─ items.Store.Search   one transaction: FileSearchSettings, then one statement per rung until the page is full
  └─ fileHits                  package and version (SearchFileVersions), malware member (one read for the page)
```

| File | Responsibility |
|---|---|
| [search_items_api.go](../../internal/api/v1/search_items_api.go) | Parameters, checksums, globs, the scope of repositories, the rows of the answer, the suggestions' kind `file` |
| [files/search.go](../../internal/files/search.go) | The read rule of a row of a repository read in part (the Files listing's, never `MayReadPath`) |
| [items/search.go](../../internal/items/search.go) | The steps of an order, the keyset per step, the scan bound, the cursor (sealed for a hidden row), `FillFolds` |
| [file_search.sql](../../internal/meta/postgres/queries/file_search.sql) | `SearchFilesByName` (tiers 0 to 3 and 9), `SearchFilesSimilar`, `SearchFilesByModified`, the position of a sealed cursor, the fill |
| [00207_file_search.sql](../../internal/meta/postgres/migrations/00207_file_search.sql) | `pg_trgm`, `items.name_fold` and the indexes ([database.md](database.md#the-file-search-and-the-trigram-indexes-00207)) |

- **Steps.** `relevance` with a name reads tier 1 (equal and prefix: the exact name sorts first in byte order), tier 2 (word start),
  tier 3 (part, from 3 characters), then the similar rung (from 4), each ordered by `(name_fold, id)` (the similar one by its score
  first) and each run only while the page has room. `name` and `modifiedAt` read one statement with every rung (tier 9). Each statement
  is planned for its values (`plan_cache_mode = force_custom_plan`): the `CASE` on the tier and every empty filter fold to constants,
  and the planner chooses between a walk of `items_name_fold` that stops at the page (a common text) and the trigram index (a rare one).
- **Cursor.** `["v", step, score, name_fold, id, modified_at]` after a row the caller sees; `["h", step, seal]` after a row it may not
  list (the id sealed by the ring's cursor key, read back with `SearchFilePosition`); `["s", step]` at the start of a step. A page reads
  at most 10,000 rows while it skips hidden ones, in chunks that double from `limit + 1` to 5,000.
- **No per-format code.** A file's package comes from `items.version_id`; a format adds nothing to the search or its tests.

## The package searches

- **Suggestions** ([suggest.go](../../internal/packages/view/suggest.go) `suggestStatements`): statement A (prefix), B (words), and C
  (`SearchPackagesByTrigram`: a part or a similar name over `packages_name_trgm`, the parts first, then the most similar), each only
  while the readable packages found leave room. A row of C is ranked by `ladderRank`, the better of its name and display name.
- **The list's text** (`PackageViewList`): `vis` keeps the versions of the packages whose name or display name holds `q` or is like it,
  and of the versions the format matched (`q_ids`), as `p.id = ANY(ARRAY(…))`, so the aggregation reads the matching packages only; the
  relevance is 5000 to 1000 by the rung, plus the format's rank. `Service.read` sets the similarity threshold with the JIT switch.

## Measured at 1,000,000 files

A measurement, not a test (`TestMeasureTheFileSearch` in [files_measure_test.go](../../test/integration/querybudget/files_measure_test.go),
run with `QUADER_TEST_MEASURE_FILES=1`), on 2026-12-06: the integration stack (PostgreSQL 18.6), 1,000,000 tiny file rows in 100 generic
repositories written by SQL, one blob for every ten files, names of the development data's shapes built of 61 words ("plugin" a word of
about a fifth of them, "setup" of a few percent, `QuaderSetup-<n>.msi` ten files), and 100,000 npm packages; an administrator, one
replica; the median of five requests after a first. Other builders ran on the machine beside it.

| Request (`GET`) | Median | Rows |
|---|---|---|
| `/api/v1/search/items?name=quadersetup` (10 files: part) | 76 ms | 10 |
| `…?name=quadrsetup` (a letter missing in a long word: the similar rung) | 91 ms | 10 |
| `…?name=plugin` (a word of a fifth of the files: prefix and word start fill the page) | 26 ms | 50 |
| `…?name=setup` (a word of a few percent: word start, part) | 42 ms | 50 |
| `…?name=re` (two letters: prefix, word start) | 31 ms | 50 |
| `…?name=qz` (two letters nothing holds) | 12 ms | 0 |
| `…?name=zzzzzz` (nothing holds it: every rung runs) | 37 ms | 0 |
| `…?name=pluign` (two letters of `plugin` swapped: not similar, H-2614) | 63 ms | 0 |
| `…?name=plugn` (a letter of `plugin` missing: 0.44, not similar) | 891 ms | 0 |
| `…?name=pluginn` (a letter added: similar to 200,000 names) | 923 ms | 50 |
| `…?checksum=<sha256>` (10 copies) | 24 ms | 10 |
| `…?pathGlob=**/*.msi` | 45 ms | 10 |
| `…?name=plugin&sort=name`, `&sort=-modifiedAt`, the second page | 56 ms, 71 ms, 42 ms | 50 |
| `/api/v1/search/suggestions?q=quadrsetup&kind=file`, `q=plugin&kind=file` | 29 ms, 14 ms | 5 |
| `…?q=plugin&kind=repository,package,project,file` (the top bar) | 72 ms | 10 |
| `/api/v1/packages?q=plugin&sort=relevance&limit=50` (100,000 packages, 3,260 hold it) | 251 ms | 50 |
| `…?q=pluign`, `…?q=quadrsetup` | 141 ms, 285 ms | 0, 10 |
| `/api/v1/search/suggestions?q=pluign&kind=package`, `q=uadersetu` (statement C) | 120 ms, 173 ms | 0, 5 |

The statements, under `EXPLAIN (ANALYZE, BUFFERS)` with the values the service sends: tier 1 for `plugin` 0.2 ms (a walk of
`items_name_fold`), tier 2 for `plugin` 3.5 ms and for `re` 25 ms (the trigram index reads the word's start from the expression; with a
negated bracket of separators it read every row, 370 ms for `qz` in the first run), tier 3 for `setup` 138 ms and for `quadersetup`
0.3 ms, the similar rung for `quadrsetup` 5.7 ms, the order of the name with every rung 76 ms, of the time 0.8 ms (a backward walk of
`items_modified`), a checksum 0.1 ms. The package list's statement for `q=plugin` took 29 ms with the trigram prefilter and 1,354 ms
when every package passes it, which is what it read before (every visible version, then the text per package, H-1683).

Writing a file row: 10,000 rows by one `INSERT` took 1.11 s with the indexes of 00207 and 0.53 s without them (111 and 53 µs a row;
in a quieter run 76 and 66 µs). The sizes at 1,000,000 files: `items` 208 MB, `items_live_path` 92 MB, `items_name_trgm` 62 MB,
`items_name_fold` 53 MB, `items_modified` 31 MB, `blobs_sha512` 12 MB (100,000 blobs).

**The threshold of the similar rung.** The trigram index hands the check every name that shares the threshold's share of the text's
trigrams, so a near variant of a word that starts a fifth of the names makes the check read those 200,000 names: `pluginn` and
`plugn` took 0.9 s at the threshold 0.5. At 0.4 (the first run) `plugn` and `plugen` are found, and `pluign` took 0.95 s as well;
0.5, pg_trgm's default, keeps that cost to fewer texts and finds a typo of a word of eight letters or more
([H-2616](../spec/api-and-ui.md#h-2616--a-near-variant-of-a-very-common-word-makes-the-similar-rung-read-every-name-that-starts-like-it)).

## What is not built

- The other searches (repositories, projects, people, tokens, the documentation) are not on the ladder
  ([H-2613](../spec/api-and-ui.md#h-2613--the-other-searches-are-not-on-the-ladder-yet)).
- A name wholly outside ASCII gets no trigrams under the C character type ([H-2612](../spec/api-and-ui.md#h-2612--a-name-of-letters-outside-ascii-is-matched-as-a-part-through-a-wider-read)),
  and two swapped letters are no similar name ([H-2614](../spec/api-and-ui.md#h-2614--two-letters-swapped-in-a-short-word-are-not-found-as-a-similar-name)).
- `property` of R-API-028 (R-API-026 is not built) and the file search on a Bastion (Q-API-503).
