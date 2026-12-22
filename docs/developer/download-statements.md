# The statements of a download

A download of a stored file costs one PostgreSQL statement per route ([R-ARCH-027](../spec/architecture.md#r-arch-027--performance-targets)), counted by the
request's ID, not assumed. This page is how the one statement is built, what reads from it, and how to add a format's rows to it.

## Measured

`TestR_ARCH_027_ADownloadCostsOneStatement` ([test/integration/querybudget](../../test/integration/querybudget/download_test.go)) starts its replica with
`testenv.RequestTransactions`, warms a path, sends 30 downloads to it and counts the statements each download ran, by their sqlc name. Statements per download:

| Route | Before | After | Budget |
|---|---|---|---|
| npm tarball, local repository | 2 (`GetLiveItem`, `NPMTombstoned`) | 1 (`GetLiveItem`) | 1 |
| npm tarball, `/files/` raw view | 2 (`GetLiveItem`, `NPMTombstoned`) | 1 | 1 |
| npm tarball, remote repository, cache hit | 4 (`ProxyEntryGet`, `GetLiveItem`, `NPMRemoteTarballFacts` x2) | 1 | 1 |
| npm tarball, virtual repository, file in the local member | 3 (`GetLiveItem`, `NPMTombstoned` x2) | 1 | 1 |
| npm tarball, virtual repository, file in the remote member (local member first) | 6 (`GetLiveItem` x2, `ProxyEntryGet`, `NPMRemoteTarballFacts` x3) | 2 | 2 ([Q-ARCH-290](../spec/architecture.md#q-arch-290--what-does-a-download-of-a-file-of-a-virtual-repository-cost-in-statements)) |
| `.nupkg`, local repository | 2 (`GetLiveItem`, `NuGetServeState`) | 1 | 1 |
| `.nupkg`, remote repository, cache hit | 2 (`ProxyEntryGet`, `GetLiveItem`) | 1 | 1 |
| `.nupkg`, virtual repository, file in the local member | 3 (`GetLiveItem`, `NuGetServeState` x2) | 1 | 1 |
| `.nupkg`, virtual repository, file in the remote member (local member first) | 3 (`GetLiveItem` x2, `ProxyEntryGet`) | 2 | 2 |
| Debian package file, `InRelease`, `Packages.gz` at its plain path and by its hash, local repository | — | 1 | 1 |

The two `.nupkg` rows of a virtual repository are the measurement of [Q-ARCH-290](../spec/architecture.md#q-arch-290--what-does-a-download-of-a-file-of-a-virtual-repository-cost-in-statements);
the test no longer counts them. A virtual repository's tiers are the same for every format (each is its member's one lookup with the facts of the
member's format), so npm's two virtual rows hold the walk, and NuGet keeps its local and its remote row, where its own facts are read.
Every format's rows run in the test's one installation: Debian's on a replica of the role `all` beside it, whose job builds the suite's
indexes while the other formats' rows are filled and counted; Debian's rows come last (`uploadDeb`,
[deb_test.go](../../test/integration/querybudget/deb_test.go)).

The vulnerability scanning adds none: its block is a lateral join of the same statement ([vulnerabilities.md](vulnerabilities.md#the-download-policy)).
At the scale of the performance run of R-VULN-028 (100,000 stored versions, 10,000 findings), V-5b counts the same in the replicas by request ID
(`testenv.RequestTransactions`, [Q-VULN-98](../spec/vulnerability-scanning.md#q-vuln-98--v-5b-is-counted-in-the-replicas-by-request-not-from-the-databases-commit-counter)):
2,000 downloads of an npm tarball of a local repository from a replica with the scanning on and 2,000 from one with it off, one statement
(`GetLiveItem`) and one transaction each, except the one or two downloads per replica and about 15 s that refill the authentication caches.
A remote hit asks the upstream nothing, however old its package document is
([Q-REPO-494](../spec/repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted)). In an npm remote with
`serveRemovedVersions` false, a hit whose package document is expired, or was validated before a restore, revalidates the document first (one
conditional request in one flight, [Q-NPM-13](../spec/formats/npm.md#q-npm-13--removal-marks-after-a-restore-and-for-cached-tarballs)) and
then reads the facts again; that request is outside the budget and costs the statements of the revalidation.

Every measurement of the area counts by the request's ID ([Q-ARCH-700](../spec/architecture.md#q-arch-700--a-statement-budget-counts-the-statements-that-ran-with-the-requests-id-not-the-databases-log-of-a-window)):
its replicas run `testenv.RequestTransactions`, the pgx tracer of the request pool and the control connection, and a statement is a request's when it
ran with that request's context, read by the answer's `X-Request-Id`. A statement of the replica's own loops (the readiness check reads
`system_state` twice), a run of the scheduler or of a task (the orphan sweep of a replica of the role `all`) and a batched writer carry no request ID and
never fall into the count, however loaded the host. A test of many identical requests (`perRequestAs`) counts a name as a statement of every request
when it ran in nine requests of ten (`RequestTransactions.PerRequest`): a name of fewer is a cache entry that expired in one of them. The count of the
vulnerability scanning's downloads ([querycount_test.go](../../test/integration/vulnblock/querycount_test.go)) counts the same way since 2026-11-23;
no test reads the database's log any more.

The count is not the cost. What one statement costs the server was measured on 2026-12-15 on an integration stack of its own with
`pg_stat_statements` (300 sequential and 1,200 concurrent `GET`s of four npm tarballs of about 200 bytes, with a token and anonymous; host
load 14 to 53 on 20 cores, [Q-HA-565](../spec/ha-and-helm.md#q-ha-565--the-item-lookup-of-a-download-runs-on-a-plan-each-server-connection-keeps)):

| Per download | Planned for each download (before) | `live_item`, planned once per server connection |
|---|---|---|
| The lookup's statement time (plan + run) | 1.4–2.6 ms, 1.3–2.5 ms of it planning | 0.45–1.2 ms, planning 0.05 ms |
| The PostgreSQL container's CPU, less its idle rate | 2.1–7.3 ms | 0.7–1.7 ms direct, 1.6–4.7 ms through PgBouncer |

The lookup is a read outside a transaction (`items.Store.Live` through `DB.Read`), bound by a deadline on its context: one round trip
where the transaction around it took three (`BEGIN …; SET LOCAL statement_timeout`, the lookup, `COMMIT`)
([Q-ARCH-1292](../spec/architecture.md#q-arch-1292--the-item-lookup-of-a-download-is-one-read-outside-a-transaction-bound-by-the-reads-deadline)).
Measured the same way, two rounds, host load 23 to 42: PostgreSQL's CPU a download 0.92–1.88 ms before and 0.64–0.76 ms after directly,
1.01–1.86 and 0.84–1.13 ms through PgBouncer, whose own CPU fell from 0.48–0.78 to 0.21–0.34 ms.

Since the function runs only the statements its call asks for
([Q-ARCH-1297](../spec/architecture.md#q-arch-1297--the-item-lookup-runs-only-the-statements-its-call-asks-for)), measured the same way,
four rounds, host load 11 to 53:

| Per download | One plan for every kind (before) | By part |
|---|---|---|
| The lookup's statement time, direct | 0.36–0.74 ms | 0.23–0.38 ms |
| The lookup's statement time, through PgBouncer | 0.40–0.51 ms | 0.26–0.52 ms |
| PostgreSQL's CPU (median of a round), direct / through PgBouncer | 0.55–1.02 / 0.64–0.79 ms | 0.40–0.57 / 0.57–0.74 ms |

`pg_stat_statements` times the run of a statement, not the start and end of its plan: compare the statement time of `live_item` and of a
statement sent by itself only with that in mind.

## How the one statement is built

`GetLiveItem` is the item lookup of every download route: the call of the PL/pgSQL function `live_item`
([00280_live_item.sql](../../internal/meta/postgres/migrations/00280_live_item.sql)), whose Go side
([q/live_item.go](../../internal/meta/postgres/q/live_item.go)) is written by hand because sqlc reads no column of a function that returns a
table. Besides the item, the blob digests and the blocking finding it reads, by parameter, what the route needs and a separate statement
used to read:

| Parameter of `GetLiveItem` | Set from | Reads | Replaces |
|---|---|---|---|
| `facts_kind`, `facts_package`, `facts_version` | `items.RepoRef.Facts` (a `servefacts.Key`) | `npm_local`: the tombstone; `nuget_local`: the version row (stored, listed) and the tombstone; `npm_remote`: the facts of the remote version, the state of the package document's cache entry and `serveRemovedVersions` | `NPMTombstoned`, `NuGetServeState`, `NPMRemoteTarballFacts` |
| `entry_probe`, `entry_variant` | `items.RepoRef.Entry` (an `items.EntryProbe`) | whether the artifact's cache entry exists at the item's path (`Item.EntryStored`) | `ProxyEntryGet` of a hit |

Inside the function the item is one statement, and each part above, like the block of the vulnerability scanning, is a statement of its own that runs only when the call asks for it (`IF`, a branch of `CASE p_facts_kind`; [ADR-614](../decisions.md#adr-614--the-item-lookup-runs-only-the-statements-its-call-asks-for)). The result is `items.Item.Facts` (`servefacts.Facts`, which carries the key
it was read for) and `Item.EntryStored`.

```
 route                         key (who names it)                         ServeCheck decides on
 ----------------------------  -----------------------------------------  --------------------------------
 format route (Items().Stat)   formathost/ingest.go: serveKeyOf            ItemRef.Facts of the Stat handle
 /files/ (files.Service.Stat)  files/download.go via files.Formats          items.Item.Facts
 remote hit, cache view        formathost/remote.go request -> proxy.Request.Facts -> proxy lookupHit
 virtual tier, local member    Items().Stat of the member (as the route)
 virtual tier, remote member   Remote().Cached (as the remote hit), then GateWith
 link source (a mount)         formathost/ingest.go: heldAt                items.Item.Facts
```

* The format names the rows: `formats.ServeFactsKeyer.ServeFactsKey(ports, repo, path)` (an optional interface, found at `Register` as `Capabilities.ServeFacts`), implemented by
  [npm](../../internal/formats/npm/servecheck.go), [NuGet](../../internal/formats/nuget/servecheck.go), [OCI](../../internal/formats/oci/servecheck.go),
  [Debian](../../internal/formats/deb/servecheck.go), [RPM](../../internal/formats/rpm/servecheck.go) and
  [Alpine](../../internal/formats/apk/servecheck.go), the last three with the shared key of an index's unit (`indexhold.Key`). The zero key reads nothing. A key may depend on what the format's data port keeps in memory, never on a
  statement: OCI names a blob's rows only for an image name its replica knows to carry a withheld mark ([oci.md](oci.md)).
* `ServeCheck` computes the same key and uses `ItemRef.Facts` only when `Facts.For(key)` holds. A caller that did not pass the key (a fake, a route not listed above) makes the check
  ask the data port as before, so a route cannot serve on facts read for another version.
* The facts live as long as the item of one request. Nothing is kept between requests ([R-ARCH-032](../spec/architecture.md#r-arch-032--no-state-between-requests-on-one-replica-inv-18)): a tombstone or a removal mark
  written on any replica applies to the next lookup of every other, and a loss of Valkey's data changes nothing.

### The remote hit

`proxy.Engine.lookupHit` ([artifact.go](../../internal/proxy/artifact.go)) is the hit: `GetLiveItem` with the entry probe and the key. An item whose entry exists is a hit; an item without an entry is a
miss; with no item the engine asks `ProxyEntryGet` once, to tell a miss from an entry whose item is gone (404, as before), and when it finds the entry it reads the item once more: a fill on another replica can have committed between the two statements, and the 404 of an entry without its item is for an item that is still missing after the entry was seen (`TestHitRace_ALookupBeforeACommitAndAnEntryAfterItIsServed`; the first version answered 404 to the clients that raced a fill, which failed the collapse legs of the end-to-end suites). The artifact entries are never marked gone (`remote_cache_entries`
has the check `kind = 'metadata' OR upstream_gone_at IS NULL`), and a gone document is served as stored (R-REPO-029), so `entry_stored` reads no mark.

The format's artifact gate (`BeforeArtifact`) used to run before the engine and read the facts itself. `formathost.remote.Artifact` now calls `Engine.Cached` first, hands the facts of that read to
the gate (`RemoteCaps.Gate`, `formats.FactsGate.BeforeArtifactWith`; `RemoteFetcher.GateWith` for a remote member of a virtual repository), and passes the item to the engine as `proxy.Request.Hit`, so the
engine reads neither the entry nor the item again. The gate of a cached artifact returns the facts the serve check is to use: those of the
lookup, or, when it revalidated (npm with `serveRemovedVersions` false), those it read again after the revalidation, so a withdrawal the
revalidation brought is never served from facts read before it. If the gate asked the upstream after the lookup (the revalidation sets
`Facts.Refreshed`), the item, its entry and the scanning's verdict are older than the answer: the hit is dropped and read again
(`formathost.remote.Artifact` clears `Request.Hit`; the virtual tier calls `Cached` again), so a version that became blocked, or an item
removed, while the conditional request ran is refused (`TestR_VULN_015_AVersionBlockedDuringARevalidationIsRefused`). Facts are stamped with their key only when `GetLiveItem` reports the kind it evaluated (`fact_kind`); a kind without a branch in the statement is read by the check itself. A miss takes the old road: the gate reads the facts itself, the engine fetches, and `serveStored` reads the item again with the key.

## Adding a format's rows to the lookup

1. Add the kind to [internal/servefacts](../../internal/servefacts/servefacts.go) (`Kind`, the fields of `Facts`), and its alias to the contract ([hooks.go](../../internal/formats/hooks.go)).
2. Add the part to `live_item` in a new migration, as a `WHEN '<kind>'` branch of its `CASE p_facts_kind` whose statements set the kind's columns (never a join or subquery of the item's statement: every node of a plan costs its start and end on every call, [ADR-614](../decisions.md#adr-614--the-item-lookup-runs-only-the-statements-its-call-asks-for)): `CREATE OR REPLACE FUNCTION` with the whole body, or `DROP FUNCTION` and `CREATE FUNCTION` when the columns change, keeping `SET plan_cache_mode = force_generic_plan`. Add new columns to `GetLiveItemRow` and its `Scan` in [q/live_item.go](../../internal/meta/postgres/q/live_item.go) in the function's order, and map them in `itemFrom` ([item.go](../../internal/items/item.go)).
3. Implement `ServeFactsKey` on the format, use `it.Facts.For(key)` in `ServeCheck` and read the data port when it does not hold. Keep the data-port statement: it is the fallback and the reader of every route that passes no key.
4. The contract is frozen ([Q-ARCH-280](../spec/architecture.md)): regenerate the surface file with `go test ./internal/formats -run TestR_ARCH_025 -update-contract` and name the new exported names in the contract blocks of R-ARCH-008 and in an ADR/Q block.
5. Add the route to `TestR_ARCH_027_ADownloadCostsOneStatement`.
