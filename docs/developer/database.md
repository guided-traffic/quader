# Database layer

PostgreSQL access lives in [internal/meta/postgres](../../internal/meta/postgres/) (the only package with
`internal/cluster` that imports the driver, R-ARCH-002). [internal/meta](../../internal/meta/) is the
driver-free leaf the rest of the code sees: `meta.Tx`, `meta.Runner`, `meta.TxState` and the revision-column registry.
[internal/backup/tables](../../internal/backup/tables/) is the table registry of R-BAK-004.

## Connection classes

`postgres.Open(ctx, cfg config.Database, instance, role, log)` opens the pools of one replica. Every
connection is named `quader:<instance>:<class>` (`application_name`, cut to 63 bytes keeping the class).

| Class | Accessor | Role | Endpoint | Notes |
|---|---|---|---|---|
| `main` request pool | `Main()` | web, worker, all | `database.host` (direct or pooler) | `pool.max_conns - 1` connections; transaction-scoped, no session state |
| `main` control connection | `Control(ctx)`, `ControlPool()` | web, worker, all | control endpoint (`control_host/port/name`, else host) | pool of size 1; change-log poll, readiness, heartbeats only |
| `lease` | `LeasePool()` | worker, all (nil on web) | session host (`session_host/port`, else host) | `lease_pool_size` connections held with their session locks; no lifetime |
| `migrate` | `Migrate`, `Status` | `quader migrate` | session host | one connection, `statement_timeout` 0 |
| `backup` | `Main()` and `Control(ctx)` (one pool of size 1), `OpenBackupSnapshot` | `quader backup` | session host | the run row, heartbeat and pins on the one pooled connection; the snapshot and `backup.database.parallel` export connections on top (R-BAK-005, [backup_snapshot.go](../../internal/meta/postgres/backup_snapshot.go)) |

Behind `database.pooler.mode: transaction` the main and control pools send only `application_name` and
`TimeZone` as startup parameters and use pgx `QueryExecModeExec` (unnamed extended-protocol statements, no
per-connection statement cache), which works with and without `max_prepared_statements`. `statement_timeout`,
`lock_timeout`, `idle_in_transaction_session_timeout`, `client_connection_check_interval` and `search_path` then come from role defaults
(`ALTER ROLE <login> IN DATABASE <db> SET …`); `Open` reads them on both endpoints and refuses to start naming the
login and the setting. Direct and session-mode connections send all of them, plus `tcp_keepalives_*`, as startup
parameters, and wrap pgx's dial with client keepalive and `TCP_USER_TIMEOUT` (Linux).

`Open` checks, with the retry below: PostgreSQL 18 or newer (`minServerVersion` of
[preflight.go](../../internal/meta/postgres/preflight.go), R-HA-013), `UTF8`, a database that orders and classifies text like C (`LC_COLLATE` and
`LC_CTYPE` `C` or `POSIX`, the provider `libc` or `builtin` with `C`; `localeFits`, Q-HA-510), runtime role not superuser unless
`database.preflight.allow_superuser`, and on `worker`/`all` that the session endpoint keeps session state
(five `pg_backend_pid()` calls; a pooler that refuses the startup parameters gives the same
`ErrSessionState` message). `sessionConn`, the connection of `migrate` and `restore`, runs the same five calls within
`database.connect_timeout` per attempt. `Open` warns when the runtime role owns the schema (single-role mode).

Credentials: `username_file` and `password_file` are read again by `BeforeConnect` for every new connection.
The connection string carries neither.

## Transactions and retry

- `DB.InTx(ctx, func(meta.Tx) error)` is `meta.Runner` (`var _ meta.Runner = (*DB)(nil)`) and the one form
  callers use. `meta.Tx` is opaque (R-ARCH-008: formats never run SQL): it has `Before` (runs last inside the
  transaction; change-log writes, R-ARCH-018), `After` (once COMMIT succeeded), `OnRollback` (once when the attempt
  ends without a commit: failed body, failed `Before` hook, failed COMMIT) and a per-attempt value slot
  (`Value`/`SetValue`, a retried attempt starts empty). Hooks and slot are `meta.TxState`, which the unit-test
  fakes embed too (`RunBefore`, `RunAfter`, `RunRollback`). A slot value that a step changes in place while a hook holds
  it implements `meta.Rewindable`, so `Mark`/`Discard` around a savepoint restore it for that hook too (storage.md Q-STOR-776).
- Stores reach SQL only through `postgres.Unwrap(tx)` (the pgx transaction) and sqlc (`q.New(ptx)`), as
  `internal/jobs` and `internal/blob` do. `DB.InPgxTx(ctx, func(pgx.Tx) error)` is the hook-less pgx form for this
  package and the retry tests. `DB.Tx` is an old name of `InTx` that stays only until the coordination integration
  tests and the e2e driver use `InTx`.
- **The request's statement bound** (R-ARCH-019, Q-ARCH-650). A context made by `meta.WithStatementTimeout(ctx, d)` makes every
  transaction of `InTx`, `InPgxTx` and `Read` run its statements under `SET LOCAL statement_timeout = d`: `beginOptions` puts it into
  the `BEGIN` (`pgx.TxOptions.BeginQuery`, one simple query, no round trip of its own); `Read`, which runs no transaction, gives each
  statement a deadline of the bound on its own context (`boundedConn`), which the driver turns into a cancel request at the server, and
  stays one round trip per statement. The client listener's chain sets `database.request_statement_timeout` (5 s) on every request
  (`httpserver.Chain.RequestContext`, [wire_endpoints.go](../../internal/app/wire_endpoints.go)); jobs and loops have no bound and run under
  `database.session.statement_timeout`. A transaction's statement past the bound is SQLSTATE `57014` and keeps its connection; a read's
  statement past it ends with its context, its connection is closed and replaced, and it is never run again (`errStatementBound`,
  `retryNo`); both answer `503` `database_timeout`. Before a read ends so, `answers` sends `SELECT 1` on another connection of the pool
  (at most 1 s, or the bound when shorter): when the database does not answer, the statement waited for one that was not there (a
  transaction-mode pooler's queue during a switchover), and the read runs again within `database.retry.max_elapsed` (`stalledError`,
  `retryFailover`, Q-ARCH-1082). Through more than one pooler instance a read's cancel can reach an instance that
  does not hold the client and be dropped; the statement still ends within `database.session.client_connection_check_interval`
  (1 s), because the pooler closes the server connection of a client that left mid-statement and the server's check sees it gone
  (Q-ARCH-1041, `TestR_ARCH_019_AStatementWhoseCancelIsDroppedEndsWhenItsClientIsGone` in
  [cancel_test.go](../../test/integration/postgres/cancel_test.go)). A handler whose requirement names a longer bound sets it on its own context.
- `q.Pipeline(ctx, tx, steps...)` ([pipeline.go](../../internal/meta/postgres/q/pipeline.go)) runs the statements of several steps
  in one round trip (`store.Eval.Pipeline` for the vulnerability store): a step calls the generated `Queries` methods it is given and
  keeps their results; the statements are recorded in a first pass, sent as one pgx batch on the transaction and answered to a
  second pass of the same steps. A step is therefore a pure function of its arguments, issues the same statements whatever the
  answers were, and none of its statements depends on the result of another step of the same pipeline; a step that issues another
  statement the second time is refused. Use it for independent statements on a path that is measured in round trips (Q-VULN-82); a
  statement that needs an earlier answer is the next pipeline.
- The one place SQL text is assembled is [blobrefs.go](../../internal/meta/postgres/blobrefs.go): the collector's
  reference check and full-sweep anti-join are built from the foreign keys to `blobs` read from the catalog
  (R-STOR-024 rule 3), every identifier quoted with `pgx.Identifier`, no value in the text. `postgres.LoadBlobRefs`
  reads the catalog once; the collector does that once per batch.
- READ COMMITTED. SQLSTATE 40001 and 40P01 repeat the function up to three times; what loses all three becomes `errs.Unavailable`
  (`unavailable`, 503, `Retry-After: 1`). Failover errors (08xxx except 08P01, 57P01-03, 25006, 53300, closed or refused
  connections) repeat with exponential backoff until `retry.max_elapsed` and then become `errs.Unavailable` (`database_unavailable`,
  503). Where that bound ended the wait for a pooled connection, the `cause` in the log names the pool's state and its borrowers
  (`pool request: 5 of 5 connections in use, 0 idle, 0 being opened; held by <function> for 2.9s, …`, at most ten; `poolState`); no
  answer does: the request's answer and a run's stored error hold the code and the detail. A connection that proved wrong is
  destroyed, not returned to the pool. A COMMIT that loses its connection has an unknown outcome and is never repeated. `fn` must
  therefore be safe to run again.
- `DB.Read(ctx, func(q.DBTX) error)` is the form for a read outside a transaction on a request path (a handler, the
  facts of `GET /system/info`). It has the retry, the bound and the error mapping of `InTx`: a failover error repeats
  on a new connection until `retry.max_elapsed`, the connection that failed is destroyed, and the failure that
  outlasts the bound is `database_unavailable` (503). Other errors come back unchanged. `fn` runs on one pooled
  connection without a transaction (several statements do not share a snapshot; use `InTx` for that) and must read
  every row before it returns. Do not call `db.Main()` for a handler read: the raw pool has no retry, and a
  failover turned into a `500` that way (found by the drain and failover harness, [e2e.md](e2e.md)). `SystemFacts`,
  `ServerVersion` and `SchemaState` go through it; `Main()` stays for the job queue, the registry and the gauge
  scrape, which have their own loops. Tests: `TestRead` in
  [test/integration/postgres/read_test.go](../../test/integration/postgres/read_test.go) (terminated backends, the
  bound, the facts reads).
- `Ready(ctx)` is the `database` readiness check: `SELECT NOT pg_is_in_recovery()` on the control connection.
  `CheckSchema(ctx, version)` is the `schema` check (below) and reads on the control connection, all its statements on one
  acquired connection; `SchemaState`
  (GET /system/info) reads on the main pool through `Read`, so a request never needs the control connection.
  The deadline of a check bounds the wait for the control connection, not the statements: they run under
  `probeStatementBound` (10 s) on a context that keeps the values of the check's and not its end, because the driver closes
  a connection whose statement was cut and the control pool, one connection big, then waits for the cleanup of the closed one
  before it hands out another ([Q-HA-284](../spec/ha-and-helm.md#q-ha-284--a-readiness-probe-does-not-cut-its-statement-at-the-end-of-its-check)).
  Test: `TestR_OPS_001_AProbeWhoseDeadlineEndsDuringItsStatementKeepsTheControlConnection`.
  The statement context ends with the DB's life, though (`DB.life`, cancelled when `CloseContext` starts): the health checks run
  until the ops listener stops, after the pools close, so a probe that is stuck on a lock or a stalled connection would hold the
  control connection for up to 10 s past the close deadline and the stop would fail with "control pool (1 connection held)".
  Test: `TestR_HA_011_CloseContextEndsAProbeStatementThatIsStillRunning`.
  A close that cannot finish names the borrowers: the error of `CloseContext` reads `control pool (1 connection held) by
  cluster.(*changeLog).poll for 8.7s`, for every pool. The pool's tracer ([holders.go](../../internal/meta/postgres/holders.go),
  `AcquireTracer` and `ReleaseTracer` of `stmtTracer`) records each checked-out connection with the program counters of its acquirer
  (resolved only when the error is built, so an acquire costs one `runtime.Callers`) or the label a borrower gave with
  `postgres.WithHolder`; the readiness probes label themselves. A connection that came back closed (a statement cut by its
  context) has no borrower, but pgxpool counts it as acquired and keeps its place until the driver has cleaned it up (the cancel
  request on a new connection, the terminate message, the wait for the server to close; up to 15 s): the error names it as
  `1 closed connection still being cleaned up`, and a connection being opened as `1 connection under construction`. A cleanup that
  takes longer than 1 s is logged when the second passes and when it ends (`a closed database connection is still being cleaned
  up`, with `db_pool`), and a close that reaches its deadline with a pool still open is logged by the shutdown with the pool counts
  and the grouped goroutines, which show where the cleanup waits
  ([Q-ARCH-497](../spec/architecture.md#q-arch-497--a-closed-connection-that-holds-its-pool-is-named-and-logged-and-a-close-that-reaches-its-deadline-logs-the-goroutines)).
  Tests: `TestR_HA_011_AHeldConnectionIsNamedByItsBorrower`, `TestR_HA_011_AClosedConnectionIsNamedUntilItsCleanupEnds`.
  A connection the pool gives up on does not wait for that cleanup any more
  ([discard.go](../../internal/meta/postgres/discard.go),
  [Q-ARCH-498](../spec/architecture.md#q-arch-498--a-connection-the-pool-gives-up-on-gives-its-place-back-at-once-its-cancel-request-goes-out-on-its-own)).
  Every pool connection gets, in the pool's `BeforeConnect`, a dial function that tells its own dial from the later dials of the
  driver's cancel request, and an `AfterConnect` that stores that state in the connection's `CustomData`. When the pool destroys a
  connection that is closed, busy or inside a transaction, its `BeforeClose` (`discard`) ends the driver's cancel request (also one
  still dialing), closes the socket below TLS, and sends the cancel request again on a connection of its own, outside the pool and
  bounded by `database.connect_timeout`; the driver's cleanup then has nothing left to wait for and the place is free at once. An
  attempt of `InTx` or `Read` that takes a wrong connection out of the pool, and the lease manager with a lease connection it gives up on
  (`Destroy`), let it go the same way, so the server ends a cut transaction, and its row locks and advisory locks, when it reads the
  closed socket, not after the driver's cancel request
  ([Q-HA-582](../spec/ha-and-helm.md#q-ha-582--a-cut-transactions-socket-closes-before-its-caller-returns-so-the-server-ends-it-without-the-cancel-request)). A
  healthy idle connection (lifetime, idle time, the close of the pool) still closes with a terminate message. A connection that comes
  back closed is logged with its pool and the borrower whose statement was cut (`a database connection came back closed and is
  discarded`); one that `CloseContext` ended, a readiness probe's statement still running when the close began, is logged at `INFO` as
  `a statement still running when the database pools closed was ended`, so the warning keeps naming a statement cut while the pools
  were open ([Q-ARCH-503](../spec/architecture.md#q-arch-503--a-control-loop-stops-between-two-statements-and-a-healthy-stop-cuts-none)).
  `CloseContext` returns as soon as no open pool has a connection a borrower holds (the pool's acquired count less the
  closed connections being cleaned up): a discarded connection and one still being opened are not waited for, and the stop ends
  without an error
  ([Q-ARCH-499](../spec/architecture.md#q-arch-499--the-close-of-the-pools-waits-for-borrowers-only-not-for-the-drivers-own-work)).
  Tests: [stall_test.go](../../test/integration/postgres/stall_test.go) puts a proxy that stops forwarding between the pools and the
  stack's PostgreSQL (the stack itself is not touched) and requires the control pool's place back and a clean stop within the
  connect timeout; `TestR_ARCH_019_TheCancelRequestOfADiscardedConnectionLeavesThePool` and
  `TestR_ARCH_024_AClosePhaseDoesNotWaitForTheDriversOwnWork` hold the parts; with every new connection held,
  `TestR_ARCH_024_ACutTransactionLetsItsRowsGoWithoutItsCancelRequest` requires a cut transaction's row free and
  `TestR_HA_006_ALeaseWhoseConnectionIsGivenUpOnIsFreeWithoutItsCancelRequest` a lost lease's lock taken by another session within 0.75 s.
  `Ready` returns `ErrStandby` for a server in recovery and destroys that connection (the control pool holds one, so
  the next check connects again and finds the new primary); `Read` destroys the connection when `fn` panics;
  `classify` treats a failed TLS verification of the server (`x509` and `tls.CertificateVerificationError` inside the
  `ConnectError`) as `retryNo`, not as an outage; `IsOutage(err)` is `IsUnavailable` or `ErrStandby`, the
  errors that get the outage grace of the readiness checks (below). `CheckBinaryVersion(v)` reports whether the
  binary's version is `major.minor.patch` or `dev`; `postgresComponent` logs an ERROR at start for a version that is
  not (`checkBinaryVersion`, [version_check.go](../../internal/app/version_check.go)). `Stats()` feeds the pool metrics.

## Connection budget

`postgres.ConnectionBudget(cfg, webMax, workerMax, superuserReserved)` is the formula of R-HA-016. The migration
runner compares it with `max_connections` when `database.preflight.expected_*_replicas` are set (`enforce` fails,
`warn` logs). The backup share is a constant of 4 until `backup.database.parallel` exists.

## Statement plans and JIT

PostgreSQL compiles a plan whose cost passes `jit_above_cost` (100,000, the default) before it runs it: 20 to 30 ms on an idle
server, hundreds of milliseconds on a loaded one, whatever the statement then reads. The planner takes a table that was never
analyzed and is empty for ten pages and a recursive query's work table for ten times its start, so a statement that joins many
such estimates is costed past the threshold on a new installation and in every integration stack, while it reads a few rows.
`TestNoStatementIsCompiledOnAnEmptyInstallation` ([jit_test.go](../../test/integration/postgres/jit_test.go), integration area
`postgres`) plans every statement of the generated code in [q](../../internal/meta/postgres/q) as a generic plan on a freshly
migrated database, a hundred to a round trip, and fails on each that would be compiled; hand-written SQL is not read. A statement it names is rewritten so its
estimate follows what it reads: a recursion that starts from the rows the statement is about, one grouping instead of a subquery
per column, a one-row view that says so ([Q-HA-574](../spec/ha-and-helm.md#q-ha-574--no-statement-is-costed-past-jit_above_cost-on-an-empty-installation),
[Q-HA-566](../spec/ha-and-helm.md#q-ha-566--the-rank-terms-of-the-malware-scanning-are-one-row-so-no-statement-that-joins-them-is-compiled)).

## Migrations

Files: `internal/meta/postgres/migrations/NNNNN_<name>.sql`, embedded. Numbers run 1..N without a gap. Until the first
stable release there is no backward compatibility ([Q-ARCH-340](../spec/architecture.md#q-arch-340--no-backward-compatibility-until-the-first-stable-release), `CLAUDE.md`): a step
may drop, rename or tighten anything, and nothing has to keep the previous release working against the new schema. A migration file
on `main` is still never edited, renamed or removed: installations upgrade, and the runner refuses a database that applied another
version of a file ([How to fix a migration that is on `main`](#how-to-fix-a-migration-that-is-on-main)). The
expand/contract rules of the files are switched off for that (`EnforceMigrationPhases = false` in
[steps.go](../../internal/meta/postgres/steps.go); how to switch them on: [Switched off until the first stable release](releasing.md#switched-off-until-the-first-stable-release)), and so is the
CI check that no migration on `main` changes (the job `compat`). A file may start with header comments, each of them optional
while the rules are off:

```sql
-- quader:phase contract          (or expand; at most one; a file without it is an expand step)
-- quader:no-transaction          (one statement, e.g. CREATE INDEX CONCURRENTLY; must be idempotent)
-- quader:requires-app >= 0.4.0   (contract only, required there)
-- quader:requires-background <name>   (contract only, optional, once per background migration it depends on)
```

`ParseSteps` (unit-tested in [steps_test.go](../../internal/meta/postgres/steps_test.go)) applies the switch. In both modes it
rejects an unknown or a second phase, a contract step without `requires-app`, `requires-app` or `requires-background` on a
step that is not `-- quader:phase contract`, a `requires-background` that names no single migration or names one twice,
an unknown `quader:` header, a `no-transaction` file with more than one statement and a file without a statement. With the rules
on it also rejects a file without a phase header and `DROP`, `RENAME` or `SET NOT NULL` in an expand file, and
`RequiredSchema()` is the newest expand step; with them off, a file without a phase header is an expand step, the statements
are not looked at by phase, and `RequiredSchema()` is the highest embedded number, so a replica serves only once every
migration of its binary is applied. `TestParseSteps` runs the strict rules and `TestParseStepsRelaxed` the relaxed ones,
whatever the switch says, so neither rots. A contract step is opt-in while the rules are off: the runner refuses it while a
live replica runs a release below its `requires-app` (the contract guard), and once applied it raises `compat_floor`.

### How to add a migration

1. Create the next number and append its checksum to
   [migration-checksums.txt](../../internal/meta/postgres/testdata/migration-checksums.txt):
   `go test ./internal/meta/postgres -run TestR_ARCH_026_AMigrationOnMainIsNeverEdited -append-migration-checksums`. A header is
   needed only for `no-transaction` or a contract step. Unqualified names: the runner sets `search_path`.
2. New table: register its export class in the owning package (`tables.Register`); a `bigint` revision column
   (`rev_seq`, `revision`, `epoch`, `*_version`) needs `meta.RegisterRevisionColumn`. The integration tests
   `TestTableRegistry` and `TestRevisionColumns` fail otherwise. A table with an `ON DELETE CASCADE` key to `repositories`
   also runs the integration area `conventions`: its `TestR_REPO_067_EveryTableThatReferencesARepositoryIsPurgedOrKeptByADecision`
   holds every such table as content
   (deleted by `upstream_repository_purge`, which the migration then replaces with the added delete), as configuration (kept), or
   as rows that cascade from the `package_versions` or `items` the purge deletes as well (`withContent`, Q-STOR-553).
   Every migration runs the integration area `postgres` as well, which holds the schema's conventions (export classes, revision
   columns, blob references, the steps' headers): a `bigint` column that only copies another row's counter or holds a number from
   outside gets a name the revision-column rule does not claim, not a registration.
3. A table with a blob reference: column `blob_sha256`, FK to `blobs`, index, both triggers
   (`TestBlobReferenceRules`).
4. Backfills are background data migrations (R-HA-022), not migration steps
   ([below](#background-data-migrations)); until the first stable release none exists for rows an older release stored
   ([CLAUDE.md](../../CLAUDE.md)). The one exception is the fill of folded text, which `quader migrate` runs after its steps (rule 8).
5. A step may drop, rename or tighten what it needs; nothing has to stay for the previous release. Mark it
   `-- quader:phase contract` with `requires-app` only when the runner shall refuse it while older replicas are live.
   A contract step that removes what a background data migration converts names it with `requires-background <name>`; the
   guard refuses the step until the migration has succeeded ([Background data migrations](#background-data-migrations), Q-HA-115).
6. Static queries for the new tables go to `queries/*.sql`, then `make generate`.
   A test that injects a migration of its own names it with `nextStep(n, name)`
   ([env_test.go](../../test/integration/postgres/env_test.go)), which numbers the file after the embedded ones, so
   it needs no edit when a milestone adds migrations.
7. `quader migrate up` checks the migrated schema against the table registry of its own binary
   (`postgres.VerifyTableRegistry`, exit 3 naming the table); [cmd/quader/registry.go](../../cmd/quader/registry.go)
   links every package that owns tables. A new owning package is added there.
8. **Case is folded in Go, never in SQL** ([ha-and-helm.md](../spec/ha-and-helm.md) Q-HA-511). A column a search compares in any
   case, or a text vector, holds text folded by [textfold](../../internal/textfold/textfold.go) (`Fold`, or `WordText` for a
   vector's words), written by the row's writer; the query folds its question the same way. A filter over a column that is not
   stored folded takes `textfold.Pattern` with `~`; a text above 1,024 code points gives the pattern that matches nothing (Q-API-640), so
   it is used to find rows, never negated to leave rows out. No `lower()`, `upper()`, `ILIKE`, `~*`, letter class or `jsonb_to_tsvector`
   in a query or a new migration: `TestRealTree` names it (R-HA-013). A question of a vector is `prefix_tsquery(…)` of
   `textfold.PrefixQuery` (migration 00287), never a cast to `tsquery` and never `to_tsquery` itself: the parser cuts a word such as
   `1e5x` into `1e5` and `x` in the vector, only the same parser cuts the question alike, and `prefix_tsquery` marks the last part
   alone as a prefix (ADR-619, Q-NPM-124, named by the same test). It costs about 18 µs a call, so a statement reads it once (a scalar
   subquery, a materialized CTE, a plan made for its text) unless that cost is what keeps a generic plan on the vector's index
   (`AnsibleDocsCandidates`). No `LIKE` pattern is put together in a statement either (`LIKE $1 || '/%'`): compare with `starts_with`, or pass
   a pattern `textfold` escaped (Q-HA-1100, named by the same test). A folded column a step adds starts empty; its fill goes into
   `textFolds` of [text_folds.go](../../internal/app/text_folds.go), which `quader migrate` runs after the steps on every run.
9. **A number of a format's settings is cast only behind a test of its text**, so that one repository's row cannot fail a statement over
   all of them: `CASE WHEN (r.config -> 'oci' ->> 'x') ~ '^[0-9]{1,4}$' THEN (r.config -> 'oci' ->> 'x')::int END`, and NULL is "not
   set". `TestRealTree` names a cast without it (R-ARCH-008,
   [Q-ARCH-1563](../spec/architecture.md#q-arch-1563--a-number-of-a-formats-settings-is-cast-only-behind-a-test-of-its-text)).
9. **Foreign text is made storable before its write** ([architecture.md](../spec/architecture.md) Q-ARCH-1564): U+0000, bytes that are no
   UTF-8 and, in `jsonb`, half a surrogate pair or a number outside `numeric` fail the whole statement. The writer takes
   [storedtext](../../internal/storedtext/storedtext.go): `Cut` for a text with a bound, `Clean` without one, `JSON` for a document, which
   writes `null` for such a number; `Text` and `Storable` where a changed text would be a false one, to refuse the value. What is read out of a package is cleaned at the statement that
   writes it, once for a publish and a remote's fill (Q-ARCH-1596), and so is a request's `User-Agent` (Q-ARCH-1710). A length CHECK on such a column gets the same bound in Go.
   A run or a batch over rows of several owners sets aside the one row `postgres.IsDataError` names and goes on (`store.Refused` of the
   signatures, `writePart` of [the usage buffer](../../internal/limits/usage/buffer.go)). No check finds a write that skips this (H-4805).

### How to fix a migration that is on `main`

Fix it forward with a new file of the next number; never edit, rename or remove the file on `main`. A database that applied the
file refuses an edited one (`verifyApplied`: `migration <name>.sql was changed after this database applied it (checksum mismatch)`,
exit status 1, nothing applied), so the migration Job fails and `helm upgrade` stops before the Deployments change. That happened
on 2026-12-03: `00094_clamav.sql` had been edited in place, and the owner's installation could not upgrade from 0.191.6 until the
file was restored and `00181_clamav_cld.sql` made the change.

`TestR_ARCH_026_AMigrationOnMainIsNeverEdited` ([checksums_test.go](../../internal/meta/postgres/checksums_test.go), a unit test)
holds the rule: it compares every embedded file with the checksum listed in
[migration-checksums.txt](../../internal/meta/postgres/testdata/migration-checksums.txt) and fails on an edited, renamed, removed
or unlisted file. The list is only appended to (`-append-migration-checksums`); a rewritten line shows in the diff. The CI checks
of the job `compat`, which compare the files with a release and with the history of `main`, stay switched off until the first
stable release ([Q-ARCH-340](../spec/architecture.md#q-arch-340--no-backward-compatibility-until-the-first-stable-release)).

`sqlc` reads the migration files as its schema. `job_state` is created inside a `DO` block on purpose: sqlc
then maps it to a Go string instead of generating enum helpers that import `database/sql/driver` (forbidden,
R-ARCH-026).

### Runner (`postgres.Migrate`, `quader migrate up`)

Preflight, schema creation if missing, `pg_try_advisory_lock(3, 0)` polled for up to `migrate.advisory_lock_wait`
(the timeout names the holder from `pg_stat_activity`), refusal of a half-restored database (exit 3), checksum
check, plan (out-of-order steps fail), contract guard (exit 3 when a live replica is below `requires-app`;
live means a `replica.heartbeat_at` within `system.heartbeat_stale_after`; also exit 3 while a background migration the step
names in `requires-background` has not succeeded), then per step one transaction:
`SET LOCAL lock_timeout`, the file as one argument-less `Exec`, the `schema_migration` row, `schema_state`.
Lock timeouts (55P03) retry `migrate.ddl_lock_retries` times. Exit codes: 0, 1 error, 2 usage, 3 refusal.
`quader migrate status` takes no lock. Output: JSON log on stderr, JSON summary on stdout.

### The migration report (`postgres.Report`, `quader migrate status`, `GET /api/v1/system/migrations`)

`postgres.Report(ctx, db, opts)` ([migrate.go](../../internal/meta/postgres/migrate.go)) reads `schema_state`, the applied
steps, the steps the binary embeds that are not applied (each with `requiresApp` and `requiresBackground`, what the guard
checks), the background migrations of `MigrateOptions.Background` with their states, and the gate's verdict. It reads only and
takes no lock, through any `q.DBTX`: `quader migrate status` (`postgres.Status`) runs it on its session connection as the schema
owner, and the `api` role runs it on its pool as the runtime role for `GET /api/v1/system/migrations` (`migrationReport` in
[migration_report.go](../../internal/app/migration_report.go); the runtime role reads `schema_migration` and `schema_state`,
R-HA-018). One code answers both, so the endpoint and the command cannot disagree (R-HA-018, R-HA-020, R-HA-021 step 4).
The endpoint leaves out `servable` and `verdict`: a replica that answers passed the gate.

### Background data migrations

A backfill runs as the job kind `data_migration_<name>` on a worker (R-HA-022). R-HA-022's table `background_migration` and its
pause and resume operations are not built; until they are, a migration is declared by the package that runs it as a
`postgres.BackgroundMigration` ([background.go](../../internal/meta/postgres/background.go)): its name, the release that
introduced it and the `system_state` key that records its completion (Q-HA-114). `postgres.ReadBackground` derives the state:

| Records | State |
|---|---|
| the completion key exists | `succeeded` |
| the newest job of the kind is `running` or `cancelling` | `running` |
| the newest job is `failed` | `failed` |
| no job, a `queued` one, a `cancelled` one, or a run that ended without the key (it waited for older replicas) | `pending` |

`processed` and `estimatedTotal` are the newest job's progress (an estimate of 0 is none); a completed migration's count can come
from its completion record (`BackgroundMigration.Processed`), which outlives the job rows. `startedAt` is the first start of
any run of the kind (`BackgroundMigrationJob` in [migration.sql](../../internal/meta/postgres/queries/migration.sql)).

`app.BackgroundMigrations()` ([migration_report.go](../../internal/app/migration_report.go)) lists the declarations of the binary;
`quader migrate` passes them to the guard and the report, the `api` role to the report. It holds none: until the first stable release
no data migration path exists for rows an older release stored ([CLAUDE.md](../../CLAUDE.md), Q-ARCH-341); the last one, the fill of
the versions' sort keys, went on 2026-12-09. The mechanism stays for the first stable release. How to add one:

1. Run it as a job kind `data_migration_<name>` that records its completion in a `system_state` key, and start it only once every
   live replica runs its release (`postgres.ReplicasUpTo`), or, when a row of the old shape is recognizable in the data (a column
   that is NULL), record the completion only after a pass that finds no such row and queue the next run otherwise. Its pacing keys
   (`jobs.background_migrations.batch_size`, `pause_between_batches`, R-HA-022) come with it.
2. Declare it next to the job (`Name`, `Release`, `DoneKey`, optionally `Processed`) and add it to `app.BackgroundMigrations()`.
   `TestBackgroundMigrations` ([migration_report_test.go](../../internal/app/migration_report_test.go)) checks that the
   declarations are valid and that every `requires-background` of the embedded steps names one of them.
3. The contract step that removes the old form, one minor later, carries `-- quader:requires-background <name>`.

The runner also writes `audit.retention_days` into `audit_policy` (when it differs) and calls `audit_maintain_partitions()` after the
steps, also when none was pending (`MigrateOptions.AuditRetentionDays`, [audit.go](../../internal/meta/postgres/audit.go); Q-OPS-39,
[audit.md](audit.md)). `quader migrate` passes the configured value; a caller that leaves the option nil (a test with steps of its own) leaves
the row alone.

Last, still under the migration lock and on the same connection, the runner calls `MigrateOptions.Declared` with a
`MigrationSession` ([migrate_session.go](../../internal/meta/postgres/migrate_session.go)), also when no step was pending:
`quader migrate` passes `app.DeclaredState`, which applies the role bindings of `authz.role_bindings` in one transaction
(R-AUTHZ-010, [authorization.md](authorization.md#role-bindings-from-the-configuration)), then ends the sessions and synchronized
memberships of a login provider `auth.oidc.providers` no longer lists (R-AUTH-009), then the CI issuers and the rest. Its error fails the run with exit
status 1; nil skips it.

The run gives `database.backup_role` its grants after the steps (`grantBackupRole`,
[backup_grants.go](../../internal/meta/postgres/backup_grants.go), R-BAK-015), and `quader backup create` checks them at start; the
restore mode of the runner is `OpenRestoreSession` ([migrate_restore.go](../../internal/meta/postgres/migrate_restore.go)).
The CI checks of the migration files, against the latest release and against the history of `main`, are in place and
switched off until the first stable release with the job `compat` ([Compatibility](releasing.md#compatibility), Q-ARCH-340);
`make compat-check` runs them by hand.

### Privileges of the runtime role

Migration 00001 grants `quader_app` (when that role exists) SELECT, INSERT, UPDATE, DELETE on every later table.
Migration 00005 revokes INSERT, UPDATE, DELETE, TRUNCATE on `schema_migration` and `schema_state` again, so a SQL
injection cannot raise `applied` or lower `compat_floor`. Migration 00006 does the same for the audit trail: the
runtime role keeps INSERT and SELECT on `audit_event`, SELECT on `audit_policy` and EXECUTE on
`audit_maintain_partitions()`, and holds nothing on the partitions (Q-OPS-4, R-OPS-015). `system_state` stays writable on purpose: the runtime sets
`deletions_paused_at` and later keys of its own (restore markers are written by restore and migrate). The runtime
preflight (`checkBookkeeping`) refuses a login that can write the bookkeeping once step 5 is applied (a later GRANT
or a restored dump re-opened it), unless it owns the tables or is a superuser. The integration test creates the
cluster-wide role `quader_app` and never drops it.

TLS: `database.ssl_mode: require` without `ssl_root_cert_file` needs `allow_insecure` (it encrypts but accepts any
certificate); `verify-ca` without a CA file is refused (`config.Database.TLSProblem`, used by the load and by
`Open`); `ssl_cert_file` and `ssl_key_file` are set together.

The TLS files are read again for every new connection (R-HA-015, R-ARCH-035), by `dbTLS` in
[connect.go](../../internal/meta/postgres/connect.go): the connection string names no `sslrootcert`, `sslcert` or
`sslkey` (pgx would read them once, at parse time), and `BeforeConnect` re-reads the files through a
`tlsfiles.Reloader` and sets the material on the connection's own TLS configuration and on each fallback of a host
list. `verify-full` is crypto/tls's verification (chain and host name) against the CA pool read for this connection;
`verify-ca` and `require` with a CA file verify the chain against that pool in `VerifyConnection`; the client pair is
presented through `GetClientCertificate`. A file that does not load at `Open` is a configuration error; a file that
breaks later keeps the last good material, is logged and counted (`quader_tls_reload_errors_total{kind="database"}`).
Every pool of a `DB` shares one `dbTLS`; `postgres.WithTLSMetrics` passes the families, see [tls.md](tls.md).

### Compatibility gate

`postgres.Gate(SchemaState, RequiredSchema(), version)`: serves iff `applied >= requiredSchema` and
`compat_floor <= version`; `ErrSchemaBehind` means wait not ready, `*FloorError` means exit with
`schema requires Quader >= <floor>`. The version `dev` passes every floor.

## Access-core tables (M1)

Migrations 00006 to 00012 create every table of milestone M1 at once (00013 adds the revision columns of the identity resources), so the work packages of M1 start from one
schema and their foreign keys resolve. The migrations hold no queries: each work package adds its own
`queries/*.sql`. The columns are the specification's sketches; where the migration differs, a decision (Q-ID) on the
owning spec page says why. Every table is registered in [tables_m1.go](../../internal/meta/postgres/tables_m1.go)
(export class, `CycleBreak`, revision columns). The package that owns a table takes the registration over and deletes
the line there in the same change. The tables of the sealed-secret registry (`internal/secrets`) and the change areas
of `internal/cluster` are not registered by this file.

Rules that hold for all of them:

- **Keys.** Identifiers of identity, authorization and endpoint objects are `uuid` (UUIDv7 from the application, no
  default). Repositories keep their `bigint` identity. A secret is never a column: tokens, sessions, flows and the
  CSRF value are `sha256 bytea` with a `CHECK (octet_length(...) = 32)`.
- **Change areas.** `00007` seeds the `cluster_epoch` row of `auth`, `00010` the row of `repo_config`, `00011` the row
  of `authz`. The Go side (`cluster.RegisterArea`, owner and payload version) is the owning package's. A write that
  changes an input of the credential caches notifies `auth`; a write that changes an input of the grant index
  notifies `authz` or `repo_config`; exposure rules notify `authz` (R-EP-012).
- **Integrity in the database** (Q-AUTH-16). SQLSTATE `AI001` comes from `principal_builtin_guard` (the built-in rows
  `anonymous` and `authenticated`, ids `00000000-0000-0000-0000-000000000001` and `...0002`, cannot be changed or
  deleted) and from `principal_kind_guard` (a membership, token, session, role binding or subtype row names a
  principal of the wrong kind). The API validates first and answers with the specified 4xx; `AI001` means a writer
  skipped that check.
- **Revision columns** (R-API-012): `repositories.config_version`, `repositories.serving_version` (no ETag, 00387), `authz_policy.version`,
  `endpoint_exposure_rule.revision`, `user_preferences.revision`. Update with
  `SET revision = revision + 1 ... WHERE key = $1 AND ($2::bigint IS NULL OR revision = $2)`.
- **sqlc types.** `timestamptz` generates `pgtype.Timestamptz`, `uuid` `pgtype.UUID`, `inet` `*netip.Addr`, `interval`
  `pgtype.Interval`, `jsonb` `[]byte`. Packages above the infra layer may not import the driver types
  (R-ARCH-002): a store in `internal/meta/postgres` converts, or `sqlc.yaml` gets an `overrides` entry for the column
  (see `blob_gc_queue.enqueued_at`).
- **Cleanup tasks** delete by the indexes the migrations create for them (`*_expires`, `ui_session_ended`,
  `api_token_revoked`, `api_idempotency_keys_expiry`).

| Migration | Area (work package) | Tables |
|---|---|---|
| [00006_audit](../../internal/meta/postgres/migrations/00006_audit.sql) | audit (WP1.7) | `audit_event`, `audit_policy`, `revocation_outbox` |
| [00007_identity](../../internal/meta/postgres/migrations/00007_identity.sql) | identity (WP1.2) | `principal`, `app_user`, `user_group`, `group_membership`, `service_account`, `api_token`, `auth_settings` |
| [00008_login](../../internal/meta/postgres/migrations/00008_login.sql) | login (WP1.1) | `user_identity`, `ui_session`, `oidc_login_flow` (dropped by 00186), `cli_login`, `auth_lockout` |
| [00009_api](../../internal/meta/postgres/migrations/00009_api.sql) | api (WP1.6) | `api_idempotency_keys`, `user_preferences`, `secret_key_canary`; `job.ran_by` and two job indexes |
| [00010_repositories](../../internal/meta/postgres/migrations/00010_repositories.sql) | repository (WP1.4) | columns of `repositories` |
| [00011_authz](../../internal/meta/postgres/migrations/00011_authz.sql) | authz (WP1.3) | `authz_policy`, `authz_policy_selector`, `authz_policy_pattern`, `authz_policy_entry`, `authz_role_binding` |
| [00012_endpoints](../../internal/meta/postgres/migrations/00012_endpoints.sql) | endpoints (WP1.9) | `endpoint_exposure_rule` |
| [00013_identity_revisions](../../internal/meta/postgres/migrations/00013_identity_revisions.sql) | identity (Q-AUTH-50) | `principal.revision` and `auth_settings.revision` (registered revision columns, R-BAK-022) and the triggers that bump a principal's revision when a member of its representation changes |

Files (WP1.5) need no migration: `items`, `item_properties`, `item_download_stats`, `blobs` and the usage counters
of 00002 and 00003 carry R-STOR-007, R-STOR-012, R-STOR-013, R-STOR-016 and R-STOR-018. Jobs (R-OPS-019, R-OPS-020)
are the `job` table of 00004: `created_by` is the starter, `created_at` the enqueue time, `locked_by` the replica.

### 00006 · Audit and revocation journal (WP1.7)

| Table | Purpose | Key columns other areas reference | Class |
|---|---|---|---|
| `audit_event` | Audit events (R-OPS-015, R-OPS-016), range-partitioned by month (UTC) on `occurred_at`; append-only for the runtime role | `PRIMARY KEY (occurred_at, id)`; `id` is the event's UUIDv7 and the `id` of its `revocation_outbox` row; `action`, `category`, `outcome`, `actor_type`, `actor_id`, `token_id`, `repository`, `resource_type`, `resource_id`, `trace_id`, `details jsonb`. No foreign keys: an event outlives what it names | data |
| `audit_policy` | One row (`id = 1`): `retention_days`, owner-written, seeded with 365 | `retention_days` | data |
| `revocation_outbox` | The revocation journal (R-HA-054): written in the transaction of the change, shipped and deleted by a worker job | `id` (= event id), `at` (= `occurred_at`), `event`, `entry jsonb` | data |
| `audit_read_mark` (00179) | The open window of a read of the trail: a claim inserts or takes over an ended one and writes `audit.read` in its transaction (R-OPS-017, Q-OPS-474) | `key` (SHA-256 of the principal and the query), `until` | transient |

Functions (owner-run `SECURITY DEFINER`, fixed `search_path` set by the migration): `audit_maintain_partitions()`
creates the partitions of the current and the next three months and drops those past `retention_days`, serialised
on the `audit_policy` row, `lock_timeout` 2 s, skipping a partition it cannot lock; the runtime role may execute
it. `audit_create_partitions(range_from, range_to)` is the restore's companion and owner-only.
`audit_attach_partition(instant)` is their shared helper. Partitions are named `audit_event_YYYYMM`, built
standalone and attached (`SHARE UPDATE EXCLUSIVE` on the parent only). The migration creates the first four
partitions; replicas (at start and every hour) and the `audit-retention` task keep them ahead (Q-OPS-38). There is no
default partition: a row outside every partition is refused. Tests:
[m1_test.go](../../test/integration/postgres/m1_test.go) (partitions, privileges, retention, the lock timeout under a
long reader).

### 00007 · Identity (WP1.2)

| Table | Purpose | Key columns other areas reference | Class |
|---|---|---|---|
| `principal` | Every principal kind in one table (R-AUTH-016): `user`, `group`, `service_account`, `anonymous`, `ci_mapping`, `bastion` | `id uuid`, `kind`, `name` (`UNIQUE (kind, name)`), `status`; the built-in row of `anonymous` is seeded, the row and the kind `authenticated` went with 00075 (a trigger refuses any grant, role, membership or owner record that names `anonymous`, `AI009`). Every other table that names a principal references `principal (id)` | data (`CycleBreak created_by`) |
| `app_user` | The user record | `principal_id` (PK, kind `user`), `origin`, `is_break_glass` (at most one true), `external` (the user's own flag, R-AUTH-044, 00074), `display_fold` and `list_key` (00349), `scim_external_id`, `last_interactive_auth_at`, `disabled_reason` | data |
| `user_group` | The group record | `principal_id` (PK, kind `group`), `auto_join`, `sync_detached` (set by the replay of a rename, cleared by `PATCH` with `false`; migration 00052), `members_external` (marks every member external, R-AUTH-044, 00166), `origin` | data |
| `group_membership` | Memberships with a source | `(group_id, member_id, source)`; member is a user or a service account; source `manual`, `auto`, `scim` or `oidc:<providerId>` | data |
| `service_account` | The service account record | `principal_id` (PK, kind `service_account`) | data |
| `api_token` | PAT, SAT and CIT; only `secret_sha256` is stored (R-AUTH-023) | `id`, `type`, `secret_sha256` (unique, 32 bytes), `principal_id`, `scope jsonb`, `expires_at`, `revoked_at`, `revocation_reason`, `rotated_from` and `derived_from` (plain uuid, Q-AUTH-15), `rejection_logged_at`, `expiry_notified_at`, `ci_context` | data |
| `auth_settings` | The runtime authentication settings, one seeded row (R-AUTH-040); NULL means the YAML value | `pat_*_ttl`, `sat_*_ttl`, `expiry_notice` | data |
| `visibility_settings` | The installation's default visibility level and its restricted levels, one seeded row (R-API-056, 00073; R-AUTHZ-037, 00077) | `default_level`, `restricted_levels` (never holding the default: a check constraint), `version` (the ETag of `PATCH /settings/visibility`) | data |
| `registry_presets` | The installation's registry presets, one seeded row (R-REPO-076, 00091) | `presets jsonb` (the list as the API answers it, validated by `internal/repository`; no credential), `version` (the ETag of `PUT /settings/registry-presets`, a registered revision column), `updated_by` | data |

`service_account_owner` (P1) and `scim` columns beyond `scim_external_id` come with their requirements.

### 00008 · Login state (WP1.1)

| Table | Purpose | Key columns other areas reference | Class |
|---|---|---|---|
| `user_identity` | The (issuer, subject) link of an OIDC user; a NULL `subject` is a pending link | `user_id` (to `app_user`; never the local administrator, `AI013`), `provider_id`, `issuer`, `subject`, `UNIQUE (issuer, subject)`, `UNIQUE (user_id, provider_id)` | data |
| `ui_session` | Server-side UI sessions with the SHA-256 of the cookie secret and of the CSRF value | `id`, `secret_sha256`, `principal_id` (kind `user`), `authenticated_at`, `last_seen_at`, `idle_timeout`, `absolute_expires_at`, `ended_at`, `end_reason`, `break_glass_key` (00210: the declared security key a local administrator session was opened with, NULL for the password alone and for every other session) | transient |
| `cli_login` | Command-line logins (R-AUTH-034, R-AUTH-036; P1, created with the login state, Q-AUTH-17) | `id`, `public_id_sha256`, `poll_secret_sha256`, `status`, `decided_by`, `expires_at` | transient |
| `auth_lockout` | The local administrator lockout, the only limiter counted in PostgreSQL (R-AUTH-038); one row `account_key = 'break-glass'` | `failures`, `window_started_at`, `locked_until` | data |
| `break_glass_password` (00178) | The local administrator's passwords the replicas mounted, as HMAC-SHA-256 under the sealed key of `break_glass_fingerprint_key`; the highest `generation` is the newest; `ui_session.break_glass_generation` names a session's (Q-AUTH-610) | `generation`, `fingerprint` (unique), `first_seen_at` | data |
| `break_glass_challenge_used` (00210) | The security-key challenges a local administrator sign-in has used, by SHA-256, claimed in one statement before the password is verified, so an assertion is accepted once on whichever replica (R-AUTH-048, Q-AUTH-618); the claim deletes the expired rows, so the table holds at most two minutes of challenges | `challenge_sha256`, `expires_at` | transient |
| `break_glass_key_counter` (00377) | The highest signature counter each of the local administrator's security keys has reported, so a key that exists twice shows (R-AUTH-048, Q-AUTH-20124) | `credential_id`, `sign_count` | data |

Provider configuration, the local administrator's password and security keys, and the other limiters (credential failures, flow starts, wrong
device codes) have no table: the first three are YAML and mounted files (R-AUTH-004, R-AUTH-014, R-AUTH-048), the limiters are
counters in Valkey with per-replica fallback buckets (R-AUTH-038, Q-AUTH-11).

### 00009 · Management API conventions (WP1.6)

| Table | Purpose | Key columns other areas reference | Class |
|---|---|---|---|
| `api_idempotency_keys` | The stored outcome of an idempotent create (R-API-014), inserted in the transaction of the change | `(principal_id, idem_key)`, `method`, `route`, `request_sha256`, `response_*`, `secret_issued_id`, `expires_at` | transient |
| `user_preferences` | UI preferences of a user (R-API-021) | `user_id` (to `app_user`), `revision` (ETag, registered) | data |
| `secret_key_canary` | The known text sealed under each key ID, for the key-ring status (R-API-049); when the key became active, and the time of the newest journal entry it signed (00350) | `key_id`, `ciphertext`, `activated_at`, `journal_signed_until` | data |

Beyond the tables, 00009 adds to `job` the column `ran_by` (uuid, no foreign key: the replica row may be pruned) and the
indexes `job_created (created_at, id)` and `job_kind_created (kind, created_at, id)`. `ClaimJobs` copies `locked_by` into
`ran_by`, so a finished job still says which replica ran it (Q-OPS-46); the job list sorts by the two indexes
(R-API-010). Each replica seeds the `secret_key_canary` row of every key ID of its ring at start-up and opens the rows of
the IDs it holds (`verifyKeyRingCanaries`, Q-ARCH-39). The query file is
[api.sql](../../internal/meta/postgres/queries/api.sql); the one statement that cannot be fixed SQL, the count of sealed
values per key ID over the registered columns, is in [listq](../../internal/meta/postgres/listq/sealed.go), the confined
builder the architecture test allows to assemble SQL text.

### 00010 · Repositories (WP1.4)

Columns added to `repositories`: `lifecycle` (`active`, `deleting`), `config_version` (ETag, registered),
`created_by`, `updated_by` (plain uuid), `last_activity_at`, and the constraint `repositories_key_dots`. The row of the
change area `repo_config` is seeded. `claims_version` is added by 00015 (M2) and `project_id` by 00019 (projects, Q-REPO-11). The authorization
settings of a repository (`cacheFillAction`, `packageOwnership`, `hideExistence`) stay in
`config` (R-REPO-004); its visibility levels are the columns `visibility_artifacts` and `visibility_wiki`, and a project's the column
`project.visibility` (00073): the wiki never above the artifacts is a check constraint, the artifacts never above the project is a
deferred constraint trigger that raises `AI008` at commit (R-AUTHZ-033).

[00165_key_collation](../../internal/meta/postgres/migrations/00165_key_collation.sql) declares `repositories.key` and `project.key`
`COLLATE "C"`, so their unique indexes and every `ORDER BY` of a key follow the bytes, not the database's locale. A trigger naming a column in
`UPDATE OF` blocks the change of its type, so the step drops `project_key_fixed` and `repositories_upstream_fixed` and creates them again.
Every other operand that meets a key is a parameter, a literal or the other key, so no statement mixes two collations.
Since Q-HA-510 the database itself orders by bytes, so these declarations change nothing and stay; a new column needs no collation of
its own. `lower()`, `ILIKE` and the text search parser fold only ASCII letters under `C`.

### 00011 · Authorization (WP1.3)

| Table | Purpose | Key columns other areas reference | Class |
|---|---|---|---|
| `authz_policy` | A permission policy (R-AUTHZ-021) | `id`, `name` (unique), `resource_type`, `version` (ETag, registered) | data |
| `authz_policy_selector` | Repository selectors (R-AUTHZ-004) | `(policy_id, ordinal)`, `kind` (`key`, `pattern`, `class`), `repository_id` (to `repositories`, cascade), `key_pattern`, `repo_class`, `format` | data |
| `authz_policy_pattern` | Package-name and path patterns (R-AUTHZ-005) | `(policy_id, dimension, mode, pattern)` | data |
| `authz_policy_entry` | Grants: a principal and its expanded actions | `(policy_id, principal_id)`, `actions text[]` of the six actions | data |
| `authz_role_binding` | A system role bound to a user, group or service account (R-AUTHZ-022) | `(role, principal_id)`, `granted_by`, `source`, `declared_name` (the name `authz.role_bindings` declared, set exactly for `source = 'configuration'`; R-AUTHZ-010, 00169) | data |

There is no epoch table: the authorization epoch is the `authz` row of `cluster_epoch`. The role `admin` of the
local administrator has no row (R-AUTH-014).

### 00012 · Endpoint exposure (WP1.9)

| Table | Purpose | Key columns other areas reference | Class |
|---|---|---|---|
| `endpoint_exposure_rule` | Exposure rules of an endpoint (R-EP-012); the endpoints themselves are configuration | `id`, `UNIQUE (endpoint, name)`, `repo_id` (to `repositories`, cascade), `enabled`, `packages`, `paths`, `versions`, `prereleases`, `dist_tags`, `revision` (ETag, registered) | data |

## M2 tables

Migrations 00014 to 00016 create every table of milestone M2 at once, before any query that uses them, so that
the generated `q/models.go` changes in one place and the later work packages add `queries/<area>.sql` only
(Q-ARCH-190). All three are `-- quader:phase expand` files without a backfill, a `no-transaction` header or a
`requires-app`: a v0.3.x replica never reads the new tables and keeps serving against them, and the M2 binary's
`RequiredSchema()` is 16. Every table is registered as data in
[tables_m2.go](../../internal/meta/postgres/tables_m2.go); the package that owns a table takes the line over in the same
change. `repositories.claims_version` is registered there with `meta.RegisterRevisionColumn`, and the sealed column
`repository_secrets.sealed` in [secret_columns.go](../../internal/repository/secret_columns.go). The change areas
`claims`, `cache_invalidation`, `upstream_state` and `metadata_changed` are declared in
[areas.go](../../internal/cluster/areas.go) between the `>>> M2 schema` markers (Q-ARCH-194).

| Migration | Area (work package) | Tables and columns | Requirements |
|---|---|---|---|
| [00014_remote_proxy](../../internal/meta/postgres/migrations/00014_remote_proxy.sql) | remote engine (WP2.2) | `remote_cache_entries`, `remote_url_map`, `remote_upstream_state`, `remote_cache_invalidations`, `repository_secrets`; seeds the `cluster_epoch` rows of `cache_invalidation` and `upstream_state` | R-REPO-025, R-REPO-029, R-REPO-033, R-REPO-043, R-REPO-045 |
| [00015_virtual_claims_ownership](../../internal/meta/postgres/migrations/00015_virtual_claims_ownership.sql) | virtual engine, ownership (WP2.3, WP-OWN) | `repositories.claims_version`, `virtual_members`, `virtual_deploy_targets`, `namespace_claims`, `virtual_pin_rules`, `virtual_pin_members`, `package_ownership`, `package_owner`; seeds the row of `claims` | R-REPO-017, R-REPO-021, R-REPO-023, R-AUTHZ-018 |
| [00016_npm](../../internal/meta/postgres/migrations/00016_npm.sql) | npm (WP2.4, WP2.5) | `npm_packages`, `npm_versions`, `npm_tombstones`, `npm_remote_packages`, `npm_remote_versions` | R-NPM-006, R-NPM-008, R-NPM-024 |

Where a migration differs from the specification's sketch, a decision says why: the surrogate `id` of
`remote_cache_entries` (Q-REPO-86), `remote_cache_invalidations.folded_at` (Q-REPO-87), the omitted `search_vector`
and the unconstrained `package_owner.ci_issuer_id` (Q-ARCH-191). [00421](../../internal/meta/postgres/migrations/00421_name_index_times.sql)
adds `remote_cache_entries.voided_at`, the newest invalidation that covered a metadata entry (R-REPO-045, Q-REPO-192010). [00428](../../internal/meta/postgres/migrations/00428_remote_url.sql)
adds `remote_url` to `remote_cache_entries`, `remote_url_map` and `ansible_roles`, the repository's `remote.url` a document was asked at,
and `gone_remote_url` to `remote_cache_entries`, the one that answered 404 or 410 (R-REPO-027, R-REPO-029, Q-REPO-206370): nullable,
nothing is filled, a row without one is of another address. It replaces `live_item` with the function of 00427 in which an npm remote's
document is current, and is deleted upstream, only by an answer of the address the repository has. The other additions are `CHECK`s only: non-negative
positions and counters, the length of `last_failure`, `deprecated` and `readme`, the JSON-pointer form of
`repository_secrets.field` and the `domain` form of `package_ownership`.

Rules that hold for them:

- **Blob references.** `remote_cache_entries.blob_sha256` follows the reference rule of R-STOR-003: indexed, guard
  trigger, delete and update release triggers. The update trigger joins on `id`, which is why the column exists. A
  refreshed metadata document that replaces the blob therefore queues the old blob for collection, and so does the
  delete of an entry or of its repository. `npm_remote_packages.doc_sha256` is a digest, not a reference: no foreign
  key to `blobs`.
- **What cascades and what restricts.** Every table that names a repository by `repo_id` or `virtual_id` cascades on its
  delete. A repository that is a member (`virtual_members.member_id`), a deploy target (`virtual_deploy_targets.target_id`)
  or a pin member (`virtual_pin_members.member_id`) cannot be deleted while it is listed: the foreign key is
  `ON DELETE RESTRICT` and the error is SQLSTATE `23001` (a reference without `RESTRICT` raises `23503`). The service validates first and answers 409 (R-REPO-013); the
  database is the backstop for a concurrent change.
- **Tombstones survive.** `npm_tombstones` references only `repositories`: the version row, the item and the package row
  may go (unpublish, permanent removal, trash retention) and the tombstone stays (R-NPM-008).
- **One look-alike per repository.** `UNIQUE (repo_id, name_fold)` on `npm_packages` is what decides the race of two
  concurrent first publishes of `acme-ui` and `acme_ui` (R-NPM-007): the loser's insert fails with `23505`.
- **One claim, one owner entry.** The primary key of `package_ownership` decides the race of two first publishes of a
  name: the claim is an `INSERT … ON CONFLICT DO NOTHING`, and the loser's insert waits for the winner and returns no row
  (R-AUTHZ-018 rule 5, [authorization.md](authorization.md#package-ownership)). `package_owner_unique` keeps one entry per
  principal or CI project and name (an owner added twice is 409 `already_exists`). `ci_issuer_id` has no foreign key until
  M4 adds it `NOT VALID` and validates it (Q-ARCH-191).
- **Ownership of a deleted repository.** `package_ownership.domain = 'repo:<id>'` carries no foreign key: the hook
  `authz.OwnershipHook` removes the rows in the transaction of the deletion job that removes the repository row
  (R-AUTHZ-018, Q-AUTHZ-156). Repository ids come from an identity column and are never reused.
- **Revision columns.** `repositories.claims_version` is the ETag of the claims resource (R-REPO-023). A save of claims checks its
  body and its precondition before it takes a lock (`readClaimsWrite`). The claims service then takes `(4, 5)`, then the row `FOR NO KEY UPDATE` (`LockRepositoryForClaims`; `FOR UPDATE` would wait for a publish's key share while
  the publish's step waits for `(4, 5)`), compares the version and bumps it with `BumpClaimsVersion` in the same transaction;
  the auto claims of a first publish raise it by their number (`RaiseClaimsVersion`) in the stage of the repository's rows of the
  publish's pre-commit step, so the row is held from there to the commit only
  ([virtual.md](virtual.md), [Q-REPO-624](../spec/repositories-and-proxy.md#q-repo-624--the-first-publishes-into-one-repository-share-their-checks-and-raise-the-claims-version-last)).
- **Rows every publish writes.** The claims version, a Debian suite's `change_seq`, an RPM root's `change_seq` and sums (its deferred triggers run
  in the step), the index revision of a Conda repository, the waiting row of a coalesced job (`index:<repository id>`, `malware-scan`) and the
  change log's epoch are taken in a pre-commit step, never in the body
  ([Q-ARCH-1118](../spec/architecture.md#q-arch-1118--a-row-every-publish-writes-is-taken-in-the-pre-commit-step-and-a-decision-on-it-is-checked-there)),
  and in a stage after the work of every step (`meta.Tx.BeforeAt`): `meta.StageRepositorySettings` for the shared lock of the settings a
  write goes by (`indexjob.Raiser.GoesBy`), `meta.StageRepositoryRows` for the claims version, the suites, the RPM roots,
  Conda's revision and the index job, `meta.StageInstanceRows` for the `malware-scan` job, `meta.StageChangeLog` for the epoch,
  `meta.StageAudit` for the rows of the audit events alone (Q-BAS-52670); `Before` is `meta.StageWork`. A check never runs while the transaction holds a row another publish waits for
  ([Q-REPO-624](../spec/repositories-and-proxy.md#q-repo-624--the-first-publishes-into-one-repository-share-their-checks-and-raise-the-claims-version-last)).
  A step that finds a decision of the body overtaken returns `meta.ErrConcurrentChange`; `meta.InTx` runs the transaction again.
- **Package rows before a shared row of the body.** Helm's revision and CRAN's directory revisions are taken in the body, after
  the package's row. A copy, a move, a restore and a person's permanent removal of several packages take all their package rows before the
  first unit, by repository id and name (`inPackageOrder` of [lock_packages.go](../../internal/items/lock_packages.go),
  [Q-STOR-60750](../spec/storage.md#q-stor-60750--an-act-of-several-packages-takes-all-their-package-rows-before-its-first-unit));
  a deletion and a move's source have taken them in the check of package ownership (`CheckRemoval`), which a restore
  and a permanent removal ask after that (`CheckRestore`, `CheckRemoval`), in name order too. In a remote repository the rows of the
  files come first, as in a fill.
  The step of every first publish takes the configuration lock `(4, 5)` shared, the repository locks (category 5) of its repository
  and of the virtual repositories above it shared (those of the format above a member it writes an auto claim into exclusively,
  `lockFirstPublish`), the lock of its repository's settings shared and its row `FOR KEY SHARE` (`holdSettings`), and
  confirms under them what its shadowing check read (`confirmExposure`): the settings of the remote
  members and of the repositories whose claims it read shared, then their rows `FOR KEY SHARE`, each in one statement in id order
  (`readRemotes`), which an update or a delete of one of them waits for.
- **Files, packages, versions.** A publish and a fill hold their file, take the package's row and then write the version. A removal for
  good, of live files or from the trash can, in every class and format, holds the files, then the package rows of their versions by name,
  and then deletes the files (`lockDeleted` of [lock_packages.go](../../internal/items/lock_packages.go),
  [Q-ARCH-207040](../spec/architecture.md#q-arch-207040--a-removal-for-good-holds-the-files-then-their-packages-and-then-deletes)):
  the delete of a version's lead file writes the version's row (`lead_item_id … ON DELETE SET NULL`). The locks of the format's
  `LockRemoval` come before. A restore takes the package rows of its versions before it makes the versions live again
  (`untrashVersions` of [restore.go](../../internal/items/restore.go)). A job or a request that writes rows of stored versions again takes
  the package rows first, several by `LockPackagesOfNames`.
- **Several repository rows, id order.** A transaction that writes one or several repositories of the project `upstream` by a list (**Switch all on**,
  the level of all, the reconcile and the accounts of `quader migrate`; the last two decide again from what they read under the locks,
  [Q-REPO-93830](../spec/repositories-and-proxy.md#q-repo-93830--the-reconcile-plans-again-under-the-locks-of-the-rows-it-writes)) takes the locks of their settings exclusively and then their rows
  `FOR NO KEY UPDATE`, each in id order, before its first write (`lockRows`, `lockUpstreamRows`), the order of the step's shared locks: in
  key order it could hold a member the step
  waits for while waiting for one the step holds, a cycle PostgreSQL ends only after `deadlock_timeout` by aborting one side. A single operation on one of them takes the same locks for its
  one repository, before it reads what it decides by (`inUpstreamRow`). The
  cascade of a lowered project (`ProjectLowerRepositories`) takes its rows in id order and `FOR NO KEY UPDATE`, the lock its update
  takes, which the step's key share never waits for; it holds the project `FOR UPDATE`, and a delete takes the project `FOR SHARE`
  before its row (`DeleteTx`), as a create and an update do, so the two never hold a row the other waits for (Q-AUTHZ-282).

A package that finds that it needs another column or constraint asks for a follow-up expand step (`00017`) and never
edits a migration of another work package. Query files by owner: `proxy.sql`, `invalidation.sql`, `remote_settings.sql`,
`virtual.sql`, `claims.sql`, `ownership.sql`, `packages.sql`, `npm_local.sql`, `npm_remote.sql`.

## What a save of a repository waits for

A repository's settings have a lock of their own, the advisory lock `(9, id)`
([Q-ARCH-97070](../spec/architecture.md#q-arch-97070--the-settings-of-a-repository-have-a-lock-of-their-own)): **who decided by them shares
it to the commit, who changes them or deletes the repository takes it exclusively, before the row.** The save then takes the row
`FOR NO KEY UPDATE`, which no key share holds back, so it does not wait for a transaction only because that stored a row naming the
repository. The table says who still holds the row against it.

```mermaid
sequenceDiagram
  participant P as First publish
  participant DB as PostgreSQL
  participant S as Save
  P->>DB: body: rows naming the repository (key share)
  S->>DB: (9, id) exclusive, the row FOR NO KEY UPDATE: granted beside the body
  S->>DB: COMMIT
  P->>DB: pre-commit step: (9, id) shared, then reads the settings as the save left them
  S->>DB: another save: (9, id) exclusive waits
  P->>DB: COMMIT
  DB-->>S: granted, before every step that asked later
```

The locks of the row of `repositories`:

| Lock on the row | Taken by | Waits for |
|---|---|---|
| `FOR KEY SHARE`, by the foreign key | every transaction that stores a row naming the repository: a publish, a fill, an index build, a job | the holders of the last line only |
| `FOR KEY SHARE`, after `(9, id)` shared | a first publish's pre-commit step (`HoldRepositoryForPublish`, `HoldExposureRowsForPublish`), a fill or a renewal of a format with checked settings or with a `NameServer` (`ProxyRepositoryKeyShare`), RPM's snapshot of a root and its record of a root the upstream lacks (`PutRemoteRoot`, `RpmRemoteAbsent`), the write of a signature's verdict (`SignatureHoldKeyRemotes`) | the holders of the last line only |
| `FOR KEY SHARE`, alone | an addressed upload (`UploadLockAddressed`), the usage fold (`FoldUpsertRepositoryUsage`), a change of a Debian file's coordinates and an owner change through the API (`RepositoryKeyShare`) | the holders of the last line only |
| `FOR SHARE` | a binding (`AuthzBindRepository`), an identity's repository (`IdentityRepositoryShare`), a new exposure rule (`EndpointsRepositoryShare`), the members of a virtual save (`LockRepositoriesByKeys`), the asked deletion of a disabled remote's cache (`RemoteCacheDeletable`, job `remote-cache-delete`), Debian's upstream keys (`DebRemoteUpstreamShared`), and the triggers `policy_selector_project_guard`, `virtual_same_project_guard` and `repository_bastion_allowed` | every update of the row |
| `FOR NO KEY UPDATE`, after `(9, id)` exclusive | the update, the delete that marks the repository, the writes of the well-known repositories, a batch for its entries (`LockRepositoryForSave`, `LockRepositoriesForWrite`) | every update and share, no key share |
| `FOR NO KEY UPDATE`, alone | claims, their replay, a remote download, the repository's keys, an upload, the cascade of a lowered project | every update and share, no key share |
| `FOR UPDATE` | the delete of a virtual repository, after `(9, id)` exclusive (`LockRepositoryByName`); the replay, a move, a single lowered repository, the virtual repositories a delete detaches | all of them |

Why the holders of `FOR SHARE` hold the row and not only its key; a save waits for each of them:

| Holder | What must not change before its commit |
|---|---|
| `AuthzBindRepository`, `policy_selector_project_guard` | the repository's project: a grant never ends on a repository of another project |
| `IdentityRepositoryShare` | that the repository is not marked for deletion |
| `LockRepositoriesByKeys`, `virtual_same_project_guard` | the members' project, state and settings |
| `repository_bastion_allowed` | the repository's project, which the Bastion allows |
| `RemoteCacheDeletable` | that the remote stays disabled: one that serves again loses no file |
| `DebRemoteUpstreamShared` | the upstream's keys and settings (Q-DEB-133, Q-DEB-45090) |

The run `remote-cache-cleanup` is not among them: it shares `(9, id)` (Q-ARCH-114060).

- **Order.** `(9, id)` comes after `(4, 1)`, `(4, 5)` and the repository locks (5), and before any lock of the same repository's row
  stronger than `FOR KEY SHARE`. Several are taken in one call in id order. A transaction that already holds the row more strongly must
  not ask for it: a save that holds the lock and waits for the row would close the cycle. A configuration change learns under its row
  whether its shadowing check compares the routing; if it does and does not hold `(4, 1)`, it ends and runs again with that lock taken first
  (`shadowSerial`, [Q-REPO-166360](../spec/repositories-and-proxy.md#q-repo-166360--changes-that-move-the-routing-run-one-after-the-other)),
  so nobody asks for it with a row in hand.
- **Debian and RPM.** A write that adds a file shares `(9, id)` in the stage `StageRepositorySettings`, before it raises a suite or a root,
  and then reads the setting it goes by: Debian the architectures its suites are held to, RPM the folder depth its body cut the root at. A
  depth that changed since the body read it runs the write again (`settleDepth` of [depth.go](../../internal/formatdata/rpm/depth.go)). A
  batch of the move after a change of the depth shares `(9, id)` as its first statement
  ([Q-ARCH-180850](../spec/architecture.md#q-arch-180850--a-write-that-goes-by-a-setting-shares-the-settings-lock-in-its-commit-step)).
- **The mirror's row after the repository's.** An update that changes `remote.url` takes the row of `mirror_state` after `(9, id)` and the
  repository's row, then deletes the mirror's names and the upstream's wait (`mirror.Readdress`). It waits at most for one write of a running
  pass, which holds `mirror_state` and asks for no more than the key share of the repository, so neither closes a cycle.
- **A signature's verdict.** The job `signature-verify` shares `(9, id)` of the remotes that attach the signature in the transaction
  that writes its verdict, then the key share of their rows (`SignatureHoldKeyRemotes`), reads their upstream keys again in the next
  statement and writes nothing where they changed since the check (`Store.KeysInForce`,
  [Q-SIG-80720](../spec/signatures.md#q-sig-80720--a-change-of-a-remotes-upstream-keys-has-its-signatures-checked-again)). It takes
  these after package rows and before the signature's row; a save takes its lock, its repository's row and then the signatures. A
  write that records a signature holds the signature's row from its body and shares `(9, id)` in its commit step, the other way round
  from a save of the keys: where the two meet, PostgreSQL ends one after `deadlock_timeout` and the runner runs it again.
- **A run that removes by the repository's retention** (`maven-sweep`, the untagged manifests of `oci-sweep`, `remote-cache-cleanup`) shares
  `(9, id)` in every removing transaction and reads the retention again in the next statement; where it changed, or the repository is
  marked for deletion, the run leaves the repository. `remote-examination-cleanup` does the same for each version it removes, holds the
  version's examination row (`RemoteExaminationHold`), compares the revision of the rules and leaves that version alone
  ([Q-ARCH-114060](../spec/architecture.md#q-arch-114060--a-saved-retention-holds-for-the-next-removal-of-a-run)).
- **The repository before its names.** The removal of a repository takes its row, then by the cascade the rows that name it, its
  packages among them, then the ownership rows of its domain (`OwnershipHook.OnRemoved`,
  [Q-AUTHZ-33690](../spec/authorization.md#q-authz-33690--the-removal-of-a-repository-clears-its-ownership-rows-after-the-row-has-gone)).
  A writer locks a name's ownership row after it holds the repository's row (by a row it stored, or by `repository.HoldForWrite`: a
  change of a Debian file's coordinates, an owner change) or the package's row. A write that locks a package's row first and stores a
  row naming the repository afterwards takes those two the other way round from the removal: PostgreSQL ends one of the two after
  `deadlock_timeout` and the runner runs it again
  ([R-ARCH-019](../spec/architecture.md#r-arch-019--database-access-connection-naming-and-budget)).
- **The repository before an endpoint's rules.** A new exposure rule shares its repository's row (`EndpointsRepositoryShare`) and then
  locks the rules of its endpoint (`EndpointsLockRuleCount`). The removal of a repository takes its row and then, by the cascade, its
  rules. A replacement or a deletion of a rule locks the rule and no repository.
- **Two calls of a step.** The step of a first publish takes the settings' locks in two calls, its own repository's and then those of the
  remote members and the claims' repositories; the order of the queue is promised for each call. Where two steps each wait in the second
  call behind a save, and each save waits for the other step, PostgreSQL's deadlock check decides after `deadlock_timeout`: it lets a step
  pass a save, or it ends one transaction, which the runner runs again.
- **A batch** of updates or deletes (R-REPO-014) takes the locks of all its entries before the first one runs, in this order: the lock of
  virtual membership (also where an entry's shadowing check compares the routing), the repository locks, the project, the settings' locks,
  the rows in id order (`lockBatch` of
  [batch_locks.go](../../internal/repository/batch_locks.go),
  [Q-REPO-102370](../spec/repositories-and-proxy.md#q-repo-102370--a-batch-takes-the-locks-of-all-its-entries-before-the-first-one-runs)).
  - An entry that would need a lock the batch did not take (a repository deleted and created again, a virtual repository that came to
    list it meanwhile) runs the batch again, up to three times
    ([R-ARCH-019](../spec/architecture.md#r-arch-019--database-access-connection-naming-and-budget)); then the answer is 503 `unavailable`
    with `Retry-After`, and nothing is stored.
  - An entry takes these rows when its turn comes: those of the members of a virtual repository it updates (`lockMembers`), those of the
    virtual repositories a detach rewrites (`lockReferencing`).
- **The removal of a Debian remote's last key** reads the virtual repositories that list the remote without a lock (`VirtualsListing`): it
  holds the remote's row, which a save that adds the remote as a member shares before it reads the keys, so the later one sees the earlier.
- Where a batch and another writer then wait for each other (a batch over the same repositories, a first publish into one of them,
    a step in its second call, a new exposure rule on a virtual repository a detach rewrites), PostgreSQL ends one after
    `deadlock_timeout` and the runner runs it again (`TestR_ARCH_019_ABatchInACycleOfWaitsRunsAgainByItself`).
- **Its own statement.** The settings are read in the statement after the lock. A read in the statement that waited returns the row as it
  was before the save committed.
- **A new writer** that decides by a repository's settings takes `cluster.LockSettings` shared and then its key share, in a pre-commit step.
  A write of a format's index frame calls `Raiser.GoesBy` ([raise.go](../../internal/formatdata/indexjob/raise.go)), which takes the lock
  before the units are raised; a setting its body went by is read again in `Raiser.Settle`.
- On a request a wait ends at `database.request_statement_timeout` (5 s by default), or earlier when the wait for one holder reaches
  `database.session.lock_timeout`, and answers `503 repository_busy`, also to a writer that waited for a save. A job's wait ends at
  the session's `lock_timeout` and has the same code.
- **The rule for every lock of an order** ([Q-ARCH-48850](../spec/architecture.md#q-arch-48850--a-change-that-waits-too-long-for-another-one-says-so-in-one-of-two-codes)):
  a statement that only takes a lock, of rows or of a table, runs through `LockWait.Take` or `postgres.TakeRows`
  ([lockwait.go](../../internal/meta/postgres/lockwait.go)), with `RepositoryWait`, `ProjectWait`, `AccountWait`, `PolicyWait` or `ChangeWait` and a
  clause that says what is being changed. `ChangeWait` takes the kind of the thing, a constant `WaitedFor…` of the same file: a new kind gets
  one there and its row in [Q-ARCH-219790](../spec/architecture.md#q-arch-219790--a-change-of-a-setting-that-waits-says-which-kind-of-thing-is-being-changed). `TestR_ARCH_019_EveryWaitForARowSaysWhatIsBusy` fails for one that does not, unless its function
  stands in `unwordedWaits` ([lockwaits_list.go](../../internal/archtest/lockwaits_list.go)) with the reason. A statement that also works does not: its end is `database_timeout`. The clause names nothing the caller may not
  read. The repository's locks are in [busy.go](../../internal/repository/busy.go); the advisory locks word their own
  ([coordination.md](coordination.md#leases-and-lock-categories)).
- `TestR_REPO_048_FirstPublishMeetsAConfigurationChange` fails when a save takes the weaker row lock without `(9, id)`.

A save beside a heavy load waits for the steps it meets, which commit one after the other; the publishes that come after it wait for
it in turn.

### Reading a setting in a write

A statement that reads `repositories.config`, or the whole row, says how each of its uses is ordered with a save. The list is
`settingsReaders` in [settings_readers_test.go](../../internal/meta/postgres/settings_readers_test.go)
([Q-ARCH-105540](../spec/architecture.md#q-arch-105540--a-statement-that-reads-a-repositorys-settings-says-how-it-is-ordered-with-a-save));
a statement can have several kinds.

| Kind | The read is | The entry names |
|---|---|---|
| `save` | a save's, a delete's or a replay's own, under the lock it writes the row with. One that only chooses the repositories comes before the lock, and the row is read again under it | the function or the change |
| `after-lock` | a writer's, in the statement after `cluster.LockSettings` shared | the function that takes the lock |
| `row-share` | made under the row `FOR SHARE` or stronger, taken in the same statement or before it | the function |
| `named-row` | the delete's of a thing a setting names (a client certificate, an outbound proxy), under that thing's row `FOR UPDATE`; a save that names the thing shares that row | the function |
| `serving` | for an answer; a later request reads again. A read ahead of the decision (Debian's `IndexTakes`) is `serving` too, also inside a write's transaction: the commit step reads the setting again after the lock and decides. So is the address by which a fill or a mark keeps one of two answers (`ProxyRepositoryAddress`): every later request judges the kept one by the address of its own settings | who answers |
| `job` | a job's: the run ends under the settings it read, the next run reads them again. Three reads that start a run that removes by a retention are `job` (`MavenSweepRepositories`, `OCIUntaggedRepositories`, the start's read of `RemoteCacheRetention`) because each removal of those runs reads the retention again, listed `after-lock` (`MavenSweepSetting`, `OCIUntaggedSetting`, `RemoteCacheRetention`). The test holds each entry; it does not hold that a `job` read of a removing run has such a second read | the job's kind |
| `gap` | not ordered | the `H-` heading of [docs/security](../security/README.md) that states it |

- **A new write** takes `after-lock`. `row-share` is for a write that has a reason not to.
- **The test fails** for a reader that is not in the list, an entry whose statement is gone or reads no setting any more, a statement that
  writes and is listed as `serving`, and a `gap` without its heading.
- **What it reads:** the named queries of `queries/*.sql`, the hand-written ones of `internal/meta/postgres/q`, and the functions and views
  of the migrations, listed as `name()`; who calls such a function reads the setting too.
- **What it does not hold.** The test holds the list of queries, not their callers: a query that reads a setting for an answer must not be
  called from a write's transaction. Such a write may take the repository's id, class and format from it, which never change.
- **A batch's lock pass** reads the document of a virtual repository under the lock of virtual membership to learn the members an update
  adds; the update reads the row again under its lock and stores what it builds from that.

## Table registry

`tables.Register(name, class, Options{CycleBreak})` with classes `Data`, `Blobs`, `Transient`, `Schema`.
`postgres.CheckTableRegistry` reads the catalog and reports unregistered tables and foreign-key cycles among
exported tables without a `CycleBreak`. Tables of this package: `tables.go`. Tables created for other packages
by the first migrations: `tables_m0.go`, by the M1 migrations: `tables_m1.go` and by the M2 migrations: `tables_m2.go`; the owning package deletes its line there when it registers the table
itself (a duplicate panics at start-up). The tables of the M3 migration are registered by their owner, the NuGet data port
([tables.go](../../internal/formatdata/nuget/tables.go)); `cmd/quader/registry.go` links that package so that `quader migrate` checks the
migrated schema against a registry that holds them, and the integration tests that compare the schema with the registry import it
(`test/integration/postgres/owners_test.go`).

## OCI tables, upload sessions and the key grammar

Five migrations of phase T-16 ([oci.md](oci.md)). [00054_upload_sessions](../../internal/meta/postgres/migrations/00054_upload_sessions.sql) and
[00055_oci](../../internal/meta/postgres/migrations/00055_oci.sql) are expand steps that create tables no earlier release knows; [00057_upload_session_tails](../../internal/meta/postgres/migrations/00057_upload_session_tails.sql) is a named contract step that replaces the two tail columns of 00054, which is in no release, by the table of segments and adds `upload_sessions.item_id` (Q-STOR-174); [00058_upload_session_indexes](../../internal/meta/postgres/migrations/00058_upload_session_indexes.sql) is a contract step as well, replacing the cleanup index of 00054 by one on `(state, last_activity_at)` and adding the index on `(repo_id, principal_id)` that the cap on open sessions counts with (Q-STOR-176):

| Table | Export class | Registered in | Meaning |
|---|---|---|---|
| `upload_sessions`, `upload_session_parts`, `upload_session_tails` | `transient` | [tables_uploads.go](../../internal/meta/postgres/tables_uploads.go) | The multi-request upload sessions of R-STOR-011 with the repository written to (`repo_id`), the repository the client addressed (`addressed_repo_id`) and the format's `binding` (the OCI image name); the statements are [uploads.sql](../../internal/meta/postgres/queries/uploads.sql) (run by [internal/uploads](../../internal/uploads/) and the session step of the collection run, [gc_uploads.go](../../internal/blob/gc_uploads.go)); the lease of a claim and the age of a session are the database's `now()`, see [oci.md](oci.md#upload-sessions-r-stor-011); `origin` ([00239](../../internal/meta/postgres/migrations/00239_upload_sessions_origin.sql), an expand step) is `request` for a client's session and `fill` for a remote's staged fill, which no request matches and no caller's bounds count (R-STOR-118); `declared_size` ([00244](../../internal/meta/postgres/migrations/00244_upload_sessions_declared.sql), an expand step) is the length a start declared, NULL for none, past which the session takes no byte (R-STOR-117) |
| `oci_manifests`, `oci_references` | `data` | [tables.go](../../internal/formatdata/oci/tables.go) | A row per manifest of an image name and the references of a manifest to manifests and blobs of the same name (R-OCI-007); no blob column, so they never hold a blob against garbage collection |
| `oci_tag_history` | `data` | [tables.go](../../internal/formatdata/oci/tables.go) | The manifests a tag of a local repository named before a push moved it or a removal took it ([00254](#a-tags-earlier-images-00254), R-OCI-058) |

[00056_key_grammar](../../internal/meta/postgres/migrations/00056_key_grammar.sql) is a **contract** step (`requires-app >= 0.1.0`, so the compatibility floor does not move: pre-alpha, no replica of an older release has to keep serving): it
replaces the checks `repositories_key_check` and `project_key_check` (and drops `repositories_key_dots`, which the grammar says by itself)
with the OCI component grammar for every format (Q-OCI-3) and validates them in the same step. A key the earlier grammar allowed and this one
refuses (`docker-`, `a.-b`, `web-`) stops the migration; the operator renames or removes that repository or project first. The checks are
added `NOT VALID` and validated with `VALIDATE CONSTRAINT`, which lets reads and writes through. The statements the data port reads are in
[oci.sql](../../internal/meta/postgres/queries/oci.sql); `test/integration/postgres/oci_test.go` pins the tables, the phases and both grammars at the database.

## Ansible Galaxy tables (00068, 00069)

Two expand migrations of unit F0 ([ansible.md](ansible.md)), registered in [tables.go](../../internal/formatdata/ansible/tables.go) as export class `data`:

| Table | Migration | What it holds |
|---|---|---|
| `ansible_collection_versions`, `ansible_tombstones` | [00068_ansible_collections](../../internal/meta/postgres/migrations/00068_ansible_collections.sql) | A row per stored version of a local repository with the metadata read from its archive and a `sort_key` that orders the version list in one index scan, and the versions that were deleted and whose numbers are not accepted again (R-ANS-011, R-ANS-012). No blob column and no revision column (Q-ANS-31) |
| `ansible_import_tasks` | [00069_ansible_import_tasks](../../internal/meta/postgres/migrations/00069_ansible_import_tasks.sql) | The final import task of every publish, deleted after `ansible.import_task_keep` (R-ANS-009). |
| `ansible_upstream_versions` | [00070_ansible_upstream_versions](../../internal/meta/postgres/migrations/00070_ansible_upstream_versions.sql) | The SHA-256 and size a remote repository's version documents announce, per version, written in the fill's transaction; the first digest of a version whose archive is cached stays (R-ANS-018, Q-ANS-38). No blob or item column; a restore without remote caches deletes the rows (R-BAK-008) |

## The search indexes and the shortcut default (00076)

[00076_search](../../internal/meta/postgres/migrations/00076_search.sql) is the expand step of T-22's suggestions (R-API-064, Q-API-274,
Q-API-280), without the extension `pg_trgm` (00017), which 00214 adds ([below](#the-file-search-and-the-trigram-indexes-00214)):

| Object | What it holds |
|---|---|
| `packages.name_words`, `packages_name_words` | A generated `tsvector` of the words of the lower-cased name (runs of `a` to `z` and `0` to `9`, the `simple` configuration; since 00172 of `search_words`, the folded words of the name and the display name) and its GIN index, which statement B of [search.sql](../../internal/meta/postgres/queries/search.sql) reads with `to_tsquery('simple', 'w1:* & w2:*')`. A backup leaves the generated column out of its column list, as every stored generated column |
| `packages_name_lower` | A B-tree on `lower(name) COLLATE "C"`, which statement A reads as the range `[low, high)` of the names that start with the text, in byte order, and which orders its rows; replaced by `packages_name_fold` on the folded name (00172) |
| `user_preferences.keyboard_shortcuts` | Default `true`; every stored `false` is set to `true` with its revision moved, because no shortcut existed before the step |

The package statements run after `SET LOCAL plan_cache_mode = force_custom_plan` (`SearchCustomPlans`): a prepared statement's generic
plan walked every package for a rare word. `TestR_API_064_ThePackageStatementsUseTheirIndexes` in the integration area
[search](../../test/integration/search) explains both statements as the server runs them.

## The file search and the trigram indexes (00214)

[00214_file_search](../../internal/meta/postgres/migrations/00214_file_search.sql) is the expand step of the file search (R-API-028) and
of the trigram matching of the package searches (R-API-062, Q-API-274 as the owner revised it on 2026-12-06):

| Object | What it holds |
|---|---|
| the extension `pg_trgm` | Created in Quader's schema (a `DO` block: refused with a hint when the server lacks it or it lives in another schema) |
| `items.name_fold` | The folded last segment of a file's path (`items.NameFold`, Q-HA-511), written by `InsertFileItem`; a folder has none. The fill of `quader migrate` writes it for a row without it (`items.FillFolds`, entry "file names" of [text_folds.go](../../internal/app/text_folds.go)) through `items_name_fold_pending`, so a run with nothing to fill reads no table |
| `items_name_fold` | B-tree `(name_fold, id)` of the live files: equal, prefix, the order of the name, a walk that stops at a page |
| `items_name_trgm` | GIN `gin_trgm_ops` of the live files' `name_fold`: a part, a word's start (`LIKE` narrows, `~` checks), a similar word (`<<%`), a glob's last segment |
| `items_modified` | B-tree `(modified_at, id)` of the live files: the order of the last change |
| `blobs_sha512` | A file found by an npm `sha512-` integrity, as `blobs_sha1` and `blobs_md5` find SHA-1 and MD5 |
| `packages_name_trgm` | GIN of `name_fold` and `display_fold`: statement C of the suggestions and the package list's prefilter of `q` |
| `search_words`, `search_words_trgm` | The vocabulary: every word of a file's or a package's folded names (`search_words_of`), added by the triggers `items_search_words` and `packages_search_words` (sorted, `ON CONFLICT DO NOTHING`), and of an Ansible documentation entry's name, added by `PutDocs` (`AnsibleDocsAddWords`, Q-ANS-20240); never removed; the migration adds the stored packages' words, the fill's update of `name_fold` the files'; since 00376 with a third index ([below](#the-words-one-edit-away-00376)). Registered as data (`tables_search.go`): a restore loads it with the triggers off |

The statements are [file_search.sql](../../internal/meta/postgres/queries/file_search.sql); [search.md](search.md) has the request path
and the measurement at 1,000,000 files.

## The restricted visibility levels (00077)

[00077_visibility_restricted](../../internal/meta/postgres/migrations/00077_visibility_restricted.sql) is an expand step of W-11
(R-AUTHZ-037, Q-AUTHZ-289): `visibility_settings.restricted_levels`, a `text[]` that is empty by default. Its check constraint admits
only the three levels and never the row's `default_level`, so neither a write through the API nor a direct `UPDATE` stores a default
that only an administrator could choose. The service stores the set without duplicates in the order of the levels; the queries of
[visibility.sql](../../internal/meta/postgres/queries/visibility.sql) read and write it with the default, under one `version`.

## The usage of a well-known member through a virtual repository (00087)

[00087_usage_via](../../internal/meta/postgres/migrations/00087_usage_via.sql) is an expand step of the built-in project `upstream`
(usage-and-limits.md Q-LIM-63): `usage_bucket.via_repository_id`, NULL but for a row whose serving repository is a repository of
`upstream` and whose request addressed a virtual repository of another project, with `ON DELETE CASCADE` like `repository_id`. The
unique key `usage_bucket_key` is replaced by one that ends with the column (`NULLS NOT DISTINCT`, so a row without it keys as before),
and the partial index `usage_bucket_via` serves the reads of a project's scope, which take a row by either repository
([limits_usage.sql](../../internal/meta/postgres/queries/limits_usage.sql)). The table stays registered as transient
([tables_limits.go](../../internal/meta/postgres/tables_limits.go)): a restore brings back no usage row, so the column needs no entry of
its own. What the column means and who writes it is in [usage-and-limits.md](usage-and-limits.md#the-usage-of-a-well-known-member-through-a-teams-virtual-repository).

## The malware scanning (00088)

[00088_malware](../../internal/meta/postgres/migrations/00088_malware.sql) is an expand step of the malware scanning (malware-scanning.md
R-MAL-002, R-MAL-010, R-MAL-019, R-MAL-021): `malware_scan`, the verdict of a blob keyed by its SHA-256 with the job's columns (due,
priority, attempts, not_before), `malware_release`, the release of a blob, the one-row tables `malware_settings` (the switch, off),
`malware_database` (the signature database in use, empty) and `malware_scanners` (dropped by 00127, Q-MAL-110), and the `cluster_epoch` rows of the change areas
`malware_settings` and `malware_database`. Neither the verdict nor the release has a foreign key to `blobs`: a foreign key to `blobs` is
a reference the collection keeps (R-STOR-024), so the job's sweep removes the row of a blob no item holds instead. `GetLiveItem` left-joins
both by the item's blob, so a download reads its verdict in its one statement (R-ARCH-027). The tables are registered in
[tables_malware.go](../../internal/meta/postgres/tables_malware.go) (the four of the class `Data`), the
statements are [malware.sql](../../internal/meta/postgres/queries/malware.sql), and the contracts the four packages share are in
[malware.md](malware.md).

**00108_download_links** ([storage.md](../spec/storage.md) R-STOR-014): `download_link_settings`, the one row of the switch of the
delivery by signed links of the object store and its details (`enabled`, `min_size`, `link_life_seconds`, `public_addresses` as a JSON
object of connection id to origin, `version` the `If-Match` revision, registered in [tables_download_links.go](../../internal/meta/postgres/tables_download_links.go)),
export class `data`, and the `cluster_epoch` row of the change area `download_link_settings`. [internal/downloadlinks](../../internal/downloadlinks/store.go)
is the one door to it.

**00110_bastion_handover** ([bastion.md](../spec/bastion.md) R-BAS-071): the column `bastion.handover` (`boolean NOT NULL DEFAULT false`),
the switch of a registration's handover per blob, the trigger `bastion_revision` replaced so that a change of it raises the registration's
revision (the ETag) as a new description does, and the `cluster_epoch` row of the change area `bastion_handover`. The table keeps its export
class `data` ([tables_bastion.go](../../internal/meta/postgres/tables_bastion.go)); the statements `BastionSetHandover`, `BastionSnapshot`
(every replica's snapshot, since 00145 with the networks too) and `BastionHandoverOff` (the journal's replay) are in
[bastion_registration.sql](../../internal/meta/postgres/queries/bastion_registration.sql); no forward reads the column.

**00145_bastion_egress** ([bastion.md](../spec/bastion.md) R-BAS-017, Q-BAS-334; package E13): the column `bastion.egress`
(`cidr[] NOT NULL DEFAULT '{}'`, at most 32 entries by a check), the networks a registration's Bastion connects from, which replace the
configuration key `bastions.trusted_proxies`; the trigger `bastion_revision` replaced so that a change of the list raises the revision; and
the `cluster_epoch` row of the change area `bastion_egress`. Nothing of the key is carried over: every registration starts with the empty
list. The statements read the column as `egress::text[]` (the text form of `cidr` always names the prefix length) and write it as
`text[]::cidr[]` (`BastionInsert`, `BastionSetEgress`, `BastionGet`, `BastionList`, `BastionSnapshot`); the service validates and
canonicalizes the entries first (`ParseEgress`, Q-BAS-431), so the cast never sees one with bits beyond its prefix. No request reads the
column: the recognition reads every replica's snapshot. Expand phase only.

**00147_bastion_configuration** ([bastion.md](../spec/bastion.md) R-BAS-093, [usage-and-limits.md](../spec/usage-and-limits.md) R-LIM-043 to
R-LIM-046; package E8): a registration's configuration. `bastion` gains `gui`, `docs`, `limits_mode`, `limits_preset` (the preset last
applied: `internet`, `partnerNetwork` or `internal`) and the `jsonb` members `limits_flood`, `limits_slots`, `limits_throughput` and
`limits_ceiling` in the interface's shapes, each with a new registration's value as its default (`bastionmain.DefaultLimits`, which an
integration test compares); `bastion_revision` covers them. `limit_assignment` gains the place kind `bastion` with `bastion_id`
(cascading with the registration), the place check `limit_assignment_place_check` and `limit_assignment_administrator_check` replace the
first migration's unnamed checks, the unique index `limit_assignment_who` names `bastion_id`, and two triggers raise a registration's
revision: `limit_assignment_bastion_revision` with a rule of its place, `limit_profile_bastion_revision` with the figures of a profile such
a rule names. The two built-in profiles `bastion-anonymous` and `bastion-signed-in` and, for every registration that exists, the five kind
rules of the preset Internet are inserted. `bastion_contact` gains `edge_limit` and `catalogue_kept`. The new transient table
`bastion_status` (`bastion_id`, `replica`, `reported_at`, `status jsonb`) holds the state each replica reported, deleted with its contact
(a foreign key to `bastion_contact`) and by the intake an hour after the last report ([tables_bastion.go](../../internal/meta/postgres/tables_bastion.go),
export class `transient`: a restore brings no state back). The `cluster_epoch` row of the change area `bastion_configuration`. The
statements: `BastionSnapshot` (one statement with each registration's rules and their profiles' figures), `BastionPlaceRules`,
`BastionPlaceRulesOfAll`, `BastionSetConfiguration`, `BastionKindRulesInsert`, `BastionKindRulesApply` in
[bastion_registration.sql](../../internal/meta/postgres/queries/bastion_registration.sql), `BastionStatus*` in
[bastion_contact.sql](../../internal/meta/postgres/queries/bastion_contact.sql), `LimitBastionsOfProfile` in
[limits.sql](../../internal/meta/postgres/queries/limits.sql). Expand phase only.

**00148_bastion_declared** ([bastion.md](../spec/bastion.md) R-BAS-127, Q-BAS-465 to Q-BAS-469): a registration the configuration declares.
`bastion` gains `declared_at` (the mark, set and cleared by `quader migrate`) and `declared_token` (a foreign key to `api_token`, `ON DELETE
SET NULL`; set only while `declared_at` is, `bastion_declared_token_check`); `bastion_revision` covers `declared_at`. `api_token_check`
admits a `bst` token without an expiry only with `created_via` `configuration` (the authenticator accepts one only when it is its registration's `declared_token`; a token issued on the screen that a declaration takes over gets `configuration` too), and
`api_token_created_via_check` admits `configuration`. The statements `BastionDeclaredList`, `BastionSetDeclared`, `BastionSetDeclaredToken`,
`BastionTokenByHash` and `BastionTokenUnexpire` in [bastion_registration.sql](../../internal/meta/postgres/queries/bastion_registration.sql);
`IdentityCountActiveTokens` leaves the declared token out of the limit per principal. Expand phase only (Q-ARCH-340 keeps the phases'
rules off: the step replaces two checks).

**00151_storage_history** ([storage.md](../spec/storage.md#the-history-of-the-stored-content) R-STOR-108 to R-STOR-110, W-37 package P2;
the plan's placeholder 00154, the number the landing gives it): the history of the stored content. `blob_copies` gains `damage_source`
and `damage_reason`; the BEFORE trigger `blob_copies_damage_mark` clears both on a change of `state` that does not set them; the AFTER
triggers `blob_copies_history_ins`, `_upd` (only on a change of `state`) and `_del` run `storage_copy_history()`, which opens a row of
`storage_findings` for a copy that becomes `missing` or `corrupt` (at most 1,000 per connection and UTC day, the rest added to
`storage_counts` as `findings_unlisted`) and resolves the open one when the copy leaves that state or its row goes. `storage_events` (an
interval per connection, kind and replica, a partial unique index on the open one) and `storage_counts` (per UTC hour, connection, kind
and reason). No foreign key to `blobs` or `storage_connections`; export class `data` for all three ([tables.go](../../internal/blob/tables.go)).
The migration opens a finding for every copy damaged before it. The statements: `SetBlobCopyState` names the mark's source and reason
([blob_copies.sql](../../internal/meta/postgres/queries/blob_copies.sql)), `SweepAdoptCopy` a corrupt adoption's, `ScrubRecordWhole`
moves `created_at` when a repair wrote the object; the recorder's and the task's statements are in
[storage_history.sql](../../internal/meta/postgres/queries/storage_history.sql). Expand phase only.

**00157_bastion_hide_repositories** ([bastion.md](../spec/bastion.md) R-BAS-131, Q-BAS-505; W-40's package P1): the switch Hide
repositories of a Bastion's web interface. `bastion` gains `hide_repositories boolean NOT NULL DEFAULT false`, off for every registration,
new and existing; `bastion_revision` covers it. `BastionGet`, `BastionList` and `BastionSnapshot` read it, `BastionSetConfiguration`
writes it with `gui` and `docs` in [bastion_registration.sql](../../internal/meta/postgres/queries/bastion_registration.sql). Expand phase
only.

**00159_bastion_distribution** ([bastion.md](../spec/bastion.md) R-BAS-134, Q-BAS-519 to Q-BAS-521, Q-REPO-491; W-41's package B1): what a
Bastion may distribute. `bastion_project` (`bastion_id`, `project_id`, `allowed_at`, `allowed_by`; both foreign keys cascade) holds the
projects an administrator allows per Bastion, `repository_bastion` (`repository_id`, `bastion_id`, `since`; both cascade) the Bastions a
repository's Owner chose. Three triggers hold the rule that a choice exists only while its Bastion allows the repository's project:
`repository_bastion_allowed` refuses a row otherwise (`AI011`, after locking the repository and the allow row `FOR SHARE`),
`bastion_project_removed` deletes a removed project's choices of that Bastion, and `repository_bastion_moved` deletes a repository's
choices when its project changes. Both tables are data in backups ([tables_bastion.go](../../internal/meta/postgres/tables_bastion.go));
the journaled removals are replayed ([distribution_replay.go](../../internal/bastionmain/distribution_replay.go)). It seeds the change area
`bastion_distribution`. The statements are in [bastion_distribution.sql](../../internal/meta/postgres/queries/bastion_distribution.sql). Expand
phase only.

**00184_bastion_spooled_event** ([bastion.md](../spec/bastion.md) R-BAS-016, R-BAS-039, Q-BAS-546): the IDs of the download events a
Bastion spooled. `bastion_spooled_event` (`id uuid` primary key, `keep_until`, indexed) holds each ID the intake took; the intake records
only the events whose ID its insert wrote (`BastionSpooledEventsInsert`, `ON CONFLICT DO NOTHING RETURNING id`), so a spool line delivered
twice is recorded once, and deletes the rows past `keep_until` every ten minutes (`BastionSpooledEventsPrune`), both in
[bastion_downloads.sql](../../internal/meta/postgres/queries/bastion_downloads.sql) through `SpooledLedger` of
[spooled.go](../../internal/bastionmain/spooled.go). Data in backups, as the audit trail it matches. Expand phase only.

**00186_oidc_login_flow_drop** ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-005, Q-AUTH-611): drops
`oidc_login_flow` and its registration in [tables_m1.go](../../internal/meta/postgres/tables_m1.go). A browser sign-in keeps its flow in
a sealed cookie ([flowcookie.go](../../internal/auth/oidc/flowcookie.go)); its four statements left
[login.sql](../../internal/meta/postgres/queries/login.sql). Expand phase only.

**00187_blob_released_copies** ([storage.md](../spec/storage.md) R-STOR-057, Q-STOR-543, Q-STOR-544): the copies collection released
without a delete that succeeded (never sent, or refused by the store). `blob_released_copies` (`connection_id` with a key to
`storage_connections`, `object_key`, primary key of both; `sha256`, `stored_size`, `released_at`; no key to `blobs`, R-STOR-024 rule 3)
is written by `DeleteCollectedCopies`, which also ends the record of
a name whose delete succeeded; `ReleasedCopyPage`, `EndReleasedCopy`, `UnclaimReleasedCopies` and `HasReleasedCopies` in
[sweep.sql](../../internal/meta/postgres/queries/sweep.sql), `ForgetReleasedCopies` in
[blob_copies.sql](../../internal/meta/postgres/queries/blob_copies.sql). Transient in backups, as the copies
([tables.go](../../internal/blob/tables.go)). Expand phase only.

**00188_circuit_failed_paths** ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-029, Q-REPO-498): the circuit of a
remote counts distinct paths. `remote_upstream_state.failed_paths bigint[]` (at most 100 keys) holds the key of each path whose failure
counted since the last success; `ProxyCircuitFailure` counts a path once, a `429` and a failed probe always, and adds no key beyond the
threshold, and `ProxyCircuitSuccess` empties it ([proxy.sql](../../internal/meta/postgres/queries/proxy.sql)). Expand phase only.

**00192_deb_remote_coordinates** ([formats/debian.md](../spec/formats/debian.md) R-DEB-025, Q-DEB-13): `deb_remote_coordinates` (`item_id`
with a cascading key to `items`, `repo_id` without a key, `suite`, `component`) records where a parsed index listed a package file a Debian
remote cached, so a virtual repository created after the upstream dropped it lists it. No key to `repositories`: the rows go with their
items, also in the purge of a retired repository and the restore without remote caches. Export class `data`. Expand phase only.

**00194_package_grades** ([api-and-ui.md](../spec/api-and-ui.md) Q-UI-373): `packages.grade_rank` and `grade_version`, the stored grade of
a package's newest version, and `package_grade_due` (`id` identity, `repo_id` without a key, `name`; no unique key, so an append never
waits), the work of `vuln-grade` ([vulnerabilities.md](vulnerabilities.md#the-stored-grade-and-the-sort-by-grade-q-ui-373)). Statement
triggers with transition tables on `vuln_finding`, `vuln_image_scan` and `package_versions` append the pairs a write touches; the migration
appends every package once. `PackageGradeDue`, `DeletePackageGradeDue`, `SetPackageGrades` (rows locked in id order),
`MarkPackageGradesDue` and `PackageGradeDueLeft` in [package_grades.sql](../../internal/meta/postgres/queries/package_grades.sql). Export
class `transient` ([tables_vuln.go](../../internal/meta/postgres/tables_vuln.go)). Expand phase only.

**00197_audit_search** ([operations-and-observability.md](../spec/operations-and-observability.md) R-OPS-017, [api-and-ui.md](../spec/api-and-ui.md)
R-UI-037): the indexes of the audit log's search, `audit_event_token_idx (token_id, occurred_at DESC)` and `audit_event_address_idx
(source_ip, occurred_at DESC)`, each partial to the events that have the column, and the column `resource_name` (the resource's name
beside its identifier). Built on the partitioned table, so every partition has them and `audit_attach_partition()` builds them on a new
one; the column changes the catalog only. Measured in [audit.md](audit.md#the-search-and-the-strip).

**00195_bastion_anonymous_burst** ([bastion.md](../spec/bastion.md) R-BAS-092): the default of `bastion.limits_flood` holds the Internet
preset's anonymous burst and misses a minute of 2,500, and a registration whose anonymous figures are the former preset's (1,000 and
1,000) gets them; changed figures stay, as in 00143 (Q-LIM-297). Expand phase only.

**00201_ci_provider_accounts** ([ci-federation.md](../spec/ci-federation.md) R-CI-037,
[identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-047): `ci_provider_connections` (name, kind, addresses,
`client_id`; written by `quader migrate`, export class `data`), `user_ci_account` (the account link, unique per principal, connection and
provider account ID; `data`) and `user_ci_account_token` (the sealed access per session and account; `transient`), each with cascading keys
to `principal`, the connection, `ui_session` and the account. The trigger `ui_session_end_ci_access` deletes a session's access when its
`ended_at` is set. Queries in [ci_accounts.sql](../../internal/meta/postgres/queries/ci_accounts.sql). Expand phase only.

**00203_storage_usage_deltas_repo** ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-052, Q-REPO-159): one statement
without a transaction, `storage_usage_deltas_repo` on `storage_usage_deltas (repo_id) WHERE repo_id IS NOT NULL`, built `CONCURRENTLY`.
The mirror's byte bound (`MirrorUsage` in [mirror.sql](../../internal/meta/postgres/queries/mirror.sql)) reads one repository's unfolded
deltas before every artifact; without it that read scanned the whole table (0.5 ms at 15,000 rows, 54 ms at 1.5 million, measured in
Q-REPO-159). The comment of 00003, "no index besides the primary key", predates that reader. Plan kept by
[usage_deltas_plan_test.go](../../test/integration/postgres/usage_deltas_plan_test.go). Expand phase only.

**00205_bastion_served** ([bastion.md](../spec/bastion.md) R-BAS-140, Q-BAS-561): `bastion_served`, one row per registration with the
main installation's time of its last report of cache hits and of the last download it lost (export class `data`, cascading with
`bastion`), written by `BastionServedNote` and read by the cleanup rules (`BastionServedUnknown`); the IDs of the reports go into
`bastion_spooled_event` beside the spooled events. The check of `cleanup_run_items.status` is replaced by one that admits `skipped`
(a new table's rows, so the validation scans little). Queries in
[bastion_downloads.sql](../../internal/meta/postgres/queries/bastion_downloads.sql). Expand phase only.

**00373_bastion_deleted_token** ([bastion.md](../spec/bastion.md) R-BAS-004, Q-BAS-15533): `bastion_deleted_token`, one row per token of a
deleted registration: what its rejection reads, no foreign key (export class `data`). Written by `BastionDeletedTokensKeep` before the
registration's principal goes, read by `BastionDeletedTokenBySecret` only when `api_token` holds no such token, deleted by `token-cleanup`.
Queries in [bastion_registration.sql](../../internal/meta/postgres/queries/bastion_registration.sql). Expand phase only.

**00377_break_glass_key_counter** ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-048, Q-AUTH-20124;
R-AUTH-009, Q-AUTH-20123): `break_glass_key_counter` (`credential_id` as the key, the highest signature counter `sign_count` seen,
`updated_at`; export class `data`, [tables_break_glass.go](../../internal/meta/postgres/tables_break_glass.go)), raised and compared in
one statement by `AdvanceBreakGlassKeyCounter` of [login.sql](../../internal/meta/postgres/queries/login.sql); and
`replica.login_providers`, the IDs of the providers a replica lists, read by `LoginProvidersListedElsewhere` of
[cluster.sql](../../internal/meta/postgres/queries/cluster.sql). Expand phase only.

**00382_bastion_usage_report** ([bastion.md](../spec/bastion.md) R-BAS-016, Q-BAS-30161): `bastion_usage_report` (`bastion_id` cascading
with `bastion`, `stream`, `sequence`, `reported_at`; export class `transient`), the number of the last batch taken per start of a
Bastion replica. `BastionUsageReportTake` raises it in one statement and says whether the batch is new; `BastionUsageReportPrune` deletes
rows older than `bastions.downloads.max_age`. Queries in
[bastion_downloads.sql](../../internal/meta/postgres/queries/bastion_downloads.sql). Expand phase only.

**00391_status_badge_endpoint** ([api-and-ui.md](../spec/api-and-ui.md) R-API-087, Q-API-20900): `status_badge.endpoint`, the name of the
endpoint the badge was asked on, part of the primary key. The kept rows go, since none says its endpoint; the next request of an address
writes its row again. Queries in [status_badges.sql](../../internal/meta/postgres/queries/status_badges.sql).

**00393_file_link_order** ([storage.md](../spec/storage.md) R-STOR-112, [api-and-ui.md](../spec/api-and-ui.md) R-API-088, Q-API-36300):
two indexes of `file_link` for its paged lists, those nobody revoked first: `file_link_repository`, made anew over the repository and the
path, and `file_link_repository_order` over the repository alone. Queries in
[file_links.sql](../../internal/meta/postgres/queries/file_links.sql).

**00209_runtime_end_of_life** ([vulnerability-scanning.md](../spec/vulnerability-scanning.md) R-VULN-038, R-VULN-056, Q-VULN-304):
`runtime_eol_line` (`product`, `line`, `release_date`, `eol_from`, `latest`; the lines of the source `eol`, replaced as a whole by an
import), `vuln_source_state.ended_digest` (the digest of the lines with whether each had ended on the day of the last comparison),
`package_runtimes` (`version_id` cascading with `package_versions`, `product`, `declared`) and `package_runtime_reads` (the mark of the
extractor's version, as `package_dependency_reads` of 00139), and a statement trigger on `package_runtimes` that appends the package of a
version whose runtimes were written or removed to `package_grade_due` (00194 is not edited). No key to `repositories`: the rows go with
their version. Every table is `transient` ([tables_runtimes.go](../../internal/meta/postgres/tables_runtimes.go)). Queries in
[package_runtimes.sql](../../internal/meta/postgres/queries/package_runtimes.sql) and `VulnRuntimeNeeds` of
[vuln_api.sql](../../internal/meta/postgres/queries/vuln_api.sql). Expand phase only.
**00210_break_glass_security_keys** ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-048, Q-AUTH-618):
`break_glass_challenge_used` (the SHA-256 of a used security-key challenge and its expiry; export class `transient`,
[tables_break_glass.go](../../internal/meta/postgres/tables_break_glass.go)) and `ui_session.break_glass_key` with the check that only a
session of `auth_method = 'break_glass'` carries one. The challenge route writes no row: the challenge travels in a sealed cookie, and
`ClaimBreakGlassChallenge` in [login.sql](../../internal/meta/postgres/queries/login.sql) inserts it once and deletes the expired rows in
the same statement. Expand phase only.
**00211_namespace_claim_reservations** ([authorization.md](../spec/authorization.md) R-AUTHZ-018 rule 1, Q-AUTHZ-344;
[repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-023): `namespace_claims.reserved` (a manual claim only, a
partial index for the reserved claims of a repository), `namespace_claim_owners` (the owners of a reservation as `package_owner`
holds an owner, export class `data`, cascading with its claim, its principal and its CI issuer, the `a_not_anonymous` trigger), and
`package_owner.reason` admits `reserved` (the CHECK of 00015, `package_owner_reason_check`, replaced). Queries in
[claims.sql](../../internal/meta/postgres/queries/claims.sql) and [ownership.sql](../../internal/meta/postgres/queries/ownership.sql).
Expand phase only.
**00213_vuln_dismissal_until** ([vulnerability-scanning.md](../spec/vulnerability-scanning.md) R-VULN-031, Q-VULN-320): `vuln_finding`
gains `dismissed_until` (the end of a dismissal, NULL for none) and `status_before_dismissal` (one of the open statuses, the one an
ended dismissal returns to), both data in backups as the table is, and the partial index `vuln_finding_dismissed_until` on
`(dismissed_until, id) WHERE status = 'dismissed' AND dismissed_until IS NOT NULL` that the task `vuln-dismissal-expiry` reads
(`VulnDismissalsEndedLock` in [vuln_api.sql](../../internal/meta/postgres/queries/vuln_api.sql)). One transactional step, as 00037 built
the table's other indexes: the index covers the dismissed findings with an end only. Expand phase only.

## The database's repository of the image scanning (00089)

[00089_vuln_image_db_drop](../../internal/meta/postgres/migrations/00089_vuln_image_db_drop.sql) removes the private slot of the image
scanning's database (vulnerability-scanning.md R-VULN-044, Q-VULN-173): it deletes the row of `vuln_image_db` first, so that the table's
statement trigger releases the archive's blob reference and the collection removes the object, then drops the table and its registration
([tables_vuln.go](../../internal/meta/postgres/tables_vuln.go)). The database in use is now the row of the source `trivy`, ecosystem `OCI`,
in `vuln_source_state` (`etag` the layer's digest, `archive_sha256` its bytes; `VulnImageDBGet` in
[vuln_image.sql](../../internal/meta/postgres/queries/vuln_image.sql)); the migration keeps that row, whose digest is the published
layer's (Q-VULN-191). It also creates the function `vuln_image_database_in_use(sha256 bytea)`, the exemption the remote-cache cleanup
applies to every candidate (storage.md R-STOR-045, Q-VULN-190): `STABLE`, one indexed read of the source's row. Migration 00238 makes it
read the row of either tool, `grype` or `trivy` (vulnerability-scanning.md R-VULN-057).

## The scanner replicas (00090)

[00090_scanner_replica](../../internal/meta/postgres/migrations/00090_scanner_replica.sql) is an expand step of the scanner replicas
(operations-and-observability.md R-OPS-048, Q-OPS-223): `scanner_replica`, one row per scanner process keyed by its instance UID, with the
kind its client certificate named (`trivy`, `clamav`), what the scanner reported (bounded by `CHECK`s as the route bounds it) and the
times on PostgreSQL's clock. It is apart from `replica`, so no reader of the registry counts a scanner. The statements are in
[cluster.sql](../../internal/meta/postgres/queries/cluster.sql) (`RecordScannerReplica`: the bound of 64 live rows of a kind and the kind of
an existing row in one `INSERT … ON CONFLICT`; `DeleteScannerReplica`; `ListScannerReplicas`, which reads the database version's build
time from `malware_database`; `PruneScannerReplicas`, run by `replica-registry-prune`). The table is registered `Transient` in
[scanner_tables.go](../../internal/cluster/scanner_tables.go): a restore brings back no row, and every scanner reports itself again
within one heartbeat.

## Signatures on artifacts (00092)

[00092_signatures](../../internal/meta/postgres/migrations/00092_signatures.sql) is an expand step of stage 1 of the signatures
([signatures.md](signatures.md), [spec](../spec/signatures.md) R-SIG-003, R-SIG-004, R-SIG-010): `signature_objects` (the original once
per its own SHA-256, as bytes or as the blob of a stored file with a locator), `signatures` (one row per object, part, subject and
subject name, `UNIQUE NULLS NOT DISTINCT`, with the state of its check and the place of its signed content), `signature_attachments`
(where a signature reaches its subject in a repository; `item_id` cascades with the carrier) and `artifact_origins` (who uploaded an
item, and a CI job's claims). No foreign key to `blobs`. The statements are in
[signatures.sql](../../internal/meta/postgres/queries/signatures.sql), batches as parallel arrays; every table is `data`
([tables_signatures.go](../../internal/meta/postgres/tables_signatures.go)). The number is 00092 because 00091 belongs to a change
that lands beside it; the runner needs numbers without a gap, so the two land together or the later one is renumbered.

## The purge of a retired repository's signature attachments (00093)

[00093_upstream_purge_signatures](../../internal/meta/postgres/migrations/00093_upstream_purge_signatures.sql) replaces
`upstream_repository_purge` of 00086 with one delete added: the purge of a retired well-known repository (R-REPO-067 step 5,
[wellknown.md](wellknown.md)) removes its `signature_attachments`, which are content; the signatures and objects they leave are the
store's orphans for the job of R-SIG-011, and `artifact_origins` goes with the items.

## A signature's publisher statement (00248)

[00248_signature_publisher](../../internal/meta/postgres/migrations/00248_signature_publisher.sql) is an expand step of R-SIG-080: the
scheme `pep740` in `signature_objects`' `CHECK`, and `signatures.publisher` (jsonb, an object of at most 8 KiB as text; the store writes
at most 4 KiB compact, jsonb's text form adds spaces). The statement is part of the row's unique key (Q-SIG-457): the same attestation under
two statements is two rows, one without a statement is one row.

**The key holds `text_sha256(publisher::text)`** in place of the column
([00431_signature_publisher_digest](../../internal/meta/postgres/migrations/00431_signature_publisher_digest.sql), the unique index
`signatures_object_part_subject_publisher`, `NULLS NOT DISTINCT`;
[Q-SIG-110100](../spec/signatures.md#q-sig-110100--the-key-of-a-signature-holds-the-sha-256-of-its-publisher-statement)). Every `ON CONFLICT` in
[signatures.sql](../../internal/meta/postgres/queries/signatures.sql) and
[signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql) names that expression, and every join on the key compares
`publisher::text`, never the `jsonb`: `1.0` and `1.00` are equal there and two rows here.

## The trust step's held epoch (00253)

[00253_signature_held_epoch](../../internal/meta/postgres/migrations/00253_signature_held_epoch.sql) is an expand step of R-SIG-028:
`signature_settings.held_epoch` (bigint, default 0), the anchor epoch under which the trust step last handed the held provenances
(`SignatureHeld` in [signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql)) to the follower of the verdicts.
`SignatureSetHeldEpoch` writes it as the last statement of that transaction, only while `anchor_epoch` is still the same.

## A signature's arrivals (00257)

[00257_signature_arrivals](../../internal/meta/postgres/migrations/00257_signature_arrivals.sql) is an expand step of R-SIG-011
(Q-SIG-494): `signatures.arrivals` (bigint, default 0). `SignatureBlobArrived` adds one on every row of the committed blob that is due
or that it makes due, `SignatureDueRows` reads it with the row, and `SignatureDefer` writes only while it is still that count, so a
check's deferral never lands over a commit that followed its read.

## The scheme apk-rsa (00308)

[00308_signature_scheme_apk_rsa](../../internal/meta/postgres/migrations/00308_signature_scheme_apk_rsa.sql) is an expand step of
R-SIG-006: the scheme `apk-rsa` (a v2 apk package's RSA signature, [formats/alpine.md](../spec/formats/alpine.md) R-APK-024) in
`signature_objects`' `CHECK`.

## The scheme gem-x509 (00315)

[00315_signature_scheme_gem_x509](../../internal/meta/postgres/migrations/00315_signature_scheme_gem_x509.sql) is an expand step of
R-SIG-006: the scheme `gem-x509` (a `.gem`'s signatures of its entries, [formats/rubygems.md](../spec/formats/rubygems.md) R-GEMS-027) in
`signature_objects`' `CHECK`.

## The mode and the theme of a user's preferences (00320)

[00320_preferences_theme](../../internal/meta/postgres/migrations/00320_preferences_theme.sql) splits the look of R-API-021 into two
choices ([api-and-ui.md](../spec/api-and-ui.md) R-UI-293, Q-UI-2421): the column `theme`, which held the mode, is renamed `scheme`
(`light`, `dark`) with its check, and a new `theme` holds the colours (`cold`, `warm`, `NULL` for the installation's). A rename and a
nullable column without a default rewrite no row; no data moves, as the stage allows. The installation's theme is no column: it is the
`system_state` key `theme` ([sysstate/theme.go](../../internal/sysstate/theme.go)), as the time format's.

## The advisory records by identifier (00321)

[00321_vuln_advisory_id](../../internal/meta/postgres/migrations/00321_vuln_advisory_id.sql) is an expand step of R-VULN-020
([Q-VULN-393](../spec/vulnerability-scanning.md#q-vuln-393--a-search-by-advisory-reads-the-ids-of-the-advisorys-findings-first-and-the-list-reads-them-by-the-primary-key)):
the index `vuln_advisory_id` on `vuln_advisory (id)`, not unique. The search by advisory looks the identifier up with `id = X OR
aliases @> … OR upstream @> …`, a bitmap of three indexes; the primary key leads with the ecosystem, so without it every supported version
scanned the table. `TestR_VULN_028_TheSearchesOfTheDashboardAtScale` bounds the records the search reads.

## The trigram indexes of the findings' search (00322)

[00322_vuln_text_search](../../internal/meta/postgres/migrations/00322_vuln_text_search.sql) is an expand step of R-VULN-020
([Q-VULN-395](../spec/vulnerability-scanning.md#q-vuln-395--the-free-text-search-q-reads-the-records-and-then-the-findings-it-matches-through-trigram-indexes)),
on pg_trgm of 00214:

| Object | What it serves |
|---|---|
| `vuln_trgm_fold(t)` | `t` with the Kelvin sign and the long s written as `k` and `s`: the two code points outside ASCII that share a class of `textfold.Pattern` with an ASCII letter, and through which pg_trgm, under the C classification, reads no trigram. The statements compare it with `q_trgm`, the pattern without them, which matches exactly when the pattern matches `t` |
| `vuln_advisory_text(summary, id, aliases)` | the record's searched text in one value, the parts joined by U+001F and folded the same way; `IMMUTABLE` and not inlined, so a query calls it to use the index; its body names only functions of `pg_catalog`, which PostgreSQL requires of an index expression in `ANALYZE` and `REINDEX` |
| `vuln_advisory_text_trgm` | GIN `gin_trgm_ops` on that function, without a pending list: `VulnSearchRecords` reads the records whose text matches `q_trgm` and checks each part with `textfold.Pattern(q)` |
| `vuln_finding_text_trgm` | GIN `gin_trgm_ops` on `vuln_finding (package_fold, vuln_trgm_fold(advisory_id))`, without a pending list: the `LIKE` of the folded package name and the pattern of the finding's identifier, in `VulnSearchFindings` and the list's walk |

A `q` without three ASCII letters or digits in a row has no trigram and reads no records first
([H-4378](../security/vulnerability-scanning.md#h-4378--a-search-text-without-three-ascii-letters-or-digits-in-a-row-or-matched-by-more-than-1000-advisory-records-tests-each-finding-of-the-scope)).
`TestR_VULN_028_TheSearchesOfTheDashboardAtScale` bounds the rows each `q` reads.

## Hex's tables (00332, 00339)

[00332_hex](../../internal/meta/postgres/migrations/00332_hex.sql) adds the tables of the Hex format (formats/hex.md R-HEX-012):
`hex_releases`, a row per release keyed by repository, name and version, its tarball and documentation items `ON DELETE SET NULL`;
`hex_packages` and `hex_key_lists`, which a remote fills from its upstream's verified files. All three cascade from `repositories` and
are emptied by `upstream_repository_purge`; a restore's purge keeps the key lists. [00339_hex_retirement_message](../../internal/meta/postgres/migrations/00339_hex_retirement_message.sql) lets
a retirement's message hold a reason of the platform's yank, 512 characters (Q-HEX-62). The format's page describes them
([hex.md](hex.md#the-tables)).

## CRAN's tables (00327)

[00327_cran](../../internal/meta/postgres/migrations/00327_cran.sql) adds the tables of the CRAN format (formats/cran.md R-CRAN-008):
`cran_files`, a row per stored package file, `cran_names`, one spelling per name in lower case, and `cran_directories`, a contrib
directory's revision, the column `RegisterRevisionColumn` names. The format's page describes them ([cran.md](cran.md#the-tables)); no
`lower(` in SQL (R-HA-013): the store folds the name in Go.

## The revision of a download kept in sync (00324)

[00324_remote_download_sync_revision](../../internal/meta/postgres/migrations/00324_remote_download_sync_revision.sql) is an expand step
of R-CUR-027 ([Q-CUR-303](../spec/remote-curation.md#q-cur-303--a-sync-is-edited-in-the-dialog-that-set-it-up)):
`remote_download_syncs.revision`, the ETag a person's edit names. `RemoteDownloadSyncUpdate` and a `RemoteDownloadSyncSetPaused` that
changes the state raise it; a run (`RemoteDownloadSyncRan`) does not.

## The VS Code extension tables (00328)

[00328_vsx](../../internal/meta/postgres/migrations/00328_vsx.sql) is an expand step of R-VSX-013 to R-VSX-015
([vsx.md](vsx.md)), registered in [store.go](../../internal/formatdata/vsx/store.go) as export class `data`; the statements are
[vsx.sql](../../internal/meta/postgres/queries/vsx.sql). No table holds a blob; the items do.

| Table | What it holds |
|---|---|
| `vsx_extensions` | An extension a repository knows, by its ID folded (`namespace.name` in lower case), with the spelling, the display name and the facts of the upstream's document as written (`jsonb`, at most 256 KiB) |
| `vsx_versions` | A version and target platform of an extension with what the upstream's page listed (pre-release, engine, dependencies, pack, whether a `.sigzip` and a `.sha256` were listed, the key) and the page it came from; `page = ''` is a version a fill holds after its page no longer lists it (R-VSX-013). Cascades from `vsx_extensions` |
| `vsx_files` | The check of each stored `.vsix`: its item, version and platform, and `signature` (`verified`, `not_signed`, `key_unavailable`) with the key's ID. Cascades from `items` and `repositories` |

The step adds `openvsx-ed25519` to `signature_objects`' scheme `CHECK` (R-SIG-006) and redefines `upstream_repository_purge` as 00323's
with the deletes of `vsx_files` and `vsx_extensions` (R-REPO-067); the area `conventions` checks both lists.

[00330_vsx_seen_at](../../internal/meta/postgres/migrations/00330_vsx_seen_at.sql) is an expand step of R-VSX-022
([Q-VSX-61](../spec/formats/vsx.md#q-vsx-61--the-release-age-counts-from-the-upstreams-timestamp-else-from-the-rows-first-write)):
`vsx_versions.seen_at` (`timestamptz NOT NULL DEFAULT now()`), when the remote first wrote the version's row. `VsxPutVersion`'s upsert
leaves it; the release age reads it where the upstream wrote no `timestamp`.

[00338_vsx_file_contents](../../internal/meta/postgres/migrations/00338_vsx_file_contents.sql) is an expand step of R-VSX-013
([Q-VSX-85](../spec/formats/vsx.md#q-vsx-85--a-stored-vsixs-row-keeps-what-the-file-says-of-itself), ADR-896): `vsx_files.contents`
(`jsonb`, at most 2 MiB, what `package.json` and `extension.vsixmanifest` say) and `vsx_files.assets` (`text[]`, the documents the archive
holds), written with every stored `.vsix`. A local's `vsx_versions` and `vsx_extensions` are written from them.

## The upstream CVEs of an advisory (00309)

[00309_vulnerability_upstream](../../internal/meta/postgres/migrations/00309_vulnerability_upstream.sql) is an expand step of R-VULN-006
([Q-VULN-392](../spec/vulnerability-scanning.md#q-vuln-392--the-upstream-cves-are-a-column-of-the-record-written-at-import)):
`vuln_advisory.upstream` (`text[]`, the CVEs of a record's `upstream[]` that are no alias), its GIN index without a pending list, and the
partial index `vuln_advisory_known_exploited` of the flagged records. No backfill: the package raised `match.AdapterVersion`
of every ecosystem, so the next run imports each in full.

## The licence a RustSec record states (00381)

[00381_vulnerability_record_license](../../internal/meta/postgres/migrations/00381_vulnerability_record_license.sql) is an expand step of
R-VULN-003 ([Q-CARGO-13021](../spec/formats/cargo.md#q-cargo-13021--a-rustsec--record-names-the-licence-it-states)): `vuln_advisory.license`
(`text`, `''` for a record of any other source). No backfill: `match.AdapterVersion` of `crates.io` rose to 4, so its next run imports
that ecosystem in full.

## Named outbound proxies (00262)

[00262_outbound_proxies](../../internal/meta/postgres/migrations/00262_outbound_proxies.sql) is an expand step of R-REPO-037: the table
`outbound_proxies` (name, URL, user, `password` sealed or `password_ref`, `bypass_hosts`, `default_scopes`, `revision`, who and when) of
export class `data` ([tables_outbound_proxies.go](../../internal/meta/postgres/tables_outbound_proxies.go)), and the `cluster_epoch` row
of the change area `outbound_proxies`, which reloads every replica's snapshot. [internal/outboundproxies](../../internal/outboundproxies/store.go)
is the one door to it. Every write takes `LOCK TABLE outbound_proxies IN SHARE ROW EXCLUSIVE MODE` before it checks that a scope has one
default (the lock conflicts with itself and with row writes, not with reads, `FOR KEY SHARE` or the backup's `ACCESS SHARE`). A
repository write that names a proxy holds its row `FOR KEY SHARE` (`ShareOutboundProxy`); a delete locks the row `FOR UPDATE` and then
reads the remote documents that name it, so neither misses the other (Q-REPO-571). Tested by `TestR_REPO_037_TheOutboundProxyOperations`
([outbound_proxies_test.go](../../test/integration/api/outbound_proxies_test.go)).

## A project's provisioning choices (00263)

[00263_ci_project_provisioning](../../internal/meta/postgres/migrations/00263_ci_project_provisioning.sql) is an expand step of
R-CI-041: `ci_mappings_provisioning_options` lets a mapping of the tier `project:<key>` carry `options.provisioning` only as
`{"projects": ["<key>"]}`, its own project; the installation's tier still requires an object and every other tier none.
`CiExchangeLockMappings` reads with each mapping `writer_owns`, whether the user who last wrote it is an active Owner of its project now
(directly or through a group), and `CiProvisioningWriters` lists the same for the project's page
([ci_mappings.sql](../../internal/meta/postgres/queries/ci_mappings.sql)).

## A level's folders alone (00264)

[00264_items_child_folders](../../internal/meta/postgres/migrations/00264_items_child_folders.sql) is an expand step without a
transaction: `CREATE INDEX CONCURRENTLY items_child_folders ON items (repo_id, parent_path, path) WHERE kind = 'folder' AND trashed_at
IS NULL`. It serves `files=false` of the children listing ([storage.md](../spec/storage.md) R-STOR-017, Q-STOR-780), which the copy
dialog's browse asks: `ListChildFoldersDirect` of [files.sql](../../internal/meta/postgres/queries/files.sql) writes `kind = 'folder'`
out instead of switching a filter by a parameter, so that a prepared statement's generic plan still matches the partial index; with a
parameter it would fall back to `items_children` and every file of the level. A file's write pays no entry. Measured on a stack of 4,500
files in 320 folders: the custom and the generic plan both read `items_child_folders` alone (the comment of the statement). Since 00364
the index holds the name in place of the path ([below](#a-path-of-2048-bytes-in-every-key-00364)).


## The global offline switch (00265)

[00265_proxy_offline_switch](../../internal/meta/postgres/migrations/00265_proxy_offline_switch.sql) is an expand step of R-REPO-031: the
one row of `proxy_offline_switch` (`enabled`, `reason` of at most 500 characters, `revision`, who and when) of export class `data`
([tables_proxy_offline.go](../../internal/meta/postgres/tables_proxy_offline.go)), `revision` registered as a revision column. A change
notes the existing area `upstream_state` with `{"offline": …}`; [internal/proxy/offline](../../internal/proxy/offline/offline.go) is the
one door to it ([proxy_offline.sql](../../internal/meta/postgres/queries/proxy_offline.sql)).

## The client certificates for upstreams (00266)

[00266_client_certificates](../../internal/meta/postgres/migrations/00266_client_certificates.sql) is an expand step of R-REPO-034: the
table `client_certificates` of R-REPO-034's sketch (name, the chain as PEM, the private key sealed, the leaf's subject, issuer, validity
and SHA-256 fingerprint, who and when) of export class `data`
([tables_client_certificates.go](../../internal/meta/postgres/tables_client_certificates.go)); `private_key` is registered as a sealed
column (re-sealed by `secrets-reencrypt`), and the change area `client_certificates` starts with an epoch row. The repositories that
name a certificate are read from the repository documents (`remote.clientCertificate`), as a proxy's references are
([client_certificates.sql](../../internal/meta/postgres/queries/client_certificates.sql)).

## A client certificate's hosts (00267)

[00267_client_certificate_hosts](../../internal/meta/postgres/migrations/00267_client_certificate_hosts.sql) adds
`client_certificates.hosts` (text array, at most 20 patterns, no default) of Q-REPO-593: the hosts a certificate is presented to,
written once by `InsertClientCertificate` and read by the list and by `ShareClientCertificate`, which the save of a remote takes to
refuse an upstream host outside them. A row stored before the migration has an empty list and is presented to no host.

## A remote npm version's repository (00252)

[00252_npm_remote_repository](../../internal/meta/postgres/migrations/00252_npm_remote_repository.sql) is an expand step of R-SIG-084:
`npm_remote_versions.repository` (text, at most 4 KiB), the version entry's `repository` normalized by the fill that stored the
document (`''` for one that is no URL so read), NULL for an entry without it. `NPMRemoteUpsertVersions` writes it with the other facts,
so it follows the stored document; `NPMRemoteVersionRepositories` in [npm_remote.sql](../../internal/meta/postgres/queries/npm_remote.sql)
reads it when a remote's attestations are recorded.

## A tag's earlier images (00254)

[00254_oci_tag_history](../../internal/meta/postgres/migrations/00254_oci_tag_history.sql) is an expand step of R-OCI-058:
`oci_tag_history`, one row per `(repo_id, name, tag, digest)` with `replaced_at` and `replaced_by` (a principal's id, no foreign key, as
`items.created_by`: a push never fails on it). The foreign key `(repo_id, name, digest)` to `oci_manifests` with `ON DELETE CASCADE` is
the row's only bound: the untagged retention's sweep (R-OCI-018) removes the manifest and the row goes with it; no blob column, so a row
holds nothing against garbage collection. `OCITagHistoryRecord` in [oci_tag_history.sql](../../internal/meta/postgres/queries/oci_tag_history.sql)
is an `INSERT … SELECT` from `oci_manifests` in the commit's transaction (a manifest the same removal took records nothing) that renews a
returning digest's row; `OCIEarlierImages` reads the newest rows of a version's tag whose manifest item is live, with what the page shows
of each, by the index `oci_tag_history_newest`.

## The formats' wire behaviour of the signatures (00096)

[00096_signature_wire](../../internal/meta/postgres/migrations/00096_signature_wire.sql) is an expand step of stage 1's package 3
([signatures.md](signatures.md), [spec](../spec/signatures.md) R-SIG-026, R-SIG-031, R-SIG-067, Q-SIG-106):

- `signature_fetches`: the state of the background fetch of a remote's signatures, which stage 3's gate reads as well. One row per
  repository and target (OCI `<name>@sha256:<hex>`, npm `<name>@<version>` and `keys`) with the item's digest in `subject_sha256` (indexed for
  the gate), `queued_at` while a run is due or running, `fetched_at` for the last run that asked the upstream to the end, `attempts` and
  `failed_at` for runs that failed. `transient` for backups; it cascades with the repository, goes with an OCI manifest's row (the OCI data
  port's `RemoveManifest`) and is purged with a retired well-known repository.
- `ansible_version_signatures`: the signatures a client posted for a local Ansible Galaxy version, cascading with the version row; `data`.
- `upstream_repository_purge` is replaced again: the body of 00093 (with `signature_attachments`) and the delete of `signature_fetches`.

The statements are in [signature_fetch.sql](../../internal/meta/postgres/queries/signature_fetch.sql) and
[ansible_local.sql](../../internal/meta/postgres/queries/ansible_local.sql).
## Signatures: trust anchors and the trust step (00098)

[00098_signature_trust](../../internal/meta/postgres/migrations/00098_signature_trust.sql) is an expand step of package 2 of the signatures
([signatures.md](signatures.md), [spec](../spec/signatures.md) R-SIG-008, R-SIG-012, R-SIG-015, R-SIG-017, R-SIG-019, R-SIG-020):
`signatures.evidence` (what the trust step judges a signature by without reading content, at most 512 KiB, Q-SIG-109),
`signature_settings` (one row: the switch for project Owners, the anchor epoch, discovery's cursor and pass, the daily retry of failed,
the trust root task's last failure), `signature_anchors` (the four kinds in four scopes, `project_id uuid REFERENCES project` for a project's,
unique per scope, project and key), `signature_blocks` (unique per kind, value and issuer), `signature_trust` (one row per signature and
scope, `project_id` NULL for the installation's, with the epoch it was computed under) and `signature_trust_roots` (the public
Sigstore root and npm's keys in use, refreshed or recorded from the release by `quader migrate`, with the TUF snapshot's version number;
since [00360_signature_trust_metadata](../../internal/meta/postgres/migrations/00360_signature_trust_metadata.sql) also the TUF root, the
targets metadata and npm's delegated role the last refresh verified, each with its own version, Q-SIG-2200, and since
[00365_signature_trust_snapshot](../../internal/meta/postgres/migrations/00365_signature_trust_snapshot.sql) the TUF snapshot as
`tuf/snapshot.json`, Q-SIG-4040). It also registers the change area `signature_anchors` in `cluster_epoch`.
No table references `repositories`. The statements are in [signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql);
`signature_trust` is `transient` (after a restore the trust job computes every row again from the restored fields), the others are `data`
([tables_signatures.go](../../internal/meta/postgres/tables_signatures.go)). The number 00098 follows 00097_usage_certificate.

[00100_signature_trust_names](../../internal/meta/postgres/migrations/00100_signature_trust_names.sql) renames two of its columns that
carried a name of the revision-column rule without being revision columns (R-ARCH-009): the trust row's copy of the anchor epoch is
`signature_trust.anchor_epoch` (the name of the counter it copies, with its index `signature_trust_anchor_epoch`, which
holds the signature too since 00445), and the TUF snapshot's
number is `signature_trust_roots.tuf_version_number`, a number of the update repository that a restore must not raise. Only the ETags
`signature_settings.version` and `signature_anchors.version` are registered ([signatures.md](signatures.md#the-flow)).

## The signing identity and the job signing (00101)

[00101_signing_identity](../../internal/meta/postgres/migrations/00101_signing_identity.sql) is an expand step of package 1 of the signatures'
stage 2 ([signatures.md](signatures.md#stage-2-quader-signs), [spec](../spec/signatures.md) R-SIG-045 to R-SIG-049, R-SIG-059):
`signing_identities` (one row per key and certificate: the source, the state with a partial unique index each for `pending`,
`announced` and `current`, the public key and its SHA-256, npm's keyid, an upload's `sealed_key` under the key ring (NULL for the files of
the Helm values and for a retired identity, Q-SIG-149), the pending request, the DER leaf, its SHA-256 (unique), the chain, the names, the
validity and the times of the states), `signing_work` (a row per kind and item, `item_id REFERENCES items ON DELETE CASCADE`, the reason,
the priority, the attempts, `failed` and the code of the last attempt, the index of the due rows), `signing_settings` (one row: the last
refused pair of the files, the daily retry, the hourly report per kind and code, discovery's cursor per kind, Q-SIG-148) and
`signatures.identity_id REFERENCES signing_identities` with `signatures_issued` (Q-SIG-152). It registers the change area
`signing_identities` in `cluster_epoch`. No table references `repositories`, so the purge of a retired well-known repository needs none of
them; no column is a revision (R-ARCH-009). The statements are in [signing.sql](../../internal/meta/postgres/queries/signing.sql); the
three tables are `data` ([tables_signing.go](../../internal/meta/postgres/tables_signing.go)). The sealed column is registered by
`internal/signing/key` and walked by `secrets-reencrypt`. The number 00101 follows 00100_signature_trust_names.

[00223_signing_key_types](../../internal/meta/postgres/migrations/00223_signing_key_types.sql), an expand step, lets `npm_keyid` be NULL:
a key that is not ECDSA P-256 has no npm keyid ([Q-SIG-53](../spec/signatures.md#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only)). The type is not a column; the
store reads it from `public_key`. `NPMLocalDocument` and `NPMLocalVersion` serve no signature while the current identity has no keyid.

[00224_credential_issuer](../../internal/meta/postgres/migrations/00224_credential_issuer.sql), an expand step, records who issued a
credential ([Q-AUTHZ-430](../spec/authorization.md#q-authz-430--a-credential-reads-as-external-while-the-user-who-issued-it-is)):
`api_token.issuer_id` and `ci_mappings.written_by` reference `principal ON DELETE SET NULL`, and `issuer_was_external` and
`writer_was_external` keep what the user was when it was deleted. The trigger `principal_issuer_gone` (`BEFORE DELETE` on a user's
`principal` row) sets them while the user's flag and memberships still exist, by the rule of R-AUTH-044; the local administrator never
counts. Rows of an earlier release record no issuer and read as before.

## The gate per repository of the signatures (00102)

[00102_signature_gate](../../internal/meta/postgres/migrations/00102_signature_gate.sql) is an expand step of stage 3's first package
([signatures.md](signatures.md#stage-3-package-1-the-gate-per-repository-built), [spec](../spec/signatures.md) R-SIG-063, R-SIG-066,
R-SIG-073):

- `oci_manifests.attachment`: the OCI format recognised the manifest at its commit by its content as a carrier of signatures, attestations or
  SBOMs (`oci.IsAttachment`: every layer of a type of R-SIG-023, and under an image's config read and no archive,
  [00429](#the-layers-an-attachment-waits-for-00429)); the gate passes it. Migration 00168 recomputed the rows of before from
  their `blobs`, and a row whose blobs do not prove it reads false and is judged as an artifact.
- `oci_manifests.image` (migration 00168): the manifest is a container image the image scanning scans (`oci.IsImage`, R-VULN-033). The rows
  of before were set from their `blobs`; a row without them is an image (scanned, fail closed).
- `signature_anchors.narrowed_epoch` and `signature_blocks.anchor_epoch`: the anchor epoch of the write that narrowed an anchor, and the one
  a block's creation raised; the gate subtracts them from an older trust row (R-SIG-066). Neither is a revision column (R-ARCH-009), so
  neither carries a name the rule claims.
- `signature_refusals`: one row per repository and refused artifact (the last reason, the first and the last refusal, the count), cascading
  with the repository, purged with a retired well-known repository (`upstream_repository_purge` is replaced again: the body of 00096 and
  the delete of `signature_refusals`), `transient` for backups.

The statements are in [signature_gate.sql](../../internal/meta/postgres/queries/signature_gate.sql) and the OCI data port's `OCIGateFacts`
([oci_manifests.sql](../../internal/meta/postgres/queries/oci_manifests.sql)). The number 00102 follows 00101_signing_identity.

## npm's registry signatures (00103)

[00103_npm_registry_signatures](../../internal/meta/postgres/migrations/00103_npm_registry_signatures.sql) is an expand step of package 2 of
the signatures' stage 2 ([signatures.md](signatures.md#package-2-of-stage-2-built), [spec](../spec/signatures.md) R-SIG-048 to R-SIG-050,
R-SIG-054): the CHECK of `signature_attachments.source` gains `issued`, the attachment of a signature Quader made with its signing identity,
which the job signing alone writes and removes (stage 1's `SignatureReplaceAttachments` leaves it alone); and `signing_settings.served`
(jsonb, per kind the ids of the identities whose signatures the documents served at the job's last look, Q-SIG-160). No new table, no
column that references `repositories`, no revision column. The statements of the kind `npm` are in
[signing_npm.sql](../../internal/meta/postgres/queries/signing_npm.sql); the documents read the served signatures in
[npm_local.sql](../../internal/meta/postgres/queries/npm_local.sql) `NPMLocalDocument` and `NPMLocalVersion`. The number 00103 follows
00102_signature_gate.

## The releases of the signature gate (00104)

[00104_signature_releases](../../internal/meta/postgres/migrations/00104_signature_releases.sql) is an expand step of stage 3's second
package ([signatures.md](signatures.md#stage-3-package-2-releases-previews-and-the-api-built), [spec](../spec/signatures.md) R-SIG-070,
R-SIG-071):

- `signature_releases`: one row per repository and released artifact (its blob, an image's manifest or index), the reason, the gate's reason
  at the grant (`refused_reason`, a reason of R-SIG-068 or `pending`), who granted it and when. It cascades with the repository and is kept
  by the purge of a retired well-known repository (Q-SIG-201, the kept list of
  [purge_test.go](../../test/integration/upstream/purge_test.go)); `data` for backups, and `signature.release.withdrawn` is replayed into a
  restore by the repository's id.
- `signature_trust_anchors` on `signature_trust (anchor_ids)` is replaced: 00098 indexed the installation's rows only (`WHERE project_id IS
  NULL`); the impact of a change of a project anchor reads its project's rows through it.

The statements are in [signature_releases.sql](../../internal/meta/postgres/queries/signature_releases.sql): the releases, the stored files a
preview reads in the order of `items_live_path`, the candidates of the impact (through `signature_trust_anchors` and `signatures_keys`), the
list of refused downloads and the stored file a release names (through `items_blob`); `BastionGatedRepositories` in
[bastion_feed.sql](../../internal/meta/postgres/queries/bastion_feed.sql) reads the repositories whose `config -> 'signatures' ->>
'onlyVerified'` is true. No column is a revision (R-ARCH-009). The number 00104 follows 00103_npm_registry_signatures.

## The receipt attestations (00105)

[00105_receipt_attestations](../../internal/meta/postgres/migrations/00105_receipt_attestations.sql) is an expand step of package 3 of the
signatures' stage 2 ([signatures.md](signatures.md#package-3-the-receipt-attestations-built), [spec](../spec/signatures.md) R-SIG-053,
R-SIG-054, Q-SIG-185): `signing_attestations`, one row per attested item (an item belongs to one repository): the signature, the identity,
the malware state and release the statement names, the blobs it names (`bytea[]` with a GIN index, so a changed verdict finds every
attestation that names the blob), where it is served (`referrer` with the manifest's digest, or `api` with the reason; the partial index on
`(repo_id, referrer)` lets the discoveries leave the job's own referrers out item by item). It goes with its item (`ON DELETE CASCADE`) and
its signature; `repo_id` carries no key, so the purge of a retired well-known repository (which removes the items) needs no line of its own.
`data` for backups. No column is a revision. The attestation's signature and its attachment are written with the source `issued` of 00103
through the signature store's `RecordIssued`, as npm's registry signature is; no batch of stage 1 names that source, so none replaces it.

The statements are in [signing_attest.sql](../../internal/meta/postgres/queries/signing_attest.sql); `SigningPostponeWork` and
`SigningNextDue` in [signing.sql](../../internal/meta/postgres/queries/signing.sql); `SignatureDetachIssuedExcept` in
[signatures.sql](../../internal/meta/postgres/queries/signatures.sql). The trust job (`SignatureTrustMissing`, `SignatureTrustStale`, `SignatureTrustBacklog`) skips a
signature with `identity_id`, and stage 1's discovery (`SignatureDiscoverItems`) leaves the job's referrer manifests out. The number 00105
follows 00104_signature_releases.

## The keys of encrypted stored content (00107)

[00107_storage_keys](../../internal/meta/postgres/migrations/00107_storage_keys.sql) is an expand step of package 2 of the encryption of
stored content ([stored-content-encryption.md](stored-content-encryption.md#package-2-the-keys-as-built), [spec](../spec/storage.md)
R-STOR-083): `storage_keys`, a row per storage key or name key ever drawn or imported, never deleted (00112 lets a destroyed key keep its row without its sealed value, R-STOR-097, [below](#destroyed-storage-keys-00112)), with the key sealed by the key ring under
its `key_id` (the sealed column `keys.Column()`); CHECKs that the identifier names the row's kind, connection and generation (Q-STOR-324), a
unique key per connection, kind and generation and a partial unique index of the active key per connection and kind, which decides two
replicas that draw at once; no foreign key, since `storage_connections` is transient in a backup and a key outlives its connection. Export
class `data` ([tables_storage_keys.go](../../internal/meta/postgres/tables_storage_keys.go)). It also adds `storage_connections.keyed_names`,
`upload_sessions.sealed_data_key` (the sealed column `keys.SessionColumn()`) and `sealed_segments`, `upload_session_parts.stored_size` and
`stored_sha256`, which package 3 writes, and the row `storage_keys` of `cluster_epoch`. The statements are in
[storage_keys.sql](../../internal/meta/postgres/queries/storage_keys.sql). No column is a revision. The number 00107 follows
00106_object_store_connections.

## Destroyed storage keys (00112)

[00112_storage_keys_destroyed](../../internal/meta/postgres/migrations/00112_storage_keys_destroyed.sql) is an expand step of package 7 of
the encryption ([stored-content-encryption.md](stored-content-encryption.md#package-7-destroying-a-retired-connections-keys-as-built),
[spec](../spec/storage.md) R-STOR-097, R-STOR-103): `storage_keys.sealed_key` becomes nullable and `destroyed_at` joins it; the state's
CHECKs of 00107 (the column CHECK `storage_keys_state_check` and the third table CHECK, which PostgreSQL named `storage_keys_check2`) are
replaced by four named ones: the state is `active`, `retired` or `destroyed`, `retired_at` is set unless the row is active, and a destroyed
row, and only it, has no sealed value and a `destroyed_at`. `storage_key_exports` records every export (when, the pod, the identifiers it
listed), export class `data` ([tables_storage_keys.go](../../internal/meta/postgres/tables_storage_keys.go)), so that a destruction reports the
exports made before it, also after a restore. A destroyed key's sealed value is NULL, never a marker, so the sealed-column registry, the
backup's `secrets.keyIds` and the walk of `secrets-reencrypt` skip it (the walk's statement reads `sealed_key IS NOT NULL`). The number 00112
follows package 4's 00111 (`backup_blob_pin.pool`), which another worktree builds: the runner refuses a gap, so 00112 lands after 00111, or
is renamed when it lands first.

## The curation of a remote repository (00114)

[00114_remote_curation](../../internal/meta/postgres/migrations/00114_remote_curation.sql) is the expand step of the contracts package of
T-24 ([remote-curation.md](remote-curation.md#c--contracts), [spec](../spec/remote-curation.md) R-CUR-006, R-CUR-011, R-CUR-015,
R-CUR-016, R-DEB-036). New tables, keys and indexes inline: `remote_delivery_requests` (one open entry per repository and subject, a
partial unique index) with `remote_delivery_request_askers` (an index by person for a person's own entries),
`remote_delivery_rules` (the subject is the identity: a unique index over the kind and the coalesced pattern, name and version),
`remote_download_bulks` and `remote_download` (the list index, the partial index of due waiting rows, the partial unique index of the one
waiting or running row of a version, the bulk's rows, the finished rows for the retention), `remote_examinations` (by age), and
`deb_remote_descriptions` (the long descriptions of a parsed `i18n/Translation-en`, removed with their index by a foreign key to
`deb_remote_indexes`, joined on `(repo_id, dir, md5)`). Columns with constant defaults: `repositories.delivery_rules_revision` (a registered
revision column, raised by a restore), and `deb_remote_entries.provides`, `description` and `description_md5`. Every table is export class
`data` ([tables_remote_curation.go](../../internal/meta/postgres/tables_remote_curation.go); the Debian one in
[tables_deb.go](../../internal/formatdata/deb/tables_deb.go)). No query reads the tables yet; `TestR_CUR_011_TheVocabularyIsTheMigrations`
in `internal/remotecuration` holds the CHECK lists to the domain package's constants. The step replaces `upstream_repository_purge` (the one of 00102) with the deletes of `remote_download`, `remote_download_bulks` and `remote_examinations`; the rules and the requests stay with a retired repository (Q-CUR-111).

## A collection's deprecation (00137)

[00137_ansible_collection_deprecations](../../internal/meta/postgres/migrations/00137_ansible_collection_deprecations.sql) adds
`ansible_collection_deprecations`, one row per deprecated collection of a repository ([formats/ansible.md](../spec/formats/ansible.md)
R-ANS-060, [api-and-ui.md](../spec/api-and-ui.md) R-API-085): a local repository's row is set and cleared through the management operation,
with the principal who set it and an optional message of at most 1,024 characters; a remote repository's row is its upstream's flag, written
by the fill of the collection document, without either. No row is a collection that is not deprecated. The key is `(repo_id, name)`, a
foreign key to `repositories` with `ON DELETE CASCADE`. Export class `data` ([tables.go](../../internal/formatdata/ansible/tables.go)); a
restore without the remote caches deletes the remotes' rows with the caches. A remote's rows are content, so `upstream_repository_purge` is
replaced again, the body of 00134 with the delete of `ansible_collection_deprecations`. Expand phase only. The statements are in
[ansible_local.sql](../../internal/meta/postgres/queries/ansible_local.sql) and
[ansible_remote.sql](../../internal/meta/postgres/queries/ansible_remote.sql).

## The changelog of a collection version (00136)

[00136_ansible_changelogs](../../internal/meta/postgres/migrations/00136_ansible_changelogs.sql) adds `ansible_changelogs`, the changelog of
an Ansible collection version read from its archive ([formats/ansible.md](../spec/formats/ansible.md) R-ANS-053, Q-ANS-98): one row per
version whose archive was read for it, local or cached by a remote, with the `generator` that read it (`docgen.Version`), the `format`
(`markdown`, `text`, or `none` for an archive without one), the member it came from, the body (at most 512 KiB) and `truncated`. The row
hangs off `ansible_collection_versions` and goes with it. The table is export class `transient` (R-BAK-004): the reindex reads it again,
and the task `describe` queues that reindex for every repository with a row that is missing or older (`AnsibleDocsStaleRepositories`,
by the id after its cursor, Q-ANS-99). Expand phase only. The statements are `AnsibleChangelog*` and `AnsibleDocsStaleRepositories` in
[ansible_docs.sql](../../internal/meta/postgres/queries/ansible_docs.sql); `AnsibleDocsStaleVersions` also selects a version whose
changelog row is missing or older.

## The roles an Ansible remote read (00134)

[00134_ansible_roles](../../internal/meta/postgres/migrations/00134_ansible_roles.sql) adds `ansible_roles`, the facts of the roles a
remote Ansible Galaxy repository read ([ansible.md](../spec/formats/ansible.md) R-ANS-056): a row per repository and upstream role id with
the owner and name (1 to 64 characters), the description (at most 4,096), the GitHub user, repository and branch, the tags and the
dependencies (JSON arrays), the upstream's download count, the commit and the import time, and the README's state (`none`, `queued`,
`available`, `absent`, `unavailable` with a reason), file name, HTML (at most 512 KiB) and the commit it was fetched for. The statements
are [ansible_roles.sql](../../internal/meta/postgres/queries/ansible_roles.sql); the view joins it to the package `role/<id>` by
`'role/' || role_id`. Export class `transient` ([roles_store.go](../../internal/formatdata/ansible/roles_store.go)): it is derived from
upstream documents, a restore leaves it empty and the next lookup writes it; a restore without the remote caches deletes it with them.
`role_id` is a text that compares byte by byte ([00425_ansible_role_ids](../../internal/meta/postgres/migrations/00425_ansible_role_ids.sql), Q-ANS-41580); a statement
that joins it to a package's name compares in the name's collation, which the index of `packages` has.
The rows are content: `upstream_repository_purge` is replaced again, the body of 00120 with the delete of `ansible_roles`. A `recorded_at`
of `-infinity` marks the facts of a held role its lookup no longer lists; they go with the role's last archive (Q-ANS-14850).
[00135_packages_display_words](../../internal/meta/postgres/migrations/00135_packages_display_words.sql) is one statement without a
transaction: the partial GIN index `packages_display_words` on the words of the lower-cased display name, `WHERE lower(display_name) <>
lower(name)`, built `CONCURRENTLY`, so the search field's suggestions find a role by its owner (R-API-064, Q-UI-1261). It holds only
the rows whose display name is more than the name's casing (Ansible roles today) and writes no row; `name_words` stays the name's, since
a stored generated column that took the display name would rewrite every package. 00172 drops it: the folded words of the display name
are in `search_words`, of which `name_words` is built.
[00162_packages_name_bytes](../../internal/meta/postgres/migrations/00162_packages_name_bytes.sql) is one statement without a transaction
as well: `packages_name_bytes` on `packages ((name COLLATE "C"))`, built `CONCURRENTLY`. The package list compares names bytewise; the walk
of a page in the order of the name and the lookups of the page's packages by their names read it ([packages.md](packages.md#the-package-list-and-the-suggestions-with-50000-packages-h-1683-measured),
H-1683). `packages_name` (00036) has the database's collation and serves neither.

## Who depends on what (00139)

[00139_package_dependencies](../../internal/meta/postgres/migrations/00139_package_dependencies.sql) adds `package_dependencies`, one row
per name a stored version depends on (or provides: `provides`), with its kind as the format names it and its range as written
([api-and-ui.md](../spec/api-and-ui.md) R-API-086, Q-API-455), and `package_dependency_reads`, the mark of a version whose dependencies
the extractor of version `reader` read, which every writer of the version's rows takes first ([packages.md](packages.md#who-depends-on-a-package)).
Both reference `package_versions` with a cascade and have no key to `repositories`: the rows go
with their version, so they are in neither list of the purge's convention test and `upstream_repository_purge` is unchanged.
`repo_id` repeats the version's repository for the index `package_dependencies_by_name (repo_id, name) INCLUDE (version_id, provides)`,
which the read walks for the repositories the caller may read alone (Q-API-458). Both tables are derived and registered `transient`
([tables_dependencies.go](../../internal/meta/postgres/tables_dependencies.go)): a backup does not export them, and the task
`describe` reads the formats' stored rows again after a restore. Expand phase only.
[00407_dependency_name_bytes](../../internal/meta/postgres/migrations/00407_dependency_name_bytes.sql) bounds a name at 1,024 bytes
instead of 256 characters and holds the reckoning of the widest key (Q-API-69930).

## The search of Ansible Galaxy collections (00138)

[00138_ansible_collection_search](../../internal/meta/postgres/migrations/00138_ansible_collection_search.sql) adds the GIN index
`ansible_collection_versions_search` over an expression of `ansible_collection_versions`: the `simple` vector of the namespace and name
(weight A), the tags (`jsonb_to_tsvector` of `collection_info.tags`, B) and the description (C) ([formats/ansible.md](../spec/formats/ansible.md)
R-ANS-057, Q-ANS-120). One statement, `CREATE INDEX CONCURRENTLY` in a step run outside a transaction; no row is written. 00172 replaces
the expression, whose dictionary lowered ASCII letters only, with the stored column `search`.

## Case is folded by Quader (00172)

[00172_case_fold](../../internal/meta/postgres/migrations/00172_case_fold.sql) moves every case fold out of the schema
([ha-and-helm.md](../spec/ha-and-helm.md) Q-HA-511):

| Table | Added | Written by | Read by |
|---|---|---|---|
| `packages` | `name_fold`, `display_fold`, `search_words`; `name_words` rebuilt of `search_words`; `packages_name_fold` | `packages.Insert`, the one caller of `InsertPackage` (`CheckPackageInserts`, Q-HA-571) | the suggestions' statements A and B, the package list's `q` and `name_prefix` |
| `ansible_collection_versions` | `search` (weighted vector), `ansible_collection_versions_search` on it | `CollectionSearch` in the upsert and the reindex | `AnsibleViewFind` |
| `ansible_roles` | `search` | `RoleSearch` in `AnsibleRolesPut` | `AnsibleRoleViewFind` |
| `nuget_version` | `search_fields` (the folded words of title, tags, authors, description and summary) | `foldSearch` in `InsertVersion`, which also folds the parts of `search_doc` (the ID's words of the ID as published, `id.Tokens`) | the field terms of the NuGet search |
| `vuln_finding` (00175) | `package_fold`, `vuln_finding_package_fold` on it and `id` | `store.PackageFold` in `InsertFinding` and the journal's replay | the vulnerability lists' `packagePrefix` (through the index) and `q` |

`oci_tag_sort_key` and `oci_tag_prerelease` match a pre-release suffix letter by letter in both cases (`[aA][lL]…`) instead of through
`lower()`; the suffix is ASCII, so no stored key changes. The columns start empty: `quader migrate` fills every row without them after
the steps (`app.TextFolds`, batches of 500, one transaction each), on every run, so rows a replica of an older release writes are filled
by the next. `TestR_HA_013_NoIndexOrStoredColumnFoldsCase` (integration area `search`) reads the migrated schema; a test fixture that
inserts rows by SQL calls `Stack.FoldText`. 00176 empties `nuget_version.search_fields`: the first writer and the fill of 00172 built the
ID's words of the lower-case ID, so the fill writes every NuGet row again with the words of the ID as published (R-NUGET-010).

## A listing's row decision (00193)

[00193_row_readable](../../internal/meta/postgres/migrations/00193_row_readable.sql) adds two functions over the caller's read compiled
by the decision point ([internal/rowfilter](../../internal/rowfilter), [api-and-ui.md](../spec/api-and-ui.md) Q-API-489):
`readable_packages(filter)` (stable SQL, `jit` off) returns the packages of the filters without a version expression in one set-based
pass, which a statement asks as `p.id IN (SELECT readable_packages(...))`, computed once and probed by hash; `row_readable(repo, name,
version, filter)` (immutable SQL) decides one version, for a filter marked `v` (an exposure rule's version globs). The statements of
[package_view.sql](../../internal/meta/postgres/queries/package_view.sql) and `NuGetSearchScan` (with `filtered`) use both; a statement of
one package takes the filter only when it is versioned, else `Scope.packageRead` decides the package once. On 200,000 versions the
per-version function costs about 13 µs a row and the set-based one a fraction of it ([H-299](../security/permissions.md#h-299--the-cost-of-a-package-list-for-a-caller-with-row-level-grants-depends-on-versions-the-caller-cannot-read)).
`rowfilter.Evaluator` is the same evaluation in Go, and `TestR_API_029_CompiledRowsAgreeInTheDatabase` holds both functions to the
decision point's answers. Expand phase only.

## The item lookup of a download (00280)

[00280_live_item](../../internal/meta/postgres/migrations/00280_live_item.sql) makes the item lookup of every download route
(`GetLiveItem`, R-ARCH-027) the PL/pgSQL function `live_item`, `SET plan_cache_mode = force_generic_plan`
([ADR-604](../decisions.md#adr-604--the-item-lookup-of-a-download-is-a-function-whose-plan-each-server-connection-keeps)). As a statement of
its own it was planned for every download: through a transaction-mode pooler the main pool runs in pgx's Exec mode, which plans each
statement anew, and a prepared statement chose a custom plan every time as well. PL/pgSQL keeps the function's plan for the session, so a
server connection plans it once, behind any pooler; a part of the statement whose kind of facts is not asked is cut when it runs (a
one-time filter on the parameter, a `CASE`). The Go side is [q/live_item.go](../../internal/meta/postgres/q/live_item.go), written by hand
(sqlc reads no column of a function that returns a table): a change of the columns drops and creates the function in a new migration and
changes that file in the same change ([download-statements.md](download-statements.md#adding-a-formats-rows-to-the-lookup)).
`TestR_ARCH_027_TheItemLookupRunsOnThePlanItsConnectionKeeps` (integration area `postgres`) reads the function's plan through
`auto_explain`. Expand phase only.

## The rank terms of the malware scanning are one row (00281)

[00281_malware_rank_terms_one_row](../../internal/meta/postgres/migrations/00281_malware_rank_terms_one_row.sql) replaces the view
`malware_rank_terms` with the same columns over `LIMIT 1` of each of its one-row tables. The tables are never analyzed (autovacuum waits
for 50 changes), the planner took each for hundreds of rows, and a statement joining the view was costed past `jit_above_cost`: each flush's
`MalwareDemand` was compiled before it ran, 20 to 99 ms for a run of 0.1 ms
([Q-HA-566](../spec/ha-and-helm.md#q-ha-566--the-rank-terms-of-the-malware-scanning-are-one-row-so-no-statement-that-joins-them-is-compiled)).
Expand phase only.

## The item lookup runs the parts a call asks for (00282)

[00282_live_item_by_part](../../internal/meta/postgres/migrations/00282_live_item_by_part.sql) replaces the body of `live_item` with the
same parameters and columns: one statement reads the item with its blob, copies, malware verdict and principals, and the block of the
vulnerability scanning, the entry probe and each kind of facts are statements of their own that run only when the call asks for them
([ADR-614](../decisions.md#adr-614--the-item-lookup-runs-only-the-statements-its-call-asks-for)). PostgreSQL starts and ends every node of
a plan on each run, the ones a one-time filter skips as well, so 00280's one plan for every kind spent most of a call on the other kinds'
parts. Each statement keeps its generic plan for the session. Expand phase only.

## A version row stores how it arrived (00283)

[00283_version_arrival](../../internal/meta/postgres/migrations/00283_version_arrival.sql) adds `package_versions.arrived_by` (`upload`,
`copy`, `fetch`; default `upload`, the arrival of a fixture's insert) and gives `package_version_listing` the column as its last, `fetch`
for a remote's tag ([storage.md](../spec/storage.md) Q-STOR-797, Q-STOR-810). `InsertPackageVersion` writes it: `copy` for the writer
`packages.Copying` that `Hooks.OnItemsCopied` binds, else `fetch` in a remote and `upload` in a local repository. The stored rows are
filled as the read had derived them. Expand phase only.

## A remote's documentation set in part is taken up again (00285)

[00285_terraform_doc_resume](../../internal/meta/postgres/migrations/00285_terraform_doc_resume.sql) adds to `tf_doc_sets`
`not_served` (the keys `<kind>/<slug>` of the pages the upstream lists and does not serve, at most 5,000) and `resumes` (the take-ups of the
task `describe` since a run last added a page). `TerraformStartRegistryDocSet` counts `listed` without the pages of `not_served`, so a later
run of the fetch never raises it; `TerraformDocSetsToResume` is the task's selection, at most five take-ups without progress
([formats/terraform.md](../spec/formats/terraform.md) Q-TF-116, Q-TF-117). `TestR_TF_024_TheDocumentationStatementsReadTheirIndexes`
(integration area `postgres`) holds the selection and the search by a resource's name to what they read; the search reads the pages
through `tf_doc_pages_names` in a materialized step, since its generic plan otherwise started at the repositories. Expand phase only.

## A chart's README and values are kept with its row (00286)

[00286_chart_files](../../internal/meta/postgres/migrations/00286_chart_files.sql) adds `helm_versions.chart_files` and
`oci_manifests.chart_files` (the JSON of `chartarchive.Docs`: a Helm chart's README with its file's name, its `values.yaml`, what was
cut at 64 KiB and why an archive was not read to its end; NULL while unread; a CHECK bounds the text at 1 MiB) and
`oci_manifests.chart_layer` (the digest of a chart's content layer, NULL for every other manifest), and fills `chart_layer` of the chart
manifests stored before from their `blobs` ([formats/oci.md](../spec/formats/oci.md) Q-OCI-348, Q-OCI-349;
[formats/helm.md](../spec/formats/helm.md) Q-HELM-42). The partial index `oci_manifests_chart_unread` (asked by the commit of a blob,
`OCIChartWaiting`, and walked by the task `describe`) empties as the job `oci-describe` reads the stored archives. An upload and a
remote's fill read every Helm chart themselves (Q-HELM-901), so 00424 drops `helm_versions_files_unread`. A view reads the column and never
the archive. Expand phase only.

## A version the upstream no longer offers (00289)

[00289_version_upstream_gone](../../internal/meta/postgres/migrations/00289_version_upstream_gone.sql) adds `version_upstream_gone`
(`package_id` cascading with `packages`, `version`, `gone_at`; key `(package_id, version)`): the versions a remote holds whose upstream no
longer offers them ([repositories-and-proxy.md](../spec/repositories-and-proxy.md) R-REPO-079, Q-REPO-620). It is keyed by the package
and the version string, not by a row of `package_versions`, so that a remote OCI or Ollama tag, which has none (`package_version_listing`),
takes a mark too. The queries are [upstream_gone.sql](../../internal/meta/postgres/queries/upstream_gone.sql); `InsertPackageVersion`
deletes the mark of the row it writes, or sets it for a fill whose document leaves the version out (`NewVersion.Unlisted`), and `PackageViewVersions` reads it. Data of the backup. Expand phase only.

## The identities of named locks (00291)

[00291_lock_names](../../internal/meta/postgres/migrations/00291_lock_names.sql) adds `lock_names` (`id`, an `int4` identity;
`category` 7 or 8; `repo_id` cascading with `repositories`; `name`, at most 2 KiB; unique `(repo_id, category, name)`): the second key
of the advisory locks whose subject is a name within a repository, a Debian remote's release directory and a Go module path's fold
([architecture.md](../spec/architecture.md) R-ARCH-017, Q-ARCH-1314). `cluster.LockRepositoryName` locks by the row and inserts it on a
name's first lock; the lock diagnostics join it to name the lock (`ListAdvisoryLocks`). A row stays when its name is gone. Transient in
a backup: a restore starts empty and the next lock inserts the row again. Expand phase only.

## The rows of changes in the audit log (00144)

[00144_audit_change_rows](../../internal/meta/postgres/migrations/00144_audit_change_rows.sql) replaces 00142's key and index with
`audit_row_key(action, repository, unit, actor_type, actor_id, actor_name, token_id, source_ip)` (immutable SQL, a hash as a `uuid`;
an MD5 here, since [00357](#keys-over-a-text-are-sha-256-00357) of SHA-256)
and the partial index `audit_event_row_idx` (the key, `occurred_at`, `id`) over every grouped action of `audit.GroupedEvents` that names a
unit: the downloads and the data keys as before, and from this step the actions of a push (`artifact.deployed`, `package.published`,
`npm.publish`), of a delete (`artifact.deleted`, `oci.manifest.deleted`, `deb.package.deleted`, `npm.unpublish`, `package.deleted`,
`ansible.version.deleted`) and the allowed writes (`authz.write.allowed`)
([operations-and-observability.md](../spec/operations-and-observability.md) R-OPS-056). The key's first part is the act, a `CASE` in the
function's body that maps the actions of a push to `upload` and those of a delete to `delete`: PostgreSQL builds and maintains an index
with the system's schemas as its search path, so an unqualified call of another function of the schema in an index expression is not
found (the first draft's `audit_row_act` failed the migration so). The key holds the actor's name, so that two system actors without a
principal are two callers. `audit_event_actor_name_idx` (`actor_name`, `occurred_at DESC`, where a name is set) makes the filter by an
actor's name an index condition of the events, the rows and the export (Q-OPS-452). No row is written and no column added. The statements
are `ListAuditRowsNewest`, `ListAuditGroupMembers` and `AuditGroupStartKey` in [audit.sql](../../internal/meta/postgres/queries/audit.sql);
a unit test (`TestR_OPS_056_TheStatementsNameTheGroupedActions`) holds their lists of actions, the index's and the key's to
`GroupedEvents`. Expand phase only.

## The rows of downloads in the audit log (00142)

[00142_audit_download_rows](../../internal/meta/postgres/migrations/00142_audit_download_rows.sql) adds the function
`audit_download_key(action, repository, unit, actor_type, actor_id, token_id, source_ip)` (immutable SQL, the MD5 of the seven as a
`uuid`) and the partial index `audit_event_download_idx` on `audit_event` (the key, `occurred_at`, `id`) for the events of
`artifact.downloaded` and `bastion.data_key.handed` that name a unit (`details ->> 'unit'`), which the read of the audit log's rows walks
([operations-and-observability.md](../spec/operations-and-observability.md) R-OPS-054, R-OPS-055, ADR-297). No row is written and no
column added: the events written before name no unit and are not in the index. The index is on the partitioned table, so every
partition has it and `audit_attach_partition()` builds it on each new one when it attaches it; PostgreSQL builds an index of a
partitioned table without `CONCURRENTLY`, so the migration holds a `SHARE` lock on each partition while it reads it (seconds for a
million events, measured in [developer/audit.md](audit.md#the-rows-of-the-screen)). The statements are `ListAuditRowsNewest`,
`ListAuditDownloadMembers` and `AuditDownloadStartKey` in [audit.sql](../../internal/meta/postgres/queries/audit.sql), since 00144 `ListAuditGroupMembers` and `AuditGroupStartKey`. 00144 replaced the function and the index. Expand phase only.

## A download from an upstream is a unit (00140)

[00140_upstream_download_units](../../internal/meta/postgres/migrations/00140_upstream_download_units.sql) makes a row of
`upstream_download_finished` one download of one replica, the unit a person asked for, not one file
([operations-and-observability.md](../spec/operations-and-observability.md) R-OPS-049, R-OPS-051, ADR-295): the columns `unit` (the
unit's key, the rows of one key are merged at the read), `parts` (its files) and `failure_path` (the file that failed it; since 00331
the failure's `file`), and the index
`upstream_download_finished_unit` (`unit`, `finished_at DESC`) that the trim and the read by unit use. The table is transient (R-BAK-004)
and its rows were files: the step removes them first, so that every row the columns describe is a unit, and adds `unit` and `parts`
`NOT NULL` without a default. The statements are `UpstreamDownloadFinishedInsert`, `UpstreamDownloadInterruptedInsert`,
`UpstreamDownloadFinishedTrim` (the rows of the newest 100 units stay) and `UpstreamDownloadFinishedList`. Expand phase only.

## An image's facts (00133)

[00133_oci_image_facts](../../internal/meta/postgres/migrations/00133_oci_image_facts.sql) adds three columns to `oci_manifests`
([formats/oci.md](../spec/formats/oci.md) R-OCI-040, Q-OCI-271): `blobs` (an image manifest's config and layers in its order, jsonb,
at most 256 KiB), `config_digest` (the digest of an image's configuration) and `config_facts` (what the format's bounded reader read of
it, jsonb, at most 256 KiB; NULL while unread), and the partial index `oci_manifests_config_unread` of the rows whose
configuration is still to be read, which the commit of a blob asks and the task `describe` walks; the job `oci-describe` fills the rows
from the repository's own items ([describe.go](../../internal/formatdata/oci/describe.go)). Every image manifest is written with its
blobs, so [00226](../../internal/meta/postgres/migrations/00226_oci_blobs_unread_dropped.sql) drops the second index 00133 made, of image
manifests without them. The rows are derived from the manifest's
and the config's bytes; the table keeps its export class `data` ([tables.go](../../internal/formatdata/oci/tables.go)). Expand phase only.
The statements are `OCIPutManifest`, `OCIConfigWaiting`, `OCIDescribeTarget`, `OCIPutConfigFacts`,
`OCIUndescribedManifests`, `OCITagFacts` (with `OCITagFactsBytes`, asked before it for its size) and `OCIViewDeprecated` (the tags of a Helm chart its `Chart.yaml` marks deprecated, R-API-085) in [oci_manifests.sql](../../internal/meta/postgres/queries/oci_manifests.sql).

## What the reader of a Debian data archive kept (00132)

[00132_deb_contents](../../internal/meta/postgres/migrations/00132_deb_contents.sql) adds `deb_contents`, one row per Debian package file
([formats/debian.md](../spec/formats/debian.md) R-DEB-039, Q-DEB-140): the state (`read` or `refused`, with a reason from a fixed list and a
sentence), the changelog's newest 64 KiB and its file name, the copyright's first 64 KiB, the licences of its machine-readable fields, the
target of a linked documentation directory, the file list as a JSON array of `{p, s, k, t}` (at most 10,000 entries) and the count of every
entry, the reader's version and the time. The key is `item_id`, a foreign key to `deb_binaries` with `ON DELETE CASCADE`, so the row goes
with the file's row in every removal the format already handles. The table is export class `transient` (derived from the stored files); after
a restore the task `describe` reads the files again. Expand phase only: a file stored before has no row and is read by that task.

[00370_deb_scripts](../../internal/meta/postgres/migrations/00370_deb_scripts.sql) adds the maintainer scripts of the control archive
(R-DEB-3980): `deb_scripts`, a row per file and script with its kind, size and text, goes with the row of `deb_contents` and is `transient`
too; `deb_contents.scripts_read` says whether the control archive could be read. It fills nothing: the reader's version went to 2, so the
task reads every file again. Step [00400](#the-scripts-of-every-formats-package-files-00400-00414-to-00416-00437) moved both to the tables of every format.

## A range of versions in a package's allow (00131)

[00131_remote_delivery_rule_range](../../internal/meta/postgres/migrations/00131_remote_delivery_rule_range.sql) adds the range of versions
of a package's allow to `remote_delivery_rules` ([remote-curation.md](../spec/remote-curation.md) R-CUR-026, Q-CUR-220): `from_version`
and `to_version` (the format's canonical form, 1 to 256 characters; NULL is no bound on that side) and `to_inclusive` (a constant default
of true, so the step rewrites no row), with the names of 00129. The CHECK `remote_delivery_rules_range` lets only a `package` rule with
the effect `allow` carry a bound, and keeps `to_inclusive` true without an upper bound, the one spelling of such a range. Every statement
of [delivery_rules.sql](../../internal/meta/postgres/queries/delivery_rules.sql) that reads or writes a rule carries the three columns;
`DeliveryRuleReplace` writes them with the effect, so an allow turned into a block loses its range in the same statement. Expand phase
only: a rule of before has no range.

## Downloads kept in sync (00130)

[00130_remote_download_syncs](../../internal/meta/postgres/migrations/00130_remote_download_syncs.sql) adds `remote_download_syncs`, the
stored definition of a bulk that the task `remote-downloads-dispatch` starts again every `remote.syncs.intervalSeconds` of its repository
([remote-curation.md](../spec/remote-curation.md) R-CUR-027, Q-CUR-240): the level, the subject, the bounds and the range of 00129,
`paused`, `next_run_at` (the due index `remote_download_syncs_due` holds the unpaused ones), `last_run_at`, `last_outcome` and who set it
up; one sync per level and subject (`remote_download_syncs_subject`). `remote_download_bulks` gains `sync_id` (the run's sync, set NULL
when the sync is removed, so a run in progress stays as a bulk) and `versions_refused` (the versions a run left out as not delivered),
and the origin `sync` joins the CHECKs of `remote_download_bulks.origin`, `remote_download.origin` and
`upstream_download_finished.queue_origin` (Q-CUR-247). The table is export class `data` and kept by the purge of a retired repository
(Q-CUR-249; the conventions' list of kept tables). Expand phase only. The statements are `RemoteDownloadSync*`, `RemoteDownloadFixedVersions`
(a package's live version rows, which a run leaves out, Q-CUR-244) and `RemoteDownloadSyncUsage` (the folded counter, Q-CUR-246) in
[remote_downloads.sql](../../internal/meta/postgres/queries/remote_downloads.sql).

## A bulk download keeps its range of versions (00129)

[00129_remote_download_bulk_range](../../internal/meta/postgres/migrations/00129_remote_download_bulk_range.sql) adds a package's range
of versions to `remote_download_bulks` ([remote-curation.md](../spec/remote-curation.md) R-CUR-010, Q-CUR-190 to Q-CUR-193):
`from_version` and `to_version` (the format's canonical form of a version, 1 to 256 characters; NULL is no bound on that side) and
`to_inclusive` (a constant default of true, so the step rewrites no row). Every step of a bulk's expansion reads the range, the bulk's
`bounds` answer it, and the tab Downloads says it. `RemoteDownloadBulkInsert` writes it for a person's bulk; a request's or an allow's bulk
(`RemoteDownloadBulkInsertOf`) leaves the columns at no bound. Expand phase only: a bulk of before bounds nothing.

## The malware settings count the scanner replicas' rows (00127)

[00127_malware_scanners_drop](../../internal/meta/postgres/migrations/00127_malware_scanners_drop.sql) drops `malware_scanners`, the one row
the malware job wrote after a run with the replicas its calls reached and the calls it had in flight at most: the settings page counts the
rows of `scanner_replica` instead ([malware-scanning.md](../spec/malware-scanning.md) Q-MAL-110). Nothing referenced the table; its
queries, the store's `Scanners` and `RecordScanners` and the member `scanners` of `GET /api/v1/malware/settings` went with it.

## Every version row carries its sort key (00225)

[00225_version_sort_key_required](../../internal/meta/postgres/migrations/00225_version_sort_key_required.sql) deletes the version rows
without a sort key or a pre-release answer (stored before 00116, or cleared by 00123 and 00126), sets both columns `NOT NULL`, and drops the
check `package_versions_sort_key_whole` and the partial index `package_versions_unkeyed`, which only such rows filled
([api-and-ui.md](../spec/api-and-ui.md) Q-API-430). The host's package writer stores both with every row it adds.

## A format says which version is a pre-release (00126)

[00126_version_prerelease](../../internal/meta/postgres/migrations/00126_version_prerelease.sql) carries the pre-release answer of the
formats' view adapters ([api-and-ui.md](../spec/api-and-ui.md) Q-API-433 to Q-API-435, ADR-282) into the database. It adds
`oci_tag_prerelease(tag)`, the rule of `tagorder.Prerelease` for a tag that is a version; the stored generated column
`remote_cache_entries.tag_prerelease` beside `tag_sort_key` (NULL for an entry that is no tag; the column writes the table once); the
partial indexes `remote_cache_entries_tag_latest_release` and `remote_cache_entries_tag_latest_prerelease (repo_id, tag_name,
tag_sort_key)` that `PackageViewLatest` walks for a remote image's highest release and highest pre-release; the views `oci_remote_tags` and
`package_version_listing` with the remote tag's flag (a new last column of the former); and it sets `sort_key` and `prerelease` to NULL on
the version rows whose answer changes (an OCI tag the rule calls a pre-release, an Ansible version with a pre-release part, both stored as
none), which 00225 then deletes. The SQL-against-Go table of `TestR_API_010_APageOfARemotesTagsReadsNoTagPastItsLimit` (area `ociremote`) holds the
function equal to the format's answer.

## A version that names content stores its digest (00124)

[00124_version_document](../../internal/meta/postgres/migrations/00124_version_document.sql) adds `package_versions.document_sha256` (32
bytes or NULL): the digest of the lead item's content of a version of a format whose fetch rule is the document (OCI), written by the host's
package writer (`InsertPackageVersion`, `SetLeadItem` with `document`) and filled for the stored OCI rows from their lead items. The row
trigger `items_document_follow` (`AFTER UPDATE OF blob_sha256 ON items`, `WHEN` the content changed and the item belongs to a version) keeps
it when a tag's item is overwritten in place. Indexes of the list by content ([api-and-ui.md](../spec/api-and-ui.md) Q-API-432, ADR-280):
`package_versions_by_document (package_id, document_sha256, sort_key)`, `package_versions_document_unranked (package_id, document_sha256,
created_at, version)`, `remote_cache_entries_tag_digest (repo_id, tag_name, blob_sha256, tag_sort_key)` and
`remote_cache_entries_tag_digest_unranked (repo_id, tag_name, blob_sha256, fetched_at, tag)`. The view `package_version_listing` returns
the column for local rows.

## The versions a format does not rank (00123)

[00123_unranked_versions](../../internal/meta/postgres/migrations/00123_unranked_versions.sql) makes an image tag that is no version
(`latest`, `main`, `sha-5ccfd1a`) a string its format does not rank, `versionkey.NotVersion` ([api-and-ui.md](../spec/api-and-ui.md)
Q-API-431, [formats/oci.md](../spec/formats/oci.md) Q-OCI-269). It replaces `oci_tag_sort_key` (the one of 00116); writes the remote tag
entries whose generated `tag_sort_key` has the old class (0x01 0x00) again (`UPDATE … SET path = path`); sets `sort_key` and `prerelease` of the local OCI version rows of the old class to NULL, which 00225 then deletes; and
adds the two partial
indexes of the second part of the order of the versions, `package_versions_unranked (package_id, created_at, version COLLATE "C")` and
`remote_cache_entries_tag_unranked (repo_id, tag_name, fetched_at, tag)`, both `WHERE … sort_key < '\x01'`.

## A remote lists no attachment tag (00122)

[00122_oci_attachment_tags_unlisted](../../internal/meta/postgres/migrations/00122_oci_attachment_tags_unlisted.sql) replaces the view
`oci_remote_tags` (the one of 00116) with the same columns and one more rule: a tag of the attachment grammar (`sha256-<64 hex>`, with or
without `.sig`, `.att`, `.sbom`) is no version of a remote ([formats/oci.md](../spec/formats/oci.md) R-OCI-036, Q-OCI-268). The statements
that restate the view's rules per entry (`PackageViewTagPage*`, `PackageViewTagKey*`, the remote branch of `PackageViewLatest`,
`CatalogueStoredVersions`) check the same grammar. No table changes.

## An upstream's rate limit of a download queue (00120)

[00120_remote_download_limits](../../internal/meta/postgres/migrations/00120_remote_download_limits.sql) adds `remote_download_limits`:
one row per remote repository whose download queue an upstream's rate limit holds or held last (remote-curation.md R-CUR-011,
Q-CUR-170 to Q-CUR-173): since, until, the waits in a row, whether the upstream named the time, and its last answer as a failure's JSON.
The queue reads and writes it under the repository's row lock (`RemoteDownloadLimitGet`, `…Put`, `…Clear` of
[remote_downloads.sql](../../internal/meta/postgres/queries/remote_downloads.sql)); the dispatch removes an ended one of an empty queue
(`RemoteDownloadLimitsPrune`); the top bar's panel reads the ones whose time lies ahead (`UpstreamDownloadLimited` of
[upstream_downloads.sql](../../internal/meta/postgres/queries/upstream_downloads.sql)). `RemoteDownloadSettle` gains `uncounted`, which takes
back the attempt a limit ended. Export class `transient`. The step replaces `upstream_repository_purge` (the one of 00119) with one more
delete, since the table references a repository by a cascading key.

## The purge of a retired repository takes its finished downloads (00119)

[00119_upstream_purge_downloads](../../internal/meta/postgres/migrations/00119_upstream_purge_downloads.sql) replaces
`upstream_repository_purge` (the one of 00114) with one more delete: `upstream_download_finished` of 00118 references a repository by a
cascading key, and its rows are a record of the repository's content, so they go with it (R-REPO-067, Q-REPO-376, R-OPS-051).
`TestR_REPO_067_EveryTableThatReferencesARepositoryIsPurgedOrKeptByADecision` in `test/integration/conventions` holds the decision.

## What judged a terminal failure of an image scan (00117)

[00117_vuln_image_scan_judged](../../internal/meta/postgres/migrations/00117_vuln_image_scan_judged.sql) adds `vuln_image_scan.judged`: what a
terminal failure was judged under, `limits:<the four bounds>` for a code of a bound, `release:<version>` for a code of reading; NULL on every
other row. `VulnImageDue` and `VulnImageUnanalysed` take a terminal row again when its `judged` is none of the judges the worker names, and
no time makes it due ([vulnerability-scanning.md](../spec/vulnerability-scanning.md) R-VULN-034, Q-VULN-270). The table stays transient for
backups.

## The storage summary (00109)

[00109_storage_summary](../../internal/meta/postgres/migrations/00109_storage_summary.sql) is an expand step of package F of the several
connections ([blob-store.md](blob-store.md#the-storage-summary-and-the-connections-list-r-stor-028-r-stor-061), [spec](../spec/operations-and-observability.md)
R-OPS-023): `storage_summary`, one row (`id = 1`) with the latest result of the task `storage-summary` as `jsonb`, its time and its duration.
Export class `transient` ([tables_storage_summary.go](../../internal/meta/postgres/tables_storage_summary.go)): a restored installation has
none until the task runs. The statements, with those of the API's list of the connections, are
[storage_summary.sql](../../internal/meta/postgres/queries/storage_summary.sql); the times travel as microseconds since the epoch or RFC 3339
text, so no driver type enters `internal/blob/summary`. The number 00109 follows 00108_download_links.

## RPM tables (00299, 00302, 00304, 00306)

The expand migrations of the RPM format ([rpm.md](rpm.md)). Registered in [store.go](../../internal/formatdata/rpm/store.go) and
[remote.go](../../internal/formatdata/rpm/remote.go); export class `data` but `rpm_remote_absent_roots` (`transient`). The statements are
[rpm.sql](../../internal/meta/postgres/queries/rpm.sql), [rpm_index.sql](../../internal/meta/postgres/queries/rpm_index.sql),
[rpm_remote.sql](../../internal/meta/postgres/queries/rpm_remote.sql) and [rpm_virtual.sql](../../internal/meta/postgres/queries/rpm_virtual.sql).

```mermaid
flowchart LR
  pk[(rpm_packages)] -- "deferred triggers:<br/>change_seq, dirty_since, sums" --> rt[(rpm_roots)]
  rf[(rpm_root_files)] -- "deferred trigger" --> rt
  rt -- "rpm-index publishes" --> rg[(rpm_root_generations)]
  rr[(rpm_remote_roots)] -- "rpm-remote-parse" --> rp[(rpm_remote_packages)]
  rr -. "member's repomd.xml" .-> rt
  it[(items)] -- "rpm-remote-describe" --> de[(rpm_remote_descriptions)]
  ra[(rpm_remote_absent_roots)] -. "shadowing lookup" .-> rp
```

| Table | Migration | What it holds, who writes and who reads it |
|---|---|---|
| `rpm_packages` | [00299_rpm](../../internal/meta/postgres/migrations/00299_rpm.sql) | A package of a local repository: key `item_id` (cascading from `items`; `repo_id` without a key), its `path` (unique per repository), `root`, `name`, `evr`, `arch`, `nevra`, `source`, `source_rpm`, `sha256`, `size`, its `primary_xml`, `filelists_xml`, `other_xml` entries as zstd frames, their uncompressed sizes `primary_bytes`, `filelists_bytes`, `other_bytes` and `kept_bytes`, what a reader keeps of the row (00361, Q-RPM-4250), `state` `live` or `trashed`. The unique index `rpm_packages_nevra` keeps one live `<NEVRA>` per root (R-RPM-010). Written by the format's storage hooks in the transaction of the item (upload, trash, restore, Q-RPM-43) and moved by a change of the folder depth; read by the build |
| `rpm_roots` | 00299, 00302, 00306, 00361, [00438](../../internal/meta/postgres/migrations/00438_rpm_refused_inputs.sql) | A root of a local or virtual repository: `change_seq` and `built_seq` (revision columns, raised by 2^32 by a restore), the sums over a local root's live packages (`packages`, `primary_bytes`, `filelists_bytes`, `other_bytes`, `kept_bytes` and the bytes of the frames, `primary_frame_bytes`, `filelists_frame_bytes`, `other_frame_bytes`; zero for a virtual, Q-RPM-4250), the unit columns of R-REPO-081 (`generation`, `dirty_since`, `published_at`, `state`, `reason`, `signed_by`), `retired_at` (a root the depth left, Q-RPM-46), and for a virtual `inputs` (what its last merge read: 32 hexadecimal digits of the fingerprint, 32 of the local members' generations, Q-RPM-204), `checked_at` (Q-RPM-68) and `refused_inputs` (the same of the merge refused for its members' size, Q-RPM-114530). Created and raised by the triggers of `rpm_packages` and `rpm_root_files`, which run in the commit step ([00412](../../internal/meta/postgres/migrations/00412_rpm_roots_at_the_commit.sql), `rpm_roots_settle()`, Q-RPM-72130), and by a key change (`KeysChanged`); written by `rpm-index`; read by the index state (R-API-090) and `RpmVirtualsDue` |
| `rpm_root_generations` | 00302 | A published generation of a root: the content-addressed files its `repomd.xml` names (`files`, path and SHA-256) and when it was superseded; written and pruned by `rpm-index` by `rpm.metadata_keep` (R-RPM-012) |
| `rpm_root_files` | 00302 | A root's attached document (`comps.xml`, `modules.yaml`, `updateinfo.xml`), its bytes (at most 16 MiB) and SHA-256 (Q-RPM-44); written by the document's `PUT` and `DELETE`, read by the build and the document's `GET` |
| `rpm_remote_roots` | [00304_rpm_remote](../../internal/meta/postgres/migrations/00304_rpm_remote.sql) | A remote's snapshot of a root: `repomd` and `signature` as the upstream sent them, their SHA-256, `keys_sha256` of the `rpm.upstreamKeys` that verified them, `signed_by`, `revision`, `fetched_at`, the refusal of a newer pair (`refused_at` the first since the stored one, `refusal`, and since [00390](../../internal/meta/postgres/migrations/00390_rpm_remote_refusal.sql) `refusal_code` and `refused_keys`, the keys its signature names, at most eight), since [00404](../../internal/meta/postgres/migrations/00403_rpm_remote_went_back.sql) `newest_at`, the newest time a stored `repomd.xml` named for itself, at most a day after its fetch, and `went_back_at`, when the first older one was stored (null while the newest is served, Q-RPM-60590), `parsed_sha256` and `packages` of the parse (R-RPM-016, R-RPM-017, Q-RPM-55), since [00421](../../internal/meta/postgres/migrations/00421_name_index_times.sql) `parsed_at`, the time the rows count for: the database's clock before the parse read the `primary`, or when the upstream confirmed the `repomd.xml` that names it where that is earlier; null for a root never parsed, whose rows then decide nothing ([Q-REPO-192010](../spec/repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)), since [00433](../../internal/meta/postgres/migrations/00433_rpm_remote_left_out.sql) `left_out`, the names of the packages the parse left out, each once and at most 1,000, and `left_out_more`, whether there are more; the shadowing lookup counts the names as served, and every name without a row where there are more ([Q-RPM-9710](../spec/formats/rpm.md#q-rpm-9710--an-entry-of-an-upstreams-lists-that-does-not-read-costs-only-itself)). A pair the keys do not verify never replaces a stored one. Written by the remote's fetch and by `rpm-remote-parse`; read by the remote's routes, the parse, a virtual's build, the index state (Q-RPM-27610) and the client setup |
| `rpm_remote_packages` | 00304 | A package a stored `primary` lists: `root`, `path`, `name`, `evr`, `arch`, `size`, `checksum_type`, `checksum`; goes with its root. Written by `rpm-remote-parse`; read by the fill (the checksum a package is held to), the catalogue, the shadowing lookup (R-RPM-018) and the advisories' miss ([vuln_rpm.sql](../../internal/meta/postgres/queries/vuln_rpm.sql)) |
| `rpm_remote_absent_roots` | [00306_rpm_virtual](../../internal/meta/postgres/migrations/00306_rpm_virtual.sql) | A root whose `repomd.xml` the upstream does not have, with `checked_at`, when it was asked (Q-REPO-206350), and `recheck_at`, the remote's period of a missing file later, at least 60 s: written by the parse and a virtual's build on a `404`, deleted when a snapshot of the root is stored (Q-RPM-70) or `remote.url` changes (Q-REPO-85600); `RpmRemoteRootsParsed` leaves out one asked before an invalidation of the remote's missing files (Q-REPO-192010) |
| `rpm_remote_descriptions` | [00395_rpm_remote_descriptions](../../internal/meta/postgres/migrations/00395_rpm_remote_descriptions.sql) | What the version screens show of a package file a remote cached: key `item_id` (cascading from `items`; `repo_id` without a key), the `sha256` that was read, the `reader`, `arch`, `source`, and its `primary_xml` and `other_xml` entries as zstd frames, both NULL for a header Quader does not read. Written by `rpm-remote-describe`, read by `RpmDescribe`, `RpmDescribeFrames` and the catalogue of a Bastion (Q-RPM-43190) |

00304 and 00306 replace `upstream_repository_purge` with the delete of `rpm_remote_roots` (00304) and `rpm_remote_absent_roots` (00306)
added; `rpm_roots` and `rpm_root_files` are kept by a purge, which only takes remotes
(`TestR_REPO_067_EveryTableThatReferencesARepositoryIsPurgedOrKeptByADecision`). The tables' behaviour is pinned by the integration areas
`rpmlocal`, `rpmremote` and `rpmvirtual`.

## apk tables (00297, 00300, 00363)

The local class of the apk format ([apk.md](apk.md), [formats/alpine.md](../spec/formats/alpine.md) R-APK-009). Both are data of a backup.

```mermaid
flowchart LR
  h["hooks of the item's<br/>transaction"] --> p[(apk_packages)]
  h -- "pre-commit step:<br/>change_seq, sums" --> d[(apk_index_dirs)]
  p -- "a removal: recount" --> d
  d -- "due directories" --> b["job apk-index"]
```

| Table | Migration | Content |
|---|---|---|
| `apk_packages` | [00297_apk](../../internal/meta/postgres/migrations/00297_apk.sql), 00363 | A package file, keyed by its item: path, directory, what an index lists of it, `state`, and what it takes of its directory's indexes: `v2_bytes`, `v3_bytes` (its entry), `v2_decoded`, `v3_decoded` (what reading the entry builds beside it); zero for a package a remote fetched. `apk_packages_dir` covers the four, so a recount reads the index alone |
| `apk_index_dirs` | [00300_apk_index](../../internal/meta/postgres/migrations/00300_apk_index.sql), [00363_apk_dir_sums](../../internal/meta/postgres/migrations/00363_apk_dir_sums.sql) | An architecture directory: `change_seq`, `built_seq` and the unit columns of R-REPO-081, `packages` and the four sums over its live packages, which hold it to the readers' bounds (Q-APK-1590, Q-APK-1591) |

## Debian tables (00060 to 00065)

Five expand migrations of phase T-17 ([deb.md](deb.md)); the numbers are the next free ones, because the runner needs numbers without a gap.
Every table is export class `data`, registered in [tables_deb.go](../../internal/formatdata/deb/tables_deb.go).

| Table | Migration | What it holds |
|---|---|---|
| `deb_suites`, `deb_binaries`, `deb_coordinates`, `deb_generations` | [00060_deb](../../internal/meta/postgres/migrations/00060_deb.sql) | The suites of a local or virtual repository with `change_seq` and `built_seq` (revision columns), a row per stored package file with its normalized control paragraph, the suites and components a file is listed in, the published and retained generations (R-DEB-008). No blob column: the items hold the blobs |
| `repo_signing_keys` | [00296_repo_signing_keys](../../internal/meta/postgres/migrations/00296_repo_signing_keys.sql) (replaces `deb_signing_keys` of 00061, whose keys it took as retired) | The signing keys of a repository whose format declares them (R-REPO-080): its `format` and `kind`, one `primary` and one `next` at most (partial unique indexes), the fingerprint unique in every state and format, one check per kind (`repo_signing_keys_kind`: `openpgp` has a v4 fingerprint, algorithm 1 or 22, a binding time and no `key_name`), `private_key` sealed with the stored-secret key ring (the sealed column `repokeys.SealedColumn`, row key `id`) and NULL exactly in state `retired` |
| `deb_remote_releases`, `deb_remote_indexes`, `deb_remote_entries` | [00062_deb_remote](../../internal/meta/postgres/migrations/00062_deb_remote.sql) | A remote's stored release documents with the verdict of their verification, its parsed indexes and their entries; cache rows (R-DEB-023). `stored_at` of an `absent` record is when the upstream was asked (Q-REPO-206350). `GetLiveItem` reads the digest of `deb_remote_entries` for the kind `deb_remote` ([files.sql](../../internal/meta/postgres/queries/files.sql)) |
| `deb_remote_files` | [00064_deb_remote_files](../../internal/meta/postgres/migrations/00064_deb_remote_files.sql) | The files each stored release of a remote lists, `current` for the release stored now and kept for `deb.by_hash_keep` after it is replaced; cache rows (R-DEB-021, Q-DEB-79) |
| `deb_remote_floors` | [00386_deb_remote_floors](../../internal/meta/postgres/migrations/00386_deb_remote_floors.sql) | The newest `Date` of any release verified for a release directory of a remote (R-DEB-019, Q-DEB-37510), written by `DebRemoteRaiseFloor`, which only raises it for one address; `upstream` ([00392_deb_remote_floor_upstream](../../internal/meta/postgres/migrations/00392_deb_remote_floor_upstream.sql), Q-DEB-45090) is the address that release was fetched from, also in `deb_remote_releases`, there of an `absent` record too (Q-REPO-85600); replaces the column `deb_remote_releases.floor_date`. No cache row: a restore without remote caches keeps it. The migration replaces `upstream_repository_purge` with its delete added |
| `deb_binaries` (constraint) | [00063_deb_binaries_detached](../../internal/meta/postgres/migrations/00063_deb_binaries_detached.sql) | Drops the foreign key from `deb_binaries.item_id` to `items`: the item store deletes the item rows of a permanent removal before the format's hook runs, and the hook needs the file's row to raise the suites and record the deletion; it deletes the row itself |
| `deb_binaries_control_trgm` | [00418_deb_binaries_control_trgm](../../internal/meta/postgres/migrations/00418_deb_binaries_control_trgm.sql) | GIN `gin_trgm_ops` on `deb_binaries.control`: the text of a search in the control data (`DebFindVersions`, [Q-DEB-73950](../spec/formats/debian.md#q-deb-73950--the-search-in-the-control-data-of-debian-packages-reads-a-trigram-index)) |
| `deb_index_sums`, `deb_binaries.index_bytes` | [00362_deb_index_sums](../../internal/meta/postgres/migrations/00362_deb_index_sums.sql) | The length of a file's paragraph as an index writes it (0 for a remote's cached file), and per suite, component and architecture the number and the bytes of the paragraphs listed there, a file in the trash can included. Written in the pre-commit step under the suites' rows; read by the uploads, copies and changes of coordinates, which a full index refuses (R-DEB-009, Q-DEB-2720) |
| `deb_remote_coordinates` | [00192_deb_remote_coordinates](../../internal/meta/postgres/migrations/00192_deb_remote_coordinates.sql) | The suites and components a parsed index listed a cached package file in, with the digest it was stored with: written by the fill and by the parse (`DebRecordCachedCoordinates`, `DebRecordParsedCoordinates`) and, for a file a virtual repository keeps listing, by its build (`DebRecordHeldCoordinates`), ordered by the lock of category 6, `cluster.LockDebCoordinates`; read by a virtual repository's build and by the check of names (R-DEB-025, Q-DEB-13, Q-DEB-105270) |
| `deb_remote_signature_events` | [00185_deb_remote_signature_events](../../internal/meta/postgres/migrations/00185_deb_remote_signature_events.sql) | When `deb.upstream_signature_invalid` was last written for a remote's directory: the upsert `DebRemoteClaimSignatureEvent` claims the hour for the cluster (R-DEB-020, Q-DEB-146); transient; the migration replaces `upstream_repository_purge` with its delete added (Q-REPO-376) |
| `deb_suites.dirty_since` | [00065_deb_suites_dirty_since](../../internal/meta/postgres/migrations/00065_deb_suites_dirty_since.sql) | The time of the first change of a suite that no build has published, so that the delay from a change to its generation can be measured (R-DEB-010, Q-DEB-58) |

`test/integration/postgres/deb_test.go` pins the tables, the phases, the constraints and the item lookup's facts.

## Session withdrawal (00059)

[00059_session_withdrawal](../../internal/meta/postgres/migrations/00059_session_withdrawal.sql) is an expand step that adds
`ui_session.withdrawn_at` and `ui_session.successor_id` with a partial index on the successor (Q-AUTHZ-262). The withdrawal statements
of [login.sql](../../internal/meta/postgres/queries/login.sql) and `IdentityEndSessions` mark the live sessions they end, and the
`WithdrawEnded…` statements that follow them mark the ended ones; `EndSessionReplaced` and `EndSessionBySecret` name the successor of a
re-authentication and of a sign-in in the same browser; only `SessionStandingChain`, the delete job's read, reads either column. The table stays `transient`; a restore ends and withdraws every session.

## M3 tables

Migration [00017_nuget](../../internal/meta/postgres/migrations/00017_nuget.sql) creates every table of the NuGet format
at once, as an expand file without a backfill, a `no-transaction` header or a `requires-app`; a release that does not
know NuGet never reads the tables. The M3 binary's `RequiredSchema()` is 17. Every table is registered as data in
[tables.go](../../internal/formatdata/nuget/tables.go) of the package that owns it. The statements the data port needs at minimum are in
[nuget_local.sql](../../internal/meta/postgres/queries/nuget_local.sql); the values that cross the port are in
[rows](../../internal/formats/nuget/rows/rows.go), a leaf by the rule of R-ARCH-002 (`internal/formats/<id>/rows` imports
only `errs` and the standard library; `archtest.CheckLayers` enforces it).

| Migration | Area (work package) | Tables | Requirements |
|---|---|---|---|
| [00017_nuget](../../internal/meta/postgres/migrations/00017_nuget.sql) | NuGet (WP3.S) | `nuget_version` (with the `search_doc` GIN index and the latest-version index), `nuget_tombstone`, `nuget_symbol_package`, `nuget_symbol_file` (P1) | R-NUGET-005, R-NUGET-006, R-NUGET-020, R-NUGET-021, R-NUGET-033 |
| [00018_role_binding_source](../../internal/meta/postgres/migrations/00018_role_binding_source.sql) | authorization | `authz_role_binding.source` (`api` by default, `configuration` for `authz.role_bindings`), an expand step; a binary of the previous release inserts `api` | R-AUTHZ-010, Q-AUTHZ-170 |
| [00019_projects](../../internal/meta/postgres/migrations/00019_projects.sql) to [00025_projects_validate](../../internal/meta/postgres/migrations/00025_projects_validate.sql) | projects (phase 5a) | `project`, `project_admin`, `authz_project_policy_entry`; `project_id` on `repositories`, `service_account` and `authz_policy`; five guard triggers (seven steps, see below) | R-AUTHZ-026, R-HA-018, Q-AUTHZ-174 to Q-AUTHZ-176, Q-AUTHZ-203 |

There is no trigram index and no `CREATE EXTENSION` (Q-NUGET-12). `search_doc` is built by `NuGetInsertVersion` with the
`simple` configuration (Q-NUGET-18). The checks and indexes beyond the specification's sketch are Q-NUGET-19. The
journal of Q-NUGET-10 is a set of objects, not a table.

## sqlc

`sqlc.yaml` (schema = migrations, output `q/`), `//go:generate go tool sqlc generate` in `doc.go`, run by
`make generate`. Catalog relations are written `pg_catalog.<name>`. Dynamic list queries belong in `listq/`,
which M1 creates with the first list endpoint.

Overrides: `jsonb` generates `json.RawMessage` (parameters, columns and rows), not `[]byte`. Behind a transaction-mode pooler the main pool
runs in pgx's exec mode, which sends no parameter types and encodes a `[]byte` as `bytea` text; a `$n::jsonb` cast then fails with
`22P02` (Q-ARCH-348). A new `jsonb` query needs nothing; a hand-written statement passes `json.RawMessage` or a string cast through
`::text::jsonb`. `TestTransactionPooler` in `test/integration/postgres` runs generated `jsonb` queries through PgBouncer in the default
integration run.

## Integration tests

`test/integration/postgres/`, tag `integration`, run with the stack up:
`set -a; . .dev/integration/env; set +a; go test -tags integration -race ./test/integration/postgres/...`.
Every test creates its own database `quader_pg_<random>`. `stepsWith` injects extra or edited migration files.
The M1 schema is checked by [m1_test.go](../../test/integration/postgres/m1_test.go) (export classes, seeded rows,
the integrity triggers, the audit partitions and privileges, a schema that is not called `quader`), the M2 schema by
[m2_test.go](../../test/integration/postgres/m2_test.go) (export classes, the expand-only steps, the seeded and registered
areas, the revision registration, and the constraints named in the section above, each under its requirement ID). The PgBouncer tests set role defaults with `ALTER ROLE` in a database of their own, because the pooler keeps
server connections per database. The stack serves TLS only (verify-full from the host);
[test/integration/tls](../../test/integration/tls) rewrites a copy of its CA in place and shows that the next new
connection uses it. Not covered: client-certificate authentication against the real server (the stack requests no
client certificate; the unit tests prove the per-connection reload against a fake server that answers the SSLRequest),
and a real PostgreSQL switchover (E0.13, e2e harness).

## CI tables (00026 to 00031)

Expand steps of beta phase 5 ([ci-federation.md](ci-federation.md)): 00026 creates `ci_issuers`, `ci_issuer_keys` (transient in backups), `ci_mappings` (tier `system`, `project:<key>` with
`project_id`, or `delegation:<uuid>`; the principal of kind `ci_mapping`), `ci_subject_token_uses` (the replay set) and `ci_token_issuances` (no key on `token_id`, issuer
`ON DELETE CASCADE`, Q-CI-20), seeds the epoch rows of `ci_mappings` and `ci_issuer_keys`, and adds `package_owner_ci_issuer_id_fkey` `NOT VALID`; 00027 builds its index
`CONCURRENTLY`; 00028 validates it. 00029 to 00031 add the indexes of the issuance statements (Q-CI-53), each a single `CREATE INDEX CONCURRENTLY` in its own no-transaction step (R-HA-018): `ci_issuances_issued` (the list without a filter), `ci_issuances_issuer_issued` (the list of one issuer) and `ci_issuances_contributions` (a GIN on `grants -> 'contributions'` for a project's list). There is no index on `audit_event.token_id`: the table is partitioned, `CREATE INDEX CONCURRENTLY` is refused on a partitioned table, and the usage summary reads a window of the partitions' primary key. The plans are checked on a seeded table by [ci_issuance_plans_test.go](../../test/integration/postgres/ci_issuance_plans_test.go). These steps add indexes only, so nothing is registered in [tables_ci.go](../../internal/meta/postgres/tables_ci.go) and no export class changes.

## Vulnerability tables (00035, 00036, 00037, 00041, 00042)

Expand steps of beta phase 6 ([vulnerabilities.md](vulnerabilities.md)): 00035 creates the eight tables of the specification's data models (`vuln_source_state`, `vuln_advisory` with
the added column `cwe_ids`, `vuln_affected`, `vuln_pending_evaluation`, `vuln_kev`, `vuln_claimed_match`, `vuln_finding`, `vuln_finding_event`) and seeds the epoch row of the area
`vuln_data`; 00036 builds `packages_name` on `packages (name)` `CONCURRENTLY` as a step of its own (Q-VULN-24); 00037 adds the indexes of `vuln_finding` that the foreign keys that are `ON DELETE SET NULL` and the retention task need (`version_id`, `package_id`, a partial `resolved_at`) in one transactional step (Q-VULN-64). 00041 sets `fastupdate = off` on the GIN index `vuln_advisory_aliases` and merges its pending list, so that the closure's lookups during an import do not read the list (Q-VULN-91). 00042 sets the statistics target of the column `ecosystem` of `vuln_advisory`, `vuln_affected`, `vuln_sync_touched` and `vuln_pending_evaluation` to 0: a sample taken while only NuGet was stored estimated `ecosystem = 'npm'` at one row and made the planner pick a scan of the whole ecosystem per row (Q-VULN-97; F-57). `vuln_finding` and `vuln_finding_event` are data in backups, the other six
tables transient, and `vuln_finding.revision` is a revision column ([tables_vuln.go](../../internal/meta/postgres/tables_vuln.go)). The queries are in one file per work package
(`vuln_sync.sql`, `vuln_evaluate.sql`, `vuln_enforce.sql`, `vuln_audits.sql`, `vuln_api.sql`, `vuln_ops.sql`). Tested by
[vuln_test.go](../../test/integration/postgres/vuln_test.go).

## The UI's shared asset store (00043)

An expand step of F-58 ([web-ui.md](web-ui.md#the-shared-asset-store), R-HA-020, Q-HA-120 to Q-HA-123):
[00043_ui_assets](../../internal/meta/postgres/migrations/00043_ui_assets.sql) creates `ui_assets`, one row per hashed file of a UI
build that a replica published: the primary key `(locale, path)`, `blob_sha256` with the reference rule of R-STOR-003 (indexed, guard
trigger, delete and update release triggers, the surrogate `id` for the update trigger), `size`, `published_by` (the publisher's
version and commit), `published_at` and `seen_at`. CHECKs keep the locale to the locale-code form or `docs`, the documentation site's directory ([00163_ui_assets_docs](../../internal/meta/postgres/migrations/00163_ui_assets_docs.sql), an expand step), and the path to `[A-Za-z0-9_./-]`
without a dot segment; the hashed pattern itself is the code's (`webui.IsHashed`). The statements compare a row's `blob_sha256` with the
replica's own digest: `seen_at` is renewed only by a replica whose build has the row's bytes (`TouchUIAssets`, rows renewed in the last
half hour are left alone), and `InsertUIAsset` replaces a row with other bytes only when its blob is not live and `ok` or it was not
renewed for 2 hours (Q-UI-142), and `PruneUIAssets` deletes the rows not renewed for 7 days, which queues their blobs for the collector. The table is transient in
backups ([tables_ui.go](../../internal/meta/postgres/tables_ui.go)): a restore leaves it empty and the replicas publish again. The
statements are in [ui_assets.sql](../../internal/meta/postgres/queries/ui_assets.sql); a list of files travels as one array of
`<locale>/<path>` names, because sqlc has no multi-array `unnest`. Tested by
[uiassets_test.go](../../test/integration/uiassets/uiassets_test.go) and `TestBlobReferenceRules`.

## Migrations of the Bastion (Q-BAS-48)

Beta phase 5b ([bastion.md](bastion.md)) adds three steps. A registration is a principal of the kind `bastion` plus a row of `bastion`,
the way a service account is a principal plus a `service_account` row; `principal.revision` is its ETag.

| Step | Class | Content |
|---|---|---|
| [00032_bastion](../../internal/meta/postgres/migrations/00032_bastion.sql) | expand | the tables `bastion` (kind guard `AI001`, a revision trigger on the description) and `bastion_contact` (last contact per registration and replica, R-BAS-010; transient in backups); the check `principal_bastion_name` (`^[a-z][a-z0-9-]{0,19}$`, added `NOT VALID`); the `api_token_kind` guard admits the kind |
| [00033_bastion_kinds](../../internal/meta/postgres/migrations/00033_bastion_kinds.sql) | **contract**, `requires-app >= 0.1.0` | replaces the checks `principal_kind_check` (adds `bastion`) and `api_token_type_check` (adds `bst`), `NOT VALID`. The step only loosens, so no release is made unable to serve and the floor of a fresh database is `0.1.0`; it is a contract step because the rules classify every `DROP` of a constraint there |
| [00034_bastion_validate](../../internal/meta/postgres/migrations/00034_bastion_validate.sql) | expand | `VALIDATE CONSTRAINT` of the three checks |

The guards of `authz_role_binding` and `group_membership` name the kinds they admit and `bastion` is none of them (`AI001`). The
feed needs no new index: it reads `audit_event` by `(occurred_at, id)`, the primary key, within a window of minutes (an index on the
partitioned table cannot be built `CONCURRENTLY`). The queries are in three files of their own, so the work packages never edit a
shared one: [bastion_registration.sql](../../internal/meta/postgres/queries/bastion_registration.sql) (package 1),
[bastion_contact.sql](../../internal/meta/postgres/queries/bastion_contact.sql) (package 2 writes, 1 and 8 read) and
[bastion_feed.sql](../../internal/meta/postgres/queries/bastion_feed.sql) (package 2). Registrations of the export classes are in
[tables_bastion.go](../../internal/meta/postgres/tables_bastion.go). Tested by
[bastion_test.go](../../test/integration/postgres/bastion_test.go).

## The Bastion's public catalogue (00146)

[00146_bastion_catalogue](../../internal/meta/postgres/migrations/00146_bastion_catalogue.sql) is an expand step of W-35's builder
([bastion.md](../spec/bastion.md) R-BAS-104 to R-BAS-108, [developer/bastion.md](bastion.md#the-public-catalogues-builder-package-p6)):

| Table | Content |
|---|---|
| `bastion_catalogue` | a registration's change list: one row per document path it ever held, with the unit it is rendered from, the SHA-256 and size of its document or none (deleted), and the change's number `seq`; keyed by `(bastion_id, path_sha256)`, the SHA-256 of the path, since [00355](../../internal/meta/postgres/migrations/00355_bastion_catalogue_key.sql) (a path has up to 4,096 bytes, an index row at most 2,704; Q-BAS-602); indexes on `(bastion_id, seq)`, `(bastion_id, unit)` and the SHA-256 |
| `bastion_catalogue_document` | a document's bytes, gzip-compressed alone, keyed by the SHA-256 of the raw bytes, once for every row of every registration that names them |
| `bastion_catalogue_state` | per registration the range of the numbers (`floor`, `seq`), the salt of the fingerprints, the base URL, why the builder stopped (`stopped`: `bastion_base_url_unknown`, or `anonymous_requests_refused` since [00155](../../internal/meta/postgres/migrations/00155_bastion_catalogue_refused.sql)), the public set, the times of the last runs |
| `bastion_catalogue_unit` | per registration and unit the fingerprint it was rendered at (the content's digest, then the malware checks', R-BAS-105) and the signature objects it names; since [00446](../../internal/meta/postgres/migrations/00446_bastion_catalogue_failures.sql) also the failure of its last render (`failure`: `reduced`, `kept` or `withheld`, with the times, the attempts, the read that failed and the unit it names; a part of the registration as a whole has a row `own/…` only while it fails), empty while it stands whole; a partial index on `(bastion_id, failed_at, unit)` |

All four reference `bastion (principal_id)` with `ON DELETE CASCADE`, except the documents, which the end of every run deletes when no
row names them (`BastionCatalogueSweep`). All four are transient in backups ([tables_bastion.go](../../internal/meta/postgres/tables_bastion.go)):
derived data, rendered again after a restore; the new state's `floor` is the clock in microseconds, so a Bastion's cursor answers `reset`.
The statements are [bastion_catalogue.sql](../../internal/meta/postgres/queries/bastion_catalogue.sql); `BastionCatalogueReserve` takes
the numbers of a transaction on the state row in that transaction, which orders the commits of one registration by their numbers. A
statement that names a path compares `path_sha256` with `sha256(convert_to(path, 'UTF8'))`, never `path`, which has no index.
`BastionCataloguePackageFacts` is the fingerprint of every package in one statement over the core tables (`packages`,
`package_versions`, `items`) and the findings, verdicts, releases, Debian contents, signatures and trust, Ansible documentation and image
scans that hang off them, and a Hugging Face model's stored documents in `remote_cache_entries` (path, variant, blob; Q-BAS-566), without
a time of a check. Tested by the area `bastion` ([catalogue_test.go](../../test/integration/bastion/catalogue_test.go)).

## Projects tables (00019 to 00025)

Migrations 00019 to 00025 hold the project model (R-AUTHZ-026, Q-AUTHZ-206 to Q-AUTHZ-209, Q-REPO-212), edited in place before the
first stable release; they keep the shape of expand steps that R-HA-018 asks of a step that touches tables that already exist
(Q-AUTHZ-203):

| Step | Content |
|---|---|
| [00019_projects](../../internal/meta/postgres/migrations/00019_projects.sql) | the new tables `project` and `project_member`; `project_id` added to `repositories` (`NOT NULL`), `service_account` and `authz_policy` with their foreign keys `NOT VALID`; the triggers `project_member_kind` (`AI001`), `AI002`, `AI003` (the key of a project and the stored names of its service accounts and policies), `AI004` |
| [00020](../../internal/meta/postgres/migrations/00020_projects_repositories_index.sql) to [00022](../../internal/meta/postgres/migrations/00022_projects_policy_index.sql) | one `CREATE INDEX CONCURRENTLY IF NOT EXISTS` per file (`-- quader:no-transaction`, one statement): `repositories_project_key` (unique, `(project_id, key)`), `service_account_project`, `authz_policy_project` |
| [00023](../../internal/meta/postgres/migrations/00023_projects_policy_unique.sql) | `CREATE UNIQUE INDEX CONCURRENTLY` on `authz_policy (id, project_id)` |
| [00024](../../internal/meta/postgres/migrations/00024_projects_policy_entries.sql) | `ADD CONSTRAINT … UNIQUE USING INDEX` for `authz_policy_id_project` and `repositories_project_key` (no scan), the entry table with its composite foreign key, the triggers `AI005`, `AI006` and `AI007` (`repositories_move_guard`: a repository its project holds by ID, a project policy's key selector or a virtual repository's member list, pin rule or deployment target, does not change `project_id`; `authz_policy_selector_project`: a project policy's key selector names a repository of its project) |
| [00025](../../internal/meta/postgres/migrations/00025_projects_validate.sql) | `VALIDATE CONSTRAINT` of the three foreign keys of 00019 |

The runner applies every step under `SET lock_timeout = migrate.ddl_lock_timeout`; a no-transaction step drops an `INVALID`
index of its name that a failed attempt left before it retries. The new tables are empty and take their indexes and keys
inline. The [test](../../test/integration/postgres/projects_test.go) checks that no foreign key is left `NOT VALID`, that the indexes
are valid, that the unique constraints exist and every guard below.

The queries are in [project.sql](../../internal/meta/postgres/queries/project.sql) and
[authz.sql](../../internal/meta/postgres/queries/authz.sql); the registrations (`project`, `project_member`,
`authz_project_policy_entry`, and `project.version` as a revision column) are in
[tables_projects.go](../../internal/meta/postgres/tables_projects.go). The page [projects.md](projects.md) lists who uses what.

| Table or column | Purpose | Notes | Class |
|---|---|---|---|
| `project` | A project: key (immutable, `AI003`), display name, description, `version` (ETag) | `version` moves with the PUT fields only (Q-AUTHZ-185) | data |
| `project_member` | The members of a project: users and groups with the role `reader`, `developer`, `maintainer` or `owner` (Q-AUTHZ-207) | primary key `(project_id, principal_id)`; trigger `principal_kind_guard` (`AI001`) refuses other kinds; cascade on both sides; the partial index `project_member_owner` served the last-Owner count, which is gone (Q-AUTHZ-360); no query reads it now | data |
| `repositories.project_id` | The project of a repository; the key is unique within it (`repositories_project_key`) | `NOT NULL`; foreign key without cascade: the project cannot be deleted while a repository belongs to it; changed by a move only | (column) |
| `service_account.project_id` | The project of a project service account | no cascade; trigger `AI003`: the stored name is `<key>/<name>`, an instance-wide one has no `/`, the project never changes | (column) |
| `authz_policy.project_id` | The project of a project policy | `ON DELETE CASCADE`; trigger `AI003` on the stored name `<key>/<name>`; `UNIQUE (id, project_id)` lets the entry table name the project | (column) |
| `authz_project_policy_entry` | The grants of project policies | composite foreign key `(policy_id, project_id)` allows rows of project policies only (Q-AUTHZ-174) | data |

Guards that the database enforces whatever the API checked. Together with the earlier ones, the SQLSTATE classes are:

| SQLSTATE | Guard | What it refuses |
|---|---|---|
| `AI001` | `principal_builtin_guard`, `principal_kind_guard` | a change of a built-in principal; a row that names a principal of the wrong kind, among them `project_member` (only users and groups) and `authz_role_binding` |
| `AI002` | `group_member_not_project_account` on `group_membership` | a project service account as a group member |
| `AI003` | `project_key_immutable`, `service_account_project_guard`, `authz_policy_project_guard` | a change of a project's key; a stored name of a project's service account or policy that is not `<key>/<name>` of its project, a `/` in the name of an instance-wide one, a change of their project |
| `AI004` | `authz_policy_entry_global_only` on `authz_policy_entry` | a row for a project policy |
| `AI005` | `project_account_principal_guard` on `authz_role_binding`, `authz_policy_entry` and `authz_project_policy_entry` | a project service account as the principal of a role binding or of an entry of a global policy, and of an entry of a policy of another project (Q-AUTHZ-175); a global service account and the project's own accounts pass |
| `AI006` | `virtual_same_project_guard` on `virtual_members`, `virtual_deploy_targets`, `virtual_pin_members` | a member, pin member or deployment target of another project than the virtual repository's (Q-AUTHZ-206); a move that would leave one is refused by the service (409 `repository_in_use`); the function locks both repositories `FOR SHARE` before it reads their projects (00045, Q-REPO-234); since 00086 a member or pin member of the built-in project `upstream` passes (R-REPO-071), a deployment target of it does not ([virtual_members_test.go](../../test/integration/upstream/virtual_members_test.go)) |
| `AI010` | the guards of [00086_upstream.sql](../../internal/meta/postgres/migrations/00086_upstream.sql), and `avatars_upstream` of [00352_avatars.sql](../../internal/meta/postgres/migrations/00352_avatars.sql) (a picture of the project or of a repository of it) | a delete of the built-in project `upstream` or a change of its display name, description or level; a member, policy, service account or CI mapping of it; a repository of it without its row in `upstream_repository` (at commit), a change of such a repository's project, key, class or format, a move into it ([wellknown.md](wellknown.md)); tested in the integration area [upstream](../../test/integration/upstream/) |
| `AI011` | `repository_bastion_allowed_guard` of [00159_bastion_distribution.sql](../../internal/meta/postgres/migrations/00159_bastion_distribution.sql) | a Bastion chosen for a repository whose project the Bastion does not allow ([bastion.md](../spec/bastion.md) R-BAS-134); tested in the integration area [bastionreg](../../test/integration/bastionreg/) |
| `AI012` | `group_member_not_scim_connector` on `group_membership`, `role_binding_not_scim_connector` on `authz_role_binding`, of the migration `00215_scim_connector.sql`; `policy_entry_not_scim_connector` on `authz_policy_entry` and `authz_project_policy_entry`, of [00358](../../internal/meta/postgres/migrations/00358_scim_connector_policies.sql) | the SCIM connector (`service_account.scim_connector`) as a group member, the principal of a role binding or of a policy entry ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-039, Q-AUTH-660, Q-AUTH-1360); tested in the integration area [identity](../../test/integration/identity/scim_test.go) |
| `AI013` | `user_identity_not_break_glass` on `user_identity`, of the migration [00351](../../internal/meta/postgres/migrations/00351_local_administrator_no_login_identity.sql) | a login identity, linked or pending, of the local administrator ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-014, Q-AUTH-695); tested in [m1_test.go](../../test/integration/postgres/m1_test.go) |

Tested in [projects_test.go](../../test/integration/postgres/projects_test.go).

## Member and selector writes lock their repositories (00045)

[00045_virtual_member_locks_repository](../../internal/meta/postgres/migrations/00045_virtual_member_locks_repository.sql)
replaces `virtual_same_project_guard` (`AI006`): it locks the referenced repository and the virtual repository `FOR SHARE`,
in ID order, before it reads their projects. A member, pin member or deployment target written beside a move of either
repository then waits for it and is refused (`AI006`), and a move that meets a write in flight waits and is refused by
`AI007`, whatever locks the Go path took (Q-REPO-234, R-REPO-060). The same migration replaces `policy_selector_project_guard`
(`AI007`) so that it locks the selected repository `FOR SHARE` before it reads its project. The integration test
[move_guard_race_test.go](../../test/integration/postgres/move_guard_race_test.go) drives both orders with raw SQL on two connections.

## Replica runtime (00044) and the overview statements (Q-OPS-175)

[00044_replica_runtime](../../internal/meta/postgres/migrations/00044_replica_runtime.sql) is an expand step that adds
`replica.runtime jsonb NOT NULL DEFAULT '{}'`: the measurement each heartbeat writes of the period since the previous one
([coordination.md](coordination.md#replica-registry)). A column with a constant default changes the catalog only and
rewrites no row; the step runs under the runner's `lock_timeout` and retries like every step. A binary of the previous
release neither writes nor reads the column (its `UpsertReplica` names the columns it knows, and sqlc expands the
`r.*` of `ListReplicas` into the columns of its own schema), so its rows keep `'{}'`, which the new release lists as no
runtime. `replica` is transient in backups ([replica_tables.go](../../internal/cluster/replica_tables.go)); the column changes no
export class. Tested by `TestR_OPS_003_ReplicaRuntimeColumn` ([overview_test.go](../../test/integration/postgres/overview_test.go)).

The counts of `GET /api/v1/system/overview` are five static statements in
[overview.sql](../../internal/meta/postgres/queries/overview.sql); they add no table, column or index. What each counts and
what it costs is in [http-api.md](http-api.md#system-overview-r-ops-004-q-ops-175); `TestR_OPS_004_OverviewStatements`
runs them against a migrated schema.

## The files of an examination and the tags a lookup listed (00326)

[00326_examination_files](../../internal/meta/postgres/migrations/00326_examination_files.sql) is an expand step: the check of
`remote_examinations.files` admits 20,000 paths instead of 2,000, two whole downloads of a version
([Q-REPO-363](../spec/repositories-and-proxy.md#q-repo-363--what-bounds-one-background-download)).

The same file adds `ollama_listed_tags`, the tags ollama.com's page listed of a model at its last lookup
([Q-OLL-76](../spec/formats/ollama.md#q-oll-76--a-lookups-tags-are-kept-per-model-in-a-table-of-the-formats-own)):

| Column | What |
|---|---|
| `repo_id`, `name` | the remote and the model's folded name, the key; the rows go with the repository |
| `tags` | the page's rows as JSON (`tag`, `cut`, `size`, `mlx`, `context`, `inputs`), at most 1,000 |
| `read_at` | the lookup's time; `OllamaTrimListedTags` keeps the newest 1,000 models of a repository, in the transaction of the write |

A lookup writes the row (`OllamaKeepListedTags`), a lookup that finds no model removes it (`OllamaForgetListedTags`), and the planner of a
bulk or a sync reads it (`OllamaListedTags`); nothing else reads the table. The purge of a retired well-known remote removes its rows
(`upstream_repository_purge`, replaced in the same file), and a backup holds the table as data
([internal/formatdata/ollama/store.go](../../internal/formatdata/ollama/store.go)). Tested by the subtest R-OLL-016 of
`TestR_OLL_018_ARemotesFetchedTagsAreVersionsWithTheModelPage` ([versions_test.go](../../test/integration/ollamaremote/versions_test.go)).

## A mirror's failed package keeps its failure (00329)

[00329_mirror_pending_failure](../../internal/meta/postgres/migrations/00329_mirror_pending_failure.sql) replaces the text
`mirror_pending.last_error` ([R-REPO-086](../spec/repositories-and-proxy.md#r-repo-086--a-mirrors-failed-packages-say-why)):

| Column | What |
|---|---|
| `failure` | the package's last failure in the download queue's form (`remotecuration.Failure`, no `earlier`), at most 8 KiB as compact JSON |
| `failed_at` | its time; set together with `failure` (a check), the order and the cursor of `MirrorFailuresList` (index `mirror_pending_failed`) |

`MirrorPackageFailed` writes both; the row's delete (the package filled, a name the patterns refuse, a mode change) takes them. The table
stays transient. Pre-alpha, the dropped texts are not carried over (Q-ARCH-340). Tested by
`TestR_REPO_086_TheMirrorsFailedPackagesAreListed` ([failures_test.go](../../test/integration/mirrorapi/failures_test.go)).

## A finished download keeps its failure (00331)

[00331_upstream_download_failure](../../internal/meta/postgres/migrations/00331_upstream_download_failure.sql) replaces
`upstream_download_finished.failure_class`, `failure_code` and `failure_path` by `failure` (`jsonb`), the unit's failure in the
download queue's form without the upstream's answer, its headers and the earlier attempts (`remotecuration.Failure.Brief`), at most
16 KiB as text (a check) ([Q-CUR-331](../spec/remote-curation.md#q-cur-331--the-version-row-and-the-top-bar-answer-a-failure-as-the-queues-list-does)).
`UpstreamDownloadFinishedInsert` writes it, `UpstreamDownloadFinishedList` reads it, and `UpstreamDownloadRepositoryNames` answers the
remote's address so the panel can name a preset's upstream. The table is transient; the step empties it, pre-alpha (Q-ARCH-340). Tested
by the unit tests of [units_test.go](../../internal/fills/units_test.go) and the integration area `proxy`
([upstream_downloads_test.go](../../test/integration/proxy/upstream_downloads_test.go)).

## The public root's last confirmation (00333)

[00333_signature_trust_root_checked](../../internal/meta/postgres/migrations/00333_signature_trust_root_checked.sql) adds
`signature_settings.trust_root_checked_at`, the last success of the task `signature-trust-root`, a newer root or not.
`SignatureTrustRootSucceeded` sets it; `SignatureStats` and `SignatureSettings` read it for the gauge of the root's age and the admin page
([Q-SIG-536](../spec/signatures.md#q-sig-536--the-roots-age-counts-from-the-last-refresh-that-confirmed-it)). The table stays `data`. Tested by
`TestR_SIG_039_EveryRefreshThatSucceedsConfirmsTheRoot` ([epoch_test.go](../../test/integration/signatures/epoch_test.go)).

## The hold of the public trust roots after a restore (00401, 00410)

[00401_signature_roots_held](../../internal/meta/postgres/migrations/00401_signature_roots_held.sql) adds three columns and
[00410_signature_roots_held_at](../../internal/meta/postgres/migrations/00410_signature_roots_held_at.sql) one to
`signature_settings`, written by the journal's replay and cleared by a refresh that reaches the held version or a release that ships that state
([Q-SIG-8430](../spec/signatures.md#q-sig-8430--after-a-restore-a-public-root-that-a-later-refresh-narrowed-is-out-of-use-until-a-refresh-succeeds)):

| Column | Value |
|---|---|
| `trusted_root_held_for`, `npm_keys_held_for` | The TUF version the document is out of use for, 0 while it is in use. Numbers of the update repository, so no revision columns |
| `roots_held_at` | When the refresh ran that the documents are held for, of an upgrade the moment before its snapshot was taken; NULL without a hold. A release built later ends the hold ([Q-SIG-55600](../spec/signatures.md#q-sig-55600--a-release-built-after-the-refresh-a-restore-holds-for-ends-the-hold-whatever-its-number)) |
| `roots_let_go_at` | When the last replayed refresh that let the kept snapshot go ran, NULL for none: numbers before and after it do not order. A release that lets the restored snapshot go clears it and leaves the versions |

`SignatureSettings` and `SignatureEpoch` read the first two, `SignatureRootsHeldLock` all four; `SignaturePublicProvenance` answers nothing while the
root is held. Tested by `TestR_SIG_041_ARestoreHoldsAPublicRootThatARefreshNarrowed` and `TestR_SIG_041_AHoldAfterAChangeOfTheSnapshotsKeys`
([trust_root_restore_test.go](../../test/integration/signatures/trust_root_restore_test.go)).

## A Debian index's rows have generations (00334)

An expand migration (R-DEB-023, Q-DEB-175 to Q-DEB-177): a parse writes its rows beside the live ones and swaps them in.

```mermaid
erDiagram
    deb_remote_indexes ||--o{ deb_remote_index_generations : "not live: pending or retired"
    deb_remote_indexes ||--o{ deb_remote_entries : "read where generation is the live one"
    deb_remote_indexes ||--o{ deb_remote_descriptions : "read where generation is the live one"
```

| Object | What |
|---|---|
| `deb_remote_indexes.generation`, `last_generation` | the live generation of the path, 0 (and `sha256` NULL) before the first swap; the highest number given |
| `deb_remote_indexes.parsed_at` | the time the live rows count for: the database's clock before the parse read the file, or when the upstream confirmed the release that names it where that is earlier; of a path with generation 0 it says nothing. The shadowing check compares it with the last invalidation (R-DEB-023) |
| `deb_remote_entries.generation`, `deb_remote_descriptions.generation` | the generation a row was parsed in; the rows that existed are generation 1; index `deb_remote_entries_generation` for the deletion |
| `deb_remote_index_generations` | a generation that is not live: `pending` (at most one per path) with its cursor, or `retired`, whose rows go in batches. Export class `data`, a cache row that goes with its index |
| `live_item` | the function of 00282, reading the digest of a remote's package file from the live generation only |

## A cut parse of a Debian index is continued (00335)

An expand migration (R-DEB-023, Q-DEB-179; R-REPO-053, Q-ARCH-1483).

| Column | What |
|---|---|
| `deb_remote_index_generations.writer` | who writes the pending generation: `job:`, `pass:` or `read:` with a random token, empty once let go. `DebRemoteTakeGeneration` sets it; `DebRemoteGenerationProgress` and `DebRemoteSwapGeneration` match it, so a run that lost its generation writes nothing. It replaces `job` |
| `mirror_state.pass_indexes_read`, `pass_indexes_total` | how many indexes of its index step the pass in progress has read; 0 of 0 outside the step. `MirrorIndexProgress` writes them under the pass's fence; a new pass, its end and a restore reset them |

`DebRemoteRetiredGenerations` and `DebRemoteGenerationsDue` keep a stopped generation 24 hours while its file is the listed one
(Q-DEB-180). Tested by the unit tests of [remote_parse_generation_test.go](../../internal/formatdata/deb/remote_parse_generation_test.go) and
the integration areas `debremote` and `mirror`.

## What a worker runs at once and how fast it downloads (00337)

[00337_worker_slots](../../internal/meta/postgres/migrations/00337_worker_slots.sql) adds two columns
([Q-HA-583](../spec/ha-and-helm.md#q-ha-583--the-long-queues-are-downloads-mirror-index-and-contents-and-their-choice-is-one-row),
[Q-OPS-503](../spec/operations-and-observability.md#q-ops-503--a-replicas-speed-is-counted-once-for-all-its-downloads-and-published-with-them)):

| Column | What |
|---|---|
| `replica.job_slots` | the most jobs of each long queue the replica runs, `{}` for one that claims none |
| `upstream_download_live.bytes_per_second` | the speed of all the replica's downloads together |

The administrator's choice is no column: it is the `system_state` key `worker_slots`
([worker_slots.go](../../internal/sysstate/worker_slots.go)). [worker_load.sql](../../internal/meta/postgres/queries/worker_load.sql) reads the
load and the runs per repository. Tested by [mirror/slots_test.go](../../test/integration/mirror/slots_test.go).

## A Conan revision its upstream no longer lists (00340)

[00340_conan_revision_upstream_gone](../../internal/meta/postgres/migrations/00340_conan_revision_upstream_gone.sql) adds
`conan_revisions.upstream_gone_at`: when a remote learned that its upstream no longer lists the recipe or package revision, NULL while it
does and on every local revision ([formats/conan.md](../spec/formats/conan.md) Q-CONAN-79). `ConanUpstreamMark` and `ConanUpstreamClear` of
[conan_remote.sql](../../internal/meta/postgres/queries/conan_remote.sql) set and clear it; `ConanTakeRevision` clears it with a fetched
file, or sets it where the stored lists leave the revision out. Expand phase only.

## The source of an npm tombstone (00341)

[00341_npm_tombstone_source](../../internal/meta/postgres/migrations/00341_npm_tombstone_source.sql) drops `npm_tombstones.journal_entry` and
the source `journal`: a restore's replay sets a tombstone as the unpublish or the move it repeats did (Q-NPM-134).

## Debian indexes after a replay (00342)

[00342_deb_replay_index](../../internal/meta/postgres/migrations/00342_deb_replay_index.sql) drops `deb_tombstones` (Debian's files follow the
platform's journal, Q-DEB-302); `upstream_repository_purge` is replaced without it. Its column `deb_suites.serve_from` is gone with
[00343](#withheld-indexes-00343).

## Withheld indexes (00343)

[00343_index_holds](../../internal/meta/postgres/migrations/00343_index_holds.sql) adds `index_holds` for every format whose index a job builds
([Q-ARCH-1534](../spec/architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index),
[index-builds.md](index-builds.md#after-a-restore-the-withheld-index)) and drops `deb_suites.serve_from`. Export class `data`: a backup of a
repository whose index is withheld brings the hold back. A row goes with its repository. A purge leaves it alone, because no remote has one.

| Column | Meaning |
|---|---|
| `repo_id`, `unit` | The repository and the format's unit: a suite, a metadata root, an architecture directory, `''` for the root at the top |
| `token` | New with every hold; a build deletes only the one it read |
| `reason` | Why the unit's last build failed, `''` while none has |

A restore's replay writes it (`Raiser.Left`), and its fix-up for the builds that were outstanding (`HoldPending`, Q-ARCH-1535).
`live_item` reads it for the serve-facts kind `index_unit`, in place of `deb_suite`.

## No mark of a withheld image (00344)

[00344_oci_replay_trash](../../internal/meta/postgres/migrations/00344_oci_replay_trash.sql) drops `oci_tombstones` and its row of
`cluster_epoch`: a restore's replay moves the files of a local OCI repository through the trash can (Q-OCI-358). The serve-facts kind
`oci_local_blob` and the statement of a blob's holders go with it, and `upstream_repository_purge` is replaced without the dropped table.

## No mark of a withheld model (00345)

[00345_ollama_replay_trash](../../internal/meta/postgres/migrations/00345_ollama_replay_trash.sql) drops `ollama_tombstones` and its row of
`cluster_epoch`, as 00344 did for OCI: a restore's replay moves the files of a local Ollama repository through the trash can (Q-OLL-77).
`upstream_repository_purge` is replaced without the dropped table; `live_item` never read it and stays.

## Symbol packages by their item (00347)

[00347_nuget_symbol_items](../../internal/meta/postgres/migrations/00347_nuget_symbol_items.sql) keys `nuget_symbol_package` by its `.snupkg`
item instead of its version, and `nuget_symbol_file` by the symbol package it came from (`package_item_id`, in place of `version_id`), so
one symbol package in the trash can and one pushed after it stand side by side
([Q-NUGET-262](../spec/formats/nuget.md#q-nuget-262--a-symbol-package-owns-its-rows-so-one-in-the-trash-can-blocks-no-push)).

## A deletion the purge could not remove (00348)

[00348_trash_purge](../../internal/meta/postgres/migrations/00348_trash_purge.sql) adds to `trash_operations`
([Q-STOR-859](../spec/storage.md#q-stor-859--a-deletion-that-cannot-be-purged-waits-and-the-others-go)):

| Column | Meaning |
|---|---|
| `purge_failures` | How often its purge failed; 0 for nearly every row, and the partial index `trash_operations_purge_failed` holds the others |
| `purge_failed_at`, `purge_retry_at` | When it last did, and from when the collection run tries again; both or neither |
| `purge_code`, `purge_error` | The last failure's code and words, at most 1,000 characters |

It also replaces the index `items_trash`: `(repo_id, path)` of the trashed items, where it began with the time
([Q-STOR-860](../spec/storage.md#q-stor-860--the-index-of-the-trash-can-begins-with-the-repository-and-the-path)).

## The place of a user in the lists (00349)

[00349_user_list_order](../../internal/meta/postgres/migrations/00349_user_list_order.sql) orders the users by the name a list shows
([Q-UI-2610](../spec/api-and-ui.md#q-ui-2610--the-users-are-in-the-order-of-the-names-the-list-shows)):

| Column of `app_user` | Meaning | Written by |
|---|---|---|
| `display_fold` | The display name folded (`textfold.Fold`, Q-HA-511) | Every writer of `display_name`; `quader migrate` for a row without it (entry "display names of users" of [text_folds.go](../../internal/app/text_folds.go)) |
| `list_key` | `user_list_key`: the first 256 characters of the shown name, U+0001, the username; unique (`app_user_list`) | The triggers `app_user_list_key` and `principal_user_list_key`, never a statement |

A test fixture that inserts a user by SQL writes both `display_name` and `display_fold`.

## Until when a key signed the journal (00350)

[00350_secret_key_journal_signed](../../internal/meta/postgres/migrations/00350_secret_key_journal_signed.sql) adds `journal_signed_until` to
`secret_key_canary`. The journal's shipper writes the time of the newest entry each key signed, before a row leaves the outbox
([Q-HA-590](../spec/ha-and-helm.md#q-ha-590--a-retired-key-stays-until-no-restore-reaches-behind-the-newest-entry-it-signed)); the key-ring status reads it.

## Pictures of users, projects and repositories (00352)

[00352_avatars.sql](../../internal/meta/postgres/migrations/00352_avatars.sql) replaces `user_avatars` by `avatars`, export class `data`
([identity.md](identity.md#avatars-of-users-projects-and-repositories-r-api-055)). The stored avatars are dropped.

| Column | Meaning | Held by |
|---|---|---|
| `user_id`, `project_id`, `repository_id` | The one owner | a check that exactly one is set; `ON DELETE CASCADE`; a unique partial index per kind with `part` |
| `part` | `icon` or `source` | a check |
| `blob_sha256`, `size` | The PNG | the foreign key, the three blob triggers; 1 MiB for an icon, 5 MiB for a source |
| `zoom`, `x`, `y` | The cut, on the row of the icon | checks of the ranges |
| `width`, `height` | The size in pixels, on the row of the source | checks: 32 and more, 1,048,576 in all |

A query names the owner **and** the part: a join on the user alone finds two rows. Three triggers bump `principal.revision` when a user's
icon changes; a project's version and a repository's `config_version` stay (Q-API-623).

## A claim holds the longest name (00356)

[00356_claim_pattern_bytes](../../internal/meta/postgres/migrations/00356_claim_pattern_bytes.sql) replaces the check of
`namespace_claims.pattern`, 256 characters, by 1 to 1,024 bytes
([Q-REPO-746](../spec/repositories-and-proxy.md#q-repo-746--every-name-a-local-repository-takes-fits-a-claim-whose-pattern-has-up-to-1024-bytes)).
`namespace_claim_owners.pattern` follows by its foreign key.

## A version row says whether it is an upstream's (00366)

[00366_version_upstream](../../internal/meta/postgres/migrations/00366_version_upstream.sql) adds `package_versions.upstream`: a copy brought
the version into a local repository under its name and version as a remote had fetched it
([Q-REPO-8610](../spec/repositories-and-proxy.md#q-repo-8610--the-first-version-that-is-no-upstreams-is-a-names-first-publish)).
`InsertPackageVersion` writes it for the writer `packages.Copying(true)`; `EndUpstreamVersion` clears it when a writer that publishes in the
package links a file to the version (`Writer.Publishes`, `LinkItem`). A fixture that inserts such a row by SQL sets it; the default is false.

## A version row says whether it holds fetched files (00434)

[00434_version_fetched](../../internal/meta/postgres/migrations/00434_version_fetched.sql) adds `package_versions.fetched`: a copy brought
files of the version out of a remote
([Q-VULN-78610](../spec/vulnerability-scanning.md#q-vuln-78610--a-copied-version-stays-matched-when-a-file-of-the-repositorys-own-joins-it)).
`InsertPackageVersion` writes it with `upstream` or for a writer with `packages.Fetched()`; `MarkVersionFetched` sets it when such a writer
links a file to a stored version. Nothing clears it, and the vulnerability scanning alone reads it. A fixture of a copied version sets both
columns.

## Keys over a text are SHA-256 (00357)

[00357_text_keys_sha256](../../internal/meta/postgres/migrations/00357_text_keys_sha256.sql) takes MD5 out of the two places where a hash
decides whether two texts are the same ([Q-STOR-1381](../spec/storage.md#q-stor-1381--a-hash-that-decides-whether-two-texts-are-the-same-is-sha-256)):

- `item_properties_unique` is on `(item_id, key, text_sha256(value))`. `text_sha256(text)` is a wrapper marked `IMMUTABLE`, because
  PostgreSQL refuses `convert_to` in an index; use it for an index over a text that may exceed the entry limit.
- `audit_row_key` and `audit_event_row_idx` are those of 00243 with the first 16 bytes of the SHA-256. The function calls no function of the
  schema (see [00144](#the-rows-of-changes-in-the-audit-log-00144)). A later migration that defines it again starts from this body; a test of
  the schema refuses an MD5 in either. PostgreSQL no longer inlines it: 7 to 9 µs a call in place of 2 (measured over 200,000 calls).

Expand phase only.

## A path of 2,048 bytes in every key (00364)

[00364_path_bound](../../internal/meta/postgres/migrations/00364_path_bound.sql) makes the bound of a path true
([Q-GENERIC-53](../spec/formats/generic.md#q-generic-53--a-path-has-at-most-2048-bytes-and-every-key-holds-it),
[Q-STOR-870](../spec/storage.md#q-stor-870--the-upgrade-removes-a-file-at-a-path-over-the-bound-and-the-children-indexes-hold-the-name)).
An index row holds 2,704 bytes, and what does not compress counts in full.

| Object | What it is |
|---|---|
| `item_name(path, parent)` | The last segment of a path; `IMMUTABLE`, `COLLATE "C"` |
| `items_children`, `items_child_folders` | `(repo_id, parent_path, item_name(path, parent_path))`, the conditions as before |
| `items_path_check`, `file_link_path_check`, `index_holds_unit_check` | At most 2,048 bytes; the migration deletes longer rows first |
| `status_badge_subject_check` | At most 2,049 bytes, a slash and a path (4,097 in 00354); longer rows go, the next request writes them again |

- **A statement that pages through one folder** orders and continues by `item_name(i.path, i.parent_path)`, spelled as in the index
  (`ListChildrenDirect`, `ListChildFoldersDirect`, `OCITagPage`). Ordered by `path` it is still right, but reads and sorts the folder:
  5,044 buffers in place of 1,014 for a folder of 5,000 files. An equality on `parent_path` and a range over `path` need nothing.
- **`items_live_path` stays the newest index that begins with `repo_id`** among the live rows' indexes. Without statistics the planner breaks a
  tie by the newest, and every lookup of one path would run on another index until the first `ANALYZE`
  (`TestR_ARCH_027_TheItemLookupRunsOnThePlanItsConnectionKeeps` holds it). A migration that adds such an index builds this one again.
- **A new `text`, `jsonb` or `bytea` column in a btree key, or a new `text[]` or `bytea[]` column under a GIN index,** needs a length in its
  `CHECK` or a line in `keyTexts` ([keytexts_test.go](../../test/integration/conventions/keytexts_test.go)) with its longest value in bytes and
  what bounds it ([Q-STOR-207270](../spec/storage.md#q-stor-207270--a-text-in-a-key-has-a-bound-at-its-door-not-a-digest-in-the-index)). The test
  reads a list, a length and a regular expression out of the `CHECK`. It fails for what it does not know: a column of another type without a
  fixed length, an array an expression builds, an index of another kind. About 630 bytes are left beside a path.

## The config a build cache waits for (00367)

[00367_oci_cache_config_unread](../../internal/meta/postgres/migrations/00367_oci_cache_config_unread.sql) adds
`oci_manifests.cache_config_unread` ([Q-OCI-5740](../spec/formats/oci.md#q-oci-5740--a-config-takes-a-manifest-out-of-the-image-scan-by-its-bytes-not-by-its-type)):
the digest of BuildKit's cache config that a remote's manifest names and the repository did not hold at the commit; NULL for every other row. A
check allows it on an image's row only (`image`), and the partial index of the same name holds the rows that wait. `OCICacheConfigWaiting` asks
it at a blob's commit; `OCIPutCacheConfigRead` clears it and sets `image`; a copy carries it. Expand phase only, nothing is filled.

## The layers an attachment waits for (00429)

[00429_oci_layers_unread](../../internal/meta/postgres/migrations/00429_oci_layers_unread.sql) adds `oci_manifests.layers_unread`
([Q-SIG-96210](../spec/signatures.md#q-sig-96210--under-an-images-config-the-bytes-of-the-layers-tell-an-attachment)): every layer has a
signature's, an attestation's or an SBOM's type, the config is an image's, and the layers were not read yet. A check allows it only on a row
with `image` and without `attachment`, and the partial index of the same name holds the rows that wait. The stored attachments under an
image's config are made to wait, and the task `describe` settles them; one of no layer, of more than 128 or whose row does not keep them
all is an image at once.

| Statement | When |
|---|---|
| `OCIPutManifest` | writes the flag; a later commit that read the layers settles a waiting row |
| `OCILayersWaiting` | a blob's commit asks which manifests wait for it |
| `OCIWaitingLayers`, `OCISettleLayers` | a request and the job read the layers' digests and record the answer |
| `OCIServeFacts` | every read of a stored manifest, with the foreign layers' question and whether a remote's top-level manifest has no row of `signature_fetches` (R-SIG-026) |
| `OCICopyManifests`, `OCIUnreadAmong` | a copy carries the flag and queues the job |

Expand phase only.

## The length of the malware limits' fingerprint (00369)

[00369_malware_limits_length](../../internal/meta/postgres/migrations/00369_malware_limits_length.sql) lets `malware_scan.limits` hold 256
characters in place of 128: the fingerprint names `malware.scanner.max_files` too
([Q-MAL-8780](../spec/malware-scanning.md#q-mal-8780--the-files-clamd-reads-of-one-part-are-a-setting-of-quaders)). A limit more in
`job.Fingerprint` is held against that length by `TestR_MAL_008_TheFingerprintHoldsTheLimitsValues`. Expand phase only, nothing is filled.

## The documentation fragments of a collection version (00371)

[00371_ansible_doc_fragments](../../internal/meta/postgres/migrations/00371_ansible_doc_fragments.sql) adds `ansible_doc_fragments`, what the
documentation of other Ansible collections takes over from this one
([formats/ansible.md](../spec/formats/ansible.md) R-ANS-063, Q-ANS-9940): one row per version, fragment and attribute, `doc` shaped as an
entry's documentation is. The rows are written with the version's row of `ansible_changelogs`, whose `generator` says by which code, and go
with the version. Export class `transient` (R-BAK-004): the reindex reads them again. The statements are `AnsibleFragment*` and
`AnsibleVersionRequirement` in [ansible_docs.sql](../../internal/meta/postgres/queries/ansible_docs.sql). Expand phase only, nothing is filled:
`docgen.Version` was raised, so the task `describe` queues the reindex.

## The package of a Debian remote's file in the item lookup (00374)

[00374_deb_remote_package](../../internal/meta/postgres/migrations/00374_deb_remote_package.sql) creates `live_item` anew with the column
`fact_deb_remote_package`
([Q-DEB-17210](../spec/formats/debian.md#q-deb-17210--a-package-file-of-another-name-is-decided-by-the-package-its-index-or-its-control-data-names)):
package and version are the version row's of a stored file, else those of the newest parsed index that lists the path, and `''` for a source
package's file. The scan side is [q/live_item.go](../../internal/meta/postgres/q/live_item.go). Expand phase only, no table changes.

## The later check beside a malware find (00375)

[00375_malware_recheck](../../internal/meta/postgres/migrations/00375_malware_recheck.sql) adds `recheck_at`, `recheck_reason` and
`recheck_limit` to `malware_scan`: the check that failed or could not read content that holds a find, and left the find in force
([Q-MAL-26970](../spec/malware-scanning.md#q-mal-26970--a-find-stays-until-a-check-finds-nothing-or-a-release)). Checks allow them on an
`infected` row only, and since [00402](#the-later-check-beside-a-clean-malware-verdict-00402) on a `clean` one, `recheck_at` and
`recheck_reason` together, `recheck_limit` with `limits_exceeded` alone. `MalwareKeepVerdict` and `MalwareKeepVerdictOnce` write them,
`MalwareWriteVerdict` clears them with every verdict, `MalwareRequestRecent` passes over a row that has them. Expand phase only, nothing is filled.

## The words one edit away (00376)

[00376_search_one_edit](../../internal/meta/postgres/migrations/00376_search_one_edit.sql) serves the names with one slip that trigrams miss
([Q-API-13410](../spec/api-and-ui.md#q-api-13410--a-word-one-edit-away-is-found-by-an-edit-distance-beside-the-trigrams)). Expand phase only, nothing is filled.

| Object | What it is |
|---|---|
| the extension `fuzzystrmatch` | Created in Quader's schema, refused with a hint as `pg_trgm` is (00214) |
| `search_one_edit(word, q, swaps)` | Whether `word` is at most one edit away from the folded text `q`: `levenshtein_less_equal`, or one of `swaps`, the texts with two neighbours swapped (`textfold.NearOf`), which it would count as two edits; no `swaps`, no match |
| `search_words_near(q, swaps, names)` | The words of `names`, folded by the caller, one edit away: for the statements that read every row (users, groups, service accounts, tokens) |
| `search_words_reverse` | B-tree of `search_words` over the word read backwards: a word that ends as the text does. One that starts as it does is read through the primary key |

Both functions are plain SQL that the planner writes into the statement; neither folds case (`TestR_HA_013_NoIndexOrStoredColumnFoldsCase`).

## Two more forms of a model file (00378)

[00378_malware_model_formats](../../internal/meta/postgres/migrations/00378_malware_model_formats.sql) lets `malware_scan.model_format` hold
`numpy` and `keras` too, the forms the model check reads since then
([malware-scanning.md](../spec/malware-scanning.md) R-MAL-044). Expand phase only, nothing is filled.

## What a built index follows (00387)

[00387_repository_serving_version](../../internal/meta/postgres/migrations/00387_repository_serving_version.sql) adds
`repositories.serving_version`: it rises with `config_version`, except where an update changed only the description or the notes
([Q-REPO-45790](../spec/repositories-and-proxy.md#q-repo-45790--a-second-counter-says-which-changes-of-a-repository-a-built-index-must-follow)).
`UpdateRepositoryConfig` takes that as `serves`; every other statement that raises `config_version` raises both, which
`TestR_REPO_011_EveryStatementThatRaisesTheVersionRaisesTheServingVersion` holds. A registered revision column (R-BAK-022). Expand phase
only, every row starts at 1.

## What a role's archive says of it (00388)

[00388_ansible_role_archives](../../internal/meta/postgres/migrations/00388_ansible_role_archives.sql) adds `ansible_role_archives`: per
archive of a role a remote cached the minimum Ansible version, the licences, the platforms and the entry points
([formats/ansible.md](../spec/formats/ansible.md#q-ans-19880--what-a-roles-archive-says-of-it-is-kept-in-a-row-of-the-archive)). The key is the item,
whose removal takes the row with it (`ON DELETE CASCADE`), so no removal and no purge names the table; the role and the version are read
through the item's version. A role that names nothing has a row too: `generator` says by which code the archive was read. Export class
`transient` (R-BAK-004). The statements are `AnsibleRoleArchive*` and `AnsibleRoleDocGet` in
[ansible_roles.sql](../../internal/meta/postgres/queries/ansible_roles.sql). Expand phase only, nothing is filled: `AnsibleDocsStaleRepositories`
finds a remote with a role archive without a row, so the task `describe` queues the reindex.

## The claims that can cover one name (00396)

[00396_claims_manual_index](../../internal/meta/postgres/migrations/00396_claims_manual_index.sql) adds what a statement needs that asks which
claims can cover one name. An automatic claim is one exact name, so it reads two things of a repository and no other automatic claim
([Q-REPO-747](../spec/repositories-and-proxy.md#q-repo-747--automatic-claims-have-a-bound-of-their-own-and-reaching-it-is-shown-where-claims-are-edited),
[Q-VULN-24480](../spec/vulnerability-scanning.md#q-vuln-24480--the-commits-evaluation-reads-the-exact-claim-of-the-name-and-the-manual-claims)):

| Arm | Read through |
|---|---|
| The name's exact claim, `pattern = claim_exact(name)` | the primary key `(repo_id, pattern)` |
| The manual claims, then the prefilter: an escape, or a literal the name starts with | `namespace_claims_manual (repo_id, pattern) WHERE source = 'manual'` |

`claim_exact` puts the backslash before each `\`, `*` and `?` of a name, as `exactClaim` of
[routing.go](../../internal/repository/routing.go) does; the planner writes it into the statement. Write the two arms as one `UNION ALL`,
`LATERAL` to the repository: as a plain join the planner may read an index as a whole. A new statement of this kind joins
`TestR_REPO_023_AStatementThatAsksForOneNameReadsNoOtherAutomaticClaim`. Expand phase only, nothing is filled.

## One date per document for every replica (00397)

[00397_document_stamps](../../internal/meta/postgres/migrations/00397_document_stamps.sql) adds `document_stamps`: the `Last-Modified` of a
document a replica makes at the request, apk's merged and cut indexes and Composer's documents
([Q-APK-45390](../spec/formats/alpine.md#q-apk-45390--one-table-dates-the-merged-and-the-cut-indexes-for-every-replica),
[Q-COMPOSER-15390](../spec/formats/composer.md#q-composer-15390--one-table-dates-the-documents-for-every-replica)).

| Column | What it is |
|---|---|
| `document` | The key: the SHA-256 of the repository, the path, the endpoint, the address and, for a virtual apk repository, the members as the caller reads them (`docstamp.Of`). No foreign key: a row holds digests and a date alone |
| `content` | The SHA-256 of the bytes last served |
| `dated_at` | The database's second in which these bytes were first served, at least a second after the date of the bytes before |

An answer reads one row by its key. Other bytes write the row (`DocumentStampPut`), and the same transaction deletes at most 100 rows whose
date is older than 30 days (`DocumentStampsPrune`), so no task cleans the table. Two replicas that date the same bytes at once end with one
date. Export class `transient` (R-BAK-004). The statements are in
[document_stamps.sql](../../internal/meta/postgres/queries/document_stamps.sql), run by
[formatdata/docstamp](../../internal/formatdata/docstamp/docstamp.go). Expand phase only, nothing is filled.

## The versions a mirror left out (00398)

[00398_mirror_skipped](../../internal/meta/postgres/migrations/00398_mirror_skipped.sql) adds `mirror_skipped`: a row per package and
version a mirror's plan left out, with `reason` (a check holds the three of `discover.SkipReasons`), `detail` and `skipped_at`
([Q-REPO-69110](../spec/repositories-and-proxy.md#q-repo-69110--the-versions-a-mirror-left-out-are-rows-of-their-own-replaced-by-the-packages-next-plan)).
The primary key is the order and the cursor of `MirrorSkippedList`; `skipped_at` is never before the pass's start, so the end of a full pass
tells its own rows from older ones. The purge of a retired well-known remote removes the rows (`upstream_repository_purge`, replaced in the
same file). Export class `transient` (R-BAK-004). Expand phase only, nothing is filled.

## The scripts of every format's package files (00400, 00414 to 00416, 00437)

[00400_item_scripts](../../internal/meta/postgres/migrations/00400_item_scripts.sql) adds the scripts package files carry, one pair of tables
for every format ([api-and-ui.md](../spec/api-and-ui.md) R-UI-221,
[Q-UI-68050](../spec/api-and-ui.md#q-ui-68050--the-scripts-a-package-file-carries-are-one-facility-of-the-host)):

| Table | Rows |
|---|---|
| `item_script_reads` | a stored file whose scripts were read: `state` is `read`, or `unread` for a file that could not be read to the end of them; `sha256` is the content they were read from, and a row of other bytes than the file's counts as none. No row: not read yet |
| `item_scripts` | a script by its `position` in the file (1 to 64, the format's order): name, `interpreter`, kind, size, the text of the kind `text`, its lines, and in `bidi` and `controls` the counts of what was left out of the text, the name and the interpreter |

[00414_item_scripts_named](../../internal/meta/postgres/migrations/00414_item_scripts_named.sql) adds three kinds of a script a package file
names apart from its text: `pending`, `unread` and `missing` ([Q-CONDA-98890](../spec/formats/conda.md#q-conda-98890--a-link-script-whose-text-is-not-there-is-named-with-the-reason)).
The file's row says `read`, since its scripts are known. The check is added `NOT VALID` and validated by
[00415](../../internal/meta/postgres/migrations/00415_item_scripts_named_validate.sql), so that no step reads the texts under a lock that
holds back a writer. The partial index `item_scripts_pending`, built `CONCURRENTLY` by
[00416](../../internal/meta/postgres/migrations/00416_item_scripts_pending.sql), serves the task `describe`, which looks for the few that wait.

[00437_item_scripts_rewritten](../../internal/meta/postgres/migrations/00437_item_scripts_rewritten.sql) adds `rewritten`: the package has its
installer change the text before it runs it ([Q-RPM-114560](../spec/formats/rpm.md#q-rpm-114560--a-script-rpm-changes-before-it-runs-it-says-so-as-one-fact)).

Both rows go with the item (`ON DELETE CASCADE`) and are export class `data`: a format that reads its files as they are stored keeps the
scripts nowhere else ([Q-UI-68060](../spec/api-and-ui.md#q-ui-68060--a-backup-carries-the-scripts-of-the-package-files)). The statements are in
[item_scripts.sql](../../internal/meta/postgres/queries/item_scripts.sql), run by [packages/scripts](../../internal/packages/scripts/scripts.go)
alone. The step copies what the Debian reader kept, leaves out a file whose row an older reader wrote (the job reads it again), and drops
`deb_scripts` and `deb_contents.scripts_read` in the same file, since no release has to run beside the one before it.

**Lock order: the item, then the rows that hang on it.** A job that writes the scripts of a stored file holds the file's row of `items`
first, then writes the format's own row of the file (`rpm_remote_descriptions`, `deb_contents`), then `item_script_reads`, then
`item_scripts`. An upload's commit holds the item by its own write and writes the scripts before its own row (`rpm_packages`). The
transaction that links or deletes the file holds the item by its own write too. The job takes it `FOR SHARE`, with the content it read,
before its first write ([`scripts.Beside`](../../internal/packages/scripts/scripts.go)): it waits for a fill or a delete of the file at the
item and nowhere else, and it writes nothing of bytes the file no longer holds. `ItemScriptsMark` takes the same share lock again, for a
writer that did not come this way. `CheckScriptWrites` of [internal/archtest](../../internal/archtest/scriptwrites.go) refuses a direct call
of `scripts.Put` outside `internal/packages`.

**Lock order: the item, the package, the version's rows.** A write that describes a stored version goes through
[`packages.Describe`](../../internal/packages/describe.go): it locks the package's row, writes the format's rows, and raises `rev_seq` only
when they changed ([R-BAS-105](../spec/bastion.md#r-bas-105--when-the-builder-runs-triggers-the-hourly-reconciliation-by-fingerprints)).
npm's and Debian's jobs, which depend on the file they read, hold its row of `items` `FOR SHARE` before that. The Debian job then deletes the
`deb_binaries` rows of files of the same package, version and architecture the remote holds no more, each with its row of `deb_contents` by
the cascade, and writes the file's own row and the version's relations. OCI, NuGet and Ansible touch no item and start at the package's row. The second
read of a marked file ([`reread.Files`](../../internal/packages/reread/reread.go)) holds the item and raises last
([`packages.Raise`](../../internal/packages/describe.go)).

**Lock order: the package, the version, its findings.** The evaluation job writes findings first and looks at the packages of
one repository afterwards, by name, in a transaction of its own that holds nothing else
([Q-VULN-15380](../spec/vulnerability-scanning.md#q-vuln-15380--a-job-looks-once-more-at-the-findings-it-inserted-or-opened-again)).

**Lock order: a remote's document, then the package.** A fill of Cargo, Composer, Conan, Pub, PyPI or RubyGems that records a file holds
the entry of the document it took the file's facts from (`CargoHoldRemoteIndex`, `ComposerHoldRemoteDocument`, `ConanHoldRemoteDocument`,
`PubHoldRemoteListing`, `PyPIHoldRemotePage`, `RubyGemsHoldRemoteDocument`, `FOR SHARE`) and only then locks the package's row. Conan holds
two, `latest` before `revisions`. The document's own fill takes its entry (`ProxyEntryLock`, `FOR UPDATE`) and then the package's row too. A hook that
holds a package's row takes no document's entry ([Q-ARCH-150140](../spec/architecture.md#q-arch-150140--a-file-fill-holds-the-row-of-the-document-its-facts-came-from)).

## The later check beside a clean malware verdict (00402)

[00402_malware_recheck_clean](../../internal/meta/postgres/migrations/00402_malware_recheck_clean.sql) lets the three columns of
[00375](#the-later-check-beside-a-malware-find-00375) stand on a `clean` row of `malware_scan` too: the check that ended without a
result or could not get the blob, which leaves the verdict in force ([Q-MAL-68190](../spec/malware-scanning.md#q-mal-68190--a-clean-verdict-outlives-one-check-without-a-result)).
Expand phase only, nothing is filled.

## Which replica of a Bastion runs (00404)

[00404_bastion_replica_presence](../../internal/meta/postgres/migrations/00404_bastion_replica_presence.sql) gives `bastion_contact` three
times, each NULL while it is not known or has not happened: `first_contact_at` (set by the insert alone), `left_at` (the replica's goodbye)
and `disable_confirmed_at` (when it first confirmed the disable in force). Rows written before the step keep a NULL first contact, which
counts for nothing ([Q-BAS-78240](../spec/bastion.md#q-bas-78240--the-main-installation-says-which-replica-runs-is-silent-or-is-an-earlier-one)).
`principal.revision_at` is the time a Bastion registration's revision last moved, written by the trigger `principal_revision_time`: the
revision is raised by triggers and by the restore, so no statement could set it everywhere. Expand phase only, nothing is filled.

## The signs of a Bastion (00406)

[00406_bastion_sign](../../internal/meta/postgres/migrations/00406_bastion_sign.sql) creates `bastion_sign`: one row per registration and rule
for what no Bastion does ([bastion.md](../spec/bastion.md#r-bas-9350--the-main-installation-notices-what-no-bastion-does) R-BAS-9350), open
while `closed_at` is NULL and gone with the registration. `event_at` and `event_count` keep the hourly event to one across the replicas. The
rules are a list in Go, so a new one needs no step. Exported as data: a restore brings back the signs open at its point. Expand phase only,
nothing is filled.

## Who confirmed the terms of a remote's provider (00408)

[00408_repository_terms](../../internal/meta/postgres/migrations/00408_repository_terms.sql) creates `repository_terms`: the latest
confirmation of a remote ([Q-REPO-121420](../spec/repositories-and-proxy.md#q-repo-121420--the-latest-confirmation-of-a-providers-terms-is-kept-with-the-remote)),
written with the repository's write, replaced by the next one and gone with the repository; `upstream_repository_purge` names it.
`confirmed_by` has no foreign key: a deleted account takes its name along, the version and the time stay. Exported as data: a restore
brings back the confirmation of the backup's state. Expand phase only, nothing is filled.

## The mark of Quader's own referrer (00409)

[00409_oci_manifest_receipt](../../internal/meta/postgres/migrations/00409_oci_manifest_receipt.sql) adds `oci_manifests.receipt`: the
manifest is Quader's attestation of an image ([signatures.md](../spec/signatures.md) R-SIG-054). `OCIPutManifest` sets it in the transaction
that stores the manifest and never takes it back; a copy leaves a marked row behind (R-OCI-059). `OCIExposureManifests` reads it for the
reach of an endpoint with exposure rules ([oci.md](oci.md#exposure-rules-r-oci-057)). A manifest a client pushed has `false`. Expand phase
only, nothing is filled: a referrer stored before the step has `false`.

## Which disabled remote the shadowing check may read (00411)

[00411_remote_check_fills](../../internal/meta/postgres/migrations/00411_remote_check_fills.sql) creates `remote_check_fills`: one row per
remote that a configuration change enables, with the `config_version` it is stored in and `expires_at`
([Q-REPO-142090](../spec/repositories-and-proxy.md#q-repo-142090--the-check-of-a-change-that-enables-a-remote-has-its-index-read-while-it-is-disabled)). `AllowRemoteCheckFills` writes or
renews the rows of one check and deletes those that have ended, in one statement; the rows of `repositories` are held `FOR KEY SHARE` in the
order of their ids, so a repository deleted meanwhile gets none. `RemoteCheckFill` reads a row that has not ended.
`upstream_repository_purge` names the table. `config_version` is registered as a revision column, as the column it repeats. Not exported
(`transient`). Expand phase only, nothing is filled.

## What a malware check that met a bound leaves (00413)

[00413_malware_check_bounds](../../internal/meta/postgres/migrations/00413_malware_check_bounds.sql) adds four columns to `malware_scan`.
`recheck_limits` is the fingerprint of the limits of a later check that could not check content that holds a find
([Q-MAL-88240](../spec/malware-scanning.md#q-mal-88240--a-change-of-the-limits-checks-a-kept-find-again)), beside `recheck_at` only.
`MalwareKeepVerdict` writes it, `MalwareWriteVerdict` and `MalwareKeepVerdictOnce` clear it, and `MalwareRequestLimits` compares it through
the partial index of the same name. `model_archives_cut` says that the model check left a part of the archives unread at a bound of its own
([Q-MAL-88250](../spec/malware-scanning.md#q-mal-88250--a-verdict-says-that-the-model-check-did-not-read-all-of-an-archive)):
`MalwareWriteVerdict` writes it with every verdict. `model_by_name` is `unnamed` where the check asked for a name of a pickle and the blob's
items had none, and `unreadable` where it read the content as a pickle for such a name alone and not to its end; that row keeps `limits` too,
and `MalwareRequestLimits` finds it by the partial index `malware_scan_unreadable_by_name` ([Q-MAL-88270](../spec/malware-scanning.md#q-mal-88270--content-that-gets-a-pickles-name-is-checked-again-at-once)): written with every
verdict too, read by `MalwareNamedPickle` and by whatever reads a verdict for one file
([Q-MAL-11610](../spec/malware-scanning.md#q-mal-11610--a-file-with-a-pickles-name-waits-for-a-check-that-knew-the-name)).
`model_name_asked` says that a file's name asked for the check the row is due for: `MalwareNamedPickle` and the gate's ask set it,
`MalwarePickleName` answers by it, and `MalwareWriteVerdict` clears it. For the downloads
`live_item` is created anew, the function of 00374 with the column `malware_model_by_name`. Expand phase only, nothing is filled.

## The bound of a signature fetch's target, and the mark of a suspended anchor (00419)

[00419_signature_state](../../internal/meta/postgres/migrations/00419_signature_state.sql), expand phase only, nothing is filled:

| Column | Rule |
|---|---|
| `signature_fetches.target` | At most 2,120 bytes: a path of a repository, `@sha256:` and 64 hex digits (`fetch.MaxTargetBytes`, [Q-GENERIC-42390](../spec/formats/generic.md#q-generic-42390--a-gate-asks-for-the-signatures-of-a-file-at-any-path)). The primary key and the keys of `job` hold a target of that length (`TestR_SIG_026_ATargetOfTheLongestPathIsQueued`) |
| `signature_anchors.suspended_at` | When the journal's replay suspended the anchor, NULL for every other and once somebody decided about it ([Q-SIG-66850](../spec/signatures.md#q-sig-66850--an-anchor-a-restore-suspended-is-marked-until-somebody-decides-about-it)). `data`: a later backup keeps it |

## The times of a package's advisories, gone (00420, 00436)

[00436_vuln_name_left_gone](../../internal/meta/postgres/migrations/00436_vuln_name_left_gone.sql) drops what
[00420_vuln_name_left](../../internal/meta/postgres/migrations/00420_vuln_name_left.sql) created, the table `vuln_name_left` and the column
`vuln_source_state.read_anew_at`: the time of a pub package's advisories is the current hour, and nothing is stored for it
([Q-PUB-43620](../spec/formats/pub.md#q-pub-43620--the-time-of-the-advisories-is-the-start-of-the-current-hour)).

## The argument specs of the roles of a remote's collection (00422)

[00422_ansible_role_specs](../../internal/meta/postgres/migrations/00422_ansible_role_specs.sql) creates `ansible_role_specs`: one row per
role of a collection version a remote has cached whose argument specs can be read
([Q-ANS-40730](../spec/formats/ansible.md#q-ans-40730--the-argument-specs-of-a-remotes-roles-are-rows-of-their-own-joined-when-the-documentation-is-read)),
with the entry points in `doc`, the short description and the words the searches find the role by (`search`, a GIN index). The rows are
written with the version's row of `ansible_changelogs` and go with the version. `AnsibleDocsTree`, `AnsibleDocsGetEntry`,
`AnsibleDocsCandidates`, `AnsibleDocsSearch` and `BastionCatalogueDocSearchWords` join them to the role's row of `ansible_doc_entries`. Export
class `transient` (R-BAK-004). Expand phase only, nothing is filled: `docgen.Version` was raised, so the task `describe` queues the reindex.

[00430_ansible_role_specs_refused](../../internal/meta/postgres/migrations/00430_ansible_role_specs_refused.sql) adds `refused` to this table
and to `ansible_role_archives` (00388): the code of argument specs that could not be read, `''` else
([Q-ANS-55520](../spec/formats/ansible.md#q-ans-55520--a-role-whose-argument-specs-could-not-be-read-says-so-to-every-reader)). Such a role of a
local version has a row here too, with an empty `doc` that no statement reads. Filled as above.

## Whether an image's detection has finished (00423)

[00423_vuln_image_detected](../../internal/meta/postgres/migrations/00423_vuln_image_detected.sql) adds `vuln_image_scan.detected`
([Q-VULN-64580](../spec/vulnerability-scanning.md#q-vuln-64580--an-image-passes-the-missing-data-rule-by-a-mark-of-its-detection)):
`VulnImageScanned` sets it for a detection and clears it for a row worked off while the repository's images are not scanned,
`VulnImageUndetect` clears it where the repository's findings resolve for that reason. `VulnImageVerdict`, `VulnImageManifests` and `VulnImageGradeScans` read it,
and a change of it makes the image's stored grade due (`package_grade_due_image`, the function of 00194 with that comparison);
`db_digest` says only what is due. The table stays transient for backups. Expand phase only, nothing is filled: a row stored before the step
counts as not detected until its next detection.

## The longest identity of a Go checksum database, and an index that goes (00424)

[00424_sumdb_key_bound](../../internal/meta/postgres/migrations/00424_sumdb_key_bound.sql) bounds `gomod_sumdb_records.database` and
`gomod_sumdb_heads.key` at 2,600 bytes, room for a post-quantum key
([Q-GO-36600](../spec/formats/go.md#q-go-36600--the-setting-of-a-checksum-database-holds-2600-characters)); the second is a primary key, whose
entries hold at most 2,704 bytes. It also drops `helm_versions_files_unread` (00286), which no statement reads. Expand phase only, no row
changes.

## The package of an RPM remote's file in the item lookup (00426)

[00426_rpm_remote_facts](../../internal/meta/postgres/migrations/00426_rpm_remote_facts.sql) creates `live_item` anew, the function of 00413
with the kind `rpm_remote` and its columns
([Q-RPM-85330](../spec/formats/rpm.md#q-rpm-85330--the-rules-and-the-check-of-a-remotes-package-go-by-its-row-else-by-its-header)):

| Column `fact_rpm_remote_…` | From |
|---|---|
| `listed`, `checksum_type`, `checksum` | the parsed row of the path in `rpm_remote_packages` |
| `package`, `version` | the version row of a stored file, unless the file is marked `rpm.unread`; else the parsed row, where its checksum is that of the stored bytes; else `''` |

`fact_deb_remote_package` and `fact_deb_remote_version` come from the index row only where its SHA-256 is that of the stored bytes.
The scan side is [q/live_item.go](../../internal/meta/postgres/q/live_item.go). Expand phase only, no table changes.

## Whether every reader may be told a file's address (00427)

[00427_upstream_public](../../internal/meta/postgres/migrations/00427_upstream_public.sql) adds `upstream_public` to `items` and to
`remote_cache_entries`, beside `upstream_url`: true where the remote's upstream was a preset of its format when the content was fetched
and the remote asked without a credential of its own
([Q-CUR-93310](../spec/remote-curation.md#q-cur-93310--whether-every-reader-may-be-told-a-files-address-is-decided-at-the-fetch-and-stored-with-the-file)).
Every statement that writes the address writes it too, and the copies, the trash and the restore carry it along; the cache entry's goes to
the item a copied document becomes (`InsertCopiedDocument`, `ReplaceWithDocument`). `live_item` is created anew, the function of 00426 with
the column. Exported with the rows of `items`. Expand phase only, nothing is filled: a file stored before reads `false`.

## The digest of a publisher statement in a signature's key (00431)

[00431_signature_publisher_digest](../../internal/meta/postgres/migrations/00431_signature_publisher_digest.sql) replaces the unique
constraint of 00248 by a unique index over the statement's SHA-256: see
[A signature's publisher statement](#a-signatures-publisher-statement-00248). Expand phase only, nothing is filled.

## The key of an owned name's spellings (00432)

[00432_package_ownership_fold](../../internal/meta/postgres/migrations/00432_package_ownership_fold.sql) adds
`package_ownership.name_fold`, the key under which the format takes several spellings for one name
([Q-AUTHZ-66410](../spec/authorization.md#q-authz-66410--a-reservation-and-an-owner-hold-for-every-spelling-a-format-takes-as-one-name)), and the
partial index `package_ownership_fold` on `(domain, format, name_fold)`. `OwnershipInsertClaim` writes it with the claim, and the
migration gives every stored claim of the six formats its key; it is NULL only where the format declares no `Fold` or the key is empty (an
npm name of nothing but `-`, `_` and `.`). Expand phase only. Test: integration `TestR_AUTHZ_018_TheStepThatAddsTheKeyOfSpellings`.

## The authorities of a trust row's time (00435)

[00435_signature_trust_time_anchors](../../internal/meta/postgres/migrations/00435_signature_trust_time_anchors.sql) adds
`signature_trust.time_anchor_ids`, the timestamping anchors that proved the time a row was judged at
([Q-SIG-139340](../spec/signatures.md#q-sig-139340--a-trust-row-names-the-authorities-that-proved-its-time-and-waits-while-none-of-them-stands)),
with a GIN index over the rows that name one (`signature_trust_time_anchors`: the count of an authority's signatures and the impact of its
change). The column has no default, and the step removes every trust row: the trust job computes them
again from the stored fields, and until then a gate waits
([Q-SIG-139341](../spec/signatures.md#q-sig-139341--a-trust-row-says-what-its-time-rests-on-or-is-not-written)). A test that writes a trust row
names the column. The table stays transient for backups.

## The request figures of a Bastion's profiles (00439)

[00439_limits_bastion_request_figures](../../internal/meta/postgres/migrations/00439_limits_bastion_request_figures.sql) sets
`requests_per_hour` of the built-in profiles `bastion-anonymous` and `bastion-signed-in` to 180,000 and 720,000 and `requests_burst` of the
first to 2,500 ([Q-LIM-60490](../spec/usage-and-limits.md#q-lim-60490--the-hour-of-a-bastion-profile-is-what-its-rate-admits-in-an-hour-and-the-anonymous-burst-is-the-flood-protections)).
Only a value 00147 wrote is replaced, as in 00143. `limit_profile_bastion_revision` raises the revision of each registration whose place names
a changed profile, so its replicas take the figures with the next handshake. Expand phase only.

## The request figures of the installation's profiles (00440)

[00440_limits_builtin_request_figures](../../internal/meta/postgres/migrations/00440_limits_builtin_request_figures.sql) sets the request
figures of four built-in profiles: `anonymous` and `restricted` 50 a second, a burst of 2,500 and 180,000 an hour, `standard` 720,000 and
`technical` 2,000,000 an hour ([Q-LIM-15190](../spec/usage-and-limits.md#q-lim-15190--the-hour-of-anonymous-restricted-and-standard-is-what-the-rate-admits-in-an-hour-technicals-is-twice-its-promise)).
Only the built-in value that stood before is replaced, figure by figure, as in 00143 and 00439; a Bastion whose place names a profile takes
the figures with its next handshake. Expand phase only.

## One bound for the repository of a CI identity (00441)

[00441_ci_repository_bytes](../../internal/meta/postgres/migrations/00441_ci_repository_bytes.sql) lets `package_owner` and
`namespace_claim_owners` hold a CI repository of 1,024 bytes, the longest claim the exchange takes
([Q-CI-22090](../spec/ci-federation.md#q-ci-22090--the-repository-of-a-ci-identity-has-one-bound-wherever-it-is-named)). Expand phase only,
nothing is filled.

## The longest sort key of a version (00442)

[00442_version_sort_key_bytes](../../internal/meta/postgres/migrations/00442_version_sort_key_bytes.sql) bounds `package_versions.sort_key` at
2,600 bytes, `versionkey.MaxBytes`
([Q-API-109820](../spec/api-and-ui.md#q-api-109820--a-versions-sort-key-has-one-bound-held-once-for-every-format)). A row with a longer key goes
first. Kit check 11 holds every format's versions to it.

## The value of a signer's block in bytes (00443)

[00443_signature_block_bytes](../../internal/meta/postgres/migrations/00443_signature_block_bytes.sql) counts `signature_blocks.value` (2,048) and
`issuer` (512) in bytes
([Q-SIG-125110](../spec/signatures.md#q-sig-125110--the-value-of-a-block-holds-every-key-identifier-of-a-signature-in-bytes)). Expand phase
only, nothing is filled.

## A row for every cached Debian file (00444)

[00444_deb_cached_rows](../../internal/meta/postgres/migrations/00444_deb_cached_rows.sql) adds `deb_binaries.cached_item`, the file's item in a
remote repository and 0 in a local one, and puts it behind the unique key of repository, package, version and architecture: a local
repository stores one file of an architecture, a remote keeps a row for each file it holds
([R-DEB-037](../spec/formats/debian.md#r-deb-037--a-package-file-a-remote-cached-is-described-by-its-control-paragraph)). The rows of remotes
are filled in the step.

## The order of the trust job (00445)

[00445_signature_trust_order](../../internal/meta/postgres/migrations/00445_signature_trust_order.sql) replaces the index
`signature_trust_anchor_epoch` by one of the same name on `(anchor_epoch, signature_id)`: `SignatureTrustStale` reads the trust rows of the
oldest epoch first, a batch behind a pair of the two
([Q-SIG-154470](../spec/signatures.md#q-sig-154470--the-trust-row-that-waits-longest-is-judged-first)). The counts of stale rows read the same
index by its first column.
