# Mirror mode of remote repositories

Status: phase 6b, built (2026-11-05): the contracts, npm and NuGet discovery (A, B), the remote engine's side (C1) and the engine
(C2), the status and run operations and the Mirror tab (D), the integration suite against the counting stubs
([below](#the-integration-suite)) and the e2e tests in the sets of the formats and the nightly HA sets ([below](#the-e2e-set)). Specified on
[repositories-and-proxy.md](../spec/repositories-and-proxy.md#mirror-mode) (R-REPO-050 to R-REPO-059) and the format pages'
sections "Mirror discovery" ([npm](../spec/formats/npm.md#mirror-discovery), [NuGet](../spec/formats/nuget.md#mirror-discovery)) and
the like section of every other format that lists names; the cut into work packages is
[Q-ARCH-288](../spec/architecture.md#q-arch-288--the-seams-of-the-mirror). npm and NuGet were the first; which formats list names for a
mirror today is the column **Names for a mirror** of [format-capabilities.md](format-capabilities.md#mirror-versions-and-the-stored-copy).
Every lister offers the method `names` (the names a person enters); which of `feed` and `listing` it adds is decided per upstream by its
`MirrorMethods` (npm's feed of the public registry, a NuGet service index's catalog, a listing of an index such as a Debian suite's, an
OCI catalog where the upstream lists one), so it is not on the generated page.

A remote repository runs in mode `pullThrough` (the default) or `mirror`. A mirror adds background passes, jobs of the job
framework on their own queue `mirror`, run by whatever process claims that queue: the format discovers names at the upstream,
the engine keeps them in a pending table and fills each package through the remote engine with the background priority, so
every rule of a client's fill applies. The pass honours rate limits, halves its window on them, never moves the clients'
circuit and yields to client fetches.

## What the contract wave laid

Only pieces that bind no process topology and are cheap to change (the owner is reconsidering the topology, 2026-11-04). The
tables, the operations, the audit types and the signal area are specified and are added by the work packages that build them.

| Piece | Where | Who changes it from now on |
|---|---|---|
| The discovery contract: `Lister` (`MirrorMethods`, `MirrorReach`, `MirrorNames`, `MirrorPlan`, `MirrorHosts`), `Upstream` (`Get`, `Document`), `PageRequest`, `Page`, `Plan`, `Item`, `Cursor`, `Scope`, `RateLimited`, `AsRateLimited`, `ErrMethodUnavailable`, `LiteralPrefix`, `Bounding` | [internal/mirror/discover](../../internal/mirror/discover/discover.go) (leaf) | shared; a change is an addition to the frozen contract (ADR-152) and a note to A, B and C |
| The format contract's alias `formats.MirrorLister`, `RemoteCaps.Mirror`, the catalog fact `Entry.Mirror` | [internal/formats/remote.go](../../internal/formats/remote.go), [formats.go](../../internal/formats/formats.go), [catalog.go](../../internal/formats/catalog/catalog.go), [testdata/contract.txt](../../internal/formats/testdata/contract.txt) | shared (ADR-152) |
| The listers: a format's remote adapter that implements `discover.Lister` has the catalog fact `Mirror` true and takes `mode: mirror` (R-REPO-050); npm's and NuGet's came first, the others with their formats ([format-capabilities.md](format-capabilities.md#mirror-versions-and-the-stored-copy)) | [internal/formats/npm/mirror.go](../../internal/formats/npm/mirror.go) (A, built), [internal/formats/nuget/mirror.go](../../internal/formats/nuget/mirror.go) and its siblings (B, built), the `mirror.go` of every other lister | each format owns its lister; C builds the engine |
| The typed rate-limit outcome `RateLimit`, `RateLimitOf`, `RateLimitWait` (the `t` of the field `RateLimit`, R-REPO-078 rule 4), `RateLimitError` (returned by the background requests of the engine) | [internal/proxy/upstream/ratelimit.go](../../internal/proxy/upstream/ratelimit.go) | C |
| What is left of the upstream's limit (Q-REPO-38640): `Quota`, `Notes`, `With`, `Note`; `QuotaOf` reads it from an answer's headers, and the engine notes it for the pass that asked (`noteQuota` of [attemptlog.go](../../internal/proxy/attemptlog.go)) | [internal/mirror/quota](../../internal/mirror/quota/quota.go), [internal/proxy/upstream/quota.go](../../internal/proxy/upstream/quota.go) | C |
| The fetch priority `proxy.Priority`, `Request.Priority`, `BackgroundShare`, the background slots, pre-emption and the yield (built by C1, see [The remote engine's side](#the-remote-engines-side-c1)) | [internal/proxy/types.go](../../internal/proxy/types.go), [slots.go](../../internal/proxy/slots.go), [fetch.go](../../internal/proxy/fetch.go) (`acquireSlot`) | C |
| `remote.mode`, `remote.mirror` with defaults, validation, the bound rule, the delegate rule, the read-back of an earlier stored section; the codes `mirror_unbounded`, `admin_only` | [internal/repository/remote.go](../../internal/repository/remote.go), [validate_mirror.go](../../internal/repository/validate_mirror.go), [delegated.go](../../internal/repository/delegated.go), [internal/errs/codes.go](../../internal/errs/codes.go) | shared; C and D read, nobody changes without the spec |
| OpenAPI: `RemoteSettings.mode`, `RemoteSettings.mirror`, `MirrorSettings`, and from the API half of D the operations `getRepositoryMirror` and `runRepositoryMirror`, the schemas `MirrorStatus`, `MirrorPass`, `MirrorPassSummary`, `MirrorErrors`, `MirrorRateLimit`, `MirrorBound`, `MirrorMethod`, `MirrorBoundKind`, `MirrorRunRequest`, `FormatDescriptor.mirror` and `FormatDescriptor.mirrorReach` | [api/openapi.yaml](../../api/openapi.yaml), the generated `web/src/app/api/generated/schema.d.ts` | D |
| The names `mirror.KindPass`, `mirror.KindDispatch`, `mirror.QueueMirror`, `mirror.PassKey`, `mirror.PassArgs`; the kinds, now registered with the engine's handlers and the task `mirror-dispatch` ([wire_mirror.go](../../internal/app/wire_mirror.go)); the queue's slots `jobs.workers.mirror: 2` | [internal/mirror/mirror.go](../../internal/mirror/mirror.go), [internal/app/wire_mirror.go](../../internal/app/wire_mirror.go), [internal/config/jobs.go](../../internal/config/jobs.go) | C (D reads the names) |

## The work packages

| | Owns | Builds | Must not |
|---|---|---|---|
| **A · npm discovery** (built, [below](#work-package-a-npm-discovery)) | `internal/formats/npm/mirror*.go`, the npm part of `test/npmstub` | `Lister` on npm's remote adapter: `feed` on the public registry through the replication host (`GET /` for `update_seq`, `registry/_all_docs` key ranges per include prefix with `limit=10000`, `registry/_changes?since=&limit=10000`, deleted changes as `Removed`), `names` elsewhere, the plan from the full document (semver order, prerelease by the pre-release part, `latest` pinned, removed versions left out), `MirrorHosts` = `replicate.npmjs.com` for the public registry only | import `internal/mirror` or `internal/proxy` (archtest), send a credential to the replication host |
| **B · NuGet discovery** (built) | `internal/formats/nuget/mirror*.go`, the NuGet part of `test/nugetstub` | `Lister` on NuGet's remote adapter: `feed` from `Catalog/3.0.0` of the service index (pages in `commitTimeStamp` order, the cursor of the last commit queued whole, `PackageDelete` as `Removed`), `listing` from the search (`take=1000`, the truncation note), `names`; the plan from the version list and the registration, `.nupkg` per version, unlisted ones included | as A |
| **C · engine** | `internal/mirror` (the engine), the migration of `mirror_state` and `mirror_pending` (R-REPO-053's data model) with their export classes, `internal/proxy` (pre-emption, background rules: no circuit move, no probe, `RateLimitOf` for background answers, `flight_role: mirror`), `internal/formathost` (the pass's `discover.Upstream` and the artifact fill through the format's gate), `internal/app/wire_mirror.go` (the handlers, the dispatch task), the engine's queries, the metrics, the signal area `mirror_yield`, the pass events | dispatch, pass, fence, window, waits, bounds, pre-emption, gauges | change the client path's behaviour of R-REPO-040 and R-REPO-029; bind a pass to a Deployment rather than to its queue |
| **D · API and UI** | `internal/api/v1/mirror_api.go`, the status and run operations and their schemas in the OpenAPI document, the format descriptor's `mirror`, the API's queries, `mirror.pass_requested`, `web/` (the mirror section of the remote form, the Mirror tab with pause, resume and run), the manual | status and run with their permissions | write the engine's columns other than `pass_requested_*` |

Dependencies: A, B and D's configuration and UI parts start from the contract wave; C starts when the owner has settled the
process topology and adds the tables; D's operations follow C's tables. C tests with a fake `Lister` until A and B land. The e2e
set needs all four.

## Work package A: npm discovery

Built: the format's part of the mirror, with unit tests over a fake `discover.Upstream` and the counting stub's replication and
throttling paths. The engine, the integration criteria of [npm.md](../spec/formats/npm.md#mirror-discovery) and the e2e set are
C's and the e2e wave's. Decisions: Q-NPM-73 (the cursor of a full pass carries the sequence) and Q-NPM-74 (the plan's size and
planned versions) in [npm.md](../spec/formats/npm.md).

| File | Responsibility |
|---|---|
| [mirror.go](../../internal/formats/npm/mirror.go) | `MirrorMethods` (`feed` for `https://registry.npmjs.org/` only, `names` always, never `listing`), `MirrorHosts` (`replicate.npmjs.com` for the public registry only), `MirrorNames` (the dispatch by method, the method `names` over the include patterns without a wildcard), the cursor type, `mirrorAdmitted` (name rule of R-NPM-002 and `Scope.Admits` before any name is returned), `replicationGet` (a rate-limit error comes back as it came; 404, 410 and 501 end the method with `ErrMethodUnavailable`) |
| [mirror_feed.go](../../internal/formats/npm/mirror_feed.go) | the method `feed`: `keyRanges` (one range per literal prefix, a prefix inside another's range left out, the whole key space without a prefix), `feedFull` (the root's `update_seq` on the first page, one `registry/_all_docs` per page, `startkey` after the last id, `limit=10000`), `feedIncremental` (`registry/_changes?since=&limit=10000`, `deleted` to `Page.Removed`) |
| [mirror_plan.go](../../internal/formats/npm/mirror_plan.go) | `MirrorPlan`: the full document through `Upstream.Document`, versions newest first, tarball paths, `Pinned` for `latest` (the engine marks the pre-releases), the size from `_attachments` only |
| [mirror_test.go](../../internal/formats/npm/mirror_test.go) | the fake upstream and the tests: the exact query strings, paging, cursors, ranges, deletions, `names`, plan order and pins, a rate-limit error returned unchanged, admitted names only |

Two rules of the validation changed after the audit: the update of a mirror that stays a mirror, by an Owner of the project without
`repositories:write-config`, keeps `remote.mirror` (the mirror's scope `remote.mirror.include` among it, `checkDelegatedMirror`), `remote.url` and `remote.extraHosts` as stored (Q-REPO-193, R-CUR-017, `checkDelegatedMirrorScope`), and "is this the well-known upstream" is
`discover.SameUpstream` for the bound rule and for npm's lister (Q-REPO-194, Q-NPM-75), with a query in a mirror's url refused (Q-REPO-195). A
format's lister that must know its well-known upstream calls `discover.SameUpstream` with the catalog's default upstream and does not compare
strings.

What a colleague needs to know:

- **The cursor of a full pass is `{"seq", "after", "range"}`** and the last page's is `{"seq"}`: `Page.Cursor` of the page with
  `Done` is the `Since` of the next incremental pass, as the contract says. The first page of an incremental pass has
  `PageRequest.Cursor` nil and `Since` set; the format reads the position from `Since` then and from the page's own cursor after.
- **A page holds at most `PageRequest.Limit` names** (10,000 when the engine sends 0): the format asks for 10,000 ids per request
  and, when it is asked for fewer, continues from the cursor of the last id it used; a page may hold no names and not be `Done`.
- **The first page of a full pass sends two requests** (`GET /` for `update_seq`, then the first `_all_docs`); a repeated call
  after a rate limit on the second sends the first again. Every later page is one request.
- **The format adds no Authorization header**: it has no way to, `Upstream.Get` takes a URL and an `Accept` only. Keeping the
  credential from `replicate.npmjs.com` is the engine's `Upstream`.
- **`Plan.Items[].Size` is 0 for the public registry**: its documents announce no tarball size (Q-NPM-74); `maxBytes` counts those
  artifacts after the fetch (R-REPO-052).
- **`mode: mirror` is accepted for npm now** and starts nothing until the engine exists. The existing contract tests that assert
  the refusal use fake formats (`internal/repository/mirror_test.go`, `npmlike`) and still hold; the npm contract is
  `TestMirrorListerIsRegisteredWithTheCatalog`.

The counting stub ([e2e.md](e2e.md#the-counting-npm-test-upstream), [test/npmstub](../../test/npmstub)): `replication.go` serves
`GET /`, `registry/_changes` and `registry/_all_docs` under a second host name (`Config.ReplicationHosts`, flag
`-replication-hosts`, default `replicate.npmjs.com`; the same listener and certificate, a request is a replication request by its
`Host` header), logs each request with the scheme of its credential (`Replications`, `GET /-/stub/replication`), and takes
changes (`Change`, `POST /-/stub/change`, `Publish`); `throttle.go` sets the throttle of R-REPO-059, which the five counting stubs
share from [test/stubkit](../../test/stubkit/throttle.go) (one `stubkit.Throttle` in `Mode`, one `stubkit.Throttler` in the `Server`, one gate call).

## The status and run operations (work package D)

`GET /api/v1/projects/{projectKey}/repositories/{repoKey}/mirror` (`getRepositoryMirror`) and
`POST /api/v1/projects/{projectKey}/repositories/{repoKey}/mirror/run` (`runRepositoryMirror`), R-REPO-056. The decisions are Q-API-196
to Q-API-200 and Q-REPO-163 to Q-REPO-166. `GET …/mirror/failures` (`listRepositoryMirrorFailures`, R-REPO-086) lists the failed
packages to the status's readers, each failure through the download queue's `failureView`, so the line of what an upstream wrote is
the queue's code (Q-REPO-696). `GET …/mirror/skipped` (`listRepositoryMirrorSkipped`, R-REPO-056) lists the versions the passes left out,
by package and version, to the same readers (Q-REPO-69110).

| File | Responsibility |
|---|---|
| [internal/api/v1/mirror_api.go](../../internal/api/v1/mirror_api.go) | the handlers; the permission decisions (`requireMirrorReader`, `requireMirrorWriter`, `hiddenOr`, `mirrorUpstreamReader`); the failed packages (`mirrorFailureView`, `mirrorFailureCursor`); the versions left out (`ListRepositoryMirrorSkipped`); the state derivation (`mirrorStateOf`); the status document (`buildMirrorStatus`, `decodeLastPass`); the enqueue and the request in one transaction (`enqueueMirrorPass`); `MirrorServices`, `MirrorState` and `MirrorRepositories`, the seams that the handler tests replace, with the PostgreSQL implementation `pgMirrorState` |
| [internal/meta/postgres/queries/mirror_api.sql](../../internal/meta/postgres/queries/mirror_api.sql) | `MirrorStatusRead` (one row from the repository outwards: the state row if any, the owning job, the counts of `mirror_pending` and `mirror_skipped`, `repository_usage.logical_bytes`), `MirrorFailuresList` (the failed packages by `failed_at` and name, latest first), `MirrorSkippedList` (by name and version) and `MirrorRequestPass` (the only write) |
| [internal/audit/events_mirror_api.go](../../internal/audit/events_mirror_api.go) | the type `mirror.pass_requested`; C registers the other `mirror.*` types in its own file |
| [internal/errs/codes.go](../../internal/errs/codes.go) | `mirror_pass_running`, `mirror_off`, `mirror_paused` (all 409) |
| [internal/api/v1/repositories_api.go](../../internal/api/v1/repositories_api.go) | `ListFormats` serves `mirror` from the catalog fact (`mirrorFact`) |

The run, in order: the permission (write-config, an Owner of the repository's project, or `manage`, which the roles `maintainer` and
`owner` hold), the body, the repository from
PostgreSQL (`not_applicable`, `mirror_off`, `mirror_paused` before anything is written), then one transaction that enqueues
`mirror.KindPass` under `mirror.PassKey(id)` (an existing queued, running or cancelling job answers 409 `mirror_pass_running` and nothing is
written), upserts the request and records `mirror.pass_requested`. The status never writes.

**What C must keep to** (the API depends on it; the integration tests of `test/integration/mirrorapi` seed rows in this shape):

- The API writes only `pass_requested_at`, `pass_requested_by` and `pass_requested_full` of `mirror_state`, creating a row with the
  defaults when the dispatch has not. It does not touch `updated_at`. A request not yet taken keeps `pass_requested_full` true when a
  later plain request arrives (Q-REPO-163), so the engine **takes a request by clearing `pass_requested_at`, `pass_requested_by` and
  `pass_requested_full` together**; a request that finds `pass_requested_at` clear starts over.
- `last_pass` is a JSON object with exactly the members of the schema `MirrorPassSummary`: `kind` (`full`, `incremental`), `method`
  (`feed`, `listing`, `names`, or `null`), `startedAt` and `finishedAt` (RFC 3339), `outcome` (`complete`, `partial`, `bound_reached`,
  `offline`, `stopped`), `packages`, `packagesFailed`, `itemsStored`, `bytesStored`, `discoveryComplete` and `discoveryNote` (`null` or text).
  The status decodes it with `encoding/json` into the generated type and shows `null` for a document that is missing, `null`, not an
  object or has no `outcome` (Q-API-197); pin the shape in the engine's tests.
- The pass's job is the one in `pass_job_id`; the status shows its `kind` and `state` from the job table. `running` is the state `running`
  or `cancelling`; a pass in progress whose job is any other state, or gone, is `waiting` (Q-API-196).
- `bound_reached` is `bytes`, `quota` or `capacity` (the check of the table), cleared by the engine when the bound no longer holds; the status
  shows `bound_reached` for as long as the column is set. `consecutive_failures >= 3` shows `failing`, ahead of the bound and the pass.
- `unbounded` is not stored: the status derives it from the document with the predicate the dispatch and the pass use
  (`repository.UnboundedMirror`, `MirrorTarget.Unbounded`), after `paused` and before `failing`; the run answers 422 `mirror_unbounded`
  for it (Q-CUR-43).
- `last_error` is shown unchanged as `errors.lastMessage`: it must name hosts and never a URL or a credential (Q-REPO-166, H-530).

**Tests.** Handler tests with narrowed callers and every error path:
[internal/api/v1/mirror_api_test.go](../../internal/api/v1/mirror_api_test.go) (the decider `mirrorDecider` answers as the engine does: a refused
`manage` is 403, only a refused `read` is hidden) and
[mirror_format_test.go](../../internal/api/v1/mirror_format_test.go). Integration, against the stack:
[test/integration/mirrorapi](../../test/integration/mirrorapi): the permission table of both operations with the real decision point, an
Owner and a Maintainer of the repository's project, 202 then 409 with the same job, the three refused modes, the status of a seeded row in
each state, the request columns
and the audit event, the pause through `PATCH` with `If-Match`.

The suite creates its mirrors as npm remotes through the management API, like any other repository (`mirrorFormat` in
[env_test.go](../../test/integration/mirrorapi/env_test.go)); it used a catalog entry of its own for the time npm had no lister, which is gone.

## The engine (work package C2)

The engine is [internal/mirror](../../internal/mirror/) beside the contract's files. It sends no request itself: it speaks to the
remote engine's side through `mirror.Host` ([host.go](../../internal/mirror/host.go)), to the formats through `discover.Lister`, and to
PostgreSQL through `mirror.Store`.

| File | Responsibility |
|---|---|
| [mirror.go](../../internal/mirror/mirror.go), [host.go](../../internal/mirror/host.go) | the names of the kinds and the queue, `PassKey`, `PassArgs`; the seam `Host`, `Pass`, `FillResult`, `ErrPreempted`, `*WaitError` (the contract, C1 implements it); the seam `Describer`, which the composition root binds to `proxy.Attempts` (R-REPO-086) |
| [engine.go](../../internal/mirror/engine.go) | `Options`, `New`, `Dispatch` (the task `mirror-dispatch`), the summary shape, `background` (the share B of R-REPO-055 through `Options.Share`, which the composition root binds to `proxy.BackgroundShare`; the engine imports no proxy package, Q-ARCH-322) |
| [pass.go](../../internal/mirror/pass.go) | `RunPass` (the job `mirror-pass`): `begin` (the checks before a claim, the claim), `run`, `prepare`, `execute`, the halts (`setHalt`, `checkStop`, `applySnapshot`) |
| [discovery.go](../../internal/mirror/discovery.go) | the discovery step: the method, the held and exact names of a full pass, a page of names and its cursor, the codes of a failed attempt |
| [indexes.go](../../internal/mirror/indexes.go) | the index step of a format whose lister is a `discover.IndexLister`, and the early fill beside it ([below](#the-index-step)) |
| [fill.go](../../internal/mirror/fill.go) | the fill step: the feeder, the package workers, the plan and the artifacts of a package in one record of exchanges (`Describer.Attempt`), what an error of a request means; a failure described when it happens, with its retry decision (`retryOf`, R-REPO-086) |
| [request.go](../../internal/mirror/request.go) | `call`: one request through the window, with the waits of a rate limit and of a `*WaitError` or the memory guard's refusal (`waitOf`), and in a `workmem.Scope` of its own (`scoped`) with a place of its own for what the plan was handed last (`lastOfItsOwn`, Q-ARCH-192350); the event of a rate limit; the long wait; `finished`: the wait once an answer leaves no more than a tenth of the upstream's limit (Q-REPO-38640) |
| [throttle.go](../../internal/mirror/throttle.go) | the window: slow start, additive increase, one halving per wait, the ceiling, the wait itself (`rateLimited`, `lowQuota`) |
| [bounds.go](../../internal/mirror/bounds.go) | the bounds before each artifact: `maxBytes` against the counter and the unfolded deltas in one read (`MirrorUsage`, through the index `storage_usage_deltas_repo` of 00203), then `StorageBounds` (the project's quota, the capacity guard's warning level, storage.md R-STOR-029); the first that holds is the pass's bound |
| [end.go](../../internal/mirror/end.go) | the ends of an attempt: complete, partial, bound reached, offline, stopped, deferred, fence lost, failed; the summary; `sanitize` |
| [policy.go](../../internal/mirror/policy.go) | the pure rules: `Clock`, `Jitter`, the back-offs, `DecideKind`, `FinalKind`, `MarkPrereleases`, `SelectItems`, `Fingerprint` |
| [store.go](../../internal/mirror/store.go), [store_pg.go](../../internal/mirror/store_pg.go) | the port `Store` and its PostgreSQL implementation `PGStore` over [mirror.sql](../../internal/meta/postgres/queries/mirror.sql); `ClearAfterRestore` |
| [metrics.go](../../internal/mirror/metrics.go) | the thirteen families of R-REPO-057, the per-pass handle that `Forget` invalidates, and the database gauge source (every role) |
| [events_mirror.go](../../internal/audit/events_mirror.go) | the four asynchronous event types (`mirror.pass_requested` is the run operation's) |
| [wire_mirror.go](../../internal/app/wire_mirror.go), [wire_mirror_host.go](../../internal/app/wire_mirror_host.go) | the area `mirror` (roles `worker`, `all`), the kinds and the task, `MirrorOverride`; the area `mirror-engine` (`worker`, `all`, and `api` and `web` for the upstream catalogue's lent upstream, Q-CUR-60) and the host's builder, which builds in stages and keeps what succeeded (Q-ARCH-316, Q-ARCH-319): the flight lock, the invalidation set, the engine and, in a `worker`, a virtual engine for the shadowing check of its jobs, then the host (Q-ARCH-26810); on the role `api` its engine reads the state and the negative L1 through the caches of the read-only view of the virtual engine (`proxy.Options.View`, Q-CUR-163) |

### How a pass runs

1. **The dispatch** (every minute, exclusive, on the queue `dispatch`, Q-ARCH-1106; it fails with the cause when `Host.Ready` errs, Q-ARCH-320): lists the snapshot, ensures a `mirror_state` row for every remote in mode mirror,
   clears the pass and the pending names of every remote repository of the snapshot that left the mode and whose pass no live job runs (Q-REPO-162, Q-REPO-700; an empty snapshot clears nothing), reads the rows that are due
   (`next_pass_at` passed or null, or a request, and no `rate_limited_until` ahead, nor an `until` of the repository's
   `remote_download_limits` row) and enqueues `mirror-pass` under `PassKey` for
   each that is in service, not paused, bounded (`repository.UnboundedMirror`, the save's bound rule of R-REPO-052, Q-CUR-43) and has a
   lister (`Host.Lister`).
2. **The claim** (`begin`): a job fails with the cause when `Host.Ready` errs; one that finds the repository gone, no longer a mirror,
   paused or disabled, its document not loading (`invalid_document`), a mirror of a well-known upstream without a bound (`unbounded`,
   Q-CUR-43) or the upstream's wait ahead (`rate_limited`, Q-REPO-187) does
   nothing (its result says `skipped`); otherwise one statement makes it the owner of the pass (the fence, [the security page](../security/mirror.md)).
   The kind of a new pass is `DecideKind`; the method may raise it to full (`FinalKind`, Q-REPO-156).
3. **The checks**: offline mode or the global switch end the attempt `offline`; a bound that was set and still holds (the repository's bytes at
   `maxBytes`) ends it `bound_reached` without any request.
4. **Discovery**: while fewer than 10,000 rows are pending (every row counts, Q-REPO-190), one page, after a read of the snapshot (a pause
   or offline mode takes effect before the next page); a request that a client pre-empted is sent again after five seconds
   (Q-REPO-184); the pending names the current admission refuses are dropped at the claim (Q-REPO-188); a full pass first adds the exact names of the mirror's scope (`remote.mirror.include`) and, in the delivery mode `onlyAllowed`, the names the rules allow (`pass.exactIncludes`, R-CUR-017), and pages the held
   names (Q-REPO-158, the end of the phase is the cursor `{"mirrorHeldDone": true}`, Q-REPO-186), then the format's pages; a page's names and its cursor are one statement; a deleted name refreshes its document
   through the plan and stores nothing.
5. **Fill**: the pending names in name order go to as many workers as the ceiling; a package is checked against the current admission,
   asks its plan, marks its pre-releases (`MarkPrereleases` by the format's `discover.PrereleaseRule`, `Options.Prerelease`: the view
   adapter's answer, and the plan's own flag only for a format that declares `PrereleaseFlag`; the catalogue's engine reads the same rule,
   Q-ARCH-1508, Q-ARCH-1509), applies the version bounds
   (`SelectItems`, which counts versions and keeps the items of a version together; a path already filled in the attempt is skipped), checks the byte bound and fills each artifact through `Host.Fill` (a `*RefusedError` is counted `refused` and skipped; a transient failure lets the other
   artifacts go on and the package fails once, Q-REPO-185; `ErrShuttingDown` stops the pass without a write, Q-ARCH-320); a finished
   package deletes its row and raises the counters in one statement. A round that leaves names waiting (a retry, a pre-empted name) waits
   for the earliest of the names that waited when the round began, so one whose time comes while the round reads is filled in the pass
   (Q-ARCH-1391). The snapshot is read before each package: a deleted, disabled, paused, offline or switched
   repository halts the attempt. The pass holds its repository by the id of its arguments (`Reader.ByID`), at its start and at every such read: a move to another project (R-REPO-060) renames the repository and neither halts a running pass nor ends a queued one as `repository_gone`; the audit events carry the name the snapshot holds at that moment, the metric series the name the pass began with. The pass records through a handle (`Metrics.of`, released by `run`): when the repository leaves the snapshot under that name `Metrics.Forget` deletes the series and invalidates the handles of the name under the lock every record takes, so the running pass records nothing more under the old name and a pass that begins under the name later starts with a fresh handle (Q-OPS-176).
6. **The end** (`finish`): one of the ends in the table below; the summary, the cursor of the last complete pass, the next pass and
   the event are written in one statement.

| Ends with | When | Pass | `next_pass_at` | Event | Metric outcome |
|---|---|---|---|---|---|
| `complete`, `partial` | discovery ended and no name is left to take (`partial`: a package was left after three attempts, or the pending table was full of such names) | cleared; `last_complete_pass_at` is set; the cursor (only if discovery ended), `last_full_pass_at` and the fingerprint advance; failures reset; the bound clears | start + `intervalSeconds`, or now | `mirror.pass_completed` | `complete`, `partial` |
| `bound_reached` | an artifact would cross `maxBytes`, or the bound still holds at the start | cleared; the pending names stay; the cursor advances only if discovery had ended | as above | `mirror.pass_completed`, `mirror.bound_reached` once per transition | `bound_reached` |
| `stopped` (pause, disabled) | before a package | kept | now | `mirror.pass_completed` | `stopped` |
| `stopped` (`reason: configuration_changed`) | the attempt cannot go on with the stored version ([below](#a-repository-that-changes-during-a-run)) | kept | now | `mirror.pass_completed` | `stopped` |
| `stopped` (mode change) | before a package | cleared, the pending names deleted | now | `mirror.pass_completed` | `stopped` |
| `offline` | offline mode or the global switch | kept | now + `min(intervalSeconds, 5 min)` | `mirror.pass_completed` | `offline` |
| deferred | a rate-limit wait over 300 s | kept; `rate_limited_until` | the end of the wait | (`mirror.rate_limited`) | `deferred` |
| failed | a failure of the pass itself | kept; `consecutive_failures` + 1, the error recorded | now + `min(60 s x 2^(failures-1), 6 h)` +-20 % | `mirror.pass_failed` | `failed` |
| released, shutting down | the job's context ended, or the host said `ErrShuttingDown` | not touched; the job is released | not touched | none | none |
| fence lost | a write matched no row | not touched | not touched | none | `stopped` |
| lease lost | the job's context ended | not touched | not touched | none | none |

### The index step

A format that reads its names out of indexes (Debian) implements `discover.IndexLister`; the pass runs `readIndexes`
([indexes.go](../../internal/mirror/indexes.go)) before its first page of names (Q-ARCH-1483).

```mermaid
flowchart LR
  L[MirrorIndexes: the list] --> I1[read index 1] --> I2[read index 2] --> I3[read index 3] --> N[pages of names, the sweep]
  I1 --> E1[store its packages] --> E2[of index 2]
  I2 --> E2
  E2 -. stops with the last index .-> N
```

| Rule | Where |
|---|---|
| The early fill is a head start: no pending name, only stored files are counted (`keep`); a failure, an absence and every name are the sweep's | `earlyFill` |
| It takes nothing under `maxVersionsPerPackage`, whose choice needs every index (H-4630), and in the method `names` only the exact names of the include | `stopped`, `startEarly` |
| Every request takes its own place in the window; a parse holds none. What a request hands out stays charged to the step while it parses (Q-ARCH-192350) | `windowedUpstream` |
| A halt cancels the read in progress, which keeps its cursor; files in flight end as in every halt | `readIndexes` |
| How many indexes are read stands in `mirror_state` before each read, under the fence | `indexProgress`, `Store.IndexProgress` |
| The notes of the step (a suite without a usable release) go with the first page of names | `notedPage` |

The next attempt of a stopped pass runs the step again: no page of names is stored yet, so the cursor is empty.

### What D and the integration wave read

- **`last_pass`** (jsonb): `{kind, method, startedAt, finishedAt, outcome, packages, packagesFailed, itemsStored, bytesStored,
  discoveryComplete, discoveryNote}`, times RFC 3339 UTC, `method` and `discoveryNote` null when there are none. It is the summary
  of the last attempt that ended with one of the five outcomes (Q-REPO-155); `packages` is the number of packages done.
- **The pass in progress** is `pass_started_at IS NOT NULL`; `pass_names` counts the names inserted, `pass_packages_done`,
  `pass_packages_failed`, `pass_items_stored` and `pass_bytes_stored` what the attempts did. Pending names are the rows of
  `mirror_pending` (`attempts < 3` are the ones a pass still takes, `mirror.MaxPackageAttempts`: the status and the gauge count those, Q-OPS-173). `pass_job_id` is the job to name in `pass.job`.
- **A package's failure** is `mirror_pending.failure` (jsonb, the download queue's `remotecuration.Failure` without `earlier`, at most
  8 KiB) with its time `failed_at`, written by `MirrorPackageFailed` (migration 00329, R-REPO-086). It stays until the package is filled
  or its row goes; a new pass sets the attempts to 0 and keeps it (Q-REPO-698).
- **The versions left out** are the rows of `mirror_skipped` (migration 00398, Q-REPO-69110): `PackageResult.Skipped` of an attempt that had
  its plan (`Planned`) replaces the package's rows in the transaction of its result (`replaceSkipped`); `MirrorEndPass` removes at the end of
  a full pass that saw everything the rows older than the pass whose package is not pending.
- **`rate_limited_until`** is set by every wait of a pass (the end of the wait), also a short one, and cleared by an end; the claim leaves it;
  the same write upserts the repository's `remote_download_limits` row (`MirrorShareRateLimit`), so the download queue holds too (R-CUR-011);
  a job that starts while it lies ahead is skipped, and the run operation answers 409 `mirror_rate_limited` with `until` while it lies
  ahead; the status shows it only then; `rate_limit_waits`,
  `rate_limit_wait_seconds`, `last_rate_limit_at` and `last_rate_limit_status` count the waits of all passes.
- **`bound_reached`** (`bytes`) and `bound_reached_at` are set when a pass ends at the bound and cleared when a pass ends complete
  or partial.
- **`state`** of the status: `waiting` is a pass in progress with no running job (a deferred or failed attempt, a release);
  `failing` is `consecutive_failures >= 3`.
- **The job results**: `{"outcome", "kind", "method", "packages", "packagesFailed", "itemsStored", "bytesStored",
  "discoveryComplete", "versionsSkipped"}` for an end (`versionsSkipped`: the versions the attempt's plans named in `Plan.Skipped`, each
  also logged with its `reason` and `detail`), `{"deferred": "rate_limited", "until": <RFC 3339>}` for a long wait,
  `{"outcome": "stopped", "reason": "fence_lost"}`, the fields of an end with `"reason": "configuration_changed"`, `{"skipped": "repository_gone" | "not_mirror" | "paused"}` for a job that
  started nothing (`invalid_document` and `rate_limited` are new); the dispatch's `{"repositories", "enqueued"}`. A failed attempt ends the job with the error
  `mirror pass failed (<code>): <message>`.
- **The codes of a failure** (`last_error_code`): `discovery_unavailable`, `discovery_failed`, `discovery_stalled`,
  `cursor_too_large`, `not_applicable`, `upstream_unavailable`, `internal`.
- **`last_complete_pass_at`** is the end of the last pass that ended `complete`, `partial` or `bound_reached` (Q-OPS-172); the gauge reads it.
- **`failing`** is `consecutive_failures >= mirror.FailingFailures` (3), which the API and the alert share (Q-OPS-173).
- **A run request** (`pass_requested_*`) is consumed by the claim of a fresh pass, not by the takeover of one in progress (Q-REPO-189); D writes only these columns and enqueues `KindPass` under
  `PassKey` with the repository and its numeric id.

### The seams of the engine's tests

`mirror.Options` takes a `Clock` (`Now`, `Sleep`) and a `Jitter`; the unit tests use a clock whose sleeps cost nothing and move its
time, and a fixed jitter ([rig_test.go](../../internal/mirror/rig_test.go), with the in-memory store, the fake host and the fake
lister). The integration tests start replicas through the composition root with `app.Options.Mirror`
(`testenv.ReplicaOptions.Mirror`) and give them a host that counts what it was asked to store
([test/integration/mirror](../../test/integration/mirror/)). `repository.Build` builds a repository of the read model without a
database.

### Tests of C2

| Tier | Where | What |
|---|---|---|
| Unit | [policy_test.go](../../internal/mirror/policy_test.go), [engine_test.go](../../internal/mirror/engine_test.go) | the window (slow start, one halving per wait, the ceiling, the floor), the waits and their ranges, the cap of a hint, the failure back-off (60, 120, 240 s, +-20 %), the version bounds with a pinned version, the full or incremental decision, a pass end to end, discovery and its bounds, the long wait and the next job at that time, pre-emption and `*WaitError` not counted as failures, the byte bound and its transitions, a pause, a mode change, offline, the fence, a release, the dispatch, the share B, several workers, the series at 0 |
| Integration | [test/integration/mirror](../../test/integration/mirror/) | a pass through the job framework, two dispatchers and the dedup key, the claim and the fence at the statements, the lost lease, the release at shutdown, pause and resume, the mode switch, offline, the error back-off against the real table, the byte bound with `repository_usage` and, with the real fold of a replica counting real file items, across three passes (`TestR_REPO_052_TheByteBoundHoldsAcrossPassesWhileTheFoldCountsWhatWasStored`), the restore statement, the gauges |
| Chart | [rules_test.yaml](../../deploy/helm/quader/tests/rules_test.yaml) (`make chart-test`) | `QuaderMirrorFailing`, `QuaderMirrorStale` |

### Not built, and open

- A mirror of an upstream that is not well known, without `maxBytes`, in a project without a quota and an installation without a stated
  capacity is bounded by nothing ([H-506](../spec/repositories-and-proxy.md)).
- The byte bound can be passed by the artifacts in flight ([H-505](../spec/repositories-and-proxy.md#h-505--the-byte-bound-of-a-mirror-can-be-passed-by-the-artifacts-in-flight)).
- **The restore of R-REPO-058** is the restore's fix-up `mirror-state` ([backup/fixup/mirror_state.go](../../internal/backup/fixup/mirror_state.go));
  `PGStore.ClearAfterRestore` is called only by tests.
- **Another `remote.url`** ([Q-REPO-131350](../spec/repositories-and-proxy.md#q-repo-131350--another-upstream-address-resets-the-mirrors-state-in-the-save))
  clears the state in the update: `upstreamChanged` ([upstream_evidence.go](../../internal/app/upstream_evidence.go)) calls `mirror.Readdress`,
  whatever the mode is. It takes the row of `mirror_state` first and deletes the names in statements after it, so the names of a pass that was
  writing are seen. It keeps `pass_requested_*`, `last_pass` and the failures. The dispatch finds the pass due at once.
  - A running attempt whose hold the update took meets `ErrFenceLost` or reads the new address, and ends `configuration_changed` either way
    (`movedEnd`; `fenceLost` reads the stored repository to tell this from another job's claim).
  - An attempt that claims after the update with an older snapshot is told by `State.RepoVersion`, read after the claim (`confirm`). Its hold is
    valid, so `End.Forget` clears what it wrote.

## The integration suite

Built by the integration wave against the real formats and the counting stubs; the exit criteria E6b.2 to E6b.5 at the integration level. The
engine-level tests with the fake host ([pass_test.go](../../test/integration/mirror/pass_test.go), [lifecycle_test.go](../../test/integration/mirror/lifecycle_test.go))
stay: they prove the fence, the lost lease, the pause and the mode switch at the statements; the files below add what the real stack adds.
A behaviour is tested once in the area: the shutdown and the back-off of a failing upstream, which the engine-level tests repeated step for
step, are in `bound_test.go` and `failure_test.go` alone, where the stub counts the upstream's requests, and the forms of a named wait are
the rows of one test.

| File | Requirement | What it proves |
|---|---|---|
| [rig_test.go](../../test/integration/mirror/rig_test.go) | | the rig: the stack, the stub behind a recorder, the replicas, the waits |
| [npm_test.go](../../test/integration/mirror/npm_test.go) | R-REPO-051, [npm.md](../spec/formats/npm.md#mirror-discovery) | the public registry's `feed` (the requests to the replication host, no credential there, the key range, the incremental pass from the stored sequence, a deleted change and a read that answers 404), `names` on a private registry with a held package, `latest` pinned under `maxVersionsPerPackage`, the version bounds, a pattern change that makes the next pass full, a held package the feed missed |
| [nuget_test.go](../../test/integration/mirror/nuget_test.go) | R-REPO-051, [nuget.md](../spec/formats/nuget.md#mirror-discovery) | the catalog read in full and after the cursor, a `PackageDelete` refreshing the version list, the truncated search listing and its note, exact IDs, the mirrored version served with the stub stopped |
| [throttle_test.go](../../test/integration/mirror/throttle_test.go) | R-REPO-054, R-REPO-057 | `Retry-After` in seconds; as a date and `403` with `X-RateLimit-Remaining: 0` as the rows of one test; an answer that says the limit is almost used up; `503` SlowDown three times in a row, `Retry-After: 3600` ending the job deferred and the continuation an hour on; the window, `quader_remote_upstream_up`, a client read during the wait, `flight_role: mirror` in the upstream log |
| [bound_test.go](../../test/integration/mirror/bound_test.go) | R-REPO-052, R-REPO-053 | the byte bound with a 30 MiB stub (`bound_reached`, one event, a client fetch of an unstored version, the raise to 64 MiB), the release at shutdown after 20 of 80 packages (the running job's attempt, the job queued again with it, the pass kept) and a second process that ends the pass, every tarball fetched once apart from the ones in flight |
| [preempt_test.go](../../test/integration/mirror/preempt_test.go) | R-REPO-055 | a client-serving replica and a process that claims `mirror`, `maxConcurrentFetches: 8`: the pass's two background fetches, eight client fetches of two callers without a wait (one caller holds a part of the slots, R-REPO-040), the ninth waits and the pass's process pre-empts both |
| [status_test.go](../../test/integration/mirror/status_test.go) | R-REPO-056, R-REPO-057 | the run (202, then 409 with the same job), the status during the pass and after it from two replicas, the metrics, the populate events, `mirror.pass_completed` |
| [failure_test.go](../../test/integration/mirror/failure_test.go) | R-REPO-053, R-REPO-056, R-REPO-057 | the stub that is down: the three back-offs from the failure's time, the pass kept, the recorded code without a URL, three `mirror.pass_failed`, the `failing` status and its message, the recovery |

**The rig** ([rig_test.go](../../test/integration/mirror/rig_test.go)). `newRig` starts the stack, the stub as a TLS server in the test process
behind a recorder (`traffic`: every request with its time, host, path, query and credential scheme, and the tarball requests in flight), and the
repository `npm-mirror` (or a NuGet remote, `newNugetRig`). `rig.runner` is a `worker` that claims the queues `mirror` and
`dispatch`, where the dispatch runs (`QUADER_JOBS_QUEUES=["mirror","dispatch"]`, Q-ARCH-1106), `rig.web` a client-serving replica; neither has a fake host, so the passes run through the real
`mirror.Host`. The state row of the repository is created with `next_pass_at` an hour ahead, so that the dispatch the scheduler runs when a
replica starts starts nothing: `rig.pass` makes the pass due and dispatches, and `waitPass` waits for a `mirror-pass` job created after a time to
end with an outcome (the job's result is the summary; `last_pass.startedAt` has whole seconds only).

**The public registry.** npm's `feed` is offered for `https://registry.npmjs.org/` only. `rigOptions.public` makes the remote's URL that
address and gives the replicas `app.Options.DialOverride` (`testenv.ReplicaOptions.DialOverride`, [outbound.WithDialOverride](../../internal/outbound/factory.go)):
`registry.npmjs.org:443` and `replicate.npmjs.com:443` connect to the stub's loopback port. The URL, the certificate name (the stub's
certificate carries both names), the Host header and every rule that reads the URL stay those of the public registry, and the egress policy applies
to the address connected to: the stack allows `127.0.0.1/32` as an operator would. The stub tells the replication host by the Host header.
Production passes no override ([Q-REPO-170](../spec/repositories-and-proxy.md#q-repo-170--the-integration-suite-reaches-a-stub-as-the-public-registry-through-a-dial-override)).

**The clock.** `rigOptions.clock` goes to `app.Options.Mirror.Clock`; `offsetClock` has real sleeps (so that the waits can be measured against the
stub's own timestamps) and an offset the test advances: the long wait of `Retry-After: 3600` is continued by moving the engine's time an hour on
([Q-REPO-172](../spec/repositories-and-proxy.md#q-repo-172--the-60-s-after-a-long-wait-are-observed-through-the-engines-clock)).

**The stubs' additions.** [npmstub](../../test/npmstub): `PublishPadded` (a version whose tarball carries a pad, for the byte bound) and `Unlist` (a
package the replication service leaves out although the registry serves it).

**What the suite found in the product, and fixed.**

- A `worker` could not build the mirror host: the remote engine needs the invalidation set, which only a process with a client listener has, so
  `Lister` answered false and no pass ever started on a worker (`buildMirrorHost` builds the set now).
- A stored document that was fresh by its period was used by the plan, so an incremental pass missed the version its feed announced
  ([Q-REPO-167](../spec/repositories-and-proxy.md#q-repo-167--a-pass-revalidates-a-stored-document-that-was-validated-before-its-attempt-began)).
- A request that began to sleep through a wait just before a long wait ended the attempt was not woken by the halt: the job stayed `running` for
  the hour of the wait (R-REPO-054: no job slot is held through a long wait). `throttle.sleep` returns `errHalted` when the pass stops taking
  work; the race was a third of the runs of the test of `Retry-After: 3600` with a window of 2.
- The successes of the requests in flight when a wait began grew the halved window
  ([Q-REPO-168](../spec/repositories-and-proxy.md#q-repo-168--a-wait-keeps-the-window-it-halved)).

**What it does not cover.** The R-REPO-050 and the first R-REPO-052 criterion (the 422 codes of the mode) are the unit tests of `internal/repository`. The
real-time 60 s of the long wait are not waited for (Q-REPO-172). Where the kind cluster is needed (three client-serving replicas, the drain) is the e2e
set.

**Run it.** `make integration-up`, then `make test-integration` or alone, with the stack's environment sourced
(`.dev/integration/env`): `go test -count=1 -p 1 -tags integration ./test/integration/mirror/... ./test/integration/mirrorapi/...`. The
suite takes about three minutes; the throttling tests wait for the real seconds of the upstream's answers.

## Tests each package writes

- **A, B:** unit tests over a fake `discover.Upstream` (pages, cursors, ranges, deletions, the plan's order and pins, a rate-limit
  error returned unchanged); the format's part of the counting stub and its criteria in `test/integration/mirror`.
- **C:** unit tests with a fake clock and a fake lister (window, back-off with jitter, the long wait, the fence); in
  `test/integration/mirror` the counting stubs of R-REPO-059: `429` with `Retry-After` in seconds and as a date, `503` with
  `SlowDown` and without a hint, `403` with `X-RateLimit-Remaining: 0`, release and resume, lease loss, the bound, pre-emption
  in one process and across a client-serving process and one that claims the queue `mirror`; the e2e test `TestNPMMirror_R_REPO_055_ClientsFirst`: a pass
  while `npm ci` and `dotnet restore` run through the same remotes (clients first), the drain of the node of the process that
  runs a pass, once with Valkey stopped.
- **D:** handler tests with permission-narrowed callers and the Owner of a project; `test/integration/mirrorapi` for the status
  and the run (202, 409 `mirror_pass_running`, `mirror_off`, `mirror_paused`); the browser journey of the Mirror tab with axe.

Every test names the requirement it checks (R-REPO-050 to R-REPO-059), so that the coverage generator counts it.

## Rules every package keeps

- A format sends no request of its own: every discovery request goes through `Upstream.Get` or `Upstream.Document`.
- A rate-limit answer is an error for which `discover.AsRateLimited` is true; whoever receives it returns it unchanged or wrapped.
- Every write of a pass in progress is conditional on the fence (`pass_job_id`, `pass_holder`); a write that matches no row stops
  the pass.
- No background outcome moves or resets the circuit of R-REPO-029; client requests keep its classification.
- The mirror deletes nothing (Q-REPO-144).

## Work package B: what is built

The files of NuGet's discovery, all in [internal/formats/nuget](../../internal/formats/nuget) (the specification is
[nuget.md](../spec/formats/nuget.md#mirror-discovery), the decisions Q-NUGET-99 to Q-NUGET-105):

| File | Responsibility |
|---|---|
| [mirror.go](../../internal/formats/nuget/mirror.go) | the `discover.Lister` methods on the remote adapter: `MirrorMethods` (what the service index offers, read through `Upstream.Document`), `MirrorNames` (dispatch by method), the exact IDs of `names`, `MirrorHosts` (none), the helpers (`admitted`: normalize and `Scope.Admits`, `fetchJSON`) |
| [mirror_feed.go](../../internal/formats/nuget/mirror_feed.go) | `feed`: the catalog index and pages in `commitTimeStamp` order, whole commits queued, the cursor `{"commit","page","skip"}`, `PackageDelete` as `Removed` |
| [mirror_listing.go](../../internal/formats/nuget/mirror_listing.go) | `listing`: the search with `take=1000` and `skip`, the cursor `{"skip","total"}`, the truncation note |
| [mirror_plan.go](../../internal/formats/nuget/mirror_plan.go) | `MirrorPlan`: the version list (at most 32,768 entries, `remote.VersionListBounded`) and the registration (one `remote.Budget`) through `Upstream.Document`, the `.nupkg` per version newest first, the sizes the registration announces |
| [mirror_test.go](../../internal/formats/nuget/mirror_test.go) | the unit tests over a fake `discover.Upstream` |
| [remote/discovery.go](../../internal/formats/nuget/remote/discovery.go) | `Discovery.Catalog`, `CatalogURL`: the catalog resource of the service index (a bad address leaves it out and never fails the index) |

The NuGet part of the counting stub ([test/nugetstub](../../test/nugetstub), described in [e2e.md](e2e.md#the-counting-nuget-test-upstream)) has
the catalog ([catalog.go](../../test/nugetstub/catalog.go)), the search cap (`Mode.SearchSkipCap`) and the throttling modes
of R-REPO-059 ([throttle.go](../../test/nugetstub/throttle.go)); [mirror_discovery_test.go](../../test/nugetstub/mirror_discovery_test.go)
runs the format's discovery against it over HTTP with the criteria of nuget.md.

What the engine builder must know of NuGet's lister:

- **A `feed` call reads at most 50 catalog pages** (`maxCatalogPagesPerCall`, Q-NUGET-106) and may return no name with `Done: false`
  and a moved cursor; `pageStep` accepts that, because it stalls only on an unchanged cursor. Discovery bodies are requested with
  `Get(..., max = 32 MiB)` and inflated within it (Q-NUGET-108); a plan fails on a version list or a registration over the bounds of a
  client's rendering (Q-NUGET-107, Q-NUGET-109).
- **Calls are stateless.** `feed` reads the catalog index in every call that has no page in its cursor, and the page in progress
  first when it has one; the engine passes the `Cursor` of the last page back as `PageRequest.Cursor`, and the `Cursor` of the last
  page of a complete pass as `Since` of the next incremental one. The cursor of the end of a pass is `{"commit": "<stamp>"}` (`{}` for
  an empty catalog); `listing` and `names` return a nil cursor at their end, so they have no incremental pass.
- **`Limit` counts names and removed names together.** A page holds whole commits, or a part of a commit larger than `Limit`
  (the cursor's `skip`); a name can appear in two pages of a pass, as the contract says.
- **An error from `Upstream.Get` or `Upstream.Document` is returned unchanged**, so a rate limit reaches the engine with
  `discover.AsRateLimited` true. A status other than 200 of a catalog or search request is an upstream failure (a plain
  error, not a rate limit); a 4xx of the search at a `skip` above 0 is the end of a capped window, and not an error.
- **`MirrorPlan` takes only a name.** It normalizes it (a name that is no ID is an empty plan and no request); the engine
  checked it against the scope when it queued it. The version list is the first document it asks for: not found is an empty plan.
  A registration the upstream does not have leaves the plan standing on the version list, with no sizes.
- **`Item.Version` is the URL form** of the version (`1.0.0`, lower-case, no build metadata), the same as in `Item.Path`.
- **`MirrorHosts` is empty**: a catalog page or a search request on a host that is neither the upstream's nor an `extraHosts` entry
  fails the pass with `foreign_host_denied` from `Upstream.Get`.

## The remote engine's side (C1)

What the engine does with a background request (`proxy.Request.Priority == PriorityBackground`), and the implementation of `mirror.Host`
behind it. Specified in R-REPO-054, R-REPO-055 and R-REPO-057; the decisions are Q-REPO-149 to Q-REPO-154 and Q-ARCH-308 to Q-ARCH-311.

| File | Responsibility |
|---|---|
| [internal/proxy/slots.go](../../internal/proxy/slots.go) | The slots of R-REPO-040 with the background counter per repository, the running background fetches (`bgRun`), pre-emption by a client fetch (`acquire`, `preempt`, `take`), `slotHold` (`exchanged` returns the repository's share and the background count, `release` the rest and the replica's slot), the yield window (`yield`, `yieldAll`, `yieldOpen`), `onWait` (a client has to queue), the worker's part of the background share (`BackgroundRuns`, Q-HA-585) |
| [internal/proxy/background.go](../../internal/proxy/background.go) | `ErrPreempted`, `*BackgroundWait` (`WaitCircuitOpen`, `WaitSpoolBusy`, `WaitServerBusy`, `WaitPace`: no turn of the remote's pace to spare, R-REPO-3270), `resultOf` and `backgroundOutcome` (the outcomes that only the leading background request sees), `rateLimited` (`upstream.RateLimitOf` on a background answer), the signals: `Signals`, `raiseYield`, `onYield`, `listenSignals`; a client's take-over of a background fetch, which opens no yield window (`preemptFlight`, `raiseTakeover`, `onTakeover`, Q-REPO-604) |
| [internal/proxy/fetch.go](../../internal/proxy/fetch.go), [flight.go](../../internal/proxy/flight.go), [metadata.go](../../internal/proxy/metadata.go), [artifact.go](../../internal/proxy/artifact.go) | The fetch path with the background rules: the circuit is read (`circuitPeek`), never claimed or changed (`fetcher.success`, `fetcher.failed`); the slot is the background one; the upstream log call carries `flight_role: mirror` and `JobID`; `flightResult.own`; a pre-empted fetch returns `ErrPreempted` and releases its flight with `failed` |
| [internal/proxy/fill.go](../../internal/proxy/fill.go) | `Engine.Fill`: steps 4 to 10 of R-REPO-025 for a background artifact request without a client: `FillOutcome{Present, Bytes}` |
| [internal/proxy/get.go](../../internal/proxy/get.go) | `Engine.Get`: one discovery GET through the repository's client (`proxy.Get`, `GetResult`, `DiscoveryDocumentMaxBytes`) |
| [internal/proxy/upstream/client.go](../../internal/proxy/upstream/client.go), [internal/outbound/hop.go](../../internal/outbound/hop.go) | `Client.AllowedMirror` (the hosts of a discovery request), `outbound.WithoutCredentials` (no credential to a discovery host) |
| [internal/formathost/mirror_host.go](../../internal/formathost/mirror_host.go) | `MirrorHost`, the implementation of `mirror.Host`: `Lister`, `Admits`, `Upstream` (the pass's `discover.Upstream`), `Fill`; `mirrorPopulate` (the populate event with the system as actor and reason `mirror`); `mapBackground`; the context mark of the pass (`withBackground`) |
| [internal/app/wire_mirror_host.go](../../internal/app/wire_mirror_host.go) | `App.mirrorHost()`: the host, built on first use |
| [internal/cluster/areas.go](../../internal/cluster/areas.go) | The signal areas `mirror_yield` (`AreaMirrorYield`) and `flight_takeover` (`AreaFlightTakeover`) |

### What the host does, for the engine (C2)

- **Every request is a background request** of the pass: `Pass.Ceiling` is the share B the request keeps within (`proxy.BackgroundShare`),
  `Pass.JobID` is written to the upstream log as `job_id` with `flight_role: mirror`; nothing the host sends moves or resets the circuit,
  and nothing probes.
- **Errors**, as `mirror/host.go` says: a rate-limit answer is a `*upstream.RateLimitError` (`discover.AsRateLimited` is true; a
  status of 403, 429 or 503 only, per `upstream.RateLimitOf`); a pre-emption wraps `mirror.ErrPreempted` (a client fetch took the slot, or
  the signal `mirror_yield` arrived); an open circuit is `*mirror.WaitError{circuit_open}`,
  or `{upstream_pause}` where a `429` opened it, with `After` between 1 s and 5 s, a refused
  spool admission `*mirror.WaitError{spool_busy}` and a format's read without room in the replica's memory
  `*mirror.WaitError{server_busy}` (R-ARCH-005) with `After` 5 s; anything else is a failure of the item. A request that waits for a
  slot (the pass's window is above what the replica can give, or a client waits) is not an error: it blocks until it has one or the
  context ends.
- **The engine counts what it sees.** The host counts nothing: `quader_mirror_preempted_total` and `quader_mirror_items_total{result=preempted}`
  are the engine's, on `mirror.ErrPreempted`, and so are the rate-limit metrics, on `discover.AsRateLimited`.
- **`Fill`** answers `Present` for an artifact that is stored (no upstream request, no gate, no event). Otherwise it runs the format's
  `BeforeArtifact` (its document requests are background requests of the pass), then the engine's fill. Offline, a negative entry, a
  refused populate check, a version blocked by the vulnerability scanning and a version the format's gate refuses are errors that
  are failures of the item (not a wait); the host does not check the repository's `mode` or `pausedAt`: that is the engine's.
- **`Upstream.Open`** (`discover.Opening`) is `Fill` plus a stream of the stored bytes (a Debian index); **`Upstream.Artifact`** reads that stream into memory,
  for a plan that has to read an artifact before it can name what is below it (an image index's manifests): the same gate, the same background request and populate event, found=false on an upstream 404, the stored bytes when they are at most `max`. What it stored is
  reported to the package's tally with `mirror.ReportStored` (read from the plan's context), so the pass counts it as an item (`maxBytes` reads it from the repository's bytes); an artifact that was stored costs
  nothing and is not reported. The Upstream also implements `discover.Bounded` (the version bounds with the format's rule of a pre-release, which a plan
  asks with `Bounds.LeavesOut`, Q-REPO-728, Q-REPO-730) and `discover.Delivering` (what the delivery rules deliver: by the rules for a pass and a sync's row, every version for a download ahead; R-CUR-026, Q-CUR-226), which a plan whose versions cost a request each reads with `discover.BoundsOf` and `discover.DeliveredBy`
  (ADR-182, [oci.md](oci.md#the-mirror-r-oci-026)).
- **`Admits`** applies the mirror's scope (`remote.mirror.include`, empty: every name) and the delivery rules (a name of which the rules deliver no
  version is never asked for, remote-curation.md R-CUR-017), the format's name rule
  (`PackageDocumentPath`, `catalog.NormalizeName`), and the claims of R-REPO-023 through `Deps.Refusal`; a failure to read the claims
  is answered by `Admits` itself, and later by a name that is not admitted. It is cheap: the claim index is the routing's snapshot.
- **`Upstream(repo, pass)`** needs the format's lister: it fails for a format without one (`Lister` is false). Its `Get` refuses a host
  that is not the upstream's, an `extraHosts` entry or one of `lister.MirrorHosts(base)` with `foreign_host_denied` and sends nothing; a
  lister's host never gets a credential. `Get` with `max` 0 reads up to 32 MiB (`proxy.DiscoveryDocumentMaxBytes`). `Document` is
  `found=false` for a negative entry (404, 410), a document the upstream deleted (which the cache keeps serving to clients) or a package
  marked gone; a stored document is returned
  only if it was validated after the attempt began (`passUpstream.since`, [Q-REPO-167](../spec/repositories-and-proxy.md#q-repo-167--a-pass-revalidates-a-stored-document-that-was-validated-before-its-attempt-began)),
  and any other is revalidated by a background request.
- **What ends a background fetch.** The flight runs detached from the context of the request that leads it (`Engine.detached`), so the
  fetch is not cancelled by the caller's context directly. The background slot links it to the pass instead (`bgSlot.link` in
  [background.go](../../internal/proxy/background.go)): the fetch runs under a context that the slot's context ends. A pre-emption (a client
  fetch or the yield, or a client's request for the same item while its exchange runs and is not almost done, R-REPO-078 rule 1) ends it always, with the cause `ErrPreempted`. The end of the pass's context ends it too, unless a follower of this
  replica joined the flight by then; a client waits for such a fetch, so it finishes (R-REPO-055); a client joins without pre-empting only a fetch past its exchange. The shutdown ends every fetch
  (R-ARCH-024). When the pass's context ends, `Fill` returns at once (`ctx.Err()`, or `ErrPreempted` after a pre-emption) and its deferred
  release gives the slot back then, so a joined fetch that finishes afterwards no longer counts in the slot counters.
- **Where a background slot ends.** A slot has two parts (R-REPO-040, [Q-REPO-235](../spec/repositories-and-proxy.md#q-repo-235--the-repositorys-share-of-a-fetch-slot-ends-with-the-upstream-exchange-the-replicas-slot-with-the-fetch)).
  The repository's share and the background counter end with the upstream exchange of the item the slot was taken for: `slotHold.exchanged`,
  called by the fetch once the body is spooled, or at a `304`, `404` or `410` (`fetcher.exchanged`). From then on the fetch is out of the set
  that a client fetch or the yield pre-empts (`runs`), so a fetch that is storing is never pre-empted, and its commit runs under the context it
  had; `exchanged` ends no context, so `bgSlot.link` does not fire because of it. The replica's slot ends with `slotHold.release`, which
  `Fill` and `Metadata` defer. The slot is taken for its item: the discovery document a fetch resolves under the same slot (`discover`) does
  not call `exchanged` (`bgSlot.owns` compares path, variant and kind), so the item keeps its share while its document is read.
- **Where it runs.** In a client-serving process the host shares the replica's engine, so a client fetch pre-empts the pass in the process;
  in a `worker` the area `mirror-engine` builds an engine and a format host of its own on the first call of the host (Q-ARCH-316): caches
  of 16 MiB of metadata bytes and 10,000 negative entries, no query cache, a set of cache invalidations of its own, and no division of the
  repository's budget by the replicas that fill client misses, so the share B is reachable (Q-ARCH-317). The engine subscribes to
  `mirror_yield`. A build error is the error of `Ready`; the next call builds what is missing (Q-ARCH-319).
  In a `worker` the same host answers the jobs that carry a caller (`forJobs`, [Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)).
  [worker_role_test.go](../../test/integration/mirror/worker_role_test.go) runs a pass on a `worker` with no host override against the npm stub.
- **The slot comes first.** A background request takes its slot before it enters a flight, so a request that may not run holds neither the
  flight nor the cross-replica lock, and a client never waits under background rules (Q-REPO-179). The slot's wait is the `slot_wait_ms` of
  the first upstream request sent under it (every later one, such as the item after its discovery document, reports 0; Q-REPO-236). A request that joins a client's flight and
  sees it fail reads the circuit: open is a wait, closed is one fetch of its own (Q-REPO-180).
- **The shutdown.** The job worker is quiesced before the engines (Q-ARCH-318): the component the coordination wiring registers
  (`workerGroup`, [wire_coordination.go](../../internal/app/wire_coordination.go)) carries the `QuiescesFirst` marker, because the
  marker on `*jobs.Worker` is not in the method set of a struct that holds the worker in a named field. A request the engine cancelled
  is an error wrapping `mirror.ErrShuttingDown`, and `Ready` answers it while the engine drains. The engine's `quiesced` is the layer
  for a straggler: a `context.Canceled` in the result of a flight (or of `fetchDirect`) whose engine was cancelled is turned into
  `shutting_down`, wherever the flight stood (a deadline stays `upstream_timeout`). Without both, a raw `context canceled` would be a
  failure of the item, written under the old fence with a retry a minute later, and the process that takes the pass over would wait for
  that retry before it could end the pass (F-79).

### What the host maps

| The engine's error | The host returns | The engine does |
|---|---|---|
| a negative entry, 404, 410, a package marked gone (`not_found`) | `*mirror.RefusedError{not_found}` | counts it, next item |
| `vulnerability_blocked`, `vulnerability_data_missing` | `*mirror.RefusedError{blocked}` | counts it, next item |
| `populate_not_permitted` | `*mirror.RefusedError{populate_denied}` | counts it, next item |
| a not-found or forbidden answer of the format's `BeforeArtifact` | `*mirror.RefusedError{gate_refused}` | counts it, next item |
| (before the engine) the path breaks the rules of a client's path (`repository.CheckPath`, R-ARCH-005, Q-REPO-602) | `*mirror.RefusedError{invalid_path}` | counts it, next item |
| (before the engine) the repository's patterns do not admit the item's name or path, or, for a pass, the delivery rules do not deliver its version (`MirrorHost.admitted`, Q-REPO-365, R-CUR-017; a row of the download queue stores what the rules do not deliver for examination, Q-CUR-147) | `*mirror.RefusedError{not_admitted}` | counts it, next item |
| `not_cached_offline` (the repository is offline, or the global offline switch cut the item's fetch, Q-REPO-606) | the error as it is | any error while the repository or the installation is offline ends the attempt `offline` (`pass.call`): the package stays pending, no failure is counted |
| `shutting_down` (the shutdown cancelled the request) | wraps `mirror.ErrShuttingDown` | stops, writes nothing |
| a pre-emption | wraps `mirror.ErrPreempted` | fetches the item later |
| `upstream.ErrVersionNotStored`: another version of the repository is stored than the one the request holds | wraps `mirror.ErrRepositoryChanged` | reads the repository again and repeats the request; no failure ([below](#a-repository-that-changes-during-a-run)) |
| an open circuit, a refused spool admission | `*mirror.WaitError` | waits `After`, repeats |
| no room in the replica's memory (`503 server_busy` of a charge) | a `*mirror.WaitError`, or the refusal as it is | waits 5 s, repeats |
| a rate-limit answer (`RateLimitError`, with `HTTPStatus()`) | the error as it is | waits, halves the window |
| any code whose cause is `errs.ErrUpstreamMoved` (the upstream has it under another name now, R-REPO-039) | `*mirror.PermanentError` | a failure of the item; the package fails |
| `upstream_integrity_mismatch`, `upstream_digest_missing` (the fetched bytes do not match what the document announced, or it announces nothing to compare with) | `*mirror.PermanentError` | a failure of the item; the package fails at once with the reason, no retry in the pass (R-REPO-041) |
| anything else | the error as it is | a failure of the item; where its class repeats on every attempt (`Failure.Recourse`: a bound, an answer the protocol does not allow, the account refused) the package fails at once, as above (Q-REPO-697) |

A `*mirror.RefusedError` keeps the engine's error as its cause: read it with `errors.As`, not a type assertion.

### A repository that changes during a run

A `passUpstream` is of one version of the repository and never changes. Once that version is not the stored one and the change is applied on
the replica, `Clients.For` has no client for it and builds none (Q-REPO-8400): the request is refused with `mirror.ErrRepositoryChanged`, and
its holder reads the repository with `repository.ReadStored`, which asks the database where the replica's copy still has the version held, and
goes on:

| Holder | Goes on with | Ends |
|---|---|---|
| A pass (`pass.call`, `reread`, `applySnapshot`) | the repository, its settings, the admission and the upstream, replaced together; the request is repeated and takes them when it runs | as the snapshot check says (deleted, disabled, paused, offline, another mode); `haltChanged` when the same stored version is refused twice; `haltMoved` when the repository has another `remote.url` than the attempt began with, in every step and before anything is built for it (Q-REPO-131350) |
| A background run (`backgroundUpstream.do`) | the `passUpstream` of the stored version (`with`); documents the run validated stay current while the URL is the same | `errRunOver` for a repository that is gone, being deleted, disabled or no remote; a queue row is then `skipped` |

A background request that names an address (`Get`, `Head`) is repeated only while the URL is the same. A step that reads addresses and asks
for them runs in `fromStart`, which starts it again after a change of the URL; a step outside it fails at that request with the `503` and its
job is retried; the run holds the stored version from then on, so a later request of the same step goes to the new URL (H-5217). A refusal is
never answered with a stored document for a pass or a run (`metadataAnswer`).

### Background fetches outside a pass

`Host.BackgroundUpstream(ctx, repo)` ([background_upstream.go](../../internal/formathost/background_upstream.go), Q-REPO-272) is for a job that fetches from a
remote repository and is no pass: the Debian remote's housekeeping, the virtual build's release fetch (R-DEB-026). It returns the
`discover.Upstream` a lister reads in a pass, so a job and a pass share one vocabulary and one set of rules.

- **Built from the pass's upstream.** `passUpstream` is built by `MirrorHost.newPassUpstream`, which `Upstream` and `BackgroundUpstream` both call; `Document`, `Artifact` (with `fillPath`,
  the gate and the engine's fill), `Get` and `VersionBounds` are the pass's. The engine is `Options.Engine` of the host, which has to be a `MirrorEngine` (the composition root
  hands in the `*proxy.Engine`); a host without one, or without `Options.Repos`, answers `not_implemented`. The repository is read by its id with `Repos.ByID`.
- **What it keeps of a pass.** The egress and address policy, the redirect rules and the credential (the engine's `Get` and the client path of the gate), the background request
  with its slot and pre-emption, `flight_role mirror` and the populate event of the system. The job's id reaches the upstream log record when the caller puts it in the context with
  `formathost.WithJobID`. The ceiling is `proxy.BackgroundShare` of the repository's `maxConcurrentFetches` and `mirror.concurrency` at the time of the call.
- **`Renew`** ([copy_renew.go](../../internal/formathost/copy_renew.go)) is `Document` for a copy, which has no use for a stored page past its
  period: it returns why the document was not renewed (Q-PYPI-7170). A caller asserts it, as `StoredDocument` and `DetectedDocument`.
- **`Host.CheckFillUpstream`** is `BackgroundUpstream` for the fills the name servers queue for the shadowing check (the parses of Debian and
  RPM, the index fills of Helm and CRAN). A remote that is stored disabled is taken as switched on where a change that enables it recorded
  the stored version (`repository.ForCheckFill`, read at the start of the run and after a change of the repository;
  [Q-REPO-142090](../spec/repositories-and-proxy.md#q-repo-142090--the-check-of-a-change-that-enables-a-remote-has-its-index-read-while-it-is-disabled)). A job whose
  name server queues it for the check takes `checkFills` ([wire_deb_remote.go](../../internal/app/wire_deb_remote.go)); every other job
  takes `debBackground`.
- **What it leaves.** No pass, no fence, no `mirror_state` row, no event. `ReportStored` finds no tally in the context, so what `Artifact` stores is counted by no pass. A document is
  current only if it was validated after the upstream was created, as in a pass (`since`), so a run revalidates a stored document once.
- **The window.** Every call goes through a `mirror.Window` of the run ([window.go](../../internal/mirror/window.go), Q-REPO-305, Q-ARCH-430): the pass's throttle
  (R-REPO-054) without the pass. It starts at 1, grows up to the ceiling, halves on a rate-limit answer and waits the time the upstream named inside the call; a pre-emption is
  repeated after `PreemptRetry` and a `*mirror.WaitError` after its `After` (`waitOf`, which also knows the memory guard's refusal); `OnWait` tells a run of these waits and their ends. A wait over `LongWait` ends the run: the call, and every later call, returns a
  `*mirror.DeferredError{Until}` (`discover.AsRateLimited` still finds the answer under it); the job fails and its queue retries it. The wait is not stored, and
  `quader_mirror_rate_limited_total` counts passes only.
  What `Upstream` hands out is charged by the host; a format charges what it builds of it. `backgroundUpstream.do` gives back what
  the run was handed last before it waits for the window, and `workmem.Take` charges the next to the run
  ([Q-ARCH-192350](../spec/architecture.md#q-arch-192350--what-a-job-is-handed-is-charged-until-it-asks-for-the-next)).
- **Errors** are those of the table above; the gate's refusal of an artifact (`gate_refused`) is returned as `*mirror.RefusedError`, not as found=false (only an upstream 404 is).

Tests: [window_test.go](../../internal/mirror/window_test.go), [background_upstream_test.go](../../internal/formathost/background_upstream_test.go) and the integration test
[test/integration/mirror/background_test.go](../../test/integration/mirror/background_test.go) (a pull-through remote with a credential, the counting npm stub, a format host of a
`web` replica reached through `App.FormatHost`, which exists only with the `integration` tag).

### Tests

- Unit: [slots_exchange_test.go](../../internal/proxy/slots_exchange_test.go) (the two parts of a hold: the share returns at the end of the exchange, the replica's slot at the end of the fetch, a fetch past its exchange is not pre-empted, the invariants of the counters), [preempt_test.go](../../internal/proxy/preempt_test.go) (pre-emption, the joined fetch, the replica limit, a waiting client, the yield with a fake clock, the signal, the
  classification of a background answer), [allowed_mirror_test.go](../../internal/proxy/upstream/allowed_mirror_test.go),
  [without_credentials_test.go](../../internal/outbound/without_credentials_test.go), [mirror_host_test.go](../../internal/formathost/mirror_host_test.go),
  [wire_mirror_host_test.go](../../internal/app/wire_mirror_host_test.go).
- Integration ([test/integration/proxy](../../test/integration/proxy)): `mirror_test.go` (pre-emption on one replica with `maxConcurrentFetches` 2, the signal across two
  replicas on the real Valkey, the circuit, the credentials of `Get`, the upstream log), `mirror_host_test.go` (the host over the real engine: the populate event, `Present`, the
  mapping of the errors, `Admits`), `largefiles_test.go` (R-REPO-078: a client's request on one replica takes the item of the worker's background download, and holds the whole body while its commit is held).

## Signatures in a pass (signatures.md R-SIG-025)

OCI's plan asks for the signatures of each kept tag with the pass's upstream ([mirror_plan.go](../../internal/formats/oci/mirror_plan.go)),
the code the background fetch runs. It needs a `HEAD`: the upstream of a pass and of a background run implement `discover.Header`
([discover.go](../../internal/mirror/discover/discover.go), [mirror_host.go](../../internal/formathost/mirror_host.go) `Head`), sent through
`proxy.Get` with the method `HEAD` ([get.go](../../internal/proxy/get.go)); a format asks with `discover.Head`, which falls back to a
bounded `GET` for an upstream without it. An attachment tag of an image's list is no version of the plan.

## The e2e set

The mirror tests are part of the sets of their formats and of the nightly HA sets ([developer/e2e.md](e2e.md#the-mirror-tests), R-REPO-059, E6b.6, Q-REPO-306). They run the engine in the process topology of the cut: three `packages` replicas that
serve clients and a worker pool of two processes that claim the queue `mirror` alone (the harness adds it to the scatter profile, `mirrorPoolValues` in [mirror_env_test.go](../../test/e2e/mirror_env_test.go)), against the counting stubs of each
format, with the real clients. They are the first tests that start a worker with the queue `mirror` on a cluster. What a colleague adding to the engine has to know:

- A change to the slots, the flights or the pass's fill ([internal/proxy](../../internal/proxy), [internal/mirror](../../internal/mirror)) is measured by
  `TestNPMMirror_R_REPO_055_ClientsFirst` (and `TestNuGetMirror_R_REPO_055_ClientsFirst`): `npm ci` of 707 packages takes about 12 s through a remote whose mirror is paused, and the same through a remote whose pass runs must stay within 120 %.
  The first build of the set measured 41 s (two requests of 31 s: a background fetch that held the flight while it waited for its slot, Q-REPO-179) and 12 s once the slot came first.
- The pool's processes are the claimants of the queue: a test that needs a pass in a client-serving process is the integration tier's (`test/integration`).
- The drain is `TestNPMHA_R_REPO_058_DrainOfTheNodeOfAMirrorPass` (set `npm-ha`): the pass of 300 packages outlasts the pool's 60 s grace period, so the release at shutdown is what ends it in the first process.
- The failure suite of R-HA-052 on a pass is [npm_ha_worker_pool_fault_test.go](../../test/e2e/npm_ha_worker_pool_fault_test.go) (Q-REPO-198): the process that holds a pass lost by a force-delete, a stop and a freeze of its kind node (`TestNPMHA_R_REPO_053_WorkerLostMidMirrorPass`), the upstream throttling across a drain and a kill, judged by the upstream's request log (`TestNPMHA_R_REPO_054_ThrottledUpstreamAcrossAMirrorMove`), and a PostgreSQL switchover and a Valkey failover during a pass. A scenario that needs the pass to be in a known process takes it from the job table (`poolPodOfPass`) and needs the two processes of the pool on different nodes.
