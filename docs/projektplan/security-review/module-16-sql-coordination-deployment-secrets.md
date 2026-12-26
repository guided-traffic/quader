# Security review · module 16: SQL and coordination, deployment artefacts, secrets in the repository

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time. The module reached the bound of four rounds while its last reviewer still named unread parts: they stand
under [Not reviewed](#not-reviewed).

## Scope

Scope: `internal/meta` (hand-written SQL, the `.sql` sources and migrations; not the generated Go of `postgres/q`), every place
in the repository that assembles SQL text, `internal/{jobs,cluster,cache}`; `deploy/{helm,compose,dev,ui-dev}`, `Containerfile`,
`Makefile`, `hack/`, `.github/workflows`, `renovate.json`, `terraform/`; `docs/security/{isolation-and-coordination,search}.md`.
Focus: SQL built with `fmt.Sprintf` or concatenation, `ORDER BY` from request parameters, manual quoting of identifiers, `LIKE`
without escaping, `to_tsquery` and PostgreSQL regular expressions with user input, advisory-lock keys, the grants of the
application logins and whether the audit tables are append-only, the authorization filter of search inside the SQL; job payloads
choosing the job kind; Valkey keys and scripts from user input. Deployment: security contexts, service account and RBAC,
NetworkPolicy defaults, Secrets rendered into ConfigMaps or environment variables, default passwords in `values.yaml`, examples
with real-looking credentials, image pinning and user, scripts that download and execute without a checksum, workflow injection
and permissions, unpinned actions. Secrets: private keys, tokens, passwords, kubeconfigs in non-test paths; test fixtures
embedded by production code.

## Findings

12 Low · 5 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-177](#sr-177) | Low | Confirmed | The dedup key of a queued copy, move or trash restore names neither who asked nor how, and can collide |
| [SR-178](#sr-178) | Low | Confirmed | The Helm push plugin and four dev charts are downloaded without a digest held in the repository |
| [SR-179](#sr-179) | Low | Confirmed | The compose file runs Quader's own image by a movable tag |
| [SR-180](#sr-180) | Low | Confirmed | The build stages of the release image are referenced by tag without a digest |
| [SR-181](#sr-181) | Low | Suspicion | A file search glob may hold hundreds of wildcards, and its expression is matched against every file the caller reads |
| [SR-182](#sr-182) | Low | Confirmed | An audit event whose details hold U+0000 is refused by the table and dropped |
| [SR-183](#sr-183) | Low | Suspicion | The release build of the Terraform provider compiles from a module cache restored without verification |
| [SR-184](#sr-184) | Low | Confirmed | The SCIM connector can be named in a permission policy, and no guard refuses it |
| [SR-185](#sr-185) | Low | Confirmed | A trash can restore or removal by entry id tells any signed-in caller the name of a repository it cannot see |
| [SR-186](#sr-186) | Low | Confirmed | Go module updates are merged and released on green CI without review or a waiting time |
| [SR-187](#sr-187) | Low | Suspicion | The release job publishes files of a downloaded artifact without refusing symbolic links |
| [SR-188](#sr-188) | Low | Suspicion | A job's end and the upstream downloads list go to jsonb with U+0000 kept, and a refused write is repeated |
| [SR-298](#sr-298) | Info | Confirmed | A raw project key is the operand of a LIKE in the limit subjects' suggestion |
| [SR-299](#sr-299) | Info | Confirmed | The local UI development database has a fixed password in the repository |
| [SR-300](#sr-300) | Info | Suspicion | The readable-rows key of the package view joins name and version with U+001F, and no rule keeps it out of either |
| [SR-301](#sr-301) | Info | Confirmed | MD5 decides the uniqueness of a property value and the key of an audit row |
| [SR-302](#sr-302) | Info | Confirmed | The release job installs npm packages with their scripts while the App's write token is stored in the checkout |

<a id="sr-177"></a>

### SR-177: The dedup key of a queued copy, move or trash restore names neither who asked nor how, and can collide

- **Severity / CWE:** Low / CWE-694
- **Status:** Confirmed (key construction, the exclusive mode and the answer with the existing job traced;
  not verified: whether an item path may hold a `:`, which decides one of the three collision ways below)
- **Fixed:** 2026-12-24, by the change "a large copy, move, restore or delete asked for while a similar one runs now runs as it
  was asked, and the trash can no longer names a repository you cannot see" (package SRL-FILEJOBS-1; R-STOR-018, R-STOR-019,
  R-STOR-023, Q-STOR-867). A queued copy, move, restore or delete is one job per request and caller: its key is the kind and the
  SHA-256 of the whole request and the job's subject. The builder's regression tests failed first. What stays, as decided: two
  different jobs may work on overlapping paths at once, and each decides per item (read, not tested).
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `internal/files/copy.go:638` (`enqueueCopy`, key at line 654),
  `internal/files/trash.go:567` (`enqueueRestore`), `internal/files/trash.go:581` (`selectionKey`),
  `internal/items/copy.go:1113` (`CopyJobSpec`, `jobs.Exclusive`),
  `internal/jobs/queue.go:290` (the enqueue answers the active job of the key)
- **Description:** A copy, a move or a restore above `storage.delete.max_sync_items` runs as a job. The job
  kinds are exclusive per dedup key, and an enqueue that meets an active job of its key is answered with
  that job and inserts nothing. The key is too coarse in three ways. (1) The copy key is
  `kind:srcID:what:tgtID:targetPath`: it leaves out the subject and the options `DryRun`, `Overwrite`,
  `StopOnError` and `CopyProperties`, though the job runs with the first asker's subject and the first
  asker's options. A large dry run and a real copy of the same paths share one key. (2) The restore key of an
  id selection is the sorted id list cut at 200 characters, so two different selections that agree in their
  first ids (about 20 to 30 ids) share one key, and the second selection is never restored. (3) The copy key
  joins free text (`what`, `TargetPath`) with `:` and no length prefix, so two different pairs of paths can
  render the same text if a path may hold a `:`. In every case the second caller gets `202` with a job id
  that is not their request, and nothing tells them.
- **Trigger condition:** A signed-in user who may read the source and deploy to the target (copy), or who may
  restore from the trash can, sends a request above the synchronous bound while a job of the same key is
  queued or running. No special configuration; the default bound applies.
- **Impact:** Integrity and availability of another user's operation, no gain of rights: a user can hold a
  cheap job (a dry run) under a key and so make another user's real copy, move or restore of the same paths
  a no-op that is answered as accepted; an administrator who asks for a restore that a user with fewer
  rights queued first gets the user's job, which refuses the items the user may not restore. The second
  caller also learns the id of a job they may not be allowed to read (`readableJob` then refuses it).
- **Fix recommendation:** Key the job by the whole request and its subject, not by a rendered text:

  ```go
  sum := sha256.Sum256(canonicalJSON(struct{ Req CopyRequest; Subject json.RawMessage }{op.req, subject}))
  DedupKey: kind + ":" + hex.EncodeToString(sum[:])
  ```

  The same for `selectionKey` (hash the full sorted id list, never cut it). Keep `TargetKey` readable.
- **Regression test:** Unit test in `internal/files` with the fake store: enqueue a large copy with
  `DryRun: true`, then the same paths with `DryRun: false` and another subject; assert two jobs. A second case
  for two id selections of 40 ids that differ only in the last id. Bytes, milliseconds.
- **Dependencies:** none; touches R-STOR-019 and R-ARCH-016, and is near H-659 and H-166 (a job outlives or
  outranks the request that queued it)

<details>
<summary>The same flaw as module 10 (Stored content and file serving) reported it: "The dedup keys of the copy, restore and delete jobs omit the options and the caller"</summary>

The duplicate check's note: Same key construction in `enqueueCopy` (files/copy.go:653-658) and `selectionKey`
(files/trash.go:567-600) under `jobs.Exclusive`; take over the delete job's key (internal/items/delete.go:574), that a version
copy's target package and version are not in the key (its `TargetPath` is empty), R-STOR-023 and the earlier id SEC-054.

- **Severity / CWE:** Low / CWE-694
- **Status:** Confirmed
- **Module:** Stored content and file serving
- **Location:** `internal/files/copy.go:653-658` (`enqueueCopy`), `internal/files/trash.go:567-600`
  (`enqueueRestore`, `selectionKey`), `internal/items/delete.go:574`,
  `internal/jobs/queue.go:266-303` (`insertJob`), `internal/items/copy.go:1113` (`CopyJobSpec`)
- **Description:** These job kinds are exclusive: a second enqueue with the key of an active job returns
  that job and stores nothing. The copy's key is kind, source id, source path or `package@version`,
  target id and `TargetPath`. It omits `dryRun`, `overwrite`, `stopOnError`, `copyProperties`, the target
  package and version of a version copy (whose `TargetPath` is empty) and the subject. The restore's key
  cuts the id list at 200 characters and omits `overwrite` and the subject. The delete's key is the
  repository and the path. A request that differs in an omitted member is answered 202 with the job of
  another request, which runs with the other request's options and the other caller's subject.
- **Trigger condition:** Two large requests on the same source and target while the first job is queued
  or runs: a dry run followed by the real copy, a version copied to two target names, or the same path
  by two callers with different permissions.
- **Impact:** A caller is told its operation was accepted and it never runs (a dry run stands in for the
  copy, or the reverse: the real run answers a request that asked for a dry run). A caller also gets the
  id of a job that another subject queued. No decision is skipped: every batch is decided on the stored
  subject.
- **Fix recommendation:** Put a hash of the whole request and of the subject into the key, or answer 409
  when the active job's arguments differ from the request's.
- **Regression test:** Package `internal/files`: enqueue a dry run and then the same copy without
  `dryRun` against a fake `CopyStore` that records the keys; assert two keys. No bytes.
- **Dependencies:** R-STOR-019, R-STOR-023. First reported as SEC-054.

</details>

<a id="sr-178"></a>

### SR-178: The Helm push plugin and four dev charts are downloaded without a digest held in the repository

- **Severity / CWE:** Low / CWE-494
- **Status:** Confirmed (the download rules and the pins read; the runner's network path not verified)
- **Documented:** 2026-12-24, as the gap H-5035 of [data-and-secret-flow.md](../../security/data-and-secret-flow.md), with the
  change "a release is built with toolchain images pinned by digest, and the Docker Compose setup runs the current release by
  its digest" (package SRL-PINS-1). No code was changed, so the finding is not counted as fixed. The gap says which jobs and
  laptops run the plugin and the four charts, what they can reach, and what would close it: a digest for each in
  `tools/versions.env`.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `Makefile:1331` (target `$(HELM_PUSH_DIR)/cm-push/plugin.yaml`),
  `tools/versions.env:50` (`HELM_PUSH_VERSION`, no SHA-256 beside it),
  `tools/versions.env:200` (`DEV_CERT_MANAGER_CHART_VERSION`), `:212` (`DEV_VALKEY_OPERATOR_CHART_VERSION`),
  `:215` (`DEV_ISO_CHART_VERSION`), `:239` (`DEV_PROMETHEUS_STACK_CHART_VERSION`),
  `deploy/dev/up.sh:242`, `deploy/dev/up.sh:253`, `deploy/dev/up.sh:395`, `deploy/dev/lib.sh:131` (`chart_tgz`)
- **Description:** Every other downloaded tool and chart carries a SHA-256 in `tools/versions.env` that the
  download rule compares (shellcheck, promtool, buildx, the CloudNativePG, HAProxy and Envoy charts). The
  Helm push plugin is compared only with the checksums file of the same GitHub release, which whoever can
  replace the archive can replace too. The charts of cert-manager, the Valkey operator, the internal
  secrets operator and the Prometheus stack are pulled by version alone. The plugin is a binary that runs on
  the runner in the Helm e2e leg (`deploy/dev/e2e.sh:1370`); the charts install controllers with cluster
  rights into the kind cluster of every e2e leg.
- **Trigger condition:** A publisher account, a release asset or a chart repository of one of the five
  projects is replaced under an unchanged version. No Quader credential is needed.
- **Impact:** Code execution on a CI runner inside a test job. Those jobs hold the read-only Docker Hub
  token and no release secret (H-80's narrowing), so the reach is the runner and the test run.
- **Fix recommendation:** Add `HELM_PUSH_SHA256_<OS>_<ARCH>` and a `*_CHART_SHA256` per chart to
  `tools/versions.env`, and check them the way `chart_release_tgz` and `oci_chart_tgz` already do; let the
  pin filler (`hack/pins/fill-checksums.mjs`) write them on a Renovate bump.
- **Regression test:** Extend the pin test of `internal/tools/ciworkflows`: every `*_VERSION` of a
  downloaded tool or chart in `tools/versions.env` has a digest variable beside it. Reads one file.
- **Dependencies:** [SR-180](#sr-180);
  H-325, H-578, H-80

<a id="sr-179"></a>

### SR-179: The compose file runs Quader's own image by a movable tag

- **Severity / CWE:** Low / CWE-494
- **Status:** Confirmed (file read; how the release writes the version into the file not traced)
- **Fixed:** 2026-12-24, by the change "a release is built with toolchain images pinned by digest, and the Docker Compose setup
  runs the current release by its digest" (package SRL-PINS-1; Q-ARCH-1681). The default of the Compose setup is a release and
  its digest, and Renovate moves it in a pull request of its own that waits behind no other. An override by a bare version works
  as before, by its tag. The default had stood at 0.216.1 since the file came. A chart test and a unit test hold it; its builder
  started the setup once.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `deploy/compose/compose.yaml:16` (anchor `x-quader-image`, used by every Quader service)
- **Description:** The compose stack names `docker.io/guidedtraffic/quader:${QUADER_VERSION:-<version>}` by
  tag only. Every third-party image of the same file is pinned `tag@sha256`, and the released Helm chart
  pins Quader's image by digest. The stack is the installation path for a single host, and no page of
  `docs/security` covers it.
- **Trigger condition:** The tag of a released version on Docker Hub is moved (the publishing token of
  H-325, or the registry account). An operator of a compose installation then pulls the moved image at the
  next `pull` or on a new host.
- **Impact:** A replaced image runs as the whole installation of a compose user: the database login, the
  object store keys and the key-encryption key are mounted into it.
- **Fix recommendation:** Let the release step write the index digest beside the version
  (`...quader:${QUADER_VERSION}@sha256:<digest>`, as `.github/scripts/chart-digests.sh` does for the chart),
  or document a check of the image's digest against the release notes as a step of the compose installation.
- **Regression test:** A test in `internal/tools/ciworkflows` (or the compose test that already parses the
  file) asserts that every `image:` of `deploy/compose/compose.yaml` holds `@sha256:`. Reads one file.
- **Dependencies:** [SR-180](#sr-180); H-325

<a id="sr-180"></a>

### SR-180: The build stages of the release image are referenced by tag without a digest

- **Severity / CWE:** Low / CWE-829
- **Status:** Confirmed (Containerfile and the Makefile's build arguments read; the registry mirror of the
  runners not verified)
- **Fixed:** 2026-12-24, by the same change as SR-179 (package SRL-PINS-1; Q-ARCH-1680). The Go and the Node.js image that
  compile a release stand in `tools/versions.env` by tag and digest, and `make versions-check` holds the tags to `go.mod` and
  `web/.nvmrc`. A unit test holds every image of the Containerfile to a digest. Renovate still merges a new digest on green CI
  (H-578).
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `Containerfile:57` (`node:${NODE_VERSION}-alpine`), `Containerfile:74`, `:101`, `:154`,
  `:171` (`golang:${GO_VERSION}-alpine`), `Makefile:18` and `Makefile:316` (the two build arguments)
- **Description:** The runtime base image is pinned by digest in `tools/versions.env`
  (`RUNTIME_BASE_IMAGE`), and H-578 discusses its automerge. The images that compile the binary and the UI
  bundle are not pinned at all: `node:<version>-alpine` and `golang:<version>-alpine` resolve at every build
  to whatever the tag names then. A moved tag changes the compiler and the npm of the release build without
  a commit, so not even the history shows it, and the provenance of the image names a tag.
- **Trigger condition:** A moved tag of the official `node` or `golang` image on Docker Hub (or a poisoned
  pull-through cache of the runners) at the time of a release build.
- **Impact:** The release binary and the UI bundle are built by an image nobody reviewed; a build-stage
  compromise reaches every installation of that release. Needs a third party's compromise.
- **Fix recommendation:** Pin both as `NODE_IMAGE` and `GO_IMAGE` with `tag@sha256` in `tools/versions.env`
  (Renovate's Docker manager already updates that file), and pass them as build arguments.
- **Regression test:** A test in `internal/tools/ciworkflows` parses the Containerfile and asserts that every
  `FROM` names a stage, or an argument whose value in `tools/versions.env` holds `@sha256:`. Reads two files.
- **Dependencies:** [SR-179](#sr-179);
  [SR-178](#sr-178); H-578, H-325

<a id="sr-181"></a>

### SR-181: A file search glob may hold hundreds of wildcards, and its expression is matched against every file the caller reads

- **Severity / CWE:** Low / CWE-407
- **Status:** Suspicion (traced: the glob's only bound is 1024 bytes, each wildcard becomes an operator, the
  statement applies the expression to every row the other filters leave, the route is public; not measured:
  how long PostgreSQL needs to compile such an expression and to run it per row, so the factor is an estimate)
- **Fixed:** 2026-12-24, by the change "a file search refuses a path pattern with more than 32 wildcards instead of running it
  against every file" (package SRL-GLOB-1; R-API-028, Q-API-631). `**/`, `**` and `*` count one each, `?` none; more is `422
  validation_failed` with `invalid_value` before any statement. The builder measured the expression alone once, on PostgreSQL
  18.7 over 100,000 made-up paths: `**/*.msi` 0.05 s, 32 wildcards and a short literal 0.4 to 0.7 s, the dearest accepted glob
  found 3.7 to 4.2 s, 340 `**/`, which are refused now, 38 to 42 s. The whole search was not measured on a large installation.
  What stays is H-5027: the bound limits the cost and does not make it small, so a dear glob can still reach the statement
  timeout of 5 s where the caller reads hundreds of thousands of files. The builder recommends leaving it, since that timeout
  and the rate class bound the harm.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `internal/api/v1/search_items_api.go:235` (`compileGlob`; `searchGlobMax` at line 39),
  `internal/meta/postgres/queries/file_search.sql:36`, `:92`, `:169` (`i.path ~ sqlc.arg(path_re)::text` of
  `SearchFilesByName`, `SearchFilesSimilar`, `SearchFilesByModified`), `api/openapi.yaml:28871`
  (`x-quader-permission: public: true` of `GET /api/v1/search/items`)
- **Description:** `compileGlob` refuses a glob above 1024 bytes and nothing else. Every `**/` becomes the
  group `(.*/)?` (a capturing group), every `**` becomes `.*`, every `*` becomes `[^/]*`. A glob of 1024
  bytes therefore holds up to 341 optional groups or up to 512 star runs between literals. A glob that
  starts with a wildcard has no literal start, so `path_low` is empty and no index narrows the rows: the
  expression is evaluated for every file of every repository the caller reads, and a glob that matches
  nothing reads them all. PostgreSQL's matcher needs no backtracking for this shape, so the cost per row
  stays polynomial, but each character of a path can cost one pass over an automaton of about a thousand
  states instead of a handful. The earlier run's report left exactly this open ("the cost of a 1024-byte
  `pathGlob` with many `**`"). What bounds the work is `database.request_statement_timeout` (5 s by default)
  per statement, the rungs of one request (one statement each) and the rate class of the caller.
  `docs/security/search.md` describes the expression's operators and says nothing about their number.
- **Trigger condition:** Any caller of the file search, also without a credential where a public repository
  exists. No special configuration. The effect needs an installation with many files (hundreds of
  thousands) in the repositories the caller reads.
- **Impact:** Availability only: each request can hold one database backend at full CPU for up to the
  statement timeout per rung, with a glob chosen to be as expensive as 1024 bytes allow. Many such requests
  inside the rate limit of the `anonymous` or `read` class take database CPU from every other request.
- **Fix recommendation:** Bound what the glob may hold, not only its bytes, and compile without captures:

  ```go
  const searchGlobWildcards = 16 // `*`, `**` and `?` together
  if strings.Count(raw, "*")+strings.Count(raw, "?") > 2*searchGlobWildcards { return refused }
  // "(?:.*/)?" instead of "(.*/)?"; collapse a run of "**/" into one group
  ```

  A glob without a literal start could also require one literal segment of `textfold.MinPart` characters,
  so that the trigram index of the name narrows the rows first (`glob_like`).
- **Regression test:** Unit test beside `compileGlob` in `internal/api/v1`: a glob of 341 times `**/` and a
  glob of 512 times `a*` are refused with `invalid_value`; a glob of `**/**/x` compiles to one group. Bytes,
  microseconds. A measurement (not a test) of the worst accepted glob over 100,000 rows belongs in
  `docs/developer/test-cost.md`.
- **Dependencies:** none; near H-2615 and H-985 (the time of a search), Q-HA-511

<a id="sr-182"></a>

### SR-182: An audit event whose details hold U+0000 is refused by the table and dropped

- **Severity / CWE:** Low / CWE-778 (insufficient logging), CWE-20
- **Status:** Confirmed. The path from the request to the statement and the drop is traced in the code. That
  PostgreSQL refuses the escape `\u0000` in `jsonb` (SQLSTATE 22P05, class 22) is its documented behaviour;
  no statement was run.
- **Fixed:** 2026-12-24, by the change "a refused request with a NUL character in its path is recorded in the audit trail"
  (package SRF-TEXT-2; R-OPS-015, Q-ARCH-1596). An event's details are cleaned after the scrubber: U+0000, bytes that are no
  UTF-8 and half a surrogate pair become U+FFFD. The journal entry of an event is refused instead, because a restore replays it.
  Not taken: the shared authorization step still decides on such a coordinate before the handler refuses it. A number outside
  what `numeric` holds still keeps an event out (SRF-TEXT-3).
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:**
  - `internal/audit/row.go:121` (`object`: checks size and JSON, scrubs secrets, removes no U+0000)
  - `internal/audit/row.go:186` (`clip`: removes NUL, but only from the text columns)
  - `internal/meta/postgres/queries/audit.sql:7` (`InsertAuditEvents`, `sqlc.arg(events)::text::jsonb`)
  - `internal/audit/async.go:184` (`writeBatch`), `:210` (`drop(r, DropRefused, ...)`)
  - `internal/authz/audit.go:108` (`decisionEvent`: `details["path"]`, `details["package"]` as given)
  - `internal/api/v1/authorize.go:504` (`coordinateOf`), `:537` (`valueOf`, `r.URL.Query().Get`)
- **Description:** The audit writer cleans the text columns of a row (`clip` cuts them and removes NUL) but
  hands the details and the journal entry to the table as the producer's JSON. A string of the details that
  holds U+0000 is encoded as the escape `\u0000`, which is valid JSON and passes `json.Valid` and the
  scrubber, and which `jsonb` cannot store. The batch statement casts the whole batch to `jsonb`, so one
  such event fails the batch; `writeBatch` then writes row by row and drops the refused row: it goes to the
  log stream and the counter `quader_audit_events_dropped_total{reason="refused"}`, not to `audit_event`.
  A caller reaches this with text of its own: the shared authorization step reads the coordinate from the
  request before the handler validates it (`valueOf` decodes `%00` of a query value; the comment of
  `classified` says a path that is not canonical "stays as it is; the handler refuses it with 400"), and
  `decisionEvent` copies the path and the package into the details. `docs/security/audit.md:129-134` says
  the writer "removes NUL bytes, so a hostile header cannot make a row large or make the insert fail";
  that holds for the columns and not for the details. Other producers that copy request text into details
  were not enumerated; the fix belongs in the writer, which covers all of them.
- **Trigger condition:** A signed-in caller sends a request to an operation whose permission names
  `query.path` or `query.package` (for example `getItem`, `internal/api/v1/openapi.yaml:15419`) for a
  repository it may not read, with U+0000 percent-encoded in that value. The refusal is audited by default
  (`internal/config/authz.go:20`, `reads: denied`); an anonymous caller only with
  `audit.record_anonymous_denials`.
- **Impact:** The caller keeps its own refused requests out of `audit_event`, the audit screen and the
  export; they remain only in the log stream, which is not the record an auditor reads. Every such event
  also turns its batch (up to the writer's batch size) into one statement per row. An event written in a
  transaction with the change fails the change instead (fail closed), which is the lesser effect.
- **Fix recommendation:** In `object`, when `bytes.Contains(raw, []byte("\\u0000"))`, decode, remove U+0000
  from every string (keys included) and encode again, as `clip` does for the columns. In addition let the
  shared authorization step refuse a coordinate that holds a control character before it decides and
  records. Correct the sentence of `docs/security/audit.md` in the same change.
- **Regression test:** Unit test in `internal/audit` (bytes, microseconds): `toRow` of an event with details
  `{"path":"a\u0000b"}` yields details without the escape. One case in the writer's existing integration
  test (in process, three rows): a batch that holds such an event stores every row and drops none.
- **Dependencies:** H-122 and H-121 of `docs/security/audit.md` are other gaps of the same writer.

<a id="sr-183"></a>

### SR-183: The release build of the Terraform provider compiles from a module cache restored without verification

- **Severity / CWE:** Low / CWE-494 (download of code without integrity check), CWE-829
- **Status:** Suspicion. Verified: the steps, the cache key and that no step verifies the cache. Not verified:
  that the go command accepts a changed module zip beside an unchanged `.ziphash` file (its known behaviour:
  an existing zip with its ziphash is not hashed again, and the ziphash is what is compared with `go.sum`;
  nothing was run); whether code in a job on `main` can obtain the token that writes the Actions cache on
  these runners; GitHub's cache scope for a `release` event.
- **Fixed:** 2026-12-24, by the change "a release takes nothing unchecked from a test job, and no code of its npm tooling runs
  before the signatures are verified" (package SRL-RELEASEJOBS-1; Q-ARCH-1682). The job that releases the Terraform provider
  downloads its Go modules into an empty cache of its own, checked against `go.sum`; by its builder's measurement 950 files in
  30 s, once a release. A unit test holds every job that publishes to restoring no shared cache. The changed workflow has not
  run yet; the first release after its landing shows it.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:**
  - `.github/workflows/build.yml:770-808` (job `terraform-provider`; `contents: write`, `id-token: write`
    at `:778-779`; `uses: ./.github/actions/go-modules` at `:795`; the build at `:808`)
  - `.github/actions/go-modules/action.yml:26-44` (restore and save of `$GOMODCACHE/cache/download`, key
    `go-modules-<hash of go.sum>`)
  - `.github/scripts/go-mod-download.sh:29` (`go mod download -x`, fetches nothing after a hit)
  - `hack/release/terraform-provider.sh:58` (`go build -trimpath ...`)
- **Description:** The job that builds the provider's release files restores the module download cache from
  the Actions cache, keyed by the hash of `go.sum`, and builds from it. After a hit nothing is downloaded,
  and no step runs `go mod verify`: a grep over `.github`, `Makefile`, `hack/release` and the Containerfile
  finds none. The same cache entry is written by the jobs of every run on `main`, among them test jobs that
  run third-party actions by a movable tag (H-325) and the code of dependencies. The release job is the one
  place where this cache meets a job with `contents: write` and `id-token: write`; the image build does not
  use it (it runs in the Containerfile without `cache-from`).
- **Trigger condition:** Code that runs in any job of a run on the default branch saves the cache entry for
  a `go.sum` hash before the honest job does, with a module zip changed and its `.ziphash` left as it was.
  The `go.sum` of an open dependency update is public, so the key of the next release is known in advance.
  A pull request's own run writes only its own cache scope and does not reach the release.
- **Impact:** The provider binaries attached to the release and published from it are built from changed
  module source, while `SHA256SUMS` describes the changed files faithfully. The step crosses the narrowing
  the documented gap H-80 relies on: test jobs hold a read-only token, the cache carries their output into
  a job that writes the release.
- **Fix recommendation:** In the release job do not restore the cache (let `go mod download` fetch through
  the proxy with the checks of `go.sum` and the checksum database), or run `go mod verify` after the restore
  and before the build. Apply the same rule to every job that holds a write permission.
- **Regression test:** One rule in `internal/tools/ciworkflows` (a unit test over the workflow files,
  milliseconds): a job with `contents: write` or `id-token: write` that uses `./.github/actions/go-modules`
  runs `go mod verify` before its first build step, or does not use the action.
- **Dependencies:** [SR-180](#sr-180),
  [SR-302](#sr-302), H-80, H-325.

<a id="sr-184"></a>

### SR-184: The SCIM connector can be named in a permission policy, and no guard refuses it

- **Severity / CWE:** Low / CWE-863 (incorrect authorization)
- **Status:** Confirmed for the write path and the missing guards, by reading. Not verified: whether package
  ownership (`package_owner`) and the owners of a namespace claim can name the connector as well; no test
  was run.
- **Fixed:** 2026-12-25, by the change "the token of the SCIM connector reads only public content outside SCIM, and no
  permission policy can name the connector" (package SRL-SCIM-1; R-AUTH-039, Q-AUTH-1360, Q-AUTH-660 amended; a migration).
  Every token of the connector's account carries the empty scope, and naming the account in a policy or a role is `409`. A unit
  test and cases of the integration area `identity` hold it. A connector token issued before keeps its reach until it is issued
  or declared again; a rotation keeps it too.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:**
  - `internal/meta/postgres/migrations/00215_scim_connector.sql:13-31` (guards on `group_membership` and
    `authz_role_binding` only)
  - `internal/meta/postgres/queries/scim.sql:17-20` (`ScimHoldsGrants`: role bindings and memberships only)
  - `internal/auth/principal/scim.go:675-709` (`EnsureSCIMConnectorTx` marks an existing account)
  - `internal/authz/validate.go:549-597` (`projectRule`: an instance service account passes)
  - `internal/authz/store.go:628-650` (`AuthzInsertProjectEntry`, `AuthzInsertEntry`)
- **Description:** The design of the SCIM connector rests on one sentence: the account "holds no role and
  joins no group; the schema refuses both (AI012)", so "on every other route the token is a token of an
  account with nothing" (`docs/security/scim-provisioning.md:50-54`, Q-AUTH-660). The schema refuses a role
  binding and a group membership. A permission policy entry is a third way to grant, and nothing refuses
  it: no trigger on `authz_policy_entry` or `authz_project_policy_entry` reads `scim_connector`, the policy
  validation has no rule for the connector (`internal/authz` does not mention it; `IsSCIMConnector` is used
  only by `internal/scim/service.go:163` to admit the SCIM routes), and `ScimHoldsGrants`, which decides
  whether an existing instance account named `scim` may become the connector, asks the two guarded tables
  only. The marking itself (`UPDATE service_account SET scim_connector`) has no trigger either.
- **Trigger condition:** An administrator with `policies:write` names the connector in a global policy, a
  project Owner names it in a project policy, or an instance account `scim` that already holds policy
  entries is marked by `quader migrate` when `auth.scim.enabled` is switched on.
- **Impact:** The connector's token, which is stored outside Quader in the identity provider's
  configuration, then carries those repository actions on every route. The statement that a leaked
  connector token "reaches no repository, policy, CI mapping or other token" is not enforced. It needs a
  write of someone who already holds the right to write policies; the harm is a guarantee that silently
  does not hold, not an escalation by an outsider.
- **Fix recommendation:** A trigger of the shape of `role_binding_not_scim_connector` on both policy entry
  tables (AI012); `ScimHoldsGrants` extended by both tables, and by package ownership and claims if they can
  name a service account; `projectRule` answering 409 for the connector so the API says why.
- **Regression test:** Integration test in `internal/auth/principal` or `internal/authz` (in process against
  the database, a handful of rows, milliseconds): an entry that names the connector is refused in both
  tables, and `EnsureSCIMConnectorTx` stops for an account `scim` that holds a policy entry.
- **Dependencies:** H-2730 of `docs/security/scim-provisioning.md` (a leaked token can make an account a role
  holder through SCIM itself) is a different, documented gap.

<a id="sr-185"></a>

### SR-185: A trash can restore or removal by entry id tells any signed-in caller the name of a repository it cannot see

- **Severity / CWE:** Low / CWE-203 (observable discrepancy), CWE-200
- **Status:** Confirmed. The path from the two routes to the 403 text is traced in the code; no request was
  sent.
- **Fixed:** 2026-12-24, by the same change as SR-177 (package SRL-FILEJOBS-1; R-STOR-023, R-AUTHZ-016, Q-STOR-868). An entry or
  a deletion in a repository the caller cannot see is left out as an unknown id is, and when nothing is left the answer is the
  `404` of an unknown id; who sees the repository keeps the `403` with its name. The builder's regression tests failed first.
  Beyond the plan, a queued restore stores only the ids the caller's plan holds, and one whose caller has lost sight of all it
  names ends with that `404`; where only some are lost, those entries are left out without a message. What stays: who holds
  `deploy` only through a package's name gets the `404` when asking by the repository's name, although the listing without it
  shows the entries (SRF-TRASHDEPLOY-1, closed on 2026-12-26); it hides too much and tells nothing.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:**
  - `internal/api/v1/openapi.yaml:17160` (`DELETE /api/v1/trash-can/items`), `:17287`
    (`POST /api/v1/trash-can/restorations`): both declare only `authenticated: true`
  - `internal/api/v1/trash_api.go:257` (`trashSelection`: an `ids` or `operationId` selection passes with no
    repository check; only the repository and path selection goes through `trashScope`, `:109`)
  - `internal/items/restore.go:92` (`PlanTrash`), `:119` (`trashSeeds`)
  - `internal/meta/postgres/queries/trash_restore.sql:69` (`TrashedSeeds`, no repository filter), `:61`
    (`TrashOperationRepos`, gives the project key and the repository key)
  - `internal/files/trash.go:302` (the 404 of an empty plan), `:324` (`decideTrash`), `:359`
    (`decideRemoval`): the 403 text ends with `refs[i].repo.Name.String()`
- **Description:** The trash can's rule is that a repository the caller cannot see is the 404 of a missing one
  (`docs/security/file-transfer.md:343-346`, Q-STOR-768 in `docs/spec/storage.md`). The selection by a
  repository and a path keeps it: `TrashRepo` (`internal/files/trash.go:63`) answers 404 unless the decision
  is a plain 403 of a visible repository. The selection by entry ids or by a deletion's id does not. The
  plan is built from the ids alone, across every repository of the instance, and the decision comes after
  it. A caller without the right gets 403 with the sentence "The action ... is not permitted on every entry
  the request names in `<project>/<repository>`.", and an id that names nothing in the trash can gets 404
  "Nothing in the trash can matches the request.". The two answers differ, and the 403 carries the qualified
  name. Entry ids are a sequential identity column, and one request may name up to 10,000 of them
  (`maxTrashIDs`); the plan stops at the first refused entry, so one request names one repository.
- **Trigger condition:** Any signed-in account, with no role anywhere, sends a restore or a permanent removal
  that names entry ids (a range of small integers) instead of a repository. A private repository with
  `hideExistence` in force and at least one file in its trash can is enough.
- **Impact:** The caller learns that a private repository exists and its project key and repository key, and,
  by narrowing the id range, which ids are trashed files of it. No path, no content and no change: the
  request is refused. A project key or a repository key may itself be confidential (a customer, a product
  not yet announced), which is what `hideExistence` is for.
- **Fix recommendation:** In `decideTrash` and `decideRemoval`, decide per unit whether the caller may see
  the unit's repository (the test `TrashRepo` already applies) and answer the 404 of the empty plan, with
  the same text, when it may not; name the repository in the 403 only for a caller that may see it. The
  same holds for the `operationId` selection.
- **Regression test:** Unit test in `internal/files` with the fake trash store: a caller without any right
  names the id of a trashed file of a private repository; the answer is 404 with the text of the empty plan
  and without the repository's name. A second case: a reader of the repository gets the 403 that names it.
  Tier: unit, milliseconds, no data.
- **Dependencies:** none

<details>
<summary>The same flaw as module 5 (Management API handlers, files n to z) reported it: "Trash restore and removal by entry id name the repository of entries the caller cannot see"</summary>

The duplicate check's note: All three report the 403 text of `decideTrash`/`decideRemoval` (internal/files/trash.go:309-363)
against the 404 of an empty plan for an id selection, the kept one down to the SQL; take over the dependencies R-STOR-023 and
R-AUTHZ-016 and the note that round 1 of module 10 listed the trash routes' decisions as sound.

- **Severity / CWE:** Low / CWE-203 (CWE-200)
- **Status:** Confirmed (handler and service traced; that `PathsAllowed` answers false and not an error for a
  repository the caller cannot see was read in `trashAllowed` only, not in `internal/authz`)
- **Module:** Management API handlers, files n to z
- **Location:** `internal/api/v1/trash_api.go:241-274` (selection by `ids`, `maxTrashIDs` = 10000),
  `internal/files/trash.go:296-305` (`planTrash`), `internal/files/trash.go:309-329` (`decideTrash`),
  `internal/files/trash.go:332-363` (`decideRemoval`)
- **Description:** `POST /api/v1/trash-can/restorations` and `DELETE /api/v1/trash-can/items` are declared
  `authenticated`. A selection by `ids` names trash entries by their sequential 64-bit id, up to 10000 per
  request, with no filter by what the caller may see. `planTrash` answers 404 "Nothing in the trash can matches
  the request." when no id exists. When one exists and the caller holds nothing on it, `decideTrash` and
  `decideRemoval` answer 403 with the text "... not permitted on every entry the request names in
  <project>/<key>.". The listing hides a repository the caller cannot see as a missing one
  (`docs/security/file-transfer.md`, "a repository it cannot see is the 404 of a missing one"); these two
  writes do not.
- **Trigger condition:** any signed-in user or token the two operations admit, no role in any project. The
  caller sends ranges of ids; nothing is changed by a refused request.
- **Impact:** the caller learns that deletions exist, how many ids are in use, and the project key and the
  repository key of a private repository of a project it cannot see. No content, no path.
- **Fix recommendation:** drop from the plan every unit whose repository the caller cannot see before the
  decision, and answer the 404 of an empty plan when nothing is left; name the repository in the 403 only when
  the caller sees it (`TrashRepo` already makes that decision for the listing).
- **Regression test:** `internal/files`, unit test with the fake trash store: a caller without any grant asks
  to restore an existing id and a missing id; both answers must have the same kind and text. Bytes,
  milliseconds.
- **Dependencies:** R-STOR-023, R-AUTHZ-016; none

</details>

<details>
<summary>The same flaw as module 10 (Stored content and file serving) reported it: "A trash-can request by entry id names a repository the caller cannot see"</summary>

The duplicate check's note: All three report the 403 text of `decideTrash`/`decideRemoval` (internal/files/trash.go:309-363)
against the 404 of an empty plan for an id selection, the kept one down to the SQL; take over the dependencies R-STOR-023 and
R-AUTHZ-016 and the note that round 1 of module 10 listed the trash routes' decisions as sound.

- **Severity / CWE:** Low / CWE-209
- **Status:** Confirmed (for every authenticated caller)
- **Module:** Stored content and file serving
- **Location:** `internal/files/trash.go:272-293` (`RestoreTrash`), `:296-305` (`planTrash`),
  `:309-329` (`decideTrash`), `:332-363` (`decideRemoval`); `internal/items/restore.go:92-146`
  (`PlanTrash`, `trashSeeds`); `internal/api/v1/trash_api.go` (`trashSelection`);
  `api/openapi.yaml:17160,17287` (`authenticated: true`)
- **Description:** A restore and a permanent removal take a selection by entry ids or by the id of a
  deletion, with no repository named. `PlanTrash` reads the units of any repository for those ids before
  anything is decided. A selection that matches nothing answers 404. One that matches an entry the caller
  may not touch answers 403 with the text "The action ... is not permitted on every entry the request
  names in <project>/<key>.". The repository's name comes from the entry's row and is given to a caller
  who may not see that repository. Entry ids are item ids, a sequence, so they can be walked. The
  security page says that a repository the caller cannot see is the 404 of a missing one
  (`docs/security/file-transfer.md:345`), and R-AUTHZ-016 hides a hidden repository's existence.
- **Trigger condition:** Any signed-in principal sends a restore (or a removal) with entry ids it did not
  get from its own listing.
- **Impact:** The caller learns the project and repository keys of repositories that hold trashed items,
  private and hidden ones included, and by 404 against 403 whether an id is a trashed item. No entry's
  path and no content is given, and nothing is changed.
- **Fix recommendation:** In `decideTrash` and `decideRemoval`, first decide whether the caller sees each
  unit's repository (the decision's 404, as `hiddenOr` does elsewhere); answer the 404 of `planTrash` for
  a unit in a repository it does not see, and name the repository only when it does.
- **Regression test:** Package `internal/files`, in process: an item trashed in a private repository; a
  caller without any grant there restores by its id; the answer must be the 404 of an unknown id and must
  not contain the repository's key. Bytes, milliseconds.
- **Dependencies:** R-STOR-023, Q-STOR-768, R-AUTHZ-016. Round 1 lists the trash routes' decisions under
  "Checked and found sound"; the decisions hold, the refusal's text is what leaks.

</details>

<a id="sr-186"></a>

### SR-186: Go module updates are merged and released on green CI without review or a waiting time

- **Severity / CWE:** Low / CWE-829 (inclusion of functionality from an untrusted control sphere), CWE-494
- **Status:** Confirmed for the configuration as it is written. Not verified: how Renovate treats a group
  branch that holds both automerging and non-automerging updates (the group "non-major dependencies" may
  hold npm updates); the group "Go version" holds only automerging rules.
- **Fixed:** 2026-12-23, by the changes "an update of a Go module or a GitHub Action is merged only once the version is seven
  days old", "a new Go version and a new tool or container image of the build are taken only once they are seven days old" and
  "images without a release date, the base of the release image among them, keep being updated without a wait" (package
  SRL-RENOVATE-1; ADR-130, H-578, H-4263). By the owner's three answers of 2026-12-23: "SR-186: 7 Tage für Go-Module und GitHub
  Actions"; "Ja, 7 Tage auch für Go-Version und versions.env Pins"; and "Option A" for the pins without a release date, which
  move as before. Of the 71 images, 30 have a date Renovate can read and wait seven days; 41 have none, the release image's base
  among them (counted by the builder). The two PostgreSQL images are updated together in a pull request of their own. Two unit
  tests hold the rules (`internal/tools/ciworkflows/renovateage_test.go`). What stays is H-4881: a bad version nobody reports
  within seven days, a backdated one, the 41 images, and security fixes of an action or of Go, which wait as well.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:**
  - `renovate.json` (rule "Go modules: automerge minor and patch updates after CI passes":
    `matchManagers: [gomod]`, `matchDepTypes: [require, indirect]`, `matchUpdateTypes: [minor, patch,
    digest]`, `automerge: true`; `platformAutomerge: true`; no `minimumReleaseAge` in the file)
  - `renovate.json` (rule "Use 'fix' instead of 'chore' for dependency updates")
  - `docs/developer/releasing.md:1140-1182`, `:1395`; ADR-130 in `docs/decisions.md`
- **Description:** A new minor or patch version of any Go module of `go.mod`, an indirect one included, is
  proposed by Renovate, merged by the platform as soon as CI is green, and, because dependency updates are
  committed as `fix`, released by Semantic Release as a patch version: binary, image and chart. No person
  reads the update, and no waiting time lets the ecosystem notice a compromised version first. The sum
  database proves that everyone gets the same bytes of a version; it says nothing about what the version
  does. The module's code runs in CI with the test jobs' rights at once and in every installation that
  takes the release afterwards. The policy is a decision (ADR-130, the organisation's standard) and is
  described in `releasing.md`; the gap it leaves for compiled-in code is not named there, and H-578
  (`docs/security/data-and-secret-flow.md`) covers only digest-pinned images and actions.
- **Trigger condition:** A maintainer account or a release of one of the modules in `go.mod` (direct or
  indirect) is taken over and a new minor or patch version is published whose tests of Quader still pass.
- **Impact:** Foreign code in the released server binary and in the CI jobs, with no step at which a person
  could have stopped it. Likelihood is low and the effect is the whole product, which is why this is Low
  and not Info: the control that is missing (a waiting time) is cheap and standard.
- **Fix recommendation:** Add `minimumReleaseAge` (for example 7 days) with `internalChecksFilter: strict`
  to the gomod automerge rules, or keep automerge only for modules that are not compiled into the release
  binary. Name what remains beside H-578 on the same page.
- **Regression test:** A test in `internal/tools/ciworkflows` that reads `renovate.json`: every rule that
  sets `automerge: true` and matches the manager `gomod` carries a `minimumReleaseAge`. Tier: unit,
  milliseconds.
- **Dependencies:** none

<a id="sr-187"></a>

### SR-187: The release job publishes files of a downloaded artifact without refusing symbolic links

- **Severity / CWE:** Low / CWE-59 (link following), CWE-200
- **Status:** Suspicion. Read in the script; nothing was run. Not verified: that the `unzip` of the runner
  image restores a symbolic link entry as a link, and that an artifact can be uploaded with such an entry.
- **Fixed:** 2026-12-24, by the same change as SR-183 (package SRL-RELEASEJOBS-1; Q-ARCH-1682). The publish of the evidence
  record and the badge reads the named files out of the artifact, unpacks nothing and follows no link. A unit test gives it an
  artifact with a link.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:**
  - `tools/publish-coverage-record.sh:102` (`unzip -q -o "$tmp/artifact.zip" -d "$into"`)
  - `tools/publish-coverage-record.sh:104` (`[ -s ... ]`, follows a link), `:160`
    (`git hash-object -w "$tmp/record/$f"`, follows a link), then commit and push to the branch `coverage`
  - `.github/workflows/release.yml:3732`, `:3791` (the step of the job `semantic-release`, which runs after
    the checkout stored the App's token)
- **Description:** The job that releases downloads the artifact `coverage-evidence` of its own run and
  writes three named files of it to the public branch `coverage`. It unpacks the whole archive and then
  reads the files by name. Neither the size test nor `git hash-object` distinguishes a regular file from a
  symbolic link. If the archive holds `implemented.txt`, `checklist.md` or `README.md` as a link, the blob
  that is committed and pushed is the content of the link's target on the release job's runner: the
  repository's git configuration with the stored token, a file of the runner's home, the process
  environment. The artifact is written by another job of the same run (`coverage-evidence`), so the
  precondition is code execution in a job of a push run on `main`; H-80 and H-325 name that precondition,
  and round 3's finding
  [SR-183](#sr-183)
  is the same kind of crossing from a test job into the release job. The App's token is revoked at the end
  of the job, which narrows that one target and not the others.
- **Trigger condition:** A job of the run that can upload an artifact named `coverage-evidence` (through a
  compromised action, tool or dependency of a test job) uploads one in which a record file is a symbolic
  link to a path of the runner.
- **Impact:** A file of the release job's runner is published on a public branch. The job with the least
  exposure to foreign code becomes readable from the jobs with the most.
- **Fix recommendation:** Do not unpack to disk: write each named file with `unzip -p "$tmp/artifact.zip"
  <name>` to a file the script creates, or refuse anything that is not a regular file
  (`[ -f "$f" ] && [ ! -L "$f" ]`) before it is tested and hashed.
- **Regression test:** A shell test of the script's fetch step in the tools tier: an archive whose
  `implemented.txt` is a symbolic link is refused and nothing is hashed. Bytes, milliseconds.
- **Dependencies:** same precondition (H-80) as
  [SR-183](#sr-183)

<a id="sr-188"></a>

### SR-188: A job's end and the upstream downloads list go to jsonb with U+0000 kept, and a refused write is repeated

- **Severity / CWE:** Low / CWE-20, CWE-754 (improper check for exceptional conditions)
- **Status:** Suspicion. The two writers and what follows a refused write are traced in the code. Not found:
  a producer that puts U+0000 into these texts today; the closed producers are listed below.
- **Fixed:** 2026-12-24, by the change "a job whose error or result holds a NUL character ends with it recorded instead of
  running until its lease is over" (package SRF-TEXT-2; R-ARCH-028, Q-ARCH-1596). A job's error, result and checkpoint and the
  list of downloads are cleaned before the statement. The builder found no producer that puts such text there today. A refused
  batch of downloads is still queued again as a whole. What stays: a job's arguments are not cleaned when it is queued
  (SRF-TEXT-3).
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:**
  - `internal/jobs/worker.go:646` (`settle`), `:703` (the error body: `truncate(jobDetail(err), 2000)`),
    `:620` (`writeWithRetry`)
  - `internal/meta/postgres/queries/jobs.sql:148-190` (`CompleteJob`, `FailOrRetryJob`:
    `sqlc.arg(error)::text::jsonb`, `NULLIF(sqlc.arg(result)::text, '')::jsonb`), `:219-245` (`ReapJobs`)
  - `internal/fills/store_pg.go:48-88` (`Publish`: `json.Marshal(p.Running)`, `json.Marshal(p.Ended)`)
  - `internal/meta/postgres/queries/upstream_downloads.sql:6-51` (`downloads::text::jsonb`,
    `jsonb_to_recordset(sqlc.arg(rows)::text::jsonb)`)
  - `internal/fills/publisher.go:111`, `:140`, `internal/fills/tracker.go:476` (`requeue`)
  - `internal/proxy/attemptlog.go:198-202` (`ContentType` of an exchange: cut to 100 bytes, not cleaned)
- **Description:** Round 3 found that the audit writer hands details with U+0000 to `jsonb`, which refuses
  the escape. Two more writers have the same shape, and both repeat a refused write instead of dropping
  it. (a) A job's error text and a handler's result go into `jsonb` as they are; the scrubber removes
  secrets, not NUL. A refused settle is retried four times and then left to the lease; `ReapJobs` hands
  the job out again until `max_attempts` and then fails it as `attempts_exhausted`. A job that had failed
  for good, or had succeeded, therefore runs again up to `max_attempts` times and loses its real error. (b)
  The publication of the running and ended upstream downloads marshals names, versions, paths and the
  failure record of each download into two `jsonb` parameters of one transaction. On an error the ended
  rows are put back in front of the queue, so one refused row fails every publication of that replica,
  every two seconds, until a hundred newer ends push it out or the replica restarts; the live list of that
  replica is in the same transaction and stops too.
  Producers that were checked and are closed: `cleanExcerpt` (`internal/proxy/failure.go:95`) reduces an
  upstream's words to printable ASCII; item paths refuse control characters (`repository.CheckPath`); the
  malware scanner's replies are cut at their NUL terminator; CRAN `DESCRIPTION` values refuse control
  characters; `json.Marshal` replaces invalid UTF-8, so a rune cut by `truncate` is harmless. Open: the
  `Content-Type` of an upstream's answer is stored as sent, and whether Go's HTTP/1 reader refuses a NUL
  byte in a header value was not verified; the names and versions of every format's download start and the
  error texts of every job handler were not enumerated.
- **Trigger condition:** An error text, a result, a download's name or version, or a stored header value
  holds U+0000. For (b) the likely source is an upstream a remote repository points at; for (a) any text
  of a foreign system that a handler wraps into its error.
- **Impact:** (a) Repeated work and a misleading job record (`attempts_exhausted` in place of the cause);
  for a handler with outside effects (a mirror run, a replication, a notification) the effect repeats. (b)
  The downloads view of one replica stands still; no data is lost and no access changes. Availability and
  diagnosis only.
- **Fix recommendation:** One helper that removes U+0000 from every string of a value before it is
  marshalled for a `jsonb` parameter, shared with the audit writer's fix, used in `settle`, `SetResult`,
  `SaveCheckpoint` and `fills.Store.Publish`. In `Publish`, when the database refuses the batch with a
  class 22 error, write the rows one by one and drop the refused one instead of requeueing all of them.
- **Regression test:** Unit test in `internal/jobs`: settling an error whose text holds U+0000 stores the
  state `failed` with the cleaned text. Integration test of `internal/fills` against the store: a
  publication with one such row stores the other rows. Tier: unit and in-process integration, a few rows,
  under a second.
- **Dependencies:** the same cause, and one helper fixes both:
  [SR-182](#sr-182)

<a id="sr-298"></a>

### SR-298: A raw project key is the operand of a LIKE in the limit subjects' suggestion

- **Severity / CWE:** Info / CWE-155
- **Status:** Confirmed as not exploitable today (the query, its one caller and the key grammar read)
- **Fixed:** 2026-12-25, by the change "the token suggestions of a project's download limits compare the project key literally"
  (package SRI-SQLTEXT-1; R-LIM-034, R-HA-013, Q-HA-1100). The statement compares with `starts_with`; before, a project given as
  `%` returned the tokens of another project in the builder's test. An architecture rule refuses a `LIKE` whose pattern is put
  together in a statement, and an integration test of the area `limits` holds the suggestion.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `internal/meta/postgres/queries/limits.sql:203` (`p.name LIKE sqlc.arg(project)::text` with
  the suffix `/%`), `internal/api/v1/usage_api.go:580` (`SuggestLimitSubjects`)
- **Description:** It is the one LIKE of the 49 pattern queries whose operand is not built by
  `internal/textfold`. The value is the request's `project` parameter. It is harmless only because of two
  facts elsewhere: a caller without `limits:read` must own the named project, and the project key grammar
  (migration `00056_key_grammar.sql`) has none of `%`, `_` and the backslash. A looser grammar, or a second
  caller of the query, would let a wildcard widen the scope to other projects' tokens.
- **Trigger condition:** none today; a holder of `limits:read` sees every subject anyway.
- **Impact:** none today; the scope filter of the statement rests on a grammar defined in another package.
- **Fix recommendation:** Compare without a pattern, as the other scope filters do:
  `starts_with(p.name, sqlc.arg(project)::text` followed by the slash `)`, or pass
  `textfold.LikeEscaped(project)`.
- **Regression test:** In the integration tests of `internal/limits/store`: two projects `a` and `ab`, each
  with a token; the suggestion for `a` with a query that matches both returns only the token of `a`.
- **Dependencies:** none

<a id="sr-299"></a>

### SR-299: The local UI development database has a fixed password in the repository

- **Severity / CWE:** Info / CWE-798
- **Status:** Confirmed (file read; the value is not repeated here)
- **Fixed:** 2026-12-25, closed by documentation, by the change "the UI development profile's page says which of its credentials
  are fixed, and that it is not for a shared host". The page [web-ui.md](../../developer/web-ui.md) and the head of the
  profile's `compose.yaml` say that the services listen on `127.0.0.1` and hold seed data. Nothing in the profile changed.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `deploy/ui-dev/compose.yaml:22` (kind of secret: PostgreSQL password, a fixed literal)
- **Description:** The development profile for the UI starts a PostgreSQL with a password written in the
  file. The port is bound to `127.0.0.1`, and the profile holds no production data, so the password protects
  nothing on a single-user machine; on a shared host any local user reaches the database with it.
- **Trigger condition:** A local user of the developer's machine while the profile runs.
- **Impact:** Read and write of the development database (seed data).
- **Fix recommendation:** Generate the password at `up` into an ignored file, as `deploy/compose/init.sh`
  does for the real stack, or bind a Unix socket only.
- **Regression test:** none worth its cost; a grep in the secrets check of CI for `POSTGRES_PASSWORD:` with a
  literal value in `deploy/` would do.
- **Dependencies:** none

<a id="sr-300"></a>

### SR-300: The readable-rows key of the package view joins name and version with U+001F, and no rule keeps it out of either

- **Severity / CWE:** Info / CWE-138
- **Status:** Suspicion (traced: how the key is built in Go and compared in SQL, and that the schema has no
  check on `packages.name` and `package_versions.version`; not verified: whether any format stores a name or
  a version that holds U+001F. Item paths cannot: `repository.CheckPath` refuses control characters)
- **Fixed:** 2026-12-25, by the same change as SR-298 (package SRI-SQLTEXT-1; R-API-029, Q-HA-1101). The one call that writes a
  package row refuses a name with a control character, so the separator of the key can stand in no name. A unit test holds it.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `internal/packages/view/service.go:434` (`rowKey`), `:1494` (`keysetQueryOf`, the prefix cut),
  `internal/meta/postgres/queries/package_view.sql:90`, `:110`, `:142` and every later statement
  (`concat_ws(chr(31), p.repo_id::text, p.name, pv.version) = ANY(sqlc.arg(rows)::text[])`),
  `internal/meta/postgres/migrations/00002_storage_core.sql:44` and `:55` (no `CHECK` on name or version)
- **Description:** For a repository whose rows the decision point decides one by one in Go (an exposure rule
  with a version range, a CI subject), the service passes the readable versions as texts of the form
  `<repository id>` U+001F `<name>` U+001F `<version>`, and the statements compare the same concatenation of
  each row. The text is not injective: the name `a` with the version `b` U+001F `c` and the name `a` U+001F
  `b` with the version `c` are one text. A row the caller may not read is then listed when its text equals
  that of a readable row of the same repository. The same holds for the per-holder cut of the prefix. It is
  harmless as long as every format refuses the separator in names and versions; that rule lives in each
  format's parser, not in the view or the schema.
- **Trigger condition:** Someone who may deploy to a repository stores two packages whose names and versions
  shift the separator, in a format whose parser lets U+001F through (not found, not excluded), and a reader
  of that repository is decided row by row. Not known to be reachable today.
- **Impact:** A reader sees the name, the version and the counts of a version the row decision refused.
  No bytes of the artifact: a fetch is decided again.
- **Fix recommendation:** Compare the three columns, not a text:
  `(p.repo_id, p.name, pv.version) IN (SELECT * FROM unnest($repos::bigint[], $names::text[], $versions::text[]))`,
  or add `CHECK (name !~ '[\x01-\x1f]')` and the same for `version` so the assumption is the schema's.
- **Regression test:** Integration test of `internal/packages/view` (in process, two tiny rows): the two
  packages above in one repository, the scope's rows name only the first; the list holds one package.
  A unit test of the format contract's kit that every format refuses a control character in a name or a
  version would close the assumption for all formats at once. Bytes, milliseconds.
- **Dependencies:** none; touches R-API-029, Q-API-489

<a id="sr-301"></a>

### SR-301: MD5 decides the uniqueness of a property value and the key of an audit row

- **Severity / CWE:** Info / CWE-328
- **Status:** Confirmed (the index, the statements that insert through it and the two key functions read; a
  practical collision between two valid UTF-8 texts was not produced and is not needed for the statement)
- **Fixed:** 2026-12-25, by the change "two different values of a property on a file are always both kept" (package
  SRI-HASHKEY-1; R-STOR-003, R-OPS-056, Q-STOR-1381; a migration). The unique index over the values and the key of an audit
  log's row hash with SHA-256. Cases of the integration area `postgres` hold both: two published texts with one MD5 are both
  kept, and neither key holds an MD5.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `internal/meta/postgres/migrations/00002_storage_core.sql:112` (`item_properties_unique` on
  `(item_id, key, md5(value))`), `internal/meta/postgres/queries/properties.sql:21` (`AddItemPropertyValues`,
  `ON CONFLICT DO NOTHING`), `internal/meta/postgres/queries/copy.sql:108` (`CopyItemProperties`),
  `internal/meta/postgres/migrations/00196_audit_reads_and_runs_rows.sql:19` (`audit_row_key`, an MD5 cast
  to `uuid`), `internal/meta/postgres/migrations/00142_audit_download_rows.sql:13` (its first form)
- **Description:** Two uses of MD5 that Quader chose itself and no ecosystem asks for. (1) A property value
  of up to 2400 characters is unique per item and key by its MD5; an insert that meets the index is dropped
  without an error. Two different values with one MD5 cannot both be stored, and the second is lost
  silently, also on a copy. (2) The audit screen joins the events of one act into one row by a key that is
  the MD5 of the action, the repository, the unit, the actor, the token and the address; two keys that
  collide are one row on the screen. The migration's comment says so and that the events and the export
  stay whole. Neither is exploitable against another user today: a collision needs both texts chosen by one
  party, and a second preimage of MD5 is out of reach. The fields of the audit key are joined with U+001F
  without lengths, which is safe only while no field holds that character.
- **Trigger condition:** A principal who may annotate an item and builds two colliding values (1); a
  principal whose own two acts are built to collide (2). Both harm only the principal's own data or rows.
- **Impact:** None against a third party today. A weak hash stands where the owner's rule wants a strong
  one, and a later use of either value as a decision (a property that gates a promotion, a row that an
  auditor counts) would inherit it.
- **Fix recommendation:** `sha256(convert_to(value, 'UTF8'))` in the index, and
  `substr(encode(sha256(convert_to(<text>, 'UTF8')), 'hex'), 1, 32)::uuid` in `audit_row_key`, each in an
  expand step that builds the new index before the old one is dropped.
- **Regression test:** A test of `internal/archtest` (it already reads every `.sql` file): no migration
  after the fixing step and no query calls `md5(` outside an allow-list of checksum columns a client asks
  for. Reads files only, milliseconds.
- **Dependencies:** none; H-2265 and H-2341 describe the row of the audit screen

<a id="sr-302"></a>

### SR-302: The release job installs npm packages with their scripts while the App's write token is stored in the checkout

- **Severity / CWE:** Info / CWE-829
- **Status:** Confirmed (the job's steps and the lock file read; today no package of `package-lock.json` has
  an install script, so the step runs none)
- **Fixed:** 2026-12-24, by the same change as SR-183 (package SRL-RELEASEJOBS-1; Q-ARCH-1683). The release tooling is installed
  with `npm ci --ignore-scripts`, in the release and in the job that tests it, so its signatures are verified before any code of
  a package runs beside the App's token. What stays: a package that is signed and bad still runs in the release step.
- **Module:** SQL and coordination, deployment artefacts, secrets in the repository
- **Location:** `.github/workflows/release.yml:3748` (checkout with `token:` and without
  `persist-credentials: false`), `:3768` (`npm ci`), `:3771` (`npm audit signatures`, after the install)
- **Description:** The job `semantic-release` checks out with the GitHub App's installation token
  (`contents: write`), which the checkout stores in the repository's git configuration for the later push of
  the branch `coverage`. The next steps run `npm ci` with lifecycle scripts enabled and only then verify the
  registry signatures of what was installed. A dependency that gains an install script in a later lock file
  would run it with the token readable, also when semantic-release never loads that package, and before its
  signature was looked at. The reach is small: the packages that semantic-release loads run with the token
  in the next step anyway, the lock file pins every archive by its integrity hash, and the job
  `release-tooling` installs the same set first in a job without the token.
- **Trigger condition:** A compromised release of a transitive development dependency that a later commit
  of `package-lock.json` takes in. No Quader credential is needed.
- **Impact:** The token can create tags and releases (a release starts `build.yml`) and push branches.
- **Fix recommendation:** `npm ci --ignore-scripts` in this job and in `make test-release-tooling`; run
  `npm audit signatures` before any package code runs; give the token to the two steps that need it (the
  release through `GITHUB_TOKEN`, the push through a header) instead of storing it at checkout.
- **Regression test:** Extend `internal/tools/ciworkflows`: in a job that names `APP_PRIVATE_KEY`, every
  `npm ci` carries `--ignore-scripts`. Reads one file.
- **Dependencies:** [SR-180](#sr-180); H-325,
  H-80

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-325 | every action is named by a movable tag, also in jobs with release secrets (accepted, ADR-130) | Medium | `.github/workflows/build.yml`, `release.yml`, `performance.yml`, `renovate.yml` |
| H-578 | Renovate merges digest updates, and major updates of actions, on green CI | Medium | `renovate.json` |
| H-80 | self-hosted runners build the code of every pull request | Medium | `.github/workflows/release.yml` |
| H-3034 | whoever may create a release tag publishes a Terraform provider | Medium | `.github/workflows/build.yml:770`, `hack/release/terraform-provider-publish.sh` |
| H-516, H-522, H-1036 | the charts restrict no egress of their pods | Medium | `deploy/helm/quader/templates/networkpolicy.yaml` |
| H-41 | `metrics.auth: none`, the ops listener answers without a credential | Low | `deploy/helm/quader/values.yaml` |
| privilege-footprint.md | port 8080 is open to every source by the default NetworkPolicy | Low | `deploy/helm/quader/templates/networkpolicy.yaml` |
| H-71 | single-role mode gives the runtime login the rights of the schema's owner | Medium | `internal/meta/postgres/preflight.go` |
| H-72, H-73 | Valkey's default user, a Valkey shared with other tenants | Medium | `internal/cluster/kv` |
| H-76 | advisory locks are per database, not per schema | Low | `internal/cluster/locks.go` |
| H-77 | a lost COMMIT answer | Low | `internal/meta/postgres/tx.go` |
| H-526, H-49 | whoever can write to Valkey forges signals and flushes caches | Low | `internal/cluster/changelog.go`, `signal_coalescer.go` |
| H-2615, H-985, H-986, H-987, H-2220, H-2616 | the gaps of search (cost of a glob, counts, suggestions) | Low | `internal/meta/postgres/queries/search.sql` |
| H-1942, H-1943, H-768 | the dev profiles hold the owner's upstream token and a dev login | Low | `deploy/dev` |
| H-3633 | extension containers of the chart run what the operator names | Low | `deploy/helm/quader/templates/_pod.tpl` |
| H-1036, H-516 (`docs/security/image-scanning.md`, `egress.md`) | the scanner pods parse untrusted images and have an ingress policy only; the template's comment says they "reach nothing else", which no rule enforces | Medium | `deploy/helm/quader/templates/vuln-scanner.yaml:435`, `malware-scanner-clamav.yaml:349` |
| H-49 (`docs/spec/architecture.md`) | a writer under the Valkey prefix can hide a remote's path with a forged negative entry; the value is checked to be 404 or 410 and nothing more | Low | `internal/cluster/kv/valkey_negative.go:79` |
| H-2265, H-2341 (`docs/spec/operations-and-observability.md`) | two acts with one key are one row of the audit screen | Low | `internal/meta/postgres/migrations/00196_audit_reads_and_runs_rows.sql:19` |
| H-2615 (`docs/security/search.md`) | the time of a file search depends on files the caller may not list | Low | `internal/meta/postgres/queries/file_search.sql` |
| Q-HA-11, ADR-130 (`docs/spec/ha-and-helm.md`, a decision, no H id) | the released images and charts carry no signature; the charts name the image by digest, the compose file does not | Low | `.github/workflows/build.yml` |
| H-325 (`docs/security/data-and-secret-flow.md`) | the Renovate job creates the App token without narrowing its permissions and runs an action named by tag | Medium | `.github/workflows/renovate.yml:35` |
| Q-SIG-53, R-SIG-045 (`docs/spec/signatures.md`, a decision) | the chart offers RSA for the signing identity; the default is ECDSA P-256 | Low | `deploy/helm/quader/values.yaml:954` |
| H-122, `docs/security/audit.md` | A replica that crashes loses the asynchronous events it still buffers | Low | `internal/audit/async.go` |
| H-121, `docs/security/audit.md` | A secret the scrubber does not recognise stays in an event's details | Low | `internal/audit/row.go:134` |
| H-39, `docs/security/audit.md` | Audit rows are not tamper-evident; the runtime role can insert a forged event | Medium | `internal/meta/postgres/queries/audit.sql:7` |
| H-2730, `docs/security/scim-provisioning.md` | A leaked SCIM token can make an account a role holder through provisioning | Medium | `internal/meta/postgres/migrations/00215_scim_connector.sql` |
| H-80, `docs/spec/ha-and-helm.md` | CI runs on self-hosted runners; isolation between jobs is the runner's | Medium | `.github/workflows/build.yml` |
| H-325, `docs/security/data-and-secret-flow.md` | Third-party actions are referenced by a movable tag | Medium | `.github/workflows/build.yml:788` |
| H-1050, `docs/spec/ha-and-helm.md` | Only the probe write and the take script are checked against Valkey at start | Low | `internal/cluster/kv/valkey_answer.go` |
| Q-HA-11, ADR-130 | The chart packages on `gh-pages` are unsigned | Low | `.github/workflows/build.yml:731` |
| H-325, `docs/security/data-and-secret-flow.md` | `docker/scout-action` and `softprops/action-gh-release` are referenced by tag in the job `docs-search`, which holds the Docker Hub token and `contents: write` | Medium | `.github/workflows/build.yml:594-621` |
| H-578, `docs/security/data-and-secret-flow.md` | The syft image (pinned by digest, updated by automerge) receives the publishing Docker Hub token in its environment | Medium | `.github/workflows/build.yml:566-580` |
| ADR-130, `docs/developer/releasing.md` (a decision, no H id) | Renovate merges minor, patch and digest updates on green CI, and a dependency update is a `fix` and so a release; the context of this round's second finding | Low | `renovate.json` |
| H-80, `docs/spec/ha-and-helm.md` | Jobs of one run share self-hosted runners; the precondition of this round's third finding | Medium | `.github/workflows/release.yml` |

## Checked and found sound

| Defence | Where |
|---|---|
| SQL text is assembled only in the files the architecture test allows; identifiers go through `pgx.Identifier.Sanitize`, values are parameters | `internal/archtest/sqlrules.go`, `internal/meta/postgres/listq/sealed.go`, `blobrefs.go`, `backup_grants.go`, `backup_snapshot.go`, `backup_load.go` |
| A repository-wide grep for `fmt.Sprintf` and concatenation with SQL keywords hits only those files and one constant | `internal/packages/view/service.go:95` |
| Restore compares the manifest's tables and columns with the catalog before any statement | `internal/meta/postgres/backup_load.go` (`checkLoad`) |
| Every regex, LIKE and tsquery parameter of 49 queries is built by `textfold` (each code point an escape, wildcards escaped); every Go caller checked | `internal/textfold`, `internal/items/search.go`, `internal/packages/view`, `internal/auth/principal`, `internal/formatdata/*`, `internal/vuln/store/api.go` |
| The item glob becomes a regex of escapes and four fixed operators, at most 1024 bytes | `internal/api/v1/search_items_api.go:235` (`compileGlob`) |
| `prefix_tsquery` reads only word tokens, never tsquery operators | `internal/meta/postgres/migrations/00287*.sql` |
| The repository filter of search is inside the SQL of every package statement | `internal/meta/postgres/queries/search.sql` |
| The audit table is append-only for the runtime role; partitions revoke everything; the start refuses a login that can change it | `migrations/00006_audit.sql`, `preflight.go` (`checkAuditGrants`), `queries/migration.sql:80` |
| SECURITY DEFINER functions have a fixed search_path, are revoked from PUBLIC and write only four backup actions | `migrations/00006_audit.sql`, `00050`, `00084` |
| The start refuses a superuser login, a server below 16, a non-UTF8 database | `internal/meta/postgres/preflight.go` (`serverChecks`) |
| Advisory locks use registered categories and row ids, never a hash of a name | `internal/cluster/locks.go` |
| Valkey keys are formed from a registered family and parts of a fixed pattern; user text is hashed first; every key has a TTL | `internal/cluster/kv/valkey_keys.go`, `valkey_flight.go:40`, `limiter.go:319`, `valkey_tokseen.go` |
| The one Lua script is a constant, reads only its KEYS and ARGV | `internal/cluster/kv/valkey_take.go` |
| A Pub/Sub message can only evict early or wake: it never advances the applied epoch, an unknown area or version is dropped or flushes | `internal/cluster/changelog.go:424`, `signal_coalescer.go:331`, `valkey_flight.go:423` |
| Job kinds come from a registry; no request names a kind | `internal/jobs/kinds.go`, `queue.go` |
| Caches are bounded (entries or bytes) and aged, and a fill is dropped when its area changed meanwhile | `internal/cache/cache.go` |
| Database and Valkey links refuse plaintext and unverified TLS unless `allow_insecure` is set; TLS 1.2 is the floor | `internal/config/database.go:121`, `internal/config/valkey.go:65`, `internal/meta/postgres/connect.go`, `internal/cluster/kv/valkey_tls.go` |
| Pods run as UID 65532, non-root, read-only root, all capabilities dropped, seccomp RuntimeDefault, no service account token | `deploy/helm/quader/values.yaml`, `templates/_pod.tpl`, `templates/serviceaccount.yaml` |
| The charts render no Secret, no Role and no binding; secrets come only from `existingSecret` files | `deploy/helm/quader/templates`, `deploy/helm/quader-bastion/templates`, `deploy/helm/quader-docs/templates` |
| NetworkPolicy is on by default; the Bastion and docs charts refuse an empty source list | `deploy/helm/*/templates/networkpolicy.yaml` |
| The compose stack generates every secret from `/dev/urandom`, uses TLS on every link, read-only non-root containers | `deploy/compose/init.sh`, `compose.yaml`, `valkey.conf`, `postgres/pg_hba.conf` |
| The runtime image is distroless, non-root, pinned by digest; release builds never carry the tag `e2etestkeys` | `Containerfile`, `tools/versions.env`, `internal/malware/database/keys_release.go` |
| Workflows: `contents: read` by default, no `pull_request_target`, no untrusted event text in `run:`, inputs pass through `env` | `.github/workflows/*.yml`, `.github/actions/*/action.yml` |
| The provider publish script checks tag and variables by pattern, passes tokens on stdin, revokes on exit | `hack/release/terraform-provider-publish.sh` |
| No live secret in the tree: private keys only in tests and testdata; no production binary imports a test helper | `git grep` for key headers and token shapes, `go list -deps ./cmd/...` |
| `row_readable` and `readable_packages` state the same decision as `rowfilter.Evaluator`: alternatives, factors and sets, the path rule for a row without a path, the other spelling, the empty version; a versioned filter never reaches `readable_packages` (member `v`) | `internal/meta/postgres/migrations/00193_row_readable.sql`, `internal/rowfilter/rowfilter.go` |
| The patterns of a row filter are anchored, start with `(?s)`, and every literal passes `regexp.QuoteMeta`; the rewrite rules are constants of the formats | `internal/repository/pattern_regexp.go`, `internal/formats/terraform/format.go:537`, `internal/formats/oci/remote_handlers.go:87` |
| Every statement of the package view names the caller's right in the statement that counts (`whole`, `rows`, `readable`); a repository in none contributes no row | `internal/meta/postgres/queries/package_view.sql`, `nuget_search.sql:234` |
| `internal/formatdata` runs only sqlc statements; its one statement in Go is a constant | `internal/formatdata/indexjob/units.go:74` |
| A backup ID reaches `quoteLiteral` only after `format.ParseID` (digits, `T`, `Z`, a dash, four hex digits) | `cmd/quader/backup_restore.go:48`, `internal/backup/format/id.go`, `internal/meta/postgres/backup_restore_state.go:148` |
| Dynamic SQL in the migrations is in six files only, each `format()` with `%I` over the current schema or a catalog name; no migration after 00084 grants or revokes | `internal/meta/postgres/migrations/00001`, `00005`, `00006`, `00050`, `00084`, `00214` |
| `audit_maintain_partitions` reads the retention from a table the runtime role cannot write and drops only partitions named `audit_event_<6 digits>` older than it | `internal/meta/postgres/migrations/00006_audit.sql:100` |
| Timeouts set by statement text are formatted integers; role and schema names of the backup grants pass `pgx.Identifier.Sanitize` | `internal/meta/postgres/tx.go:100`, `migrate.go:649`, `backup_load.go:153`, `backup_grants.go:50` |
| Every statement of `internal/cluster`, `internal/jobs` and `internal/cache` is a constant with parameters | `internal/cluster/locks.go`, `lease_held.go`, `changelog_notify.go` |
| A job's handler runs under `recover`; the end of an attempt is written only by the worker and attempt that own the row; the stored failure text is reduced to code and detail, scrubbed and cut at 2000 bytes | `internal/jobs/worker.go:533`, `:646`, `:734` |
| The cron parser accepts five bounded fields, refuses signs, steps out of range, names it does not know and an expression that never fires; no schedule source is wired, so no request reaches the scheduler's tick | `internal/jobs/cron.go`, `internal/jobs/scheduler.go:139` |
| A scanner's report is one row per replica with a bound of live rows per kind; the route validates before | `internal/cluster/scanner_replicas.go:45` |
| The Bastion's keys take an address of hex digits, `.`, `:` and `/` only, an answer key of a SHA-256 in hex, a counter index that is not negative; a claim gives back what exceeds the limit | `internal/cluster/kv/valkey_bastion.go:91`, `:154`, `valkey_bastion_bytes.go:110` |
| A negative entry is decoded strictly (two members, 404 or 410, a positive time); anything else is deleted | `internal/cluster/kv/valkey_negative.go:79` |
| Valkey credentials are read from files at every connection attempt; an error names no content | `internal/cluster/kv/valkey_auth.go:59`, `:89` |
| The scanner, the updater and their loaders: an account of their own without a token, no secret of PostgreSQL, the object store or Valkey, no key ring, the database volume read-only in the analysing container, third-party images pinned by digest | `deploy/helm/quader/templates/vuln-scanner.yaml`, `malware-scanner-clamav.yaml`, `malware-updater-freshclam.yaml`, `values.yaml:231`, `:375` |
| Secrets are mounted as files with mode 0440 by scope: login secrets only into api pods, the key ring not into the migration and backup pods, the backup target only into its Jobs, the signing pair only into workers | `deploy/helm/quader/templates/_secrets.tpl` |
| The SCIM token, the upstream accounts and the declared Bastion tokens reach the ConfigMap as a path and a Secret name, never as a value | `deploy/helm/quader/templates/_scim.tpl`, `_upstream_accounts.tpl`, `configmap.yaml` |
| The Jobs' pods (migration, backup, verify, restore, post-restore) admit no connection; a role without a peer for 8081 gets no rule instead of an empty one | `deploy/helm/quader/templates/networkpolicy.yaml` |
| Bastion, docs and docs-search pods: restricted security context, no service account token; the search's PostgreSQL listens on a Unix socket of the pod only and is read-only | `deploy/helm/quader-bastion/values.yaml:228`, `:239`, `deploy/helm/quader/charts/quader-docs-search/templates/deployment.yaml:102` |
| The Bastion and docs charts fix their certificates to ECDSA P-256 with rotation | `deploy/helm/quader-bastion/templates/certificate.yaml:26`, `deploy/helm/quader-docs/templates/certificate.yaml:25` |
| The compose stack: one container runs as root, without a network, to set the owner of four volumes; the published port serves HTTPS only | `deploy/compose/compose.yaml:178`, `:243` |
| The release job runs only for a push to `main`; its App token is asked with `contents: write` alone; Renovate may run one command, matched from start to end | `.github/workflows/release.yml:3726`, `:3745`, `.github/workflows/renovate.yml:52` |
| The inputs of the reusable e2e workflow are the callers' constants; a dispatch's `closing` is a boolean | `.github/workflows/e2e-leg.yml:250`, `.github/workflows/release.yml:2084` |
| A release download sends the job token to github.com on standard input without following a redirect, and fetches the redirect's target without it | `tools/github-download.sh` |
| The pin filler writes only a lower-case hex text of the expected length | `hack/pins/fill-checksums.mjs:43` |
| The Terraform module and the provider's examples hold no credential: passwords pass through write-only arguments and an ephemeral variable | `terraform/modules/quader-project/main.tf:91`, `terraform/provider/examples` |
| No token of a known shape and no private key in non-test paths; the PEM and armored files are public keys and certificates | `git grep` for seven token shapes and key headers; `internal/formats/apk/openwrtkeys/keys`, `internal/signatures/shipped/data`, `deploy/dev/keys` |
| The dev profile's Secrets hold annotations for a generator, no value | `deploy/dev/secrets.yaml` |
| The visibility invariant: a deferred constraint trigger, and every writer of a repository locks the project row first, so two transactions cannot pass each other | `internal/meta/postgres/migrations/00073_visibility.sql`, `internal/repository/service.go:675`, `internal/repository/effective.go:318`, `internal/project/visibility.go:80` |
| The same-project guards of virtual members and of a move lock the rows `FOR SHARE` before they read the project | `migrations/00045_virtual_member_locks_repository.sql`, `00086_upstream.sql`, `00024_projects_policy_entries.sql` |
| The Bastion distribution guard locks both rows and its cascades remove what a withdrawn permission leaves | `migrations/00159_bastion_distribution.sql` |
| Place and name guards of service accounts and policies (AI002 to AI007), the immutable project key, and that no statement renames a service account except the repository move | `migrations/00019_projects.sql`, `00024_projects_policy_entries.sql`, `00080_technical_tokens.sql`, `queries/identity.sql:47`, `:608` |
| The anonymous principal stands in no grant table (AI009) and the built-in project's upstream is guarded (AI010) | `migrations/00075_principal_builtins.sql`, `00086_upstream.sql` |
| The owner guard of technical tokens, the grant guard of repository accounts, `issuer_gone`, the end of CI access with a UI session | `migrations/00080_technical_tokens.sql`, `00224_credential_issuer.sql`, `00201_ci_provider_accounts.sql` |
| A job is read by its creator or with `settings:read` and cancelled by its starter or with `settings:write`; automatic enqueues record no creator, so a coalesced job gives nobody a cancel right | `internal/api/v1/jobs_api.go:140-330`, `internal/formatdata/indexjob/frame.go:63`, `internal/jobs/queue.go`, `run.go`, `reaper.go`, `queries/jobs.sql` |
| The audit writer cuts and cleans the text columns and falls back to one row per statement on a data error, so one bad row does not lose its batch (the details are the gap of the first finding) | `internal/audit/row.go:186`, `internal/audit/async.go:184`, `internal/meta/postgres/audit.go` |
| The statement tag puts no request text into a statement | `internal/meta/postgres/stmttag.go` |
| The vulnerability API's list, count and lock statements all carry the caller's scope arrays, and the event read follows a scoped list | `queries/vuln_api.sql:32-215`, `:415-555`, `internal/vuln/store/api.go:530`, `:872`, `internal/vuln/report/findings.go:77` |
| File links are found by the SHA-256 of the secret, and the sealed secret is read only for a live link of the repository | `queries/file_links.sql` |
| The usage statements read "no repositories" as the instance; every caller with the empty scope needs `usage:read` or reads its own subject, and a project without repositories is scoped to id -1 | `queries/limits_usage.sql:42`, `internal/api/v1/usage_api.go:1041-1090`, `:1396`, `:1461`, `internal/api/v1/openapi.yaml:30893`, `:31068` |
| The docs search binds every value, builds its text query with `phraseto_tsquery`, reads through a pool that is read-only by default and quotes the reader role as an identifier | `internal/docssearch/search.go`, `internal/docssearch/store.go:120-205` |
| A zoned client address never reaches the `inet` column: the resolver removes the zone from the peer and from every forwarded entry | `internal/httpserver/clientaddr.go:183-190`, `:339-352` |
| The limiter's Valkey key is the SHA-256 of the subject key, so request text shapes no key; the mark and answer scripts take keys and values as arguments | `internal/cluster/kv/valkey_limits.go:128`, `valkey_mark.go`, `valkey_answer.go` |
| The compatibility gate of the schema at start | `internal/meta/postgres/gate.go:1-80` |
| The chart routes a fixed path table, never the ops port; the ops Service is ClusterIP; the chart's backend TLS annotations win over the operator's; the NetworkPolicy names its peers | `deploy/helm/quader/templates/ingress.yaml`, `_edge.tpl`, `services.yaml`, `endpoint-ingress.yaml`, `endpoint-services.yaml`, `networkpolicy.yaml` |
| The Bastion chart refuses plain HTTP, an empty `https.from`, a missing Valkey secret or signing key and an ingress without trusted proxies | `deploy/helm/quader-bastion/templates/_validate.tpl`, `networkpolicy.yaml` |
| The compose stack creates an owner login and a runtime login with passwords read from files, a bucket policy for one bucket, and bounded clamd limits | `deploy/compose/postgres/init-quader.sh`, `s3-setup.sh`, `clamd.conf`, `quader.yaml` |
| The release workflow checks the tag and every digest by an anchored expression, pushes by digest and tags only after the SBOM assertion; the build context excludes `.git` and `.github` | `.github/workflows/build.yml:1-390`, `:625-831`, `.dockerignore` |
| Downloads of CI tools are checked against a SHA-256 held in the repository; apt installs are pinned | `.github/scripts/fetch.sh`, `apt-install.sh` |
| Renovate may run one command, by an anchored expression | `.github/workflows/renovate.yml` |
| No `curl` piped to a shell, no `@latest`, no `--insecure` in CI, release or deployment paths | grep over `Makefile`, `hack`, `tools`, `.github`, `deploy` |
| Package ownership and reservation owners narrow a write (the owner's identity is needed besides `deploy`) and grant nothing; naming the SCIM connector as an owner gives its token no right (answers round 3's open question) | `internal/meta/postgres/queries/claims.sql`, `queries/ownership.sql`, `internal/authz/ownership.go:23-32` |
| Sessions, CSRF secrets, CLI logins, authorization codes and break-glass challenges are found by the SHA-256 of a high-entropy secret; the lockout is counted atomically under a fixed key, so no request text creates a lockout row; a CLI login is consumed once under a row lock, a challenge is claimed once | `queries/login.sql`, `internal/auth/oidc/breakglass.go:686` |
| The policy statements are static, carry an optimistic version check, and set their timeout with `set_config(..., true)` (local to the transaction) | `queries/authz.sql`, `queries/authz_effective.sql` |
| A CI delegation's update and delete filter by id alone, but every caller first takes `CiDelegationLock` with the issuer's id | `queries/ci_delegations.sql`, `internal/ci/delegations.go:391-528` |
| Every statement of the delivery requests is bound to `repo_id`; the files of an examination are capped at 20,000 | `queries/delivery_requests.sql` |
| Operation ids of the trash can are made by the server; the purge and restore statements carry `repo_id`; the repository and path selection answers 404 for a repository the caller cannot see | `queries/trash.sql`, `internal/files/trash.go:63` |
| The cap of upload sessions is counted in the insert statement under the repository's row lock; the bindings come from validated names | `queries/uploads.sql`, `internal/formats/oci/handlers_upload.go:35`, `internal/formats/ollama/push.go:41` |
| The format views bind repositories by qualified name or `repo_id`, take a folded pattern as the operand of a regular expression, and the caller intersects ids with what the subject may read; the cast of a CRAN description to `jsonb` is safe because the parser refuses control characters and invalid UTF-8 | `queries/npm_view.sql`, `helm_view.sql`, `maven_view.sql`, `pub_view.sql`, `hex_view.sql`, `gomod_view.sql`, `cran_view.sql`, `vsx_view.sql`, `nuget_view.sql`, `oci_lists.sql`, `internal/formats/cran/dcf/dcf.go:330` |
| A status badge's row is inserted only after the anonymous decision and a live read found the subject | `queries/status_badges.sql`, `internal/api/v1/status_badges_api.go:189-341` |
| Statements of the upstream downloads and the download links are static and bound to the replica or the link | `queries/upstream_downloads.sql`, `queries/download_links.sql` |
| Sentinel probes use the same TLS configuration and credentials as the data connection; `HELLO` and `ROLE` are checked before an address is used; `verify-ca` verifies the chain by hand with a TLS 1.2 floor | `internal/cluster/kv/valkey_sentinel.go`, `valkey_endpoint.go`, `valkey_tls.go:49`, `:93` |
| The list of advisory locks is an administrator's read and shows only registered categories | `internal/cluster/lock_list.go:94-194` |
| Claim, registration and heartbeat of the worker judge only runs they snapshotted; a handler runs under `recover` | `internal/jobs/worker.go:400-560`, `:750-886` |
| The migration and restore jobs, the backup helpers and the journal's credentials ConfigMap hold file paths and Secret references, no secret values; `extraObjects` renders only what the operator wrote | `deploy/helm/quader/templates/migrate.yaml`, `restore.yaml`, `_backup.tpl:175-219`, `_storage.tpl:193-207`, `extra-objects.yaml` |
| Chart defaults: NetworkPolicy on, no service account token mounted, restricted security contexts, SCIM and Bastion tokens only through existing Secrets | `deploy/helm/quader/values.yaml:905-1100` |
| The cached buildx archive is used only when its SHA-256 equals the pin; jobs that can write get a placeholder token | `.github/actions/install-buildx/action.yml` |
| The actions `go-tool` and `go-build-cache` are used in test jobs only, not in `build.yml` | `.github/actions/go-tool`, `.github/actions/go-build-cache`, `.github/workflows/build.yml` |
| The leg selection treats changed paths as data, writes only fixed leg names to `GITHUB_OUTPUT`, and selects everything when it cannot decide | `.github/scripts/e2e-legs.sh:836-961` |
| The job `docs-search` checks the tag with an anchored expression, pushes by digest and tags only after the SBOM assertion | `.github/workflows/build.yml:385-625` |
| The connection discard of the pool takes no request input | `internal/meta/postgres/discard.go:1-80` |

## Not reviewed

What was still unread when the last round ended.

Still unread after all four rounds, security-relevant first:

- Query files with an access filter that no round read statement by statement:
  `internal/meta/postgres/queries/signature_releases.sql`, `vuln_image.sql`, `remote_downloads.sql` (list,
  retry and cancel statements), `package_grades.sql`, `overview.sql`, `identity.sql`, `project.sql`,
  `repository.sql`, `visibility.sql`, `mirror_api.sql`, `ci_exchange.sql`, `ci_issuances.sql`,
  `file_links.sql` beyond what round 3 read, and about 150 further query files (logic, not injection: all
  statements are static sqlc).
- Whether any format lets U+0000 into the name, version or path of `proxy.DownloadStart`, or any job handler
  into its error, result or checkpoint; whether Go's HTTP/1 reader refuses control bytes in a response
  header value (decides this round's fourth finding).
- Whether the runner image's `unzip` restores symbolic link entries and whether an Actions artifact can hold
  one (decides the third finding); how Renovate automerges a group with mixed rules (the second).
- About 60 counter and mark trigger functions and about 250 migrations without functions.
- `.github/workflows/release.yml` lines 85-3490 (the steps of the test jobs), `performance.yml`;
  `.github/scripts/client-images.sh`, `chart-digests.sh`, `image-meta.sh`, `journeys-install.sh`,
  `playwright-install.sh`, the body of `apt-install.sh`; the bodies of `.github/actions/build-tools`,
  `client-images`, `quader-image`, `select-leg`, `load-pins`; `tools/fetch-e2e-reports.sh`,
  `tools/sbom-generator/*.sh`.
- `internal/cluster`: `lease_manager.go`, `replica_registry.go`, `replica_list.go`, `changelog_poll.go`;
  `internal/cluster/kv`: `valkey_pubsub.go`, `valkey_ops.go`, the body of `valkey.go`, `valkey_limits.go`
  beyond the key.
- `internal/jobs`: `journal.go`, `load.go`, `probe.go`, the body of `scheduler.go`.
- `internal/meta/postgres`: `migrate.go`, `migrate_restore.go`, `migrate_session.go`, `db.go`, `retry.go`,
  `steps.go`, `holders.go`, `background.go`, `discard.go` after line 80, `tables*.go`, the body of `tx.go`,
  `gate.go` after line 80.
- Helm: `_helpers.tpl`, `_deployment.tpl`, `_tls.tpl`, `_validate*.tpl`, `_endpoints.tpl`, `_rules.tpl`,
  `_bastions.tpl`, `_signatures.tpl`, `backup.yaml`, `post-restore.yaml`, `httproute.yaml`, `gateway.yaml`,
  `backendtlspolicy.yaml`, `values.yaml` after line 1100, `values.schema.json`, `examples`, `profiles`,
  `ci`; the Bastion chart's `_helpers.tpl`, `_rules.tpl`, `ingress.yaml`, `workload.yaml`; the
  `quader-docs` chart beyond its security context and certificate.
- `deploy/dev/*.sh` and `*.yaml`, `deploy/ui-dev/*.sh`, `deploy/compose/freshclam.conf`; the `Makefile`
  beyond greps; `hack/` beyond `pins` and `release`; the custom managers of `renovate.json`.
- GitHub's own settings (fork pull requests on self-hosted runners, allowed actions, branch protection, the
  App's permissions): not in the repository.

## Notes

**Round 1.**

- The runtime role is named `quader_app` in four migrations (00001, 00005, 00006, 00050). The revokes
  apply only if a role of that name exists. A runtime login of another name is still caught: the start-up
  check asks `has_table_privilege` for the login that is connected, and refuses.
- `quoteLiteral` of `internal/meta/postgres/backup_restore_state.go:153` doubles the quote character and
  relies on `standard_conforming_strings = on` (the server's default since 9.1) and on a backup id of a
  fixed grammar. Neither was verified; the connection does not set the parameter itself. A reviewer of the
  backup module should confirm the grammar of `format.ID`.
- `SET TRANSACTION SNAPSHOT` in `backup_snapshot.go:556` is built by concatenation, with the id that the
  server's own `pg_export_snapshot()` returned in the same process. Not a finding.
- The chart offers RSA for the signing identity (`signing.identity.certManager.privateKey`). The default is
  ECDSA P-256. Whether a consumer of the signatures forces RSA was not verified; by the owner's policy an
  RSA option the ecosystem does not force would be a Low policy finding for the signing module.
- TLS 1.2 is the floor of every link read here. Go negotiates TLS 1.3 with the hybrid post-quantum key
  exchange when both sides can; a floor of 1.3 would make that the only outcome. That is the transport
  module's question.
- Two token-shaped strings exist outside secrets: a documented test vector of Quader's own token spelling
  (`docs/spec/identity-and-authentication.md:2276`) and a test constant
  (`internal/tools/devprofile/upstream_accounts_test.go:20`). Neither is a live credential by its shape.
- The dispatch input `sets` of the nightly workflow reaches shell only through `env`
  (`.github/actions/select-leg/action.yml:43`), and a dispatch needs write access to the repository.
- The helper script `<scratch>/m16_regexq.py` listed the pattern
  queries; it is outside the repository. Nothing in the repository was changed.

**Round 2.**

- Leads of the earlier run's report, followed. (1) The equivalence of `readable_packages` and `row_readable`
  with the Go decision: read side by side with `internal/rowfilter`, found equal in structure; the tests
  that hold the three to one answer were not run. (2) The cost of a glob: the first finding. (3) SQL in
  `internal/formatdata/{npm,nuget}`: only generated statements, no text assembled.
- The open question of [SR-177](#sr-177) is answered: an item path may hold a `:`. `repository.CheckPath`
  (`internal/repository/path.go:70`) refuses a backslash, control characters, bidirectional controls and
  empty, `.` and `..` segments, nothing else. Its third collision way therefore holds.
- The note of round 1 on `quoteLiteral` is answered: the id is a `format.ID` parsed by `format.ParseID` from
  the command line, a grammar without a quote. `standard_conforming_strings` then does not matter.
- `docs/security/data-and-secret-flow.md` (lines 458, 696, 708, 729) says that the jobs of `release.yml` and
  `performance.yml` hold `DOCKERHUB_PAT`, the token that may publish. They name `DOCKERHUB_READ_TOKEN` (36
  and 43 times); `DOCKERHUB_PAT` is in `build.yml` alone, as `docs/developer/releasing.md:1364` says. The
  security page overstates the reach of H-325 and H-80 for those jobs and should follow the workflows.
- The comment at the head of `deploy/helm/quader/templates/vuln-scanner.yaml` (line 23) says the scanner's
  pods "reach nothing else". The chart renders no egress rule; H-1036 and H-516 say so. The comment should
  say that the cluster's policy has to enforce it.
- Upload sessions of one group (a binding with U+001F, a Hugging Face Xet upload) count as one toward
  `storage.uploads.max_open_sessions` (`internal/meta/postgres/queries/uploads.sql:24`), so the number of
  rows in a group has no bound of its own; `storage.uploads.max_staged_bytes` bounds their bytes. Whether a
  client can open many empty sessions in one group belongs to the review of `internal/uploads` and
  `internal/formats/huggingface/xet_write.go:105`.
- `ChecksumReferrers` (`file_search.sql:249`) reads at most `max_rows` references of a blob in index order
  and leaves the read decision to the caller; with more references than the bound, a reader whose own file
  is not among the first ones is answered as if he held none. An availability edge for the stored-content
  module, no disclosure.
- The chart lets `tls.certManager.privateKey.algorithm` be RSA (`values.yaml:716`). The specification names
  it (ha-and-helm.md, the TLS requirement near line 367), so it is a decision, not a gap; by the owner's
  rule on RSA it is worth a second look together with the signing identity's option.
- TLS facts met this round: nothing new beyond round 1 (floor 1.2 on every link, `tls.minVersion` "1.2" by
  default).
- Nothing in the repository was changed; no build, test or server was run.

**Round 3.**

- The leads of `docs/projektplan/SECURITY_REPORT.md` for this module (lines 1833, 1841, 1851, 1858) were all
  answered by round 2; this round followed none of them again.
- `queries/vuln_api.sql` builds its readable-rows key with the same `concat_ws(chr(31), ...)` shape as the
  package view. It is one more place of
  [SR-300](#sr-300) and should be fixed with it; it is not a finding of its own.
- `addrOrEmpty` of `internal/audit/row.go:171` keeps an IPv6 zone, which `inet` refuses, while
  `internal/auth/token/lastused.go:74` removes it. The resolver removes the zone before any request address
  reaches the writer, so this is not reachable today; `WithZone("")` in `addrOrEmpty` would make the writer
  safe on its own, in the change of the first finding.
- The usage statements treat an empty repository array as "the whole instance". Every caller was checked and
  is sound, but the shape fails open: a future caller that builds a scope and ends with no repositories
  reads everything unless it remembers the `-1` of `projectScope`. A separate flag for the instance scope
  would fail closed.
- `build.yml` has no `concurrency:` group and its Pages job pushes `gh-pages` with `--force` (line 752). Two
  releases published close together can drop the first one's chart packages from the index. This is a
  reliability observation, not a security finding.
- No finding of the earlier rounds was found wrong, and no code they called sound was found flawed.
- Nothing in the repository was changed, and no build, test or server was run.

**Round 4.**

- The leads of `docs/projektplan/SECURITY_REPORT.md` for this module (lines 1833, 1841, 1851, 1858) were
  all answered by round 2; none was followed again.
- Round 3's open question, whether naming the SCIM connector as a package owner or a reservation owner
  gives its token anything, is answered: ownership narrows a write and grants nothing.
- The trash can's 403 sentence was written on purpose ("naming the deletion's repository and never the
  refused entry", comment at `internal/files/trash.go:307`); the gap is that it also reaches a caller who
  may not know the repository. Round 2 and round 3 read `queries/trash.sql` and found the statements bound;
  that stays true, the flaw is in the order of plan and decision, not in the SQL.
- The `Content-Type` of a failed exchange is stored as the upstream sent it (cut, not cleaned), unlike the
  excerpt, which is reduced to printable ASCII. It is shown as text in the browser; no markup path was
  followed in this module.
- No finding of an earlier round was found wrong, and no code an earlier round called sound was found
  flawed, with the nuance of the trash can above.
- Nothing in the repository was changed; no build, test or server was run. The only file written is this
  one.
