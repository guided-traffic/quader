# Mirror mode

Status: the engine of the mirror mode ([internal/mirror](../../internal/mirror/)) is built; this page describes its own mechanism:
who owns a pass and how a stale writer is stopped, what a pass takes from an upstream and what bounds it, what its state and its
messages show, and what a restore leaves. The specification is
[repositories-and-proxy.md](../spec/repositories-and-proxy.md#mirror-mode) (R-REPO-050 to R-REPO-059); the build is described in
[mirror.md](../developer/mirror.md). The requests themselves, with their credentials, egress rules and integrity checks, belong to the
remote engine's side of the seam (`mirror.Host`), described on [remote-repositories.md](remote-repositories.md) and [egress.md](egress.md);
this page covers what the engine does with the answers.

## Who writes, and as whom

The passes run in whatever process claims the queue `mirror`: every role has the area `mirror` ([wire_mirror.go](../../internal/app/wire_mirror.go)) for its counters and its gauges, and a process
builds the engine at the first job it claims (the roles `worker` and `all`); `web`, `api` and `packages` replicas only enqueue a pass
on request and read the state. The engine holds no upstream credential and sends no request itself: discovery goes through the `discover.Upstream` that
the host lends the pass, and every fill through `Host.Fill`, so the egress rules, the credential policy and the integrity checks
of a client's fill apply to a pass's (R-REPO-053 step 3, Q-REPO-146). The events a pass writes have the actor `system` named
`mirror`, the repository as subject and as event column ([events_mirror.go](../../internal/audit/events_mirror.go)); they are
asynchronous and carry counts, codes and the host name of the upstream, never a URL or a package name (Q-OPS-170).

## The fence

A pass outlives its jobs: a failed, released or crashed job is continued by the next dispatch. The row `mirror_state` therefore
names the owner of the pass in progress by the job id and the instance id of the claiming process (`pass_job_id`, `pass_holder`,
Q-ARCH-287).

- **The claim** ([mirror.sql](../../internal/meta/postgres/queries/mirror.sql), `MirrorClaim`) is one statement: it locks the row,
  writes the job and the holder, starts a new pass (zeroed counters, the attempts of the pending names given back) or keeps the
  pass in progress, and consumes the run request. Two claims serialize on the row; the later one owns the pass.
- **Every later write of the pass** (the method, the names and the cursor, the result of a package, a wait, the end, a failure)
  names the fence in its `WHERE`. A statement that matches no row returns `fenced = 0` or no rows, the store answers
  `ErrFenceLost`, and the job stops at once without writing again: its result says `{"outcome":"stopped","reason":"fence_lost"}`.
  A late write of a process that lost its lease, or of an attempt that was released and claimed elsewhere, changes no row
  (`TestR_REPO_053_AWriteUnderAnOldFenceChangesNoRow`, `TestR_REPO_053_ALostLeaseIsContinuedByTheNextDispatchAndTheOldFenceWritesNothing`).
- **The comparison is on uuids.** The instance id of a process is 16 random bytes in hex without hyphens; a text comparison against
  the column would never match the holder's own row (Q-ARCH-313).
- **A released or lease-less attempt writes nothing.** When the job's context ends the attempt returns the cause at once; the pending
  names and the counters are the state the next job continues from (R-REPO-053 drain and restart, crash and failover).
- **The dispatch clears what a mode change left**, fence included, once no job runs the pass (Q-REPO-162); a pass whose job is
  alive ends itself with `stopped` before its next package (Q-REPO-700).

## What a pass takes from an upstream

A hostile or broken upstream decides which names it lists. What bounds them:

| Bound | Where | Effect |
|---|---|---|
| The include and exclude patterns, the claims, the format's name rule | `Host.Admits`, applied by the format to every name it returns and again by the engine to the held and the exact names | a name outside them is never inserted, never asked for, not even its document |
| At most 10,000 pending rows | `MaxPending`, checked by `PendingCount` before every page; the count takes every row of the repository, the ones left after three attempts included (Q-REPO-190); the held names are paged under the same bound | discovery pauses until the fill has worked the batch off; a pass whose table is full of names that failed ends `partial` instead of growing it |
| The current admission | `Host.Admits`, built again when the repository's config version changes; checked before a package is asked for and when a pass is claimed (Q-REPO-188) | a name that was discovered under earlier patterns and is refused now is deleted unasked |
| A name of at most 1024 characters, valid UTF-8 | `fitNames` | longer or invalid names are dropped before the insert, so one name cannot fail the statement of a page |
| A cursor of at most 4096 bytes | `discover.MaxCursorBytes` and the length of the text PostgreSQL prints for the jsonb value (`MirrorCursorLength`), the `CHECK` of the columns | a longer cursor fails the attempt with `cursor_too_large`, not with a database error |
| One feed call reads at most 50 catalog pages (NuGet) | `maxCatalogPagesPerCall` | a narrow scope on a large catalog stores progress every 50 pages; a failure repeats at most 50 (Q-NUGET-106) |
| A discovery body of at most 32 MiB, inflated within the same bound; at most 32,768 versions of one ID, and a registration within one budget (NuGet) | `maxDiscoveryBytes`, `VersionListBounded`, `remote.Budget` in `announcedSizes` | a body or version list of millions of entries is refused in a bounded allocation (Q-NUGET-107 to Q-NUGET-109) |
| A page that makes no progress | `pageStep` | the attempt fails with `discovery_stalled` instead of asking for the same page forever |
| Three attempts per package, a minute more each | `MaxPackageAttempts`, `PackageRetryStep` | a package that fails is left to the next pass and counted failed |
| The window and the ceiling | `throttle.go` | never more requests in flight than the background share of R-REPO-055 |
| The byte bound, `maxBytes` | `bounds.go` | no artifact whose announced size would cross it (R-REPO-052) |
| The bound of a well-known upstream, at the pass as at the save | `repository.UnboundedMirror` in `Dispatch` and `begin` | a stored mirror of a preset without a bounding `remote.mirror.include` and without `maxBytes` (one saved under an earlier rule) does not run and reads `unbounded`, instead of storing the whole public registry (Q-CUR-43) |

The pass sends nothing while a rate limit asks it to wait, honours a wait of up to six hours, and never moves the circuit of the
clients ([Q-REPO-139](../spec/repositories-and-proxy.md#q-repo-139--the-mirrors-requests-neither-move-nor-reset-the-circuit-and-an-open-circuit-pauses-the-mirror)).

## What the state and the messages show

`mirror_state.last_error` and the job's error hold the message of a failed attempt with every URL reduced to its host
([sanitize in end.go](../../internal/mirror/end.go)); the status of R-REPO-056 shows the same text to a holder of
`repositories:read-config`, to a holder of `manage` on the repository and to an Owner of its project. The codes are closed (`discovery_unavailable`, `discovery_failed`, `discovery_stalled`,
`cursor_too_large`, `not_applicable`, `upstream_unavailable`, `internal`). The counters and gauges carry the repository's qualified name (`<projectKey>/<repoKey>`) and no
package name (Q-OPS-158); the label sets are closed.

A package that fails keeps the failure of the download queue in `mirror_pending.failure`, written by `failPackage`
([fill.go](../../internal/mirror/fill.go)) through the remote engine's `proxy.Describe`
([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-086,
[Q-REPO-696](../spec/repositories-and-proxy.md#q-repo-696--a-mirrors-failed-package-keeps-the-queues-failure-and-its-list-is-the-mirror-statuss-readers)):
its address keeps the path without the query, as a row of the queue does, and no header but a limit's; at most 8 KiB. The list
`GET …/mirror/failures` (`ListRepositoryMirrorFailures`, [mirror_api.go](../../internal/api/v1/mirror_api.go)) goes to the status's
readers above; the upstream's words in it (the excerpt, a limit's headers, a refused or a redirect's host) only to a holder of `manage`
or `repositories:write-config` and the system role `admin` (`mirrorUpstreamReader`), drawn by the queue's own `failureView`
([remote-curation.md](remote-curation.md#the-bounds-on-what-an-upstream-answers) for the bounds and the scrub).

| Reader of the list | Class, side, step, code, address, status, bytes, exchanges, retry, trace, job | Excerpt, headers, target, a redirect's host |
|---|---|---|
| `repositories:read-config` alone (an auditor) | yes | `null`, `upstreamWithheld: true` |
| `manage` on the repository (a Maintainer, an Owner), `repositories:write-config`, `admin` | yes | yes |
| `read` on the repository alone | `403` | `403` |

The versions a pass left out (`mirror_skipped`, `GET …/mirror/skipped`,
[Q-REPO-69110](../spec/repositories-and-proxy.md#q-repo-69110--the-versions-a-mirror-left-out-are-rows-of-their-own-replaced-by-the-packages-next-plan))
go to the same readers; a reader of `read` alone gets `403`. Their number and their text are the upstream's to grow, so both are bounded:
1,000 versions of a package, a version of at most 512 bytes, a sentence of at most 1,024 with every URL reduced to its host (`keptSkips`,
[fill.go](../../internal/mirror/fill.go)). The writes stand behind the pass's fence.

## What a restore leaves

`mirror_state` is data, `mirror_pending` and `mirror_skipped` transient ([tables_mirror.go](../../internal/meta/postgres/tables_mirror.go)). The restore
rule of R-REPO-058 is one statement, `RestoreResetMirrorState`, which the restore runs as its fix-up `mirror-state` in the one transaction
of its step 6 ([backup/fixup/mirror_state.go](../../internal/backup/fixup/mirror_state.go),
[backup_restore.sql](../../internal/meta/postgres/queries/backup_restore.sql)): the pass in progress and its fence, the request, the
rate-limit wait and the bound are cleared, the next pass is due at the restore time, and a restore without remote caches also forgets the
cursor of the last complete pass, so that its first pass is full. `PGStore.ClearAfterRestore` of the mirror package states the same rule
for its own tests (`TestR_REPO_058_ARestoreClearsThePassAndKeepsOrForgetsTheCursor`).

## What this does not cover

The gaps of the mirror mode that the spec records:

- [H-503](../spec/repositories-and-proxy.md#h-503--a-mirror-stores-a-malicious-version-before-anyone-asked-for-it): a mirror stores a malicious version before anyone asked for it.
- [H-505](../spec/repositories-and-proxy.md#h-505--the-byte-bound-of-a-mirror-can-be-passed-by-the-artifacts-in-flight): the byte bound of a mirror can be passed by the artifacts in flight.
- [H-506](../spec/repositories-and-proxy.md#h-506--without-a-stated-capacity-only-maxbytes-and-the-projects-quota-bound-a-mirror-of-an-upstream-that-is-not-well-known): without a stated capacity, only `maxBytes` and the project's quota bound a mirror of an upstream that is not well known.
- [H-507](../spec/repositories-and-proxy.md#h-507--a-hostile-upstream-can-make-a-mirror-send-as-many-requests-as-its-feed-lists-names): a hostile upstream can make a mirror send as many requests as its feed lists names.

### H-528 · A process that lost its lease keeps fetching until its heartbeat notices

Component: the fence of a pass (Q-ARCH-287). Subject: the cache of a mirrored remote repository. Live today.

The fence stops every write of the pass's state, but a fetch that is in flight is a request to the remote engine, which commits the
artifact it fetched through its own transaction. A process whose job lost its lease keeps its pass running until the heartbeat
finds the loss (within `jobs.lease_duration`, 60 s by default) and cancels the job's context; a fill that commits in that time stores
an artifact the pass would have stored. The content is addressed and checked like any fill (R-REPO-026), so the result is an item
that the next job would store as well; the cost is bandwidth and a store that the pass's counters do not show. What makes it real: a
process that is partitioned from PostgreSQL but not from its upstream and the object store.

### H-529 · The message of a failed attempt is reduced for URLs only

Component: the messages of a pass (R-REPO-056). Subject: a reader of the status, the job and the log of a mirrored repository.
Dormant.

`sanitize` replaces every URL in a message by its host, which is what the error texts of the discovery and of a fill carry today. A
secret that a lower layer puts in an error text outside a URL (a header echoed by an upstream's error body, a token in a free-form
message) is kept as it is up to 1024 characters. Nothing in the code that builds those messages does that; what would make it real
is a format or a host that returns an upstream's body in its error.
