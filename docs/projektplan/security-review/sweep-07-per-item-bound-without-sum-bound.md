# Security review · sweep 7: Each item is bounded but their number or sum is not: multipart parts, batch members, rows per scope, cache entries counted not weighed

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

A reader or a store holds every single item to a limit and has no limit on how many items there are or what they add up to.
Forms found: a `multipart/form-data` loop over `NextPart()` that charges only the bodies of unknown parts, so repeated known
fields, empty parts and part headers (10 MiB each by Go's default) are free and the body is not wrapped in `Ingest().Bound`; a
batch whose objects are each valid while parts times objects is unbounded; one stored document that yields an unbounded number
of rows, URL-map statements or audit events; a per-principal or per-repository collection with no count bound (limit rules, tags
and branches, upload sessions of one group, backup directories that take retention slots); an in-memory map or LRU bounded by
entry count with cost 0 whose key or value is caller text of up to the header limit, or a 'bad input' map that the size check
does not count; a line or state record written without the bound its own reader enforces; a merge of several members that are
each within their bound. The correct sibling wraps the request body (`internal/formats/cargo/publish.go` uses `Ingest().Bound`),
counts parts, hashes long keys (`hashKey` in the Bastion's shared store), bounds the product (`maxClosureManifests`, NuGet
`MaxLeaves`) and refuses at write what the reader refuses.

First seen in: [SR-007](module-03-authorization-core.md#sr-007), [SR-010](module-06-registry-formats-and-uploads.md#sr-010),
[SR-029](module-09-outbound-proxy-mirror-virtual.md#sr-029), [SR-031](module-12-bastion.md#sr-031),
[SR-044](module-18-formats-added-later.md#sr-044), [SR-047](module-19-shared-format-machinery.md#sr-047),
[SR-087](module-04-management-api-a-to-m.md#sr-087), [SR-101](module-06-registry-formats-and-uploads.md#sr-101),
[SR-103](module-06-registry-formats-and-uploads.md#sr-103), [SR-107](module-07-language-formats.md#sr-107),
[SR-109](module-07-language-formats.md#sr-109), [SR-137](module-10-stored-content-and-file-serving.md#sr-137),
[SR-143](module-10-stored-content-and-file-serving.md#sr-143), [SR-152](module-12-bastion.md#sr-152),
[SR-203](module-18-formats-added-later.md#sr-203), [SR-289](module-12-bastion.md#sr-289),
[SR-303](module-17-web-ui-and-untrusted-markup.md#sr-303).

What the reviewer says it read: I listed about 91 sibling places from the hint (4 multipart readers, 1 ParseForm, 9 format body
batches, 6 management-API batch handlers, 22 cache registrations and maps, 15 create operations, 25 fill adapters, 9
line-bounded scanners) and read about 45 of them to the sink; the rest (most fill adapters, the Hugging Face batch work per
member, several create operations, the remaining limiter and Bastion maps) are named under Not covered.

## Findings

4 Low · 1 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-231](#sr-231) | Low | Confirmed | The status badge's refusal cache on the main installation counts entries, and its key holds a version of any length |
| [SR-232](#sr-232) | Low | Confirmed | A VS Code extension remote does not hold a page of versions to the page size it asked for |
| [SR-233](#sr-233) | Low | Confirmed | A project Owner creates permission policies without a bound on their number, and every replica compiles each |
| [SR-234](#sr-234) | Low | Confirmed | Cleanup rules of one repository are not counted, and their runs fill the installation's one run queue |
| [SR-316](#sr-316) | Info | Confirmed | Service accounts of a project and links of a repository are created without a bound on their number |

<a id="sr-231"></a>

### SR-231: The status badge's refusal cache on the main installation counts entries, and its key holds a version of any length

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the path (the query read, the key, the cache's options and the `Set` read). Not
  verified: the longest request line a deployment's ingress lets through (the server's own bound is
  `server.max_header_bytes`, 64 KiB by default), and the decision of `readScope.MayRead` for an invented version
  on a public repository was read in `internal/authz/visible.go:128`, not exercised.
- **Fixed:** 2026-12-24, by the change "a status badge asked for with a very long version no longer grows a replica's memory"
  (package SRL-STATUSBADGE-1; R-API-087, Q-API-633). The cache of refusals keeps the SHA-256 of an address and not its text, so
  its 16,384 entries bound its memory: 3.3 MB full, as the builder measured once, not about 2 MB as planned. The key of a kept
  picture is copied, so it no longer holds the request's query. No address is refused for its length. Before the change a kept
  refusal held a version of 61,440 bytes. The report's figure of 1 GiB was not run, nor was the memory of a whole replica.
  H-5031, found with it, is closed by SRF-BADGEPATH-1 (2026-12-24, Q-API-650, Q-API-651): a public file whose path is longer
  than 1,023 characters answered `500` for its badge and shows its state now. What stays is H-5048: on a Bastion the badge of a
  file whose escaped path is longer than 4 KiB reads not found.
- **Module:** Sweep: Each item is bounded but their number or sum is not: multipart parts, batch members, rows per
  scope, cache entries counted not weighed
- **Location:** `internal/api/v1/status_badges_api.go:101` (`badgeAddress`), `:192` (`keptBadge`), `:227`
  (`bs.Refusals.Set`), `:328` (the key in `badgeVisible`); `internal/app/wire_status_badges.go:43-46`
  (`statusBadgeRefusals = 16384`), `:72` (the cache: `MaxEntries` only, no `Weigh`);
  `internal/statusbadge/store/store.go:21` (`Key`); `internal/api/v1/openapi.yaml:19650-19660` (the `maxLength`
  of `package`, `version`, `path` that no code applies)
- **Description:** `badgeAddress` takes `package`, `version` and `path` from the query as sent. The document
  gives them a `maxLength` (1024, 256, 1024), but the request bounds of `request_bounds.go` cover bodies only and
  the handler checks no length. `badgeVisible` builds `badgestore.Key{RepoID, Subject, Version}` with the raw
  `version`. For an address that the anonymous caller may read and that names nothing (`firstBadge` returns
  `errBadgeRefused`), `keptBadge` stores the key in `status_badge_refusal`. That cache is registered with
  `MaxEntries: 16384` and no weight, so every entry costs 1 whatever its key holds. The comment at
  `wire_status_badges.go:43` and `docs/security/status-badges.md:62` both state "about 4 MB"; that holds only
  for keys of a few hundred bytes. An entry past `NotFoundFor` (one minute) is dropped only when it is asked
  again or pushed out, so old entries stay until 16,384 newer ones arrived. The Bastion's sibling is reported;
  this is the main installation's cache, which the Bastion finding does not name.
- **Trigger condition:** An anonymous caller of an endpoint that admits anonymous reads, with one public
  repository: badge requests for a package that does not exist, each with a distinct, long `version`, within the
  badge budget (5 a second, burst 20, per address).
- **Impact:** Up to 16,384 keys of the longest request line per replica: about 1 GiB of heap at the default
  header bound instead of 4 MB, outside the memory guard (H-539). One address needs about an hour, several
  addresses less. Each request also costs one statement (`Store.Get`) and a live read.
- **Fix recommendation:** Apply the document's bounds in `badgeAddress` and give the cache a weight:
  ```go
  if len(a.pkg) > 1024 || len(a.path) > 1024 || len(a.version) > 256 { return a, refusedParam(...) }
  // wire_status_badges.go
  MaxBytes: 4 << 20,
  Weigh: func(k badgestore.Key, _ struct{}) int64 { return int64(len(k.Subject)+len(k.Version)) + 64 },
  ```
- **Regression test:** `internal/api/v1`, unit with the fake badge services: a request with a `version` of 257
  bytes answers 400 and adds no refusal; a refusal of a short address is kept. Bytes, milliseconds.
- **Dependencies:** the same shape in three reported places:
  [SR-152](module-12-bastion.md#sr-152),
  [SR-031](module-12-bastion.md#sr-031),
  [SR-007](module-03-authorization-core.md#sr-007);
  H-539, H-2492, R-API-087

<a id="sr-232"></a>

### SR-232: A VS Code extension remote does not hold a page of versions to the page size it asked for

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the code path (`readPage`, `preparePage`, `MirrorPage` read). Not verified: the
  figures (estimated, not measured) and whether a statement timeout ends the fill first.
- **Fixed:** 2026-12-25, by the change "a VS Code extension remote refuses a page of versions that holds more entries than it
  asked for, before it reads them into memory" (package SRL-VSXPAGE-1; R-VSX-012, R-VSX-013, Q-VSX-780). Entry 101 refuses the
  page before it is decoded, and the stored copy stays. Unit tests hold it. The lists inside one entry are not counted.
- **Module:** Sweep: Each item is bounded but their number or sum is not: multipart parts, batch members, rows per
  scope, cache entries counted not weighed
- **Location:** `internal/formats/vsx/documents.go:111-125` (`readPage`: no check of `len(pg.Extensions)`),
  `:32` (`maxAnswerBytes`, 8 MiB), `internal/formats/vsx/paths.go:52` (`pageSize = 100`),
  `internal/formats/vsx/remote.go:259-283` (`preparePage`: one row and up to nine mappings per entry),
  `internal/formatdata/vsx/store.go:125-145` (`MirrorPage`: one `VsxPutVersion` per entry; its comment says
  "A page lists at most 100 versions, one statement each"), `internal/proxy/metadata.go:870` (`recordMappings`)
- **Description:** A remote asks the upstream for pages of 100 versions and bounds the pages to 50. The answer
  is held to its offset and to the extension asked for, but not to the number of entries: `readPage` accepts
  whatever the 8 MiB document holds. `preparePage` makes a version row of each entry and a URL mapping for each
  of the nine file kinds the entry names; `MirrorPage` runs one statement per version and `recordMappings` one
  per mapping, all in the fill's transaction. The writer relies on a bound ("at most 100") that its reader does
  not enforce. An entry that names its extension, a version and a platform is some 100 bytes, so one page can
  carry tens of thousands of versions; with file addresses each entry adds up to nine statements.
- **Trigger condition:** Control of the upstream's answer (its operator, an on-path attacker of an `http://`
  upstream, or a project Owner who points a remote at a server of their own) and one request that reads the
  extension's version list through the remote.
- **Impact:** Tens of thousands of row and URL-map statements in one transaction per page, up to 50 pages per
  extension, and rows of `vsx` versions that no quota counts. No data is disclosed.
- **Fix recommendation:** Refuse a page with more entries than were asked for:
  ```go
  if len(pg.Extensions) > pageSize { return upstreamPage{}, notADocument("list of the versions of "+e.id(), tooMany) }
  ```
- **Regression test:** `internal/formats/vsx`, unit: `readPage` of a page with 101 minimal entries is refused,
  one with 100 passes. Kilobytes, milliseconds.
- **Dependencies:** the same shape:
[SR-109](module-07-language-formats.md#sr-109),
  [SR-051](sweep-04-decoded-size-not-bounded-by-input.md#sr-051);
  R-VSX-013, R-REPO-043

<a id="sr-233"></a>

### SR-233: A project Owner creates permission policies without a bound on their number, and every replica compiles each

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed for the missing bound (`CreateIn`, `validate.go`, `pattern.go`, the migrations' guards
  grepped) and for the index build (`addPolicy` read). Suspicion for the size of the effect: the memory of a
  large index, the time of a rebuild and the walk of a principal's grants in a decision were not measured or
  traced, and the general write budget in front of the POST was not read.
- **Fixed:** 2026-12-25, by the change "one project can no longer slow down every permission check with thousands of permission
  policies" (package SRL-POLICYCOUNT-1; R-AUTHZ-005, R-AUTHZ-021, Q-AUTHZ-1220). A project holds at most 500 policies with 5,000
  patterns in all of them; a write past that is `409 policy_limit_reached` and stores nothing. A case of the integration area
  `authz` holds it. The number of a project's repositories is still not bounded; the follow-up SRF-REPOCOUNT-1 takes it.
- **Module:** Sweep: Each item is bounded but their number or sum is not: multipart parts, batch members, rows per
  scope, cache entries counted not weighed
- **Location:** `internal/api/v1/project_policies_api.go:192` (`CreateProjectPermissionPolicy`),
  `internal/authz/store.go:121` (`CreateIn`: no count), `internal/authz/pattern.go:23-24` and `:102` (the bound
  of one pattern list, 256 patterns of 1024 bytes), `internal/authz/index.go:44-47` (the build reads every
  policy, selector, pattern and entry), `:667-723` (`addPolicy`: one `grant` per policy, covered repository and
  entry, appended to `grants[repo][principal]`)
- **Description:** One policy is bounded: its body by the API's 1 MiB, each pattern list by 256 patterns, one
  entry per principal. Nothing bounds how many policies a project holds. Every policy is part of the
  authorization index that each replica builds from all rows after every change of the area: `addPolicy`
  compiles the policy's pattern sets and appends one grant for each repository it covers and each of its
  entries. A project's policies cover that project's repositories, so N policies that name the same principal
  leave N grants per repository for it. The sibling with a bound is CI mappings (`ci.mappings.max_per_project`,
  100) and the exposure rules (`MaxExposureRules`, 1000).
- **Trigger condition:** An Owner of one project (session, an `admin` token or a CI provisioning token with the
  capability) posts policies in a loop under `/api/v1/projects/{projectKey}/policies`, each with full pattern
  lists.
- **Impact:** The index held in memory by every replica, the time of each rebuild and the rows read for it grow
  with one tenant's writes; the installation-wide decision point is what degrades. No data is disclosed.
- **Fix recommendation:** Count the project's policies in `CreateIn` under the project's lock and refuse beyond
  a configured bound (for example `authz.max_policies_per_project`, 200) with 409 or 422:
  ```go
  if n, _ := qs.AuthzCountProjectPolicies(ctx, rp.project); n >= max { return Policy{}, tooManyPolicies(max) }
  ```
- **Regression test:** `internal/authz`, integration test of the store that exists already: with the bound set
  to 2, the third create in a project answers the refusal and writes no row; a global policy is not counted.
  Bytes, milliseconds.
- **Dependencies:** the same shape in another table:
  [SR-087](module-04-management-api-a-to-m.md#sr-087);
  H-396, R-AUTHZ-021

<a id="sr-234"></a>

### SR-234: Cleanup rules of one repository are not counted, and their runs fill the installation's one run queue

- **Severity / CWE:** Low / CWE-770
- **Status:** Confirmed (`CreateTx`, `validate`, `enqueueRun`, `startQueued`, `CleanupRunsOpenCounts`,
  `CleanupRunsQueued` and the defaults read). Not verified: how the dispatch orders the rules of several
  repositories that come due in the same minute.
- **Fixed:** 2026-12-24, by the change "one project's cleanup runs no longer keep the cleanup of other projects from starting"
  (package SRL-CLEANQUEUE-1; R-STOR-040, Q-STOR-869). `cleanup.queue_size` counts the waiting runs of one project, the
  instance-wide rules have places of their own, a free slot goes to the project with the fewest running cleanups, and the
  dispatch reads the due rules in turns over the projects. Eight integration cases hold the order. Rules are still not counted.
  What stays: a running run is not interrupted, so three long runs of one project hold the default slots until one ends, and
  more than 100 projects with full queues can fill the places of a dispatch until their runs drain. Not run: thousands of due
  rules.
- **Module:** Sweep: Each item is bounded but their number or sum is not: multipart parts, batch members, rows per
  scope, cache entries counted not weighed
- **Location:** `internal/cleanup/service.go:289` (`CreateTx`: no count of the repository's rules), `:483`
  (`Trigger`), `:515-525` (`enqueueRun`: the queue check over all runs), `:569-600` (`startQueued`: the oldest
  first); `internal/meta/postgres/queries/cleanup.sql:124-137`; `internal/config/cleanup.go:11-12`
  (`max_concurrent_runs` 3, `queue_size` 10); `internal/api/v1/cleanup_api.go:367`, `:460`
- **Description:** A rule is bounded (key, 100 patterns, 100 selectors) and has at most one open run. The number
  of rules of a repository is not bounded, and the run gate is one for the installation: at most
  `max_concurrent_runs` runs run and `queue_size` wait, counted over every repository, started oldest first. A
  holder of `manage` and `delete` on one repository who creates 13 rules and asks for a preview of each (a
  preview needs no enabled rule and changes nothing) holds all three running slots and the ten waiting ones.
  Each run may last `max_run_duration` (2 h). While the queue is full, a person's run of any other repository
  answers `429 cleanup_queue_full` and a scheduled rule is put off to the next minute, where it competes with
  the same caller's next trigger. Many scheduled rules of one repository do the same without a person.
- **Trigger condition:** A principal with `manage` and `delete` on one repository (a project Owner, or a role
  with both actions) creating rules and triggering their runs or previews.
- **Impact:** The cleanup of every other repository and the instance-wide rules do not run for as long as the
  caller keeps the queue full; storage that retention rules should free stays. No data is disclosed or removed.
- **Fix recommendation:** Bound the rules of a repository in `CreateTx` (for example 50) and give one repository
  a share of the queue in `enqueueRun`:
  ```go
  if counts.QueuedOfRepo >= max(1, s.o.Settings().QueueSize/4) { return Run{}, queueFull(...) }
  ```
- **Regression test:** `internal/cleanup`, the service's integration test: with `queue_size` 4, the second
  waiting run of one repository is refused while a run of another repository is still queued. Milliseconds.
- **Dependencies:** rows per scope without a count, as in
  [SR-087](module-04-management-api-a-to-m.md#sr-087);
  H-2581, R-STOR-040, Q-STOR-550

<a id="sr-316"></a>

### SR-316: Service accounts of a project and links of a repository are created without a bound on their number

- **Severity / CWE:** Info / CWE-770
- **Status:** Confirmed for the missing count (both create paths read). No in-memory multiplier was found for
  either: the rows cost PostgreSQL only, and lists of both are paged or cut.
- **Fixed:** 2026-12-25, by the change "a project holds at most 1,000 service accounts, those of its repositories included"
  (package SRI-ACCOUNTS-1; R-AUTH-020, R-AUTH-046, Q-AUTH-2030). One more is `409 service_account_limit_reached`, and nothing is
  written. A case of the integration area `identity` holds it. The links of a repository get no bound, by the package's
  decision: the gap H-5025 of [file-links.md](../../security/file-links.md).
- **Module:** Sweep: Each item is bounded but their number or sum is not: multipart parts, batch members, rows per
  scope, cache entries counted not weighed
- **Location:** `internal/auth/principal/serviceaccounts.go:163` (`createAccountTx`), `:171`
  (`checkNewServiceAccount`: name and role only), `:191` (`createServiceAccount`);
  `internal/filelinks/filelinks.go:227` (`Create`: no count per file or repository), `:56` (`MaxListed`, the
  bound of a list, not of the rows)
- **Description:** A project Owner creates service accounts of the project and of its repositories with no
  count; each account then takes up to `max_technical_tokens_per_account` (100) technical tokens, so the
  per-account bound does not bound a project. A principal who may deploy a file creates links to it with no
  count per file or repository; a list shows the newest 1000. Both are rows per scope whose single item is
  bounded and whose number is not.
- **Trigger condition:** A project Owner (accounts), a principal with deploy on a file where links are allowed
  (links), each posting in a loop within the API's write budget.
- **Impact:** Table growth that no quota counts, and for the links more live bearer secrets than the list
  shows. No amplification in memory was found.
- **Fix recommendation:** A count per project in `createAccountTx` and per repository in `filelinks.Create`,
  refused with 409 beyond a configured bound, as `ci.mappings.max_per_project` does for mappings.
- **Regression test:** `internal/auth/principal` and `internal/filelinks`, store tests: with the bound set to 2
  the third create is refused and writes no row. Milliseconds.
- **Dependencies:** rows per scope without a count, as in
  [SR-087](module-04-management-api-a-to-m.md#sr-087);
  H-400 (tokens of a project are not bounded per project)

Reported here as well and kept with another module's finding of the same flaw: "A pub remote's listing has no bound on its
versions: one URL-map statement per entry of a 16 MiB document" in
[SR-051](sweep-04-decoded-size-not-bounded-by-input.md#sr-051).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-2476 (`docs/security/artifact-signatures.md`) | A project's anchors are not counted | Low | `internal/signatures/store/anchors.go:123` |
| H-400 (`docs/security/tokens-and-credentials.md`) | Technical tokens have no bound per project | Low | `internal/auth/token/technical.go:178` |
| H-2492 (`docs/security/status-badges.md`) | Kept badge rows grow with the addresses asked for | Low | `internal/api/v1/status_badges_api.go:251` |
| H-539 (`docs/spec/architecture.md`) | A cache that grows after admission is outside the memory charges | Low | `internal/cache/cache.go:127` |
| H-3556 (`docs/security/repository-model.md`) | A batch-get looks up as many unknown keys as it names | Low | `internal/repository/batch.go:180` |
| H-590 (`docs/security/upload-sessions.md`) | Open sessions are capped per principal and repository only | Low | `internal/uploads/service.go:292` |

## Checked and found sound

| Defence | Where |
|---|---|
| RubyGems push form: whole body in `Ingest().Bound`, one `gem`, one `attestations` (16 bundles of 64 KiB), other parts 1 MiB | `internal/formats/rubygems/push.go:114-167` |
| pub upload form: declared length refused above archive plus frame, whole body in `Ingest().Bound`, one `file` | `internal/formats/pub/publish.go:116-163` |
| `Ingest().Bound` always has a limit: `storage.upload.max_size` (min 1 MiB, default 10 GiB) or the repository's | `internal/formathost/ingest.go:121`, `internal/blob/store.go:131` |
| NuGet push reads the first part only (`NextPart` once), preamble bounded, the part spooled under the upload limit | `internal/formats/nuget/handlers_publish.go:116-140` |
| Terraform provider publish: every part a named file of the release, a file once, at most 64 zips, small files 64 KiB | `internal/formats/terraform/provider_files.go:156-231` |
| Token service form: `ParseForm` behind a 16 KiB body bound (as module 6 found) | `internal/api/registry/token.go:223` |
| VSX unpublish list: body 1 MiB, work per stored file, not per named element | `internal/formats/vsx/delete.go:113-150` |
| npm bulk audit: bytes, tenfold inflation, 100,000 names, four slots per replica | `internal/formats/npm/handlers_audit.go:36-43`, `:361-411` |
| Composer advisories request: 256 KiB and 1000 names | `internal/formats/composer/advisories.go:36-37` |
| Repository batches: `repositories.batch_limit` (100) on create, update, get, delete | `internal/repository/batch.go:28` |
| Vulnerability triage batch: `triage.MaxBulk` | `internal/api/v1/vulnerabilities_api.go:772` |
| The shared cache evicts by entries or by weighed bytes; a value above the whole budget is not stored | `internal/cache/cache.go:127-141` |
| Proxy negative L1: key is a hashed flight key, not the path | `internal/proxy/negative.go:74` |
| Proxy query results, metadata bytes, renderings, sumdb tiles, HF listings, NuGet pages: weighed by key and value | `internal/proxy/query.go:113`, `internal/app/wire_markup.go:37`, `internal/formatdata/go/sumdb.go:41` |
| Upstream tokens and challenges: keyed by repository, version and a SHA-256 | `internal/proxy/authenticator.go:147-157` |
| Principal cache keeps found principals only, keyed by ID or name | `internal/auth/principal/store.go:104-146` |
| CI key and mapping caches are keyed by a configured issuer's ID | `internal/ci/keys_source.go:51`, `internal/ci/mappings_read.go:387` |
| The limiter's fallback store is bounded by `kv.MaxFallbackBuckets` (the unbounded `LocalLimiter` has no production caller) | `internal/cluster/kv/limiter.go:557`, `internal/auth/limiter.go:52` |
| Cargo remote fill writes rows for held versions only | `internal/formats/cargo/hooks_remote.go:104-150` |
| Helm, NuGet and Composer remotes bound the entries of a document (100,000 versions, `MaxLeaves`, too-many-versions) | `internal/formats/helm/index/read.go`, `internal/formats/nuget/remote`, `internal/formats/composer` |
| CLI login starts take `auth.flow_starts` per address | `internal/auth/clilogin/service.go:77` |
| Backup readers with a line bound read rows the system wrote in a fixed shape (digests, sealed keys) | `internal/backup/format/bloblist.go:214`, `internal/backup/storagekeys.go:82` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| `OnFill` and `PrepareFill` of apk, hex, conan, ansible, deb, rpm, conda, cran, ollama, oci, go, maven, rubygems, terraform, huggingface for rows per upstream entry | time; only pub, vsx, cargo read, helm, nuget, composer by their bounds |
| Hugging Face commit (100,000 operations), preupload and paths-info batches: product of members and work per member | time; the count bounds exist, the work per member was not traced |
| Package owners (`authz.Ownership.AddOwner`), CI delegations, upload tokens, repository signing keys, delivery requests: count per scope | time; no count was seen in the handlers' greps, the services were not read |
| Repositories per project (no count seen; every replica holds the snapshot) | time; not traced to a statement of the specification |
| `internal/limits/engine.go` maps (`due`, `pacers`), `internal/proxy/staged_bound.go`, `internal/auth/token/lastused.go`, `internal/auth/session/store.go` (`csrfLast`), `internal/authz/metrics.go` | time; module 10 and 12 list several as bounded |
| The Bastion's maps beyond those module 12 reported or listed as sound | other module |
| `internal/importer/journal.go:54` (a 16 MiB line bound whose `sc.Err()` is not checked) against its writer | operator's command-line tool, not a request path; noted only |
| Whether a query parameter's `maxLength` of the document is unenforced on other anonymous routes than the badge | time; only the badge route was traced |

## Notes

Sibling places listed from the hint: 4 multipart readers, 1 `ParseForm`, 9 body batches of formats, 6 batch
handlers of the management API, 22 cache registrations and maps, 15 create operations, 25 fill adapters, 9
scanners with a line bound. The query parameters of the management API carry a `maxLength` in
`openapi.yaml` that no shared code applies (`request_bounds.go` covers bodies); the badge finding is one place
where that matters, and the other anonymous routes with free-text parameters are worth the same check.
