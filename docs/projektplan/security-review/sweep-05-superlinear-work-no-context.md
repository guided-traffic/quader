# Security review · sweep 5: Work that grows faster than the input (or runs per request over stored data) in a loop that never looks at the context

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

A loop over entries an uploader, an upstream or a query chose does a linear search, a full rescan or a re-hash per entry, so a
document inside its byte bound costs n squared (or n times m) steps: `slices.Contains`/`slices.ContainsFunc` on the slice built
so far as a dedup, a map walked once per operation line, a prefix looked up in a map at every path separator for every link,
punctuation stripped one character at a time with a full count per step, an overlap check that runs only after every entry was
walked. The loop takes no `ctx` (or only checks it per page), so a deadline, a cancelled request or a lost job lease does not
stop it, and it often runs again on every read of the stored document or under a package or repository row lock. A related form:
a read route that scans or polls per request with no bound of its own (list every version folder, decompress a whole index per
missing file, wait for a change number that cannot come, a caller pattern with hundreds of wildcards or a huge character set
matched against every row). The correct sibling uses a map or sort for the dedup (the Terraform provider list parser), bounds
the count before the loop, checks `ctx.Err()` every N steps, and caches the parsed result.

First seen in: [SR-014](module-07-language-formats.md#sr-014), [SR-016](module-08-os-and-infrastructure-formats.md#sr-016),
[SR-024](module-08-os-and-infrastructure-formats.md#sr-024), [SR-026](module-08-os-and-infrastructure-formats.md#sr-026),
[SR-042](module-18-formats-added-later.md#sr-042), [SR-045](module-18-formats-added-later.md#sr-045),
[SR-084](module-04-management-api-a-to-m.md#sr-084), [SR-089](module-04-management-api-a-to-m.md#sr-089),
[SR-104](module-06-registry-formats-and-uploads.md#sr-104), [SR-123](module-08-os-and-infrastructure-formats.md#sr-123),
[SR-167](module-14-scanners-processes-format-host.md#sr-167), [SR-181](module-16-sql-coordination-deployment-secrets.md#sr-181),
[SR-197](module-18-formats-added-later.md#sr-197), [SR-205](module-19-shared-format-machinery.md#sr-205),
[SR-294](module-15-ci-federation-assistant-docs-search.md#sr-294).

What the reviewer says it read: I listed about 560 sibling places (384 slices sites of which about 290 are outside tests, about
60 merge/fold/version-list parsers, 42 textfold.Pattern callers plus about 20 compiled patterns, 19 job files and the timer
sites of the request path) and read about 190 of them in context; the rest (about 180 slices sites judged from the grep line
only, a dozen virtual merges, the hand-written matchers, most job handlers, the deb remote's reference lookups and several
waits) is listed under Not covered in the file.

## Findings

1 Medium · 4 Low · 1 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-055](#sr-055) | Medium | Confirmed | A PyPI upstream page's versions are deduplicated by a linear search per file, on every page read and file fetch |
| [SR-219](#sr-219) | Low | Confirmed | A Go upstream's version list is deduplicated by a linear search per line, at every request |
| [SR-220](#sr-220) | Low | Confirmed | Mirror plans of Conan and CRAN deduplicate an upstream's entries by a linear search and ignore their context |
| [SR-221](#sr-221) | Low | Confirmed | The Debian coordinate list is deduplicated by a linear search before its count is bounded |
| [SR-222](#sr-222) | Low | Confirmed | Ten more list endpoints and the VS Code REST search pass a text of any length into textfold.Pattern |
| [SR-312](#sr-312) | Info | Suspicion | A pub remote's listing is scanned once for every version the remote holds, at every read of the listing |

<a id="sr-055"></a>

### SR-055: A PyPI upstream page's versions are deduplicated by a linear search per file, on every page read and file fetch

- **Severity / CWE:** Medium / CWE-407
- **Status:** Confirmed (read: `index.Parse`, `parseJSON`, `parseHTML`, `upstreamPage`, `withHeld`,
  `deliveredFiles`, `remotePage`, `Rewrite`, `BeforeArtifact`, `memberFiles`, `heldFiles`, `projectPage`, the
  bound `MaxDocumentBytes`; the run time is computed from the bounds, not measured)
- **Fixed:** 2026-12-23, by the change "a very long version list of an upstream no longer slows down Terraform, PyPI, Go, Conan
  and CRAN remotes" (package SRF-LISTS-1; R-ARCH-028, R-PYPI-013, Q-ARCH-1582, Q-ARCH-1583). Versions and held files are found
  in maps, and a page of more than 100,000 files is refused while it is read. Measured by the builder: a page of 50,000 versions
  took 2.3 s before and 0.1 s after. The largest real page found, `ddtrace`'s, has 47,691 files in 31 MB and takes 0.3 s; it is
  parsed at each request, by decision (Q-ARCH-1584).
- **Module:** Sweep: Work that grows faster than the input (or runs per request over stored data) in a loop that
  never looks at the context
- **Location:** `internal/formats/pypi/remote.go:314` (`upstreamPage`, `slices.Contains(pg.Versions, v)` at
  line 336), `internal/formats/pypi/handlers_remote.go:65` (`withHeld`, `slices.ContainsFunc(pg.Files, ...)` at
  line 67 and `slices.Contains(pg.Versions, v)` at line 78), `internal/formats/pypi/handlers_local.go:112`
  (`projectPage`, `slices.Contains(p.Versions, v)` at line 158); bound
  `internal/formats/pypi/remote.go:47` (`MaxDocumentBytes`, 64 MiB); no count bound in
  `internal/formats/pypi/index/parse.go:71` (`parseJSON`) and `:129` (`parseHTML`); callers
  `internal/formats/pypi/handlers_remote.go:44` (`remotePage`, every read of a remote's project page),
  `remote.go:301` (`Rewrite`), `remote.go:369` (`BeforeArtifact`, every file the remote has not stored),
  `handlers_remote.go:240`, `catalogue.go:162`, `virtual.go:179` (`memberFiles`, every merge of a virtual)
- **Description:** an upstream's project page is bounded by its bytes only (64 MiB); neither reader of the
  page counts its files. `upstreamPage` keeps each version once by searching the slice built so far, for
  every file of the page. A page of n files with n distinct versions costs n squared over two string
  comparisons. The smallest entry that parses as a distribution of the project is about 25 bytes in the HTML
  form and about 40 bytes in the JSON form, so a page inside the bound holds 1.5 to 2.5 million files: on the
  order of 10^12 comparisons, tens of minutes of one core for one parse. `withHeld` adds the same shape once
  more: one scan of all the page's files for every file the remote holds. None of the three functions takes
  a context, so the work goes on after the client left and after the request's deadline. The parse is not
  cached: it runs again for every read of the page, for every fetch of a file the remote has not stored,
  for the catalogue and for every merge of a virtual repository that has the remote as a member.
  `deliveredFiles` in the same file does it right (a map), and so do `mergeFiles` (`virtual.go:229`) and the
  file-name dedup of `upstreamPage` itself (`seen` map at line 320). `projectPage` has the shape over stored
  rows: a local project with many versions pays it on every page read, but each version costs an upload.
- **Trigger condition:** control of an upstream's answer for one project page: the upstream's operator, a
  person who may create or edit a remote repository and points it at a host of theirs, or a network position
  on a plain-HTTP upstream. After the page is stored, any caller who may read the project in the remote or in
  a virtual repository above it starts the work with one GET, as often as the rate limit allows.
- **Impact:** availability: one request holds a core for minutes and cannot be cancelled; a few parallel
  requests take every core of a replica. No data is disclosed.
- **Fix recommendation:** bound the files of a page where it is read and keep the versions with a map:

  ```go
  const maxPageFiles = 200_000 // PyPI's largest pages are far below
  if len(up.Files) > maxPageFiles { return index.Page{}, 0, notAPage(project, "more files than a remote reads") }
  seenVersion := make(map[string]bool, len(up.Files))
  if v := d.Version.String(); !seenVersion[v] { seenVersion[v] = true; pg.Versions = append(pg.Versions, v) }
  ```

  In `withHeld` build one `map[string]bool` of the page's file names before the loop. Give `upstreamPage` a
  `ctx` and return `ctx.Err()` every few thousand files. Cache the parsed page by the stored document's
  digest, as the CRAN remote caches its parsed index (`parsedCache` in `internal/formats/cran/upstream.go`).
- **Regression test:** `internal/formats/pypi` (unit): `upstreamPage` of a generated page of `maxPageFiles+1`
  entries of 25 bytes each is refused as no page; `upstreamPage` with a cancelled context returns the
  context's error. A second test counts nothing but asserts the result of 2,000 files with 2,000 versions
  and with 1 version is the same list as before the change. Kilobytes to a few megabytes, milliseconds.
- **Dependencies:** [SR-024](module-08-os-and-infrastructure-formats.md#sr-024) (the same shape and the same fix),
  [SR-109](module-07-language-formats.md#sr-109) (the same missing count bound of the page);
  already reported in this class: [SR-016](module-08-os-and-infrastructure-formats.md#sr-016),
  [SR-026](module-08-os-and-infrastructure-formats.md#sr-026), [SR-042](module-18-formats-added-later.md#sr-042),
  [SR-045](module-18-formats-added-later.md#sr-045), [SR-104](module-06-registry-formats-and-uploads.md#sr-104),
  [SR-014](module-07-language-formats.md#sr-014)

<a id="sr-219"></a>

### SR-219: A Go upstream's version list is deduplicated by a linear search per line, at every request

- **Severity / CWE:** Low / CWE-407
- **Status:** Confirmed (read: `listed`, `remoteListed`, `memberVersions`, `Merge` of the Go virtual adapter,
  the bound `MaxDocumentBytes`; the run time is computed, not measured)
- **Fixed:** 2026-12-23, with SR-024, by the change "a very long version list of an upstream no longer slows down Terraform,
  PyPI, Go, Conan and CRAN remotes" (package SRF-LISTS-1; R-GO-011, Q-ARCH-1582). Measured by the builder: a list of 90,000
  versions took 7.94 s before and 42 ms after. The document's bound of 1 MiB stays the only one.
- **Module:** Sweep: Work that grows faster than the input (or runs per request over stored data) in a loop that
  never looks at the context
- **Location:** `internal/formats/go/handlers_remote.go:225` (`listed`, `slices.Contains(out, f[0])` at
  line 229), `:190` (`remoteListed`, the held versions searched in the list at line 212),
  `internal/formats/go/virtual.go:153` (`memberVersions`, line 174), `internal/formats/go/catalogue.go:67`;
  bound `internal/formats/go/remote.go:37` (`MaxDocumentBytes`, 1 MiB)
- **Description:** `listed` reads an upstream's `@v/list` line by line and keeps each canonical version once
  by searching the slice built so far. The list is bounded by 1 MiB only; a line is 7 to 11 bytes, so a list
  inside the bound names about 100,000 distinct versions: about 5 x 10^9 string comparisons, several seconds
  of one core. `remoteListed` and `memberVersions` then search the result once more for every version the
  remote holds. `listed` takes no context. It runs for every read of a remote's list, for the catalogue and
  for every merge of a virtual repository; the parsed list is not cached. The merge beside it
  (`virtualAdapter.Merge`, `seen` map at `virtual.go:117`) does it right.
- **Trigger condition:** control of an upstream's answer for one module's list (the upstream's operator, a
  person who may configure a remote, a network position on a plain-HTTP upstream); then any caller who may
  read the module, with one GET of `<module>/@v/list` per run.
- **Impact:** availability: seconds of one core per cheap request, not cancellable; parallel requests add up.
  The factor is small beside the PyPI and Terraform instances because the document's bound is 1 MiB.
- **Fix recommendation:** a `map[string]bool` in `listed` (and one lookup map of the listed versions for the
  held ones), a bound on the lines (for example 50,000), and `ctx.Err()` every few thousand lines.
- **Regression test:** `internal/formats/go` (unit): `listed` of a list above the line bound is cut or
  refused as the fix decides; `listed` of 3 lines with a repeat returns each version once in order. Bytes.
- **Dependencies:** [SR-024](module-08-os-and-infrastructure-formats.md#sr-024), [SR-055](#sr-055) (one helper for "each once,
  in order" would serve all three)

<a id="sr-220"></a>

### SR-220: Mirror plans of Conan and CRAN deduplicate an upstream's entries by a linear search and ignore their context

- **Severity / CWE:** Low / CWE-407
- **Status:** Confirmed (read: both `MirrorPlan` functions, `searchReferences`, `readResults`, the bounds
  `maxAnswerEntries` and `maxIndexEntries`, the Conan catalogue's `Package`; the run time is computed)
- **Fixed:** 2026-12-23, with SR-024, by the change "a very long version list of an upstream no longer slows down Terraform,
  PyPI, Go, Conan and CRAN remotes" (package SRF-LISTS-1; Q-ARCH-1582): both plans find an entry seen before in a map. The loops
  still do not look at their context, by decision (Q-ARCH-1584): their work is linear now.
- **Module:** Sweep: Work that grows faster than the input (or runs per request over stored data) in a loop that
  never looks at the context
- **Location:** `internal/formats/conan/mirror.go:86` (`MirrorPlan`, `slices.Contains(versions,
  r.VersionText())` at line 97; bound `internal/formats/conan/documents.go:34`, 100,000 results),
  `internal/formats/cran/mirror.go:89` (`MirrorPlan`, `slices.ContainsFunc(all, ...)` at line 105; bound
  `internal/formats/cran/upstream.go:41`, 200,000 entries)
- **Description:** both plans build the list of one package's versions (Conan) or source files (CRAN) from
  an upstream's answer and keep each once by searching the slice built so far. The count bounds exist, but
  they are large enough for the square to matter: 100,000 results of one name are 5 x 10^9 comparisons,
  200,000 index entries of one name are 2 x 10^10 closure calls, tens of seconds of one core each. Both
  functions take the job's context and never look at it inside the loop, so a mirror run whose lease was
  lost or that was cancelled keeps computing. The Conan catalogue reads the same answer correctly
  (`internal/formats/conan/catalogue.go:190`: sort, then `slices.Compact`).
- **Trigger condition:** control of the upstream's search answer (Conan) or source index (CRAN) and a mirror
  run of that remote for a name the answer repeats; the run is started by an administrator or the schedule.
- **Impact:** a worker slot is held for tens of seconds per planned name and does not stop on cancellation.
- **Fix recommendation:** Conan: collect, sort with `refs.CompareVersionTexts`, `slices.Compact`, as the
  catalogue does. CRAN: a `map[string]bool` of the files. Check `ctx.Err()` every few thousand entries.
- **Regression test:** `internal/formats/conan` and `internal/formats/cran` (unit, with the kit's upstream
  stub): a plan over an answer that names one version three times lists it once; a plan with a cancelled
  context returns the context's error. Bytes, milliseconds.
- **Dependencies:** [SR-197](module-18-formats-added-later.md#sr-197)
  (same format, other loop); the same helper as [SR-219](#sr-219)

<a id="sr-221"></a>

### SR-221: The Debian coordinate list is deduplicated by a linear search before its count is bounded

- **Severity / CWE:** Low / CWE-407
- **Status:** Confirmed for the order of the checks and the path from the body (read: `PutDebCoordinates`,
  `DecodeJSON`, `StrictUnmarshal`, `debCoordinates.Replace`, `CoordinateList`; the OpenAPI `maxItems: 32` is
  enforced by no production code, only by `apitest`); the run time is computed, not measured
- **Fixed:** 2026-12-23, with SR-024, by the change "a very long version list of an upstream no longer slows down Terraform,
  PyPI, Go, Conan and CRAN remotes" (package SRF-LISTS-1; R-DEB-009, Q-ARCH-1585): a list of more than 32 pairs is refused
  before its first pair is read (422 `validation_failed`), and a repeated pair counts.
- **Module:** Sweep: Work that grows faster than the input (or runs per request over stored data) in a loop that
  never looks at the context
- **Location:** `internal/formats/deb/coordinates.go:19` (`CoordinateList`: `slices.Contains(out, c)` at
  line 34, the bounds `maxCoordinates`, `maxRequestSuites`, `maxRequestComponents` only at line 46 after the
  loop), `internal/app/wire_deb_api.go:133` (`Replace`), `internal/api/v1/deb_coordinates.go:58`
  (`DecodeJSON` with `s.bodyLimit()`, `api.max_request_body_bytes`, 1 MiB by default, no upper bound in
  `internal/config/m1.go:66`)
- **Description:** the replacement of a file's coordinates decodes the whole body and hands every pair to
  `CoordinateList`. The function validates each value, searches the list built so far for the pair and only
  after the last pair compares the count with 32. A body of 1 MiB holds about 29,000 valid, distinct pairs:
  about 4 x 10^8 comparisons of two strings each, on the order of a second, before the request is refused
  with "at most 32 coordinates". The work grows with the square of the configured body bound. The list is
  built before the transaction, so no lock is held. `values` in `internal/formats/deb/handlers_upload.go:62`
  has the same order (the count is compared after the loop) but reads the query string, which the header
  bound keeps small.
- **Trigger condition:** a caller who passes the metadata read decision of the repository (the decision in
  front of `Replace`); deploy or delete is asked only after the list was built.
- **Impact:** a second or more of CPU for a request that is refused anyway; with a raised body bound more.
- **Fix recommendation:** refuse before the loop: `if len(pairs) > maxCoordinates { return OutOfRange(...) }`
  (duplicates then count against the bound, which the API's `maxItems: 32` already says).
- **Regression test:** `internal/formats/deb` (unit): `CoordinateList` of 33 pairs, all the same, answers the
  bound's error; of 32 distinct pairs it answers the list. Bytes, microseconds.
- **Dependencies:** none

<a id="sr-222"></a>

### SR-222: Ten more list endpoints and the VS Code REST search pass a text of any length into textfold.Pattern

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the missing bound on each path from the query string to `textfold.Pattern`;
  Suspicion for the size of the effect (the database's cost of a pattern of megabytes was not measured)
- **Fixed:** 2026-12-24, by the change "a very long search text no longer keeps the database busy for seconds" (package
  SRL-LISTTEXT-1; R-API-011, R-HA-013, R-VSX-010, Q-API-640). The bound of 256 characters stands where every list reads its
  filters, so it holds for each of them; the Open VSX search bounds `query` and `category` at 511 characters, as the gallery's
  search does.
- **Module:** Sweep: Work that grows faster than the input (or runs per request over stored data) in a loop that
  never looks at the context
- **Location:** `internal/api/edge/list.go:87` (`ParseList`, no bound on a filter's value) with the callers
  `internal/api/v1/vulnerabilities_api.go:169` (`q`, to `internal/vuln/store/api.go:127`),
  `internal/api/v1/malware_api.go:331` (to `internal/malware/store/store.go:719`),
  `internal/api/v1/signatures_findings.go:57` (to `internal/signatures/store/findings.go:62`),
  `internal/api/v1/delivery_rules_api.go:142` (to `internal/remotecuration/rules/store/store.go:596`),
  `internal/api/v1/users_api.go:80` (to `internal/auth/principal/manager.go:599`),
  `internal/api/v1/groups_api.go:49` (to `principal/groups.go:206`), `groups_api.go:309` (to
  `principal/serviceaccounts.go:330`), `internal/api/v1/project_accounts_api.go:36` (to
  `principal/projectaccounts.go:89`), `internal/api/v1/repository_accounts_api.go:50` (to
  `principal/repoaccounts.go:191`), `internal/api/v1/bastion_projects_api.go:34` (to
  `internal/bastionmain/distribution.go:152`); and outside `ParseList`
  `internal/formats/vsx/restsearch.go:108` (`restSearchParams`: `query` and `category` copied as they came),
  `internal/formats/vsx/localsearch.go:135` (`restSearch`), `internal/formatdata/vsx/local.go:144`
  (`Search`: three patterns), `internal/meta/postgres/queries/vsx.sql:164` (`VsxSearch`: the pattern against
  the ID, the display name, the description and every tag of every extension of the repository, no `LIMIT`)
- **Description:** the reported package list is not the only caller. Each list above takes `q` with
  `lq.First("q")` and hands it, unbounded, to a store that wraps it with `textfold.Pattern` for PostgreSQL's
  `~`; a character becomes a bracket expression of 14 to about 40 bytes, so the request line's 64 KiB become
  a pattern of 1 to 2.5 MiB that the database compiles and matches against every candidate row. The VS Code
  format's REST search `GET api/-/search` copies `query` and `category` without a length check into
  `VsxSearch`, which matches four columns of every extension of the repository and has no row limit. The
  same format's gallery query bounds every value to 511 characters (`internal/formats/vsx/query/query.go:33`,
  `MaxValue`), and the documentation search bounds its text (`internal/api/v1/docs_search_api.go:59`): those
  are the correct siblings.
- **Trigger condition:** the caller each endpoint admits: a signed-in user for the malware finds, the
  delivery rules and the findings lists within their scope; an administrator for users and groups; any
  reader of a VS Code repository (an anonymous one where it is public) for the REST search.
- **Impact:** database CPU and memory out of proportion to the request, on the shared metadata database, up
  to the statement timeout and the rate limit. No data is disclosed.
- **Fix recommendation:** one bound in `ParseList` for every declared filter value (`ListSpec` with a maximum
  length, 256 bytes by default), `MaxValue` applied in `restSearchParams`, and a cut or refusal inside
  `textfold.Pattern` above a constant as the second line. Give `VsxSearch` a row limit.
- **Regression test:** `internal/api/edge` (unit): `ParseList` refuses a declared filter above the bound with
  422. `internal/formats/vsx` (unit): `restSearchParams` refuses a `query` of 512 characters. Bytes.
- **Dependencies:** [SR-205](module-19-shared-format-machinery.md#sr-205) (the same fix in `ParseList` and `textfold.Pattern`),
  [SR-308](module-19-shared-format-machinery.md#sr-308), [SR-181](module-16-sql-coordination-deployment-secrets.md#sr-181)

<a id="sr-312"></a>

### SR-312: A pub remote's listing is scanned once for every version the remote holds, at every read of the listing

- **Severity / CWE:** Info / CWE-407
- **Status:** Suspicion (read: `remoteListingOf`, `hasEntry`, `upstreamListing.entry`, `readUpstreamListing`;
  not verified: how many versions of one package a remote realistically holds, which is the second factor)
- **Fixed:** 2026-12-23, with SR-051, by the change "a package's version list with millions of entries no longer takes a
  RubyGems, pub or Cargo remote's memory" (package SRF-DECODE-2; R-PUB-015): a version of a listing is found by an index over
  it, not by a scan for each version the remote holds.
- **Module:** Sweep: Work that grows faster than the input (or runs per request over stored data) in a loop that
  never looks at the context
- **Location:** `internal/formats/pub/held.go:65` (the loop over `stored` with `hasEntry`), `:87` (`hasEntry`),
  `internal/formats/pub/rewrite.go:55` (`entry`, a linear scan); bound `internal/formats/pub/remote.go:39`
  (16 MiB, no count bound)
- **Description:** `readUpstreamListing` deduplicates with a map, but drops it; `remoteListingOf` then asks
  `up.entry(version)` for every version row the remote holds, each a scan of all entries of the listing. A
  listing of 16 MiB holds some 250,000 entries; with h held versions that is h times 250,000 steps per read
  of `api/packages/<name>`. The held versions are archives the remote fetched, so h is bounded by what
  clients downloaded; the product stays small unless a package has thousands of stored versions.
- **Trigger condition:** control of the upstream's listing and many stored versions of the package; any
  reader of the listing.
- **Impact:** CPU per request in proportion to listing size times held versions; small in practice.
- **Fix recommendation:** keep the `seen` map of `readUpstreamListing` in `upstreamListing` (version to
  index) and answer `entry` from it.
- **Regression test:** `internal/formats/pub` (unit): `entry` finds the first, the last and no entry of a
  listing of three versions. Bytes.
- **Dependencies:** [SR-055](#sr-055) (`withHeld` there has the same shape)

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

None.

## Checked and found sound

| Defence | Where |
|---|---|
| Cargo: index lines and held versions joined by maps (`listed`, `stored`, `best`) | `internal/formats/cargo/remote_index.go:162`, `internal/formats/cargo/virtual.go:263` |
| Maven: upstream metadata versions kept once by a `seen` map; the virtual merge and the held versions by maps | `internal/formats/maven/metadata/read.go:77`, `internal/formats/maven/virtual.go:130` |
| Composer: held entries joined by a `listed` map; first entry per version by a map | `internal/formats/composer/virtual.go:275`, `:300` |
| Ansible: held versions by a `have` map; `MergeLists` by maps, then one sort | `internal/formats/ansible/held.go:54`, `internal/formats/ansible/merge/merge.go:58` |
| NuGet: leaves collected by a `seen` map, 32,768 leaves at most; held versions by a `have` map | `internal/formats/nuget/remote/catalog.go:241`, `internal/formats/nuget/held.go:48` |
| NuGet v2 scan: batches of IDs, `ctx.Err()` between batches, `$filter` bounded to 4096 bytes and 32 levels | `internal/formats/nuget/v2_store.go:228-271`, `internal/formats/nuget/odata/filter.go` |
| OCI tags list: 100,000 entries refused before any work, then sort and `slices.Compact`; held tags the same | `internal/formats/oci/remote_handlers.go:351`, `:369` |
| pub: the listing's versions kept once by a map; the catalogue search dedup bounded by `searchWindow` | `internal/formats/pub/rewrite.go:106`, `internal/formats/pub/catalogue.go:163` |
| Hub refs: the linear dedup of commits is bounded by `maxRefs` (10,000) | `internal/formats/huggingface/upstream_versions.go:39` |
| VS Code: pages bounded to 50 of 100 (5,000 objects) before the linear dedups of versions | `internal/formats/vsx/paths.go:56`, `internal/formats/vsx/remote.go:353`, `internal/formats/vsx/catalogue.go:253` |
| VS Code gallery query: 64 KiB body, 10 filters, 1,024 criteria, values of 511 characters | `internal/formats/vsx/query/query.go:29-33` |
| Hex `metadata.config`: 128 KiB, so the pairwise check of the requirements stays small | `internal/formats/hex/erlterm/erlterm.go:49`, `internal/formats/hex/tarball/metadata.go:288` |
| CRAN upstream index: 200,000 entries, 256 fields, 8,000,000 cells; parsed once and cached | `internal/formats/cran/upstream.go:38-51`, `:421` |
| Conan catalogue: the search answer's versions sorted and compacted, 100,000 results at most | `internal/formats/conan/catalogue.go:181-191`, `internal/formats/conan/query.go:97` |
| PyPI: `deliveredFiles` and `mergeFiles` keep versions and file names by maps | `internal/formats/pypi/handlers_remote.go:87`, `internal/formats/pypi/virtual.go:229` |
| npm: keywords of a manifest bounded to 64 before the linear dedup; search terms cut to 32 | `internal/formats/npm/manifest/keywords.go:12`, `internal/formats/npm/search.go:66` |
| Removal hooks: a removal reaches the formats in chunks of 5,000 files, so their linear dedups stay small | `internal/items/delete.go:322`, `:415`, `internal/formats/vsx/delete.go:189`, `internal/formats/hex/hooks.go:129` |
| Index builds of deb, rpm and apk: loops over suites, roots and generations; file lists sorted and compacted | `internal/formatdata/deb/build.go`, `internal/formatdata/rpm/build.go`, `internal/formats/rpm/build/build.go:160-196`, `internal/formatdata/apk/build.go` (loop headers only) |
| Authorization wait: an epoch the database never reached answers 412 at once; the wait ends at the budget | `internal/authz/wait.go:19-74` |
| Signature gate wait: a deadline timer, the request's context and the replica's stop end the wait | `internal/signatures/gate/wait.go:117-134` |
| Documentation search: the text is held to a minimum and a maximum of characters and of terms | `internal/api/v1/docs_search_api.go:49-63` |
| Suggestions: `q` of 2 to 100 characters | `internal/api/v1/search_api.go:94` |
| Mirror exact names: the linear dedup runs over the repository's include patterns, an administrator's setting | `internal/formats/pypi/mirror.go:167` and the same function of ten formats |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| About 180 of the 290 non-test `slices.Contains`/`Index` sites of `internal/formats` and `internal/formatdata` were judged from the grep line only (single lookups, constant lists) | time |
| `internal/formatdata/deb/remote_store.go:175`, `:527`, `remote_names.go:119-125`, `remote_parse.go:251`: a release's index references searched in the parsed rows and in the release's file list, one inside a transaction; whether `rows.InScope` and `PreferredIndexes` bound the references of a hostile `Release` was not traced | time |
| `internal/items/restore.go:345`, `:398` (`containsID` over the versions of a trash unit): the size of a unit was not traced | time |
| `internal/limits/store/names.go:127`, `:140`, `internal/project/lookup.go:118`, `internal/api/v1/ci_view_api.go:39`, `internal/api/v1/repositories_api.go:935`: the bound of the text at the handler was not traced | time |
| The `ViewFind` statements of the formats besides those the reported package list names (composer, conan, cran, hex, pub, rubygems, vsx, npm, nuget): reached through the same package list; not traced again | other finding |
| Virtual merges not read: `apk/merge.go`, `conda/repodata/merge.go`, `conda/handlers_virtual.go`, `deb/index/merge.go` and `held.go`, `rpm/repodata/merge.go`, `hex/virtual.go`, `vsx/virtual.go`, `conan/virtual.go`, `npm/merge/merge.go`, `terraform/virtual.go`, `helm/handlers_virtual.go` (`part`), `cran/virtual.go` | time |
| Hand-written matchers and lexers: `ansible/docgen` beyond the reported changelog, `conan/recipe`, `rubygems/gemver`, the `version` packages of the formats, `conda/version/spec.go:142` (a regular expression per `*` clause), `composer/semver/version.go:215` (two expressions compiled per call), `nuget/odata/filter.go` (parser) | time |
| Job handlers not read: `formatdata/ansible/reindex*.go`, `formatdata/conda/build.go`, `formats/conda/build.go`, `formatdata/npm/reindex.go`, `formatdata/terraform/reindex*.go`, `formats/hex/registry/build.go`, `formatdata/deb/virtual_build.go`, `formatdata/rpm/virtual_build.go` beyond its loop headers | time |
| Waits and polls outside the three read: `internal/proxy/slots.go`, `flight.go`, `resume.go`, `internal/malware/gate/gate.go`, `internal/uploads/stage.go`, `internal/bastion/engine/readflow.go` | time |
| Read routes that list per request without a bound in formats other than generic (the sibling of the reported latest-version lookup) were not searched for | time |
| `internal/formats/composer/virtual.go:279`: `append(entries[:len(entries):len(entries)], r)` copies the whole list for every held version the upstream does not list; the factor is the held versions, not traced further | time |
| Every run time in the findings is computed from the bounds; nothing was measured | no builds or tests in a read-only review |

## Notes

- The sweep listed about 560 sibling places (384 `slices` sites, of which about 290 outside tests; about 60
  merge, fold and version-list parsers; 42 `textfold.Pattern` callers and about 20 compiled patterns; 19 job
  files; the timer sites of `internal/api`, `internal/formats`, `internal/authz` and the gates) and read about
  190 of them in context.
- npm search: the terms are cut to 32, but one `keywords:` term may hold as many comma-separated keywords as
  the request line allows; the linear dedup at `internal/formats/npm/search.go:79` is then bounded only by
  the 64 KiB of the header bound (about 5 x 10^8 comparisons at worst). Not reported as a finding; a count
  bound beside `searchMaxTerms` would close it.
- The instances have one fix in common: a small helper "each once, in order" over a map, a count bound in
  front of the loop, and a context check every few thousand steps. The Terraform, PyPI, Go, Conan and CRAN
  places would all use it.
