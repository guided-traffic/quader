# Operations and observability

Status: built, except R-OPS-029 to R-OPS-032 (configuration as code), R-OPS-033 (outgoing mail)
and R-OPS-035 to R-OPS-044 (the event outbox and
webhooks), all P1. Of the maintenance tasks of R-OPS-019,
`webhook-retention` is not built.

This page specifies how Quader is run, watched and automated from outside. It covers:

- Health and readiness semantics per process role (`web`, `worker`) on the operations listener,
  including the degraded state while Valkey or object storage is unavailable; ping, version and
  system information.
- The Prometheus metrics catalog, with its naming and cardinality rules, the metrics of Valkey, the
  change log and the connection pools, and how a series names the role it comes from.
- The operational signals and alerts behind the owner constraints on availability, horizontal
  scale and backup.
- The structured log stream: application, request, upstream and audit records, plus secret
  redaction.
- The audit event catalog, with its storage, query, export and retention.
- OpenTelemetry tracing.
- Administrative operations: scheduled maintenance tasks, the garbage-collection trigger, remote
  cache invalidation, the installation-wide cache flush, the storage summary (the metadata reindex is
  [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-016),
  read-only maintenance mode, the system banner, lock diagnostics and support bundles.
- The configuration file and how environment variables map onto it.
- Configuration as code: declarative documents with diff and apply semantics.
- Outgoing mail and content types for raw downloads.
- Webhooks: the event outbox, envelope, event types, subscriptions, signing, templated requests,
  retries through the job queue on `worker` replicas, outbound address protection, test delivery
  and the delivery log.

Backup and restore belong to [backup-and-restore.md](backup-and-restore.md) (format, commands, run
visibility) and [ha-and-helm.md](ha-and-helm.md) (the CronJob, the restore Job and the platform
protection). This page carries the backup's metrics and audit events in its catalogs and lists, in
[Backup and restore](#backup-and-restore), only what it adds to them.

Covers: features from [operations-and-monitoring.md](../features/operations-and-monitoring.md) and
[events-and-extensibility.md](../features/events-and-extensibility.md). From
[retention-and-cleanup.md](../features/retention-and-cleanup.md) it takes only the operational side
(scheduling, run visibility, audit). The retention policies themselves are specified in
[storage.md](storage.md). It also covers the related operation entries of
[api-content-operations.md](../features/api-content-operations.md) and
[api-admin-operations.md](../features/api-admin-operations.md), and single entries from
[ha-and-deployment.md](../features/ha-and-deployment.md),
[storage-and-blobs.md](../features/storage-and-blobs.md) and
[artifacts.md](../features/artifacts.md).

## Conventions used on this page

- **API.** Every `/api/v1` operation follows the conventions of [api-and-ui.md](api-and-ui.md):
  JSON bodies, [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) problem details for errors,
  cursor paging, and the credentials of INV-8. The JSON shown here is a sketch. The OpenAPI document
  is authoritative (INV-6).
- **Time.** Records and responses carry RFC 3339 timestamps in UTC with millisecond precision.
  Durations in configuration are Go duration strings (`10s`, `15m`, `24h`). Retention periods are
  whole days, in keys that end in `_days`.
- **Schedules.** Five-field cron expressions evaluated in UTC, with the fields, names and macros
  of [Kubernetes CronJobs](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/#schedule-syntax)
  (`@yearly`, `@annually`, `@monthly`, `@weekly`, `@daily`, `@midnight`, `@hourly`). Every
  schedule in Quader goes through one parser (Q-OPS-7). The normative dialect, its parser tests and
  the rejected forms are in [storage.md](storage.md) R-STOR-025: among others six-field
  expressions, `?`, the day-of-week value `7`, `@every`, and `TZ=` or `CRON_TZ=` prefixes, each
  rejected with an error that names the key. The backup CronJob's schedule is the one that
  Kubernetes evaluates, in `backup.timeZone` (default `Etc/UTC`, [ha-and-helm.md](ha-and-helm.md)
  R-HA-060); the chart rejects the same forms in it (Q-OPS-7).
- **Roles.** `web` replicas serve the client listener; `worker` replicas run the job queue, the
  scheduler and webhook delivery; both serve the operations listener (INV-2,
  [architecture.md](architecture.md) R-ARCH-001). "Every replica" on this page means every `web`
  and `worker` replica. `backup` pods, the restore Job and the migration Job are not replicas: they
  have no probes and no registry row ([ha-and-helm.md](ha-and-helm.md) R-HA-003, R-HA-060).
- **Cross-replica propagation** follows [architecture.md](architecture.md) R-ARCH-018 (INV-3,
  INV-12). Quader issues no `LISTEN` and no `NOTIFY`. A change that other replicas must apply within
  a bound goes to a *change area*: the writing transaction advances the area's epoch in PostgreSQL,
  every replica polls the change log every `cluster.epoch_poll_interval`, and a Valkey message sent
  after commit only makes it faster. A wake-up that nothing depends on goes to a *signal area*,
  published to Valkey only. This page owns the change areas `support` and `webhooks` and the
  signal areas `events` and `deliveries`; its settings in `system_state` travel in the area `cache` (Q-OPS-207, Q-OPS-482). "In force on every replica" means
  within `cluster.epoch_poll_interval` plus 1 s whether Valkey is available or not (P-13 of
  [architecture.md](architecture.md) R-ARCH-027).
- **Permissions** used on this page. [authorization.md](authorization.md) defines them; the names
  are proposals. Token scopes that narrow them (TOK-014) belong to
  [identity-and-authentication.md](identity-and-authentication.md).

| Permission (proposed name) | Grants |
|---|---|
| system administrator | Every operation on this page |
| `system.read`: the capability `settings:read` of [authorization.md](authorization.md) R-AUTHZ-010 | Read replicas, system information, tasks, jobs, locks, effective configuration, log levels, backup runs ([backup-and-restore.md](backup-and-restore.md) R-BAK-014), the migration report ([ha-and-helm.md](ha-and-helm.md) R-HA-018) |
| `audit.read` | Query and export audit events (the auditor role, IAM-006) |
| `storage.read`: the capability `settings:read` ([storage.md](storage.md) Q-STOR-267) | Read the storage summary (`GET /api/v1/storage/summary`) and the damaged-blob list (`GET /api/v1/storage/damaged-blobs`); both read paths are owned by [storage.md](storage.md) (R-STOR-027, R-STOR-028) |
| `config.read` | Run configuration diff and export |
| `webhooks.read`, `webhooks.manage` | Webhook subscriptions and delivery log (R-OPS-039) |
| repository action `manage` (INV-9) | Cache invalidation and reindex of that repository |

## Health and system information

### R-OPS-001 · Liveness and readiness probes
Priority: **MVP** · Covers: OPS-002, OPS-003, OPS-004, ADMAPI-069, HA-023

Every `web` and `worker` replica MUST serve `GET /healthz` (liveness) and `GET /readyz`
(readiness) on the operations listener (INV-6) without authentication. Neither path exists on the
client listener, and a `worker` replica has no client listener at all
([architecture.md](architecture.md) R-ARCH-001). After the cut into roles (phase 6a, built), `api`
and `packages` replicas are what this requirement calls `web`: each runs the checks, loops and drain of the `web` column,
and a ready one is an endpoint of its role's Service; the watched identity loops of R-AUTH-042 run on `api` only. `backup` pods have no probes
([ha-and-helm.md](ha-and-helm.md) R-HA-060).

A probe request MUST answer from cached check results. It MUST NOT open a database connection, call
object storage or send a Valkey command itself, so a probe storm cannot load the dependencies. A
background loop runs every check every `health.check_interval`, each bounded by
`health.check_timeout`; the `valkey` check runs every `valkey.health_check_interval`
([ha-and-helm.md](ha-and-helm.md) R-HA-056), and at once when the Valkey client turns available
again, so `degraded` clears with the client ([ha-and-helm.md](ha-and-helm.md) R-HA-057 rule 6).

**Liveness** reflects the process only (Q-OPS-1). It returns `200` while the HTTP server answers
and every watched loop has finished an iteration within its bound, the heap gate included; otherwise `503`. It never reads
a readiness check result and is never coupled to readiness, so no outage of PostgreSQL, Valkey,
object storage, the OIDC provider or an upstream can fail it. Restarting replicas does not repair a
dependency outage, and coupling liveness to one would restart every replica at the same moment.

- **Watched loops.** The health check loop, with a bound of three `health.check_interval`s. With a
  bound of `health.watchdog_timeout` each, under the names that [architecture.md](architecture.md)
  R-ARCH-016 registers:

  | Loop | `web` | `worker` |
  |---|---|---|
  | `cluster.changes`: the change-log poll (R-ARCH-018) | yes | yes |
  | `cluster.signals`: the Valkey subscriber (R-ARCH-018, R-ARCH-031) | yes | yes |
  | `cluster.leases`: the lease check (R-ARCH-017) | — | yes |
  | `jobs.claim` and `jobs.reaper` (R-ARCH-016) | — | yes |
  | `jobs.scheduler`, while this replica holds the `scheduler` lease | — | yes |
  | `webhooks.dispatch`: the outbox dispatcher, while webhooks are enabled (R-OPS-035, P1) | — | yes |

  The development role `all` watches both columns.
- **The heap gate.** A replica with client listeners and a known memory limit also watches `memory.heap_gate`: it fails liveness once
  memory that no request holds has kept the heap gate of R-ARCH-005 closed for 5 minutes, since only a restart frees it
  ([architecture.md](architecture.md) [Q-ARCH-40700](architecture.md#q-arch-40700--a-replica-whose-heap-gate-stays-closed-on-retained-memory-reports-itself-not-live)).
- **Progress, not success.** A loop records progress at the end of every iteration, including
  iterations that did no work or failed against a dependency. A loop that keeps retrying an
  unreachable PostgreSQL is alive, and so is the Valkey subscriber while Valkey is unreachable.
  Waiting for a free worker slot is not part of an iteration: the claim loop records progress
  while every worker is busy, and while an unready `worker` claims nothing (Q-OPS-12), so a long
  job (a full garbage collection, for example) never fails liveness. Only a loop that has not
  finished an iteration within its bound, because of a deadlock or a call without a deadline,
  fails liveness.
- **Deadlines.** Every call a watched loop makes MUST carry a context deadline shorter than
  `health.watchdog_timeout`. A blackholed dependency then produces failed iterations, not a stuck
  loop. A unit test per loop asserts this.
- **Draining.** A loop that stops on purpose during shutdown leaves the watchdog first.
- **Evidence before the restart.** When a loop is first reported stuck, the replica writes one
  `ERROR` record that names the loop and carries a goroutine dump
  ([`runtime/pprof`](https://pkg.go.dev/runtime/pprof) profile `goroutine`), truncated to 256 KiB.
  The restart would otherwise erase the only trace of the deadlock.
- **Restart.** The chart's liveness probe ([ha-and-helm.md](ha-and-helm.md) R-HA-034) restarts the
  pod once `/healthz` has failed for its threshold.

**Readiness** means "may take work", for both roles (Q-OPS-12): a ready `web` replica is an
endpoint of the client Service, and a ready `worker` replica claims jobs; an unready `worker` keeps
running its loops but claims nothing. Readiness also drives the rollout of each Deployment and the
disruption budget, which counts only ready pods as healthy
([PDB healthiness](https://kubernetes.io/docs/tasks/run-application/configure-pdb/#healthiness-of-a-pod)).
`/readyz` returns `200` only while every gating check below passes. A check counts as failed after
`health.failure_threshold` consecutive failures and as passed again after
`health.success_threshold` consecutive successes; reported checks use the same thresholds for
their `degraded` state.

| Check | Passes when | Kind | Why |
|---|---|---|---|
| `startup` | The start-up steps of [architecture.md](architecture.md) R-ARCH-024 have completed: the ops listener is bound; on `web` the client listener is bound, on `worker` the claim loop, the reaper and the scheduler loop run; in-process caches are initialised; audit partitions for the current and the next month exist (R-OPS-015); Valkey has answered once, accepted or refused, or `valkey.startup_answer_timeout` has passed ([ha-and-helm.md](ha-and-helm.md) R-HA-008). Its reason is `waiting_for_valkey` during that wait and `starting` before | gating | No half-started replica receives traffic or claims a job, and a wrong Valkey credential shows before the first request |
| `schema` | The applied schema version is inside the window this binary supports: at least the highest migration it embeds, with a `compat_floor` not above its version ([ha-and-helm.md](ha-and-helm.md) R-HA-018), and `system_state` holds no `restore_in_progress` marker ([backup-and-restore.md](backup-and-restore.md) R-BAK-021) | gating; a connectivity failure gets the outage grace below | A replica never serves against a schema it does not understand, or against a half-restored database |
| `database` | `SELECT 1` on the replica's control connection ([architecture.md](architecture.md) R-ARCH-019) succeeds within the timeout, and the server is a primary | gating, with the outage grace below | Nothing works without PostgreSQL (INV-3). The control connection keeps an exhausted request pool from failing the check, so load never takes replicas out of the Service one after another ([ha-and-helm.md](ha-and-helm.md) R-HA-008, Q-HA-20) |
| `invalidation` | The last successful change-log poll is younger than `cluster.epoch_max_staleness` ([architecture.md](architecture.md) R-ARCH-018) | gating | A replica that cannot poll the change log cannot bound how stale its revocations and policies are (INV-8, INV-9). The check depends on PostgreSQL only, never on Valkey. The poll runs on the replica's reserved control connection ([architecture.md](architecture.md) R-ARCH-019), so a saturated request pool does not fail it. Its evaluations start failing only once the poll has been stale for `cluster.epoch_max_staleness`, and it is debounced like `database`, so for the same outage it never turns a replica unready sooner than `database` does ([ha-and-helm.md](ha-and-helm.md) R-HA-008) |
| `objectStore` | A `HEAD` request on the bucket (or on a sentinel object under the configured prefix) succeeds within the timeout, for each connection of [storage.md](storage.md) R-STOR-050; the reason names the connections that fail | gating until the replica is first ready, then reported; gating throughout with `health.require_object_store: true` (Q-OPS-2), then while no connection that is not draining answers | The first readiness requires the object-store startup check of [storage.md](storage.md) R-STOR-035 on one connection that is not draining and no configuration error on any such connection (R-STOR-060), so a release with a wrong bucket never replaces working pods and one provider's outage does not hold new pods back |
| `objectStoreMarker` | No marker of a connection names another installation, connection or incarnation than this replica's, read each minute ([backup-and-restore.md](backup-and-restore.md) Q-BAK-134); the reason names the connection and the incarnation its marker names | gating | A replica of the installation a restore replaced writes and deletes nothing (Q-BAK-137) and leaves the Service; it stays out until it stops, also when the marker changes back |
| `valkey` | The Valkey health probe ([architecture.md](architecture.md) R-ARCH-030: a `SET` of the replica's probe key with its expiry) succeeds within `valkey.command_timeout`, and the replica's Valkey circuit is closed ([ha-and-helm.md](ha-and-helm.md) R-HA-057) | reported; before the replica is first ready it gates on a *configuration error* only (Q-HA-13), found in Valkey's first answer, which the `startup` check waits for | Valkey holds shared ephemeral state only (INV-3). While it is unavailable every mechanism runs its fallback, so the replica still answers correctly and stays in the Service (INV-12) |
| `tls` | Every TLS material of the listeners that this process serves has loaded at least once (the pairs, the client CA and its revocation lists of each listener; [architecture.md](architecture.md) R-ARCH-035). A rotation that does not load keeps the previous material and does not change the check | gating until the replica is first ready, then never again | A replica whose listeners cannot serve a handshake does not enter the Service; a later broken rotation is counted in `quader_tls_reload_errors_total` and does not make the replica unready |
| `configBootstrap` | Startup configuration documents were applied (R-OPS-031); passes trivially when none are configured | gating | An invalid document stalls a rollout instead of breaking the service |
| `draining` | No termination signal was received | gating | Removes a `web` replica from the Service and stops a `worker` from claiming before either stops |
| `vulnScannerGrype` | The image scanner of an installation that scans with Grype, the default (R-VULN-057), the unit `vuln-scanner-grype`: its listener's pair and the internal CA have loaded, the pair allows client authentication, the analyser answers its version, the spool directory is writable, and it is not draining; reasons `certificate`, `analyser`, `spool`, `draining` ([ha-and-helm.md](ha-and-helm.md) R-HA-065) | gating in the role `scanner`; reported in the role `all`, which builds the same scanner ([architecture.md](architecture.md) Q-ARCH-551) | A scanner pod that cannot analyse takes no call; a development process without the analyser keeps serving everything else |
| `vulnScannerTrivy` | The image scanner of an installation that scans with Trivy, the unit `vuln-scanner-trivy`: its listener's pair and the internal CA have loaded, the pair allows client authentication, the analyser answers its version, the spool directory is writable, and it is not draining; reasons `certificate`, `analyser`, `spool`, `draining` ([ha-and-helm.md](ha-and-helm.md) R-HA-065) | gating in the role `scanner`; reported in the role `all`, which builds the same scanner ([architecture.md](architecture.md) Q-ARCH-551) | A scanner pod that cannot analyse takes no call; a development process without the analyser keeps serving everything else |
| `malwareScannerClamav` | In the malware scanner, the unit `malware-scanner-clamav`: its TLS material has loaded, a signature database is loaded and `clamd` answers `PING`, and it is not draining; reasons `certificate`, `database`, `clamd`, `draining` ([ha-and-helm.md](ha-and-helm.md) R-HA-068). In a `worker` or `all` while the malware scanning is on: the worker has a malware scanner to call, reason `no_scanner` ([malware-scanning.md](malware-scanning.md) Q-MAL-60) | gating in the malware scanner; reported in `worker` and `all` | A malware scanner without its database takes no call; a worker without an address runs its job idle and says so |

**Database outage grace** (Q-OPS-31). The `database` and `schema` checks read PostgreSQL, and a switchover takes
10 to 15 s while queries retry for `database.retry.max_elapsed` (R-ARCH-019). Once the replica has been ready, a failure
of one of them that is a connectivity failure (a refused, reset or timed-out connection, SQLSTATE `57P01`, `57P02`,
`57P03`, `53300` or class `08`, a server in recovery, a check that exceeded `health.check_timeout`, and a pooler's own
answer to a switchover behind it: `invalid server parameter` and a `28P01` on a connection that had already authenticated,
[ha-and-helm.md](ha-and-helm.md) Q-HA-306) does not make the
replica unready until it has lasted `health.database_outage_grace`. Until then the check shows as `degraded` in
`/readyz?verbose=1` and in the registry, `/readyz` answers `200`, and the replica stays in the Service while its
requests wait within their retry. The grace is measured from the first failed evaluation of an unbroken run, and a
single passing evaluation does not restart it: only the check being `pass` again (`health.success_threshold`)
does. After the grace the check fails as any gating check does. Three things the grace does not do: a failure that is
not an outage (a schema that is behind, a credential rejected at connect, a half-restored database) gates after the usual
debounce; the first readiness of a replica gets no grace; `0` switches it off. The value MUST be below
`database.retry.max_elapsed`, and start-up refuses a configuration that is not, naming the key: a replica has to turn
unready before its queries give up. A replica that is up but so loaded that its checks exceed `health.check_timeout` is treated the
same: it stays ready, and its worker claims, for the grace, and stops claiming after it until the check passes again
([ha-and-helm.md](ha-and-helm.md#q-ha-575--a-replica-whose-readiness-checks-time-out-under-load-keeps-claiming-for-the-outage-grace-then-stops) Q-HA-575).

A Valkey *configuration error* is what [ha-and-helm.md](ha-and-helm.md) R-HA-008 lists: Valkey or a
Sentinel rejects the credentials (`WRONGPASS`, `NOAUTH`, an ACL denial `NOPERM`, also for the probe
write and the take script of the first connection), TLS verification fails, or every reachable
Sentinel answers that it does not know `valkey.sentinel.primary_name`. Unreachable Sentinels or data
nodes are never a configuration error; a starting replica waits for an answer for at most
`valkey.startup_answer_timeout` and then becomes ready degraded ([ha-and-helm.md](ha-and-helm.md) Q-HA-293). After the first readiness, a
configuration error (a rotation mistake) counts as unavailability and is reported like it
([ha-and-helm.md](ha-and-helm.md) R-HA-007). The running replicas stay ready, but every pod that
starts while the error lasts stays unready: a drain's replacement pods and the autoscaler's new
pods add no capacity, so `kubectl drain` waits on the disruption budget instead of causing an
outage, until the Secret or the ACL is corrected. `QuaderValkeyUnavailable` (R-OPS-046) fires,
because every running replica reports the error as `degraded`.

**Gating and reported checks** (Q-OPS-2, [ha-and-helm.md](ha-and-helm.md) Q-HA-13). Once the
replica has been ready, two checks are reported instead of gating: `objectStore` (unless
`health.require_object_store: true`) and `valkey` (always). The checks of the scanner units are reported from the start where the process
only calls the unit or embeds it: `vulnScannerGrype` or `vulnScannerTrivy` (the installation's tool) in the role `all`, `malwareScannerClamav` in `worker` and `all`
(Q-OPS-221). A check
of a scanner unit carries the unit's name in camel case, the same in the unit's own process and in the one that calls it. While one of
the reported checks fails:

- `/readyz` answers `200` with the check under `degraded`, for example `"degraded":["valkey"]`;
- the replica registry (R-OPS-003) and `quader_health_check_passing{name}` show the failure, and so
  does `quader_valkey_available` for Valkey (R-OPS-045); the alerts of R-OPS-046 fire;
- `objectStore`: blob requests fail one by one with a retryable `503` through the circuit breaker
  ([storage.md](storage.md) R-STOR-033, R-STOR-036);
- `valkey`: no request fails because of it. Fetch collapse and the negative cache work per replica,
  cluster-scoped rate limits fall back to per-replica shares, changes take effect at the next
  change-log poll, and signal consumers wait for their own polls
  ([ha-and-helm.md](ha-and-helm.md) R-HA-057, [architecture.md](architecture.md) R-ARCH-030).

A shared object-store outage therefore leaves logins, CI token exchange, metadata, deletes, the UI
and the API working, and a Valkey outage costs upstream load and latency, instead of removing every
replica from the Service. A release with a wrong bucket, endpoint or credential, or with a wrong
Valkey password, primary name or CA, still never becomes ready, so it cannot replace working pods.
With `health.require_object_store: true` the object-store check gates readiness continuously, with
the same thresholds as every other check (`health.failure_threshold`, `health.success_threshold`);
storage has no readiness settings of its own ([storage.md](storage.md) R-STOR-036). Valkey has no
such switch: INV-12 forbids gating on it.

**Shutdown.** On `SIGTERM` the replica follows the order of [architecture.md](architecture.md)
R-ARCH-024. This page owns what probes, the registry and the records show:

1. Fail the `draining` check, so readiness answers `503` at once, and set the registry row to
   `draining` (R-OPS-003). A support-bundle part this replica is still collecting (R-OPS-027) is
   abandoned. A `worker` that holds the `scheduler` lease stops its scheduler tick and releases
   that lease now, not at the end of its drain (R-OPS-019).
2. `web`: keep serving for `health.shutdown_drain_delay`, so that requests a proxy still routes to
   the replica succeed; responses completed from now on carry `Connection: close` (on HTTP/2 a `GOAWAY`). The
   delay must exceed the edge's endpoint-removal time ([ha-and-helm.md](ha-and-helm.md) R-HA-059
   rule 4). `worker`: no delay, because no Service routes to it; it stops claiming at once.
3. `web`: stop accepting connections and let in-flight requests finish within
   `server.shutdown_timeout`. Streams that never become idle on their own, the delivery-log follow
   stream of R-OPS-044, are ended at this point through `http.Server.RegisterOnShutdown`, because
   `Shutdown` waits for active connections to become idle and does not end such streams itself
   ([`net/http`](https://pkg.go.dev/net/http#Server.Shutdown)); their clients reconnect to another
   replica ([api-and-ui.md](api-and-ui.md) R-API-051). `worker`: running jobs finish, or are
   released without counting the attempt 11 s before the deadline
   ([architecture.md](architecture.md) R-ARCH-016).
4. Write the open audit deduplication summaries and flush the asynchronous audit buffer
   (R-OPS-015), so that a drain loses no audit event while PostgreSQL is reachable.
5. Delete the registry row and exit.

Liveness stays `200` while the replica drains: every loop that stops leaves the watchdog first.
[ha-and-helm.md](ha-and-helm.md) R-HA-011 sets each role's termination grace period and derives
`server.shutdown_timeout` from it.

**API (operations listener, no authentication):**

```http
GET /readyz              → 200 {"status":"ready"}
GET /readyz              → 200 {"status":"ready","degraded":["valkey"]}
GET /readyz              → 200 {"status":"ready","degraded":["objectStore","valkey"]}
GET /readyz              → 503 {"status":"unready","failing":["database","invalidation"]}
GET /readyz?verbose=1    → 200 | 503
GET /healthz             → 200 {"status":"alive"} | 503 {"status":"stuck","stuck":["jobs.claim"]}
```

```json
{
  "status": "ready",
  "replica": "quader-api-6f9c7d8b5-x2v4q",
  "role": "api",
  "checkedAt": "2026-10-28T12:00:05.120Z",
  "degraded": ["valkey"],
  "checks": {
    "startup": {"status": "pass"},
    "schema": {"status": "pass", "applied": 42, "supported": [41, 42]},
    "database": {"status": "pass", "latencyMs": 2},
    "invalidation": {"status": "pass", "lastPollAgeMs": 412},
    "objectStore": {"status": "pass", "latencyMs": 11},
    "valkey": {"status": "degraded", "reason": "connecting", "since": "2026-10-28T11:58:40.002Z"},
    "configBootstrap": {"status": "pass"},
    "draining": {"status": "pass"}
  }
}
```

A check's `status` is `pass`, `fail` (gating) or `degraded` (reported). The `valkey` check's
`reason` is the client's reason code, a fixed vocabulary (`kv.ReasonCodes`): `connecting`,
`no_sentinel`, `timeout`, `auth_failed` (`WRONGPASS`, `NOAUTH`, `NOPERM`), `config_error` (a
certificate the replica does not trust, a primary name no reachable Sentinel knows), `unsupported`,
`circuit_open`, `probe_failed`, `closed` and `foreign_installation` (a Bastion's client that found the main installation's
mark, [bastion.md](bastion.md) R-BAS-136; never a main installation's). A configuration error is `auth_failed` or
`config_error` before the replica was first ready, with `status: fail` and `"configError": true`;
afterwards the same reasons are reported as `degraded`. While a starting replica waits for Valkey's
first answer, the `startup` check fails with the reason `waiting_for_valkey` and the `valkey` check
shows the client's reason as `degraded` ([ha-and-helm.md](ha-and-helm.md) Q-HA-330).

Failure text in verbose output MUST be sanitised. It never contains a connection string,
credentials or a presigned URL (R-OPS-013), and it names no host, address or user name: the
operations listener is unauthenticated (H-41). Addresses are in system information (R-OPS-004),
behind `system.read`.

**Configuration:**

```yaml
health:
  check_interval: 5s              # default (proposed)
  check_timeout: 2s               # default (proposed)
  failure_threshold: 2            # default (proposed)
  success_threshold: 1            # default (proposed); each pass above 1 delays a recovery by one interval of the check (R-HA-057)
  require_object_store: false     # default (proposed); true = object storage gates readiness continuously (Q-OPS-2)
  watchdog_timeout: 2m            # default (proposed); bound for the watched loops of liveness (Q-OPS-1)
  shutdown_drain_delay: 5s        # default; must exceed the edge's endpoint removal time (R-HA-059, Q-HA-111)
  database_outage_grace: 20s      # default (proposed); a ready replica tolerates a PostgreSQL outage this short (Q-OPS-31); 0 = off; below database.retry.max_elapsed
```

**Acceptance criteria:**

- `kubectl -n quader port-forward pod/<web replica> 8081:8081` followed by
  `curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8081/readyz` prints `200`. The same
  path on port 8080 returns `404`. On a `worker` pod, `/readyz` on 8081 prints `200` and nothing
  listens on 8080.
- Switch PostgreSQL over (`kubectl cnpg promote`, a 10 to 15 s outage). `/readyz` answers `200` on every
  replica throughout, with `"degraded"` containing `database` while the outage lasts, and no replica
  leaves the Service.
- Apply a NetworkPolicy that denies egress from the Quader pods to PostgreSQL. Once the outage has lasted
  `health.database_outage_grace` (20 s) plus one check interval, `/readyz` answers `503` on `web` and
  `worker` pods with `"failing"` containing `database`, while `/healthz` keeps answering `200`. While the policy is in
  place, no `worker` replica's instance ID appears in `job.locked_by` of a newly claimed job.
  Remove the policy, and `/readyz` returns to `200` within 5 s.
- Run `npm ci --registry https://quader.example.com/api/npm/web/npm-all/` in a loop while
  `kubectl -n quader rollout restart deploy/quader-api deploy/quader-packages deploy/quader-worker` runs (before phase 6a:
  `deploy/quader-web deploy/quader-worker`). No iteration fails.
- Kill the Valkey Pub/Sub connection of one replica (`CLIENT KILL TYPE pubsub` on the primary),
  then revoke a token through another replica. The token is rejected on the first replica within
  `cluster.epoch_poll_interval` plus 1 s, and its `/readyz` answers `200` throughout.
- Scale the Valkey data nodes and Sentinels to 0 for 3 minutes, and delete one `web` pod meanwhile.
  Every replica answers `/readyz` with `200` and `"degraded":["valkey"]`, no pod leaves the
  Service's endpoints, `quader_health_check_passing{name="valkey"}` is `0`, the replacement pod
  answers `503` with the `startup` reason `waiting_for_valkey` for `valkey.startup_answer_timeout`
  and then becomes ready, and the e2e client suite passes. After Valkey returns, `degraded` clears within
  `valkey.circuit_breaker.open_duration` plus `valkey.health_check_interval` plus 5 s.
- A new `web` pod started with a wrong Valkey password stays unready with `"failing":["valkey"]`,
  reason `auth_failed` and `"configError": true`, and the running replicas stay ready (Q-HA-13); so
  does a pod whose first attempts get no answer, when a later one inside
  `valkey.startup_answer_timeout` is refused ([ha-and-helm.md](ha-and-helm.md) Q-HA-293).
- A replica started while `system_state` holds `restore_in_progress` stays unready with
  `"failing":["schema"]` and claims no job.
- 1,000 parallel requests to `/readyz` cause no additional PostgreSQL sessions
  (`pg_stat_activity` count unchanged) and no Valkey command (`INFO commandstats` on the primary
  unchanged apart from the probe interval).
- A `web` pod that holds an open delivery-log follow stream (R-OPS-044) is deleted. The stream
  ends within `health.shutdown_drain_delay` plus 1 s, the client reconnects with `Last-Event-ID`
  to another replica, and it misses no delivery event.
- 1,000 denied pushes are sent at random over three `web` replicas, and one of them is deleted
  during the burst. Afterwards the sum of `details.count` over the `authz.denied` events of that
  principal is 1,000 (R-OPS-015).
- Apply a NetworkPolicy that denies egress from every Quader pod to the object store for 3 minutes.
  `/readyz` keeps answering `200` with `"degraded":["objectStore"]`, no pod leaves the Service's
  endpoints, `npm view @acme/ui --registry …/web/npm-local/` succeeds, and downloading its tarball
  answers `503` with `Retry-After`. A replica started while the policy is in place does not become
  ready.
- The same policy against PostgreSQL for 5 minutes leaves every watched loop progressing:
  `/healthz` stays `200` and no restart count increases.
- A fault-injection build that blocks the job claim loop makes `/healthz` answer `503` with
  `"stuck":["jobs.claim"]` within `health.watchdog_timeout`, and the log holds one `ERROR` record
  with a goroutine dump that names the loop.
- A replica whose heap gate retained memory keeps closed answers `/healthz` with `503` and `"stuck":["memory.heap_gate"]` after 5 minutes,
  while `/readyz` stays `200`; one whose gate the admitted requests hold closed stays alive.
- With `jobs.workers.maintenance: 1`, a job that runs for three times `health.watchdog_timeout`
  leaves `/healthz` at `200` throughout.

### R-OPS-002 · Ping, version and identification headers
Priority: **MVP** · Covers: OPS-001, OPS-005, OPS-006, ADMAPI-070

`GET /api/v1/system/ping` on the client listener (`web` replicas) answers `200 text/plain` with
`OK` while the replica serves, and `503` with `UNAVAILABLE` otherwise (Q-OPS-30). A replica serves while
it is ready, a degraded replica included (R-OPS-001), and while it drains after it had been ready: the drain
delay (R-ARCH-024 step 2) exists so that requests the edge still routes to the pod succeed, a ping among them.
It does not serve, and ping answers `503`, while a gating check other than `draining` fails (the database,
the schema, the invalidation check) and while the replica has never been ready. A Valkey outage therefore
never fails a ping. Anonymous callers MUST be
accepted even when anonymous repository access is off (AUTHN-036). Credentials that are presented MUST be
validated, so tooling can check base URL and token in one call. An invalid, expired or revoked token
yields `401`.

`GET /api/v1/system/version` returns build facts. By default it requires an authenticated caller
of any kind (Q-OPS-3). With `system.public_version: true` anonymous callers are accepted as well.
Invalid credentials yield `401` in either mode.

```json
{
  "version": "v0.3.0",
  "revision": "4f1c2a9e0d7b…",
  "buildTime": "2026-10-20T09:12:00Z",
  "goVersion": "go1.27.5",
  "formats": ["npm", "nuget"]
}
```

Every client-listener response MUST carry `X-Request-Id` with the request's trace ID
(R-OPS-018). `X-Quader-Replica` with the replica name is sent according to
`server.replica_header`: `authenticated` (default) sends it only to authenticated callers,
`always` sends it to everyone, `never` suppresses it. A further endpoint has its own
`replica_header`, `never` by default ([endpoints.md](endpoints.md) R-EP-009). No response carries
the product version in a header.

```yaml
system:
  public_version: false           # default (proposed)
server:
  replica_header: authenticated   # default (proposed); authenticated | always | never
```

**Acceptance criteria:**

- `curl -s https://quader.example.com/api/v1/system/ping` prints `OK`.
- `curl -s -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer qdr_pat_<revoked>' …/ping`
  prints `401`.
- Send `SIGTERM` to a `web` replica and call `/api/v1/system/ping` on it every 20 ms during
  `health.shutdown_drain_delay`: every answer is `200 OK` while `/readyz` on the ops listener answers
  `503` with `"failing":["draining"]`.
- An anonymous call to `/api/v1/system/version` gets `401`. The same call with a valid token gets
  `200`, and the response has an `X-Quader-Replica` header that the anonymous response lacks.

### R-OPS-003 · Replica registry and service status
Priority: **MVP** · Covers: OPS-008

The table, the heartbeat, the pruning of stale rows and the read-only API below are MVP, because
the HA mechanisms of [ha-and-helm.md](ha-and-helm.md) build on them (Q-HA-12 there). The UI
status screen is MVP as well ([api-and-ui.md](api-and-ui.md) R-UI-038, Q-API-8): it renders only
MVP endpoints and is the only view of the replicas, the scheduled tasks and the key ring.

Every `api`, `packages`, `worker` and `web` replica MUST register itself in PostgreSQL at startup, with its role, and
refresh its row every `system.heartbeat_interval` on its control connection
([architecture.md](architecture.md) R-ARCH-019), so that a request pool exhausted under load never
makes a live replica look lost. On `SIGTERM` the replica marks its row `draining` at once and keeps it so in every later
heartbeat (Q-HA-283 in [ha-and-helm.md](ha-and-helm.md)); on a clean shutdown it deletes its own row, on the request pool: by
then the pool is idle, and the control connection is still used by the change-log poll and the readiness checks (Q-HA-202 in
[ha-and-helm.md](ha-and-helm.md)). Both writes are retried within their shutdown step, so a switchover of the primary during a stop
does not leave the row behind; `draining` is the last state of an instance, and a heartbeat never writes another state over it; a
row that could not be deleted is logged with what it will be listed as (Q-HA-307, Q-HA-308 in [ha-and-helm.md](ha-and-helm.md)). A
replica whose heartbeat has not reached its row for longer than `system.heartbeat_stale_after` logs once that the others list it as
lost, and again when a heartbeat reaches the row (Q-HA-309). A replica that reaches PostgreSQL at no point of its shutdown leaves its
row in its last state, which is listed as lost; nothing in the process can remove it (Q-HA-310). Backup pods, the restore Job and the migration Job never register
([ha-and-helm.md](ha-and-helm.md) R-HA-003), and neither does a `scanner` replica, which has no database connection
([architecture.md](architecture.md) R-ARCH-036): it reports itself through the scan listener of `packages` into rows of its own
([R-OPS-048](#r-ops-048--a-scanner-replica-reports-itself-through-the-scan-listener)), which no reader of this registry counts.

A row whose heartbeat is older than `system.heartbeat_stale_after` is one of two things, by the state it last wrote
([Q-OPS-210](#q-ops-210--a-row-that-went-stale-while-draining-has-signed-off-the-list-leaves-it-out-and-the-prune-deletes-it)):

- **Signed off**, when that state is `draining`: the process was stopped on purpose and ended without deleting its row (killed
  inside its drain, or the deletion did not fit the close phase). The list does not show it, so no reader of the registry counts
  it as a live or a lost replica, and the `replica-registry-prune` task (R-OPS-019) deletes it at its first run after
  `system.heartbeat_stale_after`.
- **Lost**, in every other state: the process ended without a drain (a crash, a kill, the loss of its node) or is cut off from
  PostgreSQL. It is listed with `"lost": true` and its last heartbeat, so the administrator sees that it happened, and the prune
  deletes it 24 h after its last heartbeat.

Besides the HA mechanisms of [ha-and-helm.md](ha-and-helm.md) R-HA-003, four things on other
pages count the live replicas of a role here: the per-replica fallback of cluster-scoped rate
limits ([architecture.md](architecture.md) R-ARCH-034), the support bundle, which waits for one
part per live replica (R-OPS-027), the gauge `quader_valkey_primary_views` (R-OPS-045), and the
proxy's fetch shares ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-040), which
divide a remote repository's `maxConcurrentFetches` by the count of live replicas that fill client misses
(`packages` and `web`, their pools included, or `all` in the local profile; [architecture.md](architecture.md)
Q-ARCH-297), refreshed with the heartbeat. The rate-limit fallback counts the live replicas of the process's own role and pool, plus `web`
and `all` replicas of that pool ([internal/app/replica_count.go](../../internal/app/replica_count.go) counts `web` and `all`
today). None of them needs Valkey.

**Node.** Each row names the Kubernetes node the replica runs on: `spec.nodeName`, which the
downward API offers only as an environment variable, passed by the chart as `QUADER_NODE_NAME`
(R-OPS-028); `NULL` outside Kubernetes. The instance name, which is not the node name, comes from `QUADER_POD_NAME`, then `POD_NAME`, then
`HOSTNAME` inside Kubernetes, and otherwise `<hostname>-<pid>` (Q-OPS-28). The
number of distinct nodes per role tells whether a role survives the drain of one node (INV-12,
[ha-and-helm.md](ha-and-helm.md) R-HA-059); system information reports it (R-OPS-004).

**Valkey view.** Each heartbeat also writes the replica's view of Valkey. This page owns its shape,
and [api-and-ui.md](api-and-ui.md) R-API-038 publishes it unchanged (cross-page): `state`
(`available` or `degraded`), `reason` (`null`, an error kind of `quader_valkey_errors_total` or
`unsupported_version`, as in the `valkey` check of R-OPS-001), `circuit`, the `primary` address
its client currently uses (host and port; `null` while it has none), `sentinelsReachable`,
`sentinelsConfigured`, `serverVersion` and `lastPrimaryChangeAt`. No credential, ACL user name or key appears. A replica
whose client stayed bound to a demoted primary ([architecture.md](architecture.md) R-ARCH-031)
shows up here as a disagreement with the others. `sentinelsReachable` is the replica's
`quader_valkey_sentinels_reachable` (R-OPS-008) at the heartbeat, refreshed with every heartbeat
like the rest of the view. The fields that [api-and-ui.md](api-and-ui.md) R-API-038 and R-UI-038
name `valkeyPrimary`, `valkeyPrimarySince` and `valkeySentinelsReachable` are `valkey.primary`,
`valkey.lastPrimaryChangeAt` and `valkey.sentinelsReachable` of this view (cross-page).

**Checks.** `checks` holds every check of R-OPS-001, gating and reported, as an object with its
`status` (`pass`, `fail` or `degraded`); the `valkey` check also carries its `reason` in the
vocabulary of R-OPS-001, so the status screen can name the cause (a timeout, a rejected
credential, a missing primary) without a second call; the circuit state is `valkey.circuit` of
the view above.
Each check also carries `durationMs`, how long its last finished run took (Q-OPS-175), absent while
the check has not finished a run; the admin dashboard shows the slowest run per dependency as its
connection latency.

**Object-store view** ([storage.md](storage.md) R-STOR-060). Each heartbeat also writes the replica's connections into the column
`object_store` (jsonb): `{"connections": [{"id", "circuit", "drain"}]}`, the ids of its configuration in order, its circuit state per
connection (`closed`, `open`, `half_open`) and the `drain` flag. No endpoint, bucket or credential appears. The connections' API and states
read it (storage.md R-STOR-051, R-STOR-061): a connection that no live replica lists is `detached`.

**Runtime snapshot** (Q-OPS-175). Each heartbeat also writes the replica's own measurements of the
time since its previous heartbeat into the column `runtime` (jsonb, `{}` until the first heartbeat
after the start and for a replica of a release before it), published as `runtime` of the API: the
requests it finished on its client listener and how many of them were answered with a `5xx`
status, the 50th, 95th and 99th percentile of their duration, the requests in flight at the
snapshot, the CPU time used per second of the window against `GOMAXPROCS`, the memory the Go runtime
holds against the container's limit, and the number of goroutines. The replica measures these
itself; no replica asks another, and no metrics system is needed. The figures are the current
state, not a history: trends stay with the metrics of R-OPS-008.

**Pool.** With the endpoint pools of [endpoints.md](endpoints.md) R-EP-008 (MVP) and the further
splits of [ha-and-helm.md](ha-and-helm.md) R-HA-062 (P1), the column `pool` names the pool of the
replica's Deployment, from the variable `QUADER_POOL_NAME` that the
chart sets on each pool Deployment (R-OPS-028); it is `NULL` for a role's main Deployment and
outside the chart (cross-page to R-HA-030 and R-HA-062).

**Key IDs of the stored-secret key ring.** Each row carries the key IDs of the replica's ring
(`secrets.encryption_key_files`) and its `secrets.active_key_id`
([architecture.md](architecture.md) R-ARCH-021), written at registration and refreshed with every
heartbeat. They are key IDs only: never key material, fingerprints or ciphertext. The key-ring
status of [api-and-ui.md](api-and-ui.md) R-API-049 reads them from here to decide whether the
rings of all live replicas are compatible, and the `secrets-reencrypt` task (R-OPS-019) refuses to
start while they are not.

```sql
CREATE TABLE replica (
  instance_uid  uuid        PRIMARY KEY,          -- random per process start
  -- runtime    jsonb       NOT NULL DEFAULT '{}' (Q-OPS-175, migration 00044), the runtime snapshot above
  -- login_providers text[] NOT NULL DEFAULT '{}' (Q-AUTH-20123, migration 00377), the IDs of auth.oidc.providers the replica lists
  -- job_slots  jsonb       NOT NULL DEFAULT '{}' (Q-HA-583, migration 00337): {"downloads":4,…}, the most jobs of each long queue a worker runs
  name          text        NOT NULL,             -- pod name (QUADER_POD_NAME), else host name
  version       text        NOT NULL,
  revision      text        NOT NULL,
  roles         text[]      NOT NULL,             -- {api}, {packages}, {worker}; {web} and {all} for the development roles (INV-2, Q-OPS-161)
  state         text        NOT NULL CHECK (state IN ('starting','ready','unready','draining')),
  checks        jsonb       NOT NULL DEFAULT '{}',-- {"<check>":{"status":…,"reason":…}}: last results, gating and reported, sanitised
  leases        jsonb       NOT NULL DEFAULT '[]',-- [{"name":"scheduler","since":"…"}]; worker role only
  secret_key_ids       text[] NOT NULL,           -- key IDs of the replica's stored-secret key ring (R-ARCH-021); IDs only
  active_secret_key_id text   NOT NULL,           -- the replica's secrets.active_key_id; ID only
  node          text,                             -- Kubernetes node name (QUADER_NODE_NAME); NULL outside Kubernetes
  valkey        jsonb       NOT NULL DEFAULT '{}',-- the replica's view of Valkey (shape above), sentinelsReachable included; no credentials
  object_store  jsonb       NOT NULL DEFAULT '{}',-- the replica's connections and their circuits (storage.md R-STOR-060); no endpoint, no credential
  pool          text,                             -- endpoint pool (MVP) or R-HA-062 pool (P1), from QUADER_POOL_NAME; NULL for a role's main Deployment
  started_at    timestamptz NOT NULL,
  heartbeat_at  timestamptz NOT NULL
);
```

The table has the backup export class `transient` ([backup-and-restore.md](backup-and-restore.md)
R-BAK-004): a restored installation starts with an empty registry.

API: `GET /api/v1/system/replicas` → `200`. Requires `system.read`.

```json
{
  "items": [
    {
      "name": "quader-packages-6f9c7d8b5-x2v4q",
      "instanceUid": "8a0b…",
      "version": "v0.3.0",
      "revision": "4f1c2a9e0d7b…",
      "roles": ["packages"],
      "pool": null,
      "state": "ready",
      "lost": false,
      "startedAt": "2026-10-28T08:01:12.004Z",
      "heartbeatAt": "2026-10-28T12:00:10.311Z",
      "leases": [],
      "node": "pool-a-7x2k",
      "checks": {"database": {"status": "pass"}, "invalidation": {"status": "pass"}, "objectStore": {"status": "pass"},
                 "valkey": {"status": "degraded", "reason": "connection"}},
      "degraded": ["valkey"],
      "valkey": {"state": "degraded", "reason": "connection", "circuit": "open", "primary": null,
                 "sentinelsReachable": 3, "sentinelsConfigured": 3, "serverVersion": "9.0.7",
                 "lastPrimaryChangeAt": "2026-10-28T11:20:03.511Z"}
    },
    {
      "name": "quader-worker-7c4d9f6b8-m3k8p",
      "instanceUid": "c19e…",
      "version": "v0.3.0",
      "revision": "4f1c2a9e0d7b…",
      "roles": ["worker"],
      "pool": null,
      "state": "ready",
      "lost": false,
      "startedAt": "2026-10-28T08:01:14.870Z",
      "heartbeatAt": "2026-10-28T12:00:09.002Z",
      "leases": [{"name": "scheduler", "since": "2026-10-28T08:01:15.880Z"}],
      "node": "pool-a-9m4q",
      "checks": {"database": {"status": "pass"}, "invalidation": {"status": "pass"}, "objectStore": {"status": "pass"},
                 "valkey": {"status": "pass"}},
      "degraded": [],
      "valkey": {"state": "available", "reason": null, "circuit": "closed", "primary": "10.42.3.17:6379",
                 "sentinelsReachable": 3, "sentinelsConfigured": 3, "serverVersion": "9.0.7",
                 "lastPrimaryChangeAt": "2026-10-28T11:20:03.498Z"}
    }
  ]
}
```

`roles` is the role the replica registered with, one entry: `api`, `packages`, `worker`, or one of the development roles `web`
and `all` (Q-OPS-161). Every replica is listed with its own role; no class stands in for it (Q-ARCH-341). `pool` is the
replica's pool or `null`.

*(example values)* The UI shows this list as the service status screen
([api-and-ui.md](api-and-ui.md) R-UI-038). Mixed versions during a rolling upgrade, the replicas of
each role and degraded replicas are visible here.

**What the workers run now** ([Q-OPS-504](#q-ops-504--what-waits-is-the-jobs-whose-time-has-come-and-the-load-is-one-read-of-postgresql)).
`GET /api/v1/system/workers` (`settings:read`, `no-store`) answers, from PostgreSQL alone, so that every replica answers alike:

| Member | What it says | From |
|---|---|---|
| `queues[]`: `maximum`, `slots` | per long queue ([architecture.md](architecture.md) R-ARCH-016) the greatest maximum of a live worker, and the number in force | `replica.job_slots`, the choice in `system_state` |
| `queues[]`: `busy`, `waiting` | the jobs that run on all workers together; the jobs whose time has come and that wait for a slot | `job` |
| `workers[]`: `name`, `node`, `pool`, `state` | the live replicas that claim a long queue, the longest running first | `replica` |
| `workers[]`: `bytesPerSecond`, `downloads` | what the replica reads from upstreams for artifacts, all its downloads together, over the last 10 s ([Q-OPS-503](#q-ops-503--a-replicas-speed-is-counted-once-for-all-its-downloads-and-published-with-them)); its running downloads | `upstream_download_live` (R-OPS-050) |
| `workers[].queues[]`: `maximum`, `slots`, `busy` | the replica's own; `busy` is above `slots` while the runs of a lowered number finish | `replica`, `job` |

```yaml
system:
  heartbeat_interval: 10s         # default (proposed)
  heartbeat_stale_after: 30s      # default (proposed)
```

**Acceptance criteria:**

- With two `api`, three `packages` and two `worker` replicas, the list shows seven `ready` entries, two with `roles`
  `["api"]`, three with `["packages"]` and two with `["worker"]`, each with the node it
  runs on; only a `worker` entry
  lists a lease; a pod of a pool carries its `pool`. After
  `kubectl delete pod --grace-period=0 --force <replica>`, that entry shows `"lost": true` within
  30 s and is replaced by the new pod's entry.
- After `kubectl rollout restart deploy/quader-api`, no entry shows `"lost": true` and no entry of an old pod is listed
  30 s after the rollout returns. A replica killed (`kill -9`) after its `SIGTERM`, inside its drain delay, shows `draining`
  until its heartbeat is 30 s old and is then not listed; the next run of `replica-registry-prune` deletes its row. One
  killed while `ready` stays listed as `lost` until the prune's 24 h.
- With Valkey stopped, every entry stays `ready`, lists `valkey` under `degraded`, and carries
  `checks.valkey` with `"status": "degraded"` and a reason.
- With three Sentinels configured and two of them stopped, every entry's
  `valkey.sentinelsReachable` is 1 within `valkey.sentinel.refresh_interval` plus
  `system.heartbeat_interval`, while `checks.valkey.status` stays `pass`.
- After `SENTINEL FAILOVER quader`, every entry's `valkey.primary` names the new primary within
  `valkey.sentinel.refresh_interval` plus `system.heartbeat_interval`.
- While a backup Job and the migration Job run, the list contains no entry for their pods.

### R-OPS-048 · A scanner replica reports itself through the scan listener
Priority: **MVP** · Covers: OPS-008

**Status.** Built ([Q-OPS-223](#q-ops-223--a-scanner-reports-itself-on-the-scan-listener-and-packages-records-it-under-the-kind-its-certificate-names),
[decisions.md](../decisions.md) ADR-224). The owner's words of 2026-11-21: "Also immer so benennen, dass man sieht um welches Tool es sich
handelt und das man später evtl mal mehrere Tools nebeneinander laufen lassen kann." and, to the report that no screen named a scanner pod
or its tool: "Vom Builder gemeldet, nicht geändert: direkt nacharbeiten. Das ist alles wichtig und muss umgesetzt werden."

A replica of the role `scanner` ([architecture.md](architecture.md) R-ARCH-036) holds no credential of PostgreSQL
([decisions.md](../decisions.md) ADR-212) and so no row of R-OPS-003. It reports itself instead, to the scan listener of `packages` it
already reaches with the certificate of its kind ([ha-and-helm.md](ha-and-helm.md) R-HA-066), and `packages` writes the row:

- **The report.** At its start and every `system.heartbeat_interval` the scanner sends `PUT /scan/v1/replicas/{instanceUid}` (the UID random
  per process, in a UUID's canonical form) with its pod name (`QUADER_POD_NAME`, else the host's name and the process ID), its node
  (`QUADER_NODE_NAME`), its build of Quader, its state in the vocabulary of R-OPS-003 (`starting`, `ready`, `unready`, `draining`) with the
  reason of the readiness check that fails (`database` for a malware scanner that has no signature database loaded yet, `clamd`, `disk` where `clamd` cannot write its temporary files, `analyser`,
  `certificate`, `spool`, `starting`, `seed` for the updater before its seed ended, or the check's name where it gave none), the version of
  its tool (the analyser's version that Trivy or Grype answered at the start, Trivy's with the revision of Quader's settings, `0.77.0+settings.1`, Grype's also with the libraries that make the analysis, `0.124.0+syft.1.58.0.stereoscope.0.4.3.rpmdb.0.2.2.readers.1a2b3c4d.settings.1`; `clamd`'s from its answer to `VERSION`, asked until it answered once;
  `freshclam`'s from the first line of `freshclam --version` that its container wrote, [malware-scanning.md](malware-scanning.md)
  R-MAL-032), its slots in use and in all (none for the updater), and for ClamAV the signature database `clamd` scans with, for the updater
  the set its directory holds and the build time of its newest daily (the member `databaseBuiltAt`, kept in the column `db_built_at`,
  [Q-OPS-226](#q-ops-226--the-updaters-report-carries-its-dailys-build-time-in-a-column-of-its-own-and-no-slots)), and for ClamAV the
  calls its slots hold, each with the digest the worker's call named and since when (the member `calls`, kept in the column `calls`,
  [Q-OPS-460](#q-ops-460--a-malware-scanners-report-names-the-calls-its-slots-hold)). At `SIGTERM` it reports `draining` at once; at its clean shutdown it signs off with
  `DELETE` on the same path, tried again while the scan listener cannot take it (no connection, `5xx`, `429`, `408`) for at most 10 s
  within its close phase ([ha-and-helm.md](ha-and-helm.md) Q-HA-495). Two processes may carry one name (both containers of a
  `vuln-scanner-grype` or `vuln-scanner-trivy` pod carry the pod's): a row's key is the UID, so they never share a row, and only the scanner of a pod reports
  (Q-HA-496).
- **The kind is the certificate's.** The route takes no token and admits a request whose verified client certificate lists the name of a
  kind exactly: `vulnerabilities.images.registry.client_name` is the kind of the installation's tool, `grype` or `trivy`
  ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-057), `malware.scan_listener.client_name` the kind `clamav`,
  `malware.scan_listener.updater_client_name` the kind `freshclam` (the chart sets them, [ha-and-helm.md](ha-and-helm.md) R-HA-066, R-HA-068,
  R-HA-069; [Q-OPS-224](#q-ops-224--the-updater-reports-as-the-kind-freshclam-with-the-newest-daily-it-holds)). A certificate of none, of
  more than one, and a request without TLS are refused with `401`; the body names no kind, and a member it does not know is refused. The
  names must differ and each must be one of `server.scan_clients` (the configuration refuses otherwise).
- **Nothing beyond its size and shape.** A body of at most 16 KiB ([Q-OPS-461](#q-ops-461--a-report-may-be-16-kib)), decoded strictly;
  the pod's and the node's name 1 to 253 letters, digits, dots, hyphens or underscores; a version, a revision, a tool's version and a
  database's version of letters, digits and `. + _ ~ -`; a reason of at most 32 letters, digits and underscores; slots 1 to 64, in use 0 to
  all, and none from the kind `freshclam`; a database only from the kinds `clamav` and `freshclam`, the latter with the daily's build time;
  calls only from the kind `clamav`, at most its slots in all, each `sha256:` and 64 lower-case hexadecimal digits with its time, no digest
  twice. Anything else is `400`. The table checks the same bounds.
- **The row.** `packages` writes it with PostgreSQL's clock: `heartbeat_at` at every report, `started_at` at the first, `state_since` when
  the state or its reason changes. `draining` is the last state of a row, as in R-OPS-003. A kind has at most 64 live rows: the report of a
  new UID beyond them is refused `409`, and so is a report whose UID is a row of the other kind. The route writes no other table.
- **Gone the way a replica goes.** The list reads the rows by the rule of R-OPS-003 (Q-OPS-210): a row whose report is older than
  `system.heartbeat_stale_after` is `lost`, unless it went stale while `draining`, and then it is not listed; `replica-registry-prune`
  deletes them by the same rule. A replica that ended in order is gone at its sign-off; one that vanished without a word is listed as
  ready until its report is stale, then as lost, in no count, until the prune deletes it 24 h after its last report. A rolling update of a
  scanner Deployment (`maxSurge: 1`, `maxUnavailable: 0`) shows the new pod's row beside the old ones and each old row leaving at its
  sign-off, never one row per pod of both generations and none lost (Q-HA-495, minute by minute there); a sign-off that finds no
  `packages` replica within its bound of 10 s (`packages` scaled to zero, its Service without a ready endpoint) leaves the row in its last
  state: `draining` leaves the list once it is stale, and a row whose `draining` report did not arrive either is listed as lost for 24 h
  though its pod ended in order. It is in no count and decides nothing; the System page's header warns of it (Q-UI-602).
- **The table** `scanner_replica` (migration 00090, export class `transient`) is apart from `replica`: the key rings, the support bundle,
  the fetch shares and the rate-limit shares count no scanner.

API: `GET /api/v1/system/scanners` → `200`. Requires `settings:read`, the permission of the replica list.

```json
{
  "kinds": [
    {"kind": "grype", "deployment": "vuln-scanner-grype", "purpose": "vuln", "tool": "Grype", "replicas": "reporting"},
    {"kind": "clamav", "deployment": "malware-scanner-clamav", "purpose": "malware", "tool": "ClamAV", "replicas": "reporting"},
    {"kind": "freshclam", "deployment": "malware-updater-freshclam", "purpose": "malware", "tool": "freshclam", "replicas": "reporting"}
  ],
  "items": [
    {
      "kind": "clamav", "instanceUid": "5c0f8a52-1d4e-4b7a-9f3c-2e6d7a8b9c05",
      "name": "quader-malware-scanner-clamav-6d9c7b5f4-x2v4q", "node": "pool-a-7x2k", "version": "0.42.0", "revision": "4f1c2a9e0d7b",
      "state": "starting", "reason": "database", "stateSince": "2026-11-21T09:58:02Z", "lost": false,
      "startedAt": "2026-11-21T09:58:02Z", "heartbeatAt": "2026-11-21T10:02:12Z",
      "toolVersion": "1.5.5", "slots": {"inUse": 0, "total": 2}, "database": null, "calls": []
    }
  ]
}
```

*(example values)* `kinds` are the kinds whose scanning is on, the image scanning's first: the kind of the installation's tool, `grype`
(`vuln-scanner-grype`, the default) or `trivy` (`vuln-scanner-trivy`), never both (R-VULN-057). `replicas` says whether their replicas report
here, from the answering replica's configuration (every role reads the same file, [ha-and-helm.md](ha-and-helm.md) R-HA-002): `reporting`
while the installation calls scanner pods of the kind (`vulnerabilities.images.scanner.url`, `malware.scanner.url`) and the scan listener
can tell their kind (TLS and the kind's name), so an empty list is a fault; `unverified` while it calls them but cannot tell their kind and
records none; `none` while no scanner of the kind is configured (the role `all` builds none, Q-ARCH-563). `database.builtAt` is the build time of the version in use when the row names it, `null` for another
version. `calls` is a malware scanner's (`clamav`) list of what it works on, `[{"sha256", "since"}]`, the oldest first, at most
`slots.total`, its own statement as its slots are (H-1161); `null` for the other kinds. The screens are [api-and-ui.md](api-and-ui.md)
R-UI-038 (the System page), [malware-scanning.md](malware-scanning.md) R-MAL-023 (its **Working on**, R-MAL-041) and
[vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-022 (Q-UI-897).

**Acceptance criteria:**

- With the defaults of the chart, `GET /api/v1/system/scanners` lists every running pod of `quader-vuln-scanner-grype` as a row of the
  kind `grype` and every pod of `quader-malware-scanner-clamav` as one of the kind `clamav`, by its pod name; an image scanner that
  analysed an image is `ready` and names its Grype's and Syft's version (the end-to-end set `vuln`). An installation that scans with Trivy lists
  the pods of `quader-vuln-scanner-trivy` as rows of the kind `trivy` the same way.
- A malware scanner before its first database is listed `starting` with the reason `database`, its row names `clamd`'s version, and once a
  database is loaded the row is `ready` with that version and its build time. Stopped cleanly, its row is gone at once (integration,
  `test/integration/malware`).
- A report with the image scanner's certificate is recorded as `trivy` whatever its body says; a member `kind`, markup in a name, a
  database of `trivy` that is not the 64 hexadecimal digits of a digest, the worker's certificate, a token and a request without TLS are
  refused (unit tests of `internal/scanreport`, `internal/api/scanlisten`, `internal/auth`).
- With 64 live rows of a kind, the report of a 65th UID is refused and a stale row does not count; a row that went stale while draining is
  not listed and the prune deletes it at once, a lost one after 24 h (integration, `test/integration/coordination`).

**With the detection in the scanner** (owner, 2026-11-21, [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-048, R-VULN-049;
built on 2026-11-21, `Service.Database` in [scanner/detect.go](../../internal/vuln/scanner/detect.go), the check in
[report.go](../../internal/scanreport/report.go), the list's rule in `ListScannerReplicas`;
[Q-OPS-225](#q-ops-225--an-image-scanner-reports-the-database-it-detects-with)): a scanner of the kind `trivy` reports
the newest database its pod holds (the one its loader wrote last, which is the database in use once the pod has loaded it, also when it was
built before the one it follows: [vulnerability-scanning.md](vulnerability-scanning.md#q-vuln-213--a-pods-newest-database-is-the-one-its-loader-wrote-last-not-the-one-built-last)
Q-VULN-213), `database.version` the 64 hexadecimal digits of its layer's digest and `database.builtAt` the build time of
its `metadata.json`, or no database before its first load; the route accepts a database from `trivy`, and the third criterion above loses
"a database from `trivy`". The answer's `database.builtAt` follows the rule above: the build time while the row names the database in use (the
source state's digest), `null` for another. The screens show it on the trivy rows, on the System page and in the fold of the advisory
sources (R-UI-038, [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-022; built on 2026-11-21,
[api-and-ui.md](api-and-ui.md#q-ui-915--an-image-scanners-database-is-a-badge-beside-its-tool-and-the-installations-statement-a-line-beside-the-counts)
Q-UI-915): **Database in use** with "built" and the age of the build for the one in use, **Older database** for another, **No database
yet** before the first, the digest the badge's title; the System page and the summary of the advisory sources count the ready pods that
do not hold the database in use. The loader of the kind `trivy-db` does not report itself; it is part of the scanner's pod.
A scanner of the kind `grype` reports the same way ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-057, built on
2026-12-11): `database.version` the 64 hexadecimal digits of its archive's digest, `database.builtAt` the build time its import read, and
the list names the build time while the source `grype`'s checksum names that archive; the route checks both kinds by one rule
(`Report.Validate` of [report.go](../../internal/scanreport/report.go)), and the loader of the kind `grype-db` does not report itself either.
The value `inProcess` of `replicas` goes: the role `all` builds no image scanner
([architecture.md](architecture.md) Q-ARCH-563), so the UI development profile answers `none`.

### R-OPS-004 · System information
Priority: **MVP** · Covers: ADMAPI-070, OPS-007

`GET /api/v1/system/info` → `200`. Requires `system.read`. It returns the facts an operator needs to
describe the deployment, with every secret omitted. Cluster-wide facts come from PostgreSQL;
`answeredBy` and the pools describe the `web` replica that answered,
because requests reach replicas at random and replicas never ask each other (R-ARCH-002). The
replica registry (R-OPS-003) holds the per-replica view of every replica.

```json
{
  "installationId": "0b7c3f5e-…",
  "incarnation": "5d10e2a4-…",
  "answeredBy": {"replica": "quader-api-6f9c7d8b5-x2v4q", "role": "api"},
  "version": {"version": "v0.3.0", "revision": "4f1c2a9e0d7b…", "buildTime": "2026-12-11T09:12:00Z", "goVersion": "go1.27.5"},
  "baseUrl": "https://quader.example.com",
  "baseUrlSource": "config",
  "maintenanceMode": "normal",
  "replicas": {
    "live": 7,
    "ready": 7,
    "versions": {"v0.3.0": 7},
    "roles": {
      "api": {"live": 2, "ready": 2, "degraded": 0, "nodes": 2},
      "packages": {"live": 3, "ready": 3, "degraded": 0, "nodes": 3},
      "worker": {"live": 2, "ready": 2, "degraded": 0, "nodes": 2}
    }
  },
  "database": {
    "serverVersion": "17.6",
    "schemaVersion": 42,
    "supportedSchemaVersions": [41, 42],
    "poolerMode": "transaction",
    "pools": {
      "request": {"max": 19, "inUse": 3, "idle": 5},
      "control": {"max": 1, "inUse": 0, "idle": 1}
    }
  },
  "valkey": {
    "mode": "sentinel",
    "primaryName": "quader",
    "sentinels": 3,
    "tls": "verify-full",
    "keyPrefix": "quader:",
    "keyspace": "5f2a9c0b13de",
    "degradedReplicas": 0
  },
  "objectStore": {
    "connections": [
      {"id": "default", "endpoint": "https://s3.eu-central-1.amazonaws.com", "bucket": "quader-prod", "prefix": "blobs",
       "credentialSource": "webIdentity", "encrypted": false, "drain": false}
    ]
  },
  "backup": {
    "expectedIntervalSeconds": 86400,
    "lastSuccessAt": "2026-10-28T02:41:17.000Z",
    "overdue": false,
    "lastRunState": "completed"
  },
  "features": {"tracing": false, "webhooks": true, "configAsCode": true},
  "formats": ["npm", "nuget"],
  "runtime": {"goos": "linux", "goarch": "amd64", "gomaxprocs": 4, "memoryLimitBytes": 2147483648}
}
```

`replicas.roles` has one member per role of the live replicas (`api`, `packages`, `worker`, `web`,
`all`), the pools of a role counting in it. `answeredBy.role` is the role of the replica that answered, in the same vocabulary
(Q-ARCH-341).

`maintenanceMode` is `normal` or `read_only`, the mode of R-OPS-024 (Q-OPS-209); the screen of the system status shows a row for it only while the value is not `normal` (Q-OPS-156).

*(example values)*

- `installationId` is a UUID generated by the first migration and stored in `system_state`
  (R-OPS-024). Support bundles use it, and it is the stable identifier of the installation in
  exported data. A restore keeps it and writes a new `incarnation`
  ([backup-and-restore.md](backup-and-restore.md) R-BAK-022).
- `valkey.keyspace` is the keyspace segment of every key and channel
  ([architecture.md](architecture.md) R-ARCH-030). It changes with every restore, so an operator
  can tell the keys of the running installation from stale ones on a shared Valkey.
- `backup` is read from `backup_run` (R-BAK-014). The replicas never hold the backup target's
  credentials, so the block shows runs, not the target's contents. `expectedIntervalSeconds` is
  `backup.expected_interval` in seconds; the unit is part of the name, as
  [api-and-ui.md](api-and-ui.md) R-API-003 requires for durations. `overdue` follows the rule of
  [api-and-ui.md](api-and-ui.md) R-API-050: it is true when `lastSuccessAt` is older than
  1.5 × `backup.expected_interval`, the condition on which `QuaderBackupStale` fires (R-OPS-046),
  so this block, the backup summary and the alert agree. With no successful run at all,
  `lastSuccessAt` and `overdue` are `null`.
- `database.pools` are the answering replica's. The Valkey block holds installation facts only;
  each replica's view of Valkey (its primary, circuit and Sentinels) is in the replica registry
  (R-OPS-003), and no Sentinel address appears in either.
- From M4b, `vulnerabilityData` ([vulnerability-scanning.md](vulnerability-scanning.md)
  R-VULN-024): `enforcement` and, per source and ecosystem, `source`, `ecosystem`, `mode`, `state`,
  `stale`, `syncedAt` and `failures` (consecutive), read from `vuln_source_state` as the sources
  API of R-VULN-021 reads them. Advisory data is cluster-wide state, so it is here and not in the
  replica registry, and it never affects readiness.

**Overview** (Q-OPS-175). `GET /api/v1/system/overview` (`settings:read`) answers what the admin
dashboard counts besides the registry: repositories per class as the screens show it (`lifecycle` active; a repository of a
system-only format as `system` by the catalog's fact, [api-and-ui.md](api-and-ui.md) Q-UI-1217), packages,
package versions that are not in the trash, users, groups and service accounts (disabled ones
included), active tokens of every type (neither revoked nor expired), projects, the endpoints of the configuration, Bastions; the
artifacts (`artifacts`: their count and their gross size, below); the stored
content from the maintained totals `storage_usage_totals` of [storage.md](storage.md) R-STOR-003 (objects and bytes, one per
distinct content, not what the object store bills) with the objects queued for deletion; and the
job queue (queued, running, failed in the last 24 hours). The replica that answers counts with
static queries and reuses the result for `cacheSeconds` (30), so a dashboard that refreshes does
not count again on every request.

**Artifacts** (the owner, 2026-12-03: "wieviel Artefakte speichern wir gerade, wie groß ist das alles? … Immer Brutto, also ohne die
Deduplizierung im Backend hinzuzunehmen"). `artifacts.bytes` is gross: the sum of every repository's `repository_usage.logical_bytes`
(R-STOR-003), each untrashed file in full however often the store keeps its content, a repository being deleted counted until its row
is gone, so the projects' figures of R-STOR-049 add up to it; `storage.bytes` is the same content once. `artifacts.count` counts the
logical units a person asks for ([Q-OPS-427](#q-ops-427--the-unit-of-a-download-is-the-works-for-background-work-and-the-formats-for-a-clients)):

| Format | One artifact |
|---|---|
| A format with package names (npm, NuGet, OCI, Debian, Ansible, the ClamAV definitions) | A live version: an npm or NuGet version, an OCI tag with its index, manifests, config and layers (an attachment tag of R-SIG-024 is none), a Debian package's version, an Ansible collection's or role's version, a ClamAV database's version |
| A format without package names (generic) | A file |

The catalog's fact `PackageNames` decides, never a format's name. The versions are the overview's count of `package_versions`; the
files come from the counters per repository, one row each, so no statement reads an item.

**Acceptance criteria:** the response contains no field whose value is a password, key, token or
presigned URL. `grep -iE 'secret|password|qdr_'` over the response finds only key names, never
values and no Sentinel address. With Valkey stopped, the call answers `200` and
`valkey.degradedReplicas` equals `replicas.live`. With three `packages` replicas on one node,
`replicas.roles.packages.nodes` is `1`; outside Kubernetes, where no replica names its node, it is `0`. A replica that signed
off (R-OPS-003) is in no count; a lost one is in none either, and a `draining` one counts as live, not as ready. `replicas.roles` has a key per role with a live replica, `web` and `all`
included. A 1,000-byte file in an npm repository and in a generic one, and two live versions in the npm repository, raise
`artifacts.count` by three and `artifacts.bytes` by 2,000, `storage.bytes` by 1,000 (`TestR_REPO_012_TheListAndTheOverviewShowTheGrossSize`).

### R-OPS-1080 · The newest released version
Priority: **P1** · Covers: OPS-008

The dashboard of the admin area shows the running version with the day it was built and the newest released one with the day it was
released (the owner, 2026-12-25; [Q-OPS-2260](#q-ops-2260--quader-reads-the-newest-released-version-from-its-public-chart-repository-once-a-day)).
Quader installs nothing.

| Part | Rule |
|---|---|
| Source | The index of the public Helm chart repository, `system.release_index_url`, default `https://guided-traffic.github.io/quader/index.yaml`; or a mirror's |
| When | The task `release-check`, once a day (R-OPS-019), on one worker; also when an administrator turns the check on, and at the first start of another version than the one that checked last. **Run now** on the task checks at once |
| Request | One `GET` without a body or a query, `User-Agent: quader`: no version, no installation ID. Purpose `release_check`: the address policy, the outbound proxy of `system`, 30 s in all, a redirect on the index's host only |
| Reading | At most 8 MiB, and a YAML tree of at most 256 MiB by its count of nodes, judged before it is built. Of the chart `quader` two fields: `version`, only a plain `x.y.z` (a pre-release is never offered), and `created`. No address of the index is followed; the link to the release notes is made from the version |
| Result | `system_state`, so every replica answers the same: when the last attempt was, by which version, why it failed, the newest version found. A failed attempt keeps the version found before, writes one `WARN` and is not tried again before the next day |
| Switch | `system.release_check` (`daily`, `never`) wins and is read-only elsewhere (`409 managed_by_config`); empty, the administrator's switch under **Settings › General**; **on until changed**. The Terraform provider sets it with `quader_release_check`. Off, nothing is fetched. `system.release_check_changed` records a change |

`GET /api/v1/system/release-check` (`settings:read`) answers the stored state and asks nobody; `PUT` with `{"enabled": false}`
(`settings:write`) turns the switch. `state` is one of:

| `state` | The card says |
|---|---|
| `newest` | This is the newest version. |
| `update_available` | A newer version is available. |
| `ahead` | This version is newer than the newest one the chart repository listed: a release minutes old, or an old mirror |
| `development` | This build is no release, so it cannot be compared |
| `failed` | The newest version could not be checked, and why: `reason`, a connection's of R-UI-288 or `http_status`, `too_large`, `unreadable` |
| `off`, `pending` | The check is turned off, with the way to its switch; not checked yet |

The global offline mode is the remote repositories' and does not stop the check; an installation without a way out says `never`, or
reads "could not be checked" once a day. Quader has no metric and no alert for it: a version behind is no fault of the installation.

**Acceptance criteria:** the request a stub of the chart repository receives carries no header but `User-Agent: quader` and
`Accept-Encoding`; what a worker found, the other replicas answer; a `502` gives `failed` with `http_status` and keeps the version found
before; turned off, the task's run asks nobody (`TestR_OPS_1080_TheReleaseCheckAcrossReplicas`). Terraform turns the check on and off without
a change left to plan, a destroy leaves the switch, and a declared one is an error at `enabled`
(`TestR_OPS_1080_TerraformTurnsTheReleaseCheck`). Pre-releases, malformed entries, another
chart's entries and an index over a bound are unit tests of [releasecheck](../../internal/releasecheck).

### R-OPS-005 · External base URL and forwarded hosts
Priority: **MVP** · Covers: OPS-051, OPS-052, ADMAPI-071

`server.base_url` is the canonical external URL. Every absolute URL that Quader generates MUST be
built from it: npm tarball URLs, NuGet service-index resources, the OIDC redirect URI, UI links,
`Location` headers, webhook `source` (R-OPS-036) and links in mail.

- **An origin, never a path below one.** `server.base_url` MUST be an origin: scheme `http` or
  `https`, a host and an optional port. Its path is empty or `/`, and it has no query, no fragment
  and no user information. The host is a DNS name (letters, digits and hyphens between dots, an international name in its `xn--` form,
  no dot at the end) or an IP address without a zone: the client setup writes the address into commands and files unquoted, so it
  holds nothing a shell or a file format reads ([Q-OPS-600](#q-ops-600--the-host-of-an-origin-is-a-dns-name-or-an-ip-address)). Every
  `server.additional_base_urls` entry, an endpoint's `base_url` and `ui_base_url`, and a Bastion's `base_url` and addresses of the main
  installation follow the same rule. A value that breaks it stops startup with an error that names the key and the offending part. Quader owns
  the host it runs on: INV-6's host-root routes (the npm token exchange of
  [formats/npm.md](formats/npm.md) Q-NPM-1, `/v2/` reserved for OCI), the `__Host-qdr_session`
  cookie with `Path=/` ([identity-and-authentication.md](identity-and-authentication.md) Q-AUTH-2)
  and `GET /{$}` all assume it. Below a path prefix of a shared host, npm would post GitLab ID
  tokens to that host's root, and the session cookie would reach every service on it.
- **Unset.** Allowed for development only. URLs are then derived from the request's `Host` and
  scheme, a warning is logged at startup and every hour, and system information reports
  `baseUrlSource: request`. An Ollama key does not sign in
  ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-050). The Helm chart MUST require the value
  ([ha-and-helm.md](ha-and-helm.md)).
- **Per-request override.** The forwarded scheme and host from an RFC 7239 `Forwarded` header, or
  from `X-Forwarded-Proto`, `X-Forwarded-Host` and `X-Forwarded-Port`, are used only when both
  conditions hold:
  - the TCP peer lies in `server.trusted_proxies`;
  - the forwarded origin equals one entry of `server.additional_base_urls`.

  In every other case forwarded headers are ignored for URL generation. The same trust rule
  derives the client address used in logs and audit: the right-most address in `X-Forwarded-For`
  that is not a trusted proxy.
- **The content host (P1).** With `server.content_base_url` set
  ([architecture.md](architecture.md) R-ARCH-029), its host is a known host under these rules as
  well: the per-request override selects it under the same two conditions, with
  `content_base_url` in place of a list entry. A request resolved to it is a content-host request.
  R-ARCH-029 decides what is served there, and URLs generated for such a response are built from
  `content_base_url`. It is never a base URL for UI, API, OIDC, mail or webhook links, so it MUST
  NOT appear in `server.additional_base_urls`: an entry with the content host's host name stops
  startup, as R-ARCH-029's origin rules require.
- **Endpoints.** These rules describe the default endpoint. A further endpoint has its own
  `base_url`, host set and trusted proxies; a request on it is answered with the base URL of its
  matched host, a host outside its set answers `421`, and a forwarded host counts only inside the
  set ([endpoints.md](endpoints.md) R-EP-003). With `server.endpoints.default.hosts` configured,
  the default endpoint checks its hosts the same way. Absolute URLs that leave a request (OIDC,
  mail, webhooks) are always built from `server.base_url`.
- **No runtime write operation.** The base URL is configuration (GitOps). It is shown in system
  information, and it cannot be changed through the API.
- **Cached metadata.** Metadata that embeds URLs MUST be cached in a form that does not depend on
  the base URL, and rewritten per response (INV-11, [repositories-and-proxy.md](repositories-and-proxy.md)).
  Otherwise one host name's URLs would leak into another host name's responses.

```yaml
server:
  base_url: https://quader.example.com              # example; required in production
  trusted_proxies: []                                # default (proposed); example ["10.0.0.0/8"]
  additional_base_urls: []                           # default (proposed); example ["https://npm.example.com"]
```

**Acceptance criteria:**

- With `base_url` set and no trusted proxies, `curl -H 'X-Forwarded-Host: evil.example' …/api/npm/web/npm-all/lodash`
  returns tarball URLs on `quader.example.com`.
- With the ingress controller's pod CIDR trusted and `https://npm.example.com` listed,
  `npm view lodash dist.tarball --registry https://npm.example.com/api/npm/web/npm-all/` prints a URL on
  `npm.example.com`. An unlisted host falls back to `base_url`.
- Each of `base_url: https://shared.example.com/quader`, `base_url: https://quader.example.com/?x=1`,
  `base_url: https://user@quader.example.com` and
  `additional_base_urls: ["https://npm.example.com/registry"]` stops `quader serve` with a non-zero
  exit and an error that names the key, and so does a host such as `my_quader`, `quader.example.com.` or one with a quote.
  `base_url: https://quader.example.com/`, `base_url: https://quader.example.com:8443` and `base_url: http://127.0.0.1:8080` start.
- (P1) With `content_base_url: https://quader-content.example.net`,
  `additional_base_urls: ["https://quader-content.example.net"]` stops startup.

## Downloads from upstreams

The owner, 2026-11-24, 08:20 (task T-26, whole): "Ich will als Admin oben Rechts eine Downlaod Übersicht haben wie aus dem
Screenshot. Dort werden alle laufenden Downloads, ihr Forschritt, Download-Geschwindigkeit abgebildet. Es werden nur Downloads
von Upstream Repos angezeigt. Zusätzlich zu den laufenden Downloads werden auch die letzten 100 abgeschlossenen Downloads
abgebildet zu sammen mit ihrer Download-Dauer und der durchschnittlichen Geschwindigkeit". Record:
[ADR-279](../decisions.md#adr-279--administrators-see-the-downloads-from-upstreams-live-and-the-last-100-finished).

The owner, 2026-11-26, about 09:05 (W31), with a picture of the drawer's Finished (100) holding seven rows of one image, one per layer:
"Ich habe gestern ein Image herunter geladen und festgestellt, dass der Download-Drawer mir einzelne Layer anzuzeigen scheint. Das ist
nicht gewünscht. Alle Downloads sind überall in Quader zu logischen Einheiten zusammen zu fassen. Bei OCI-images ist es das Image selbst
mit allem was dazu gehört. Einen Download in vielen kleinen Dateien anzuzeigen, macht den gesamten prozess unübersichtlich. Bitte beachte
das." Record: [ADR-295](../decisions.md#adr-295--a-download-is-the-unit-a-person-asked-for-not-one-of-its-files).

The security view is [security/upstream-downloads.md](../security/upstream-downloads.md); the code is described in
[developer/upstream-downloads.md](../developer/upstream-downloads.md). Status: specified on 2026-11-24; the tracker, the publication,
the tables and the API are built (T-26 package A); the top bar's button and its panel are built (T-26 package B), with their
requirements in [api-and-ui.md](api-and-ui.md) R-UI-210 to R-UI-212; since 2026-11-26 every list and count of this section is one of
units (W31).

### R-OPS-049 · What a download from an upstream is
Priority: **P1** · Covers: quader-only

- **A download is the unit a person asked for** ([Q-OPS-419](#q-ops-419--a-download-is-the-unit-a-person-asked-for-whatever-caused-it-and-its-files-are-the-artifact-bodies-it-read)):
  an image with everything that belongs to it, a version's package, a queue row's run. It is never one of its files; a screen that
  shows downloads shows units.
- **Its files** are the transfers of an artifact's body from the upstream of a remote repository into Quader: the fetch of
  [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-025 step 10 that got a success answer (2xx) and passed the checks before
  the first byte (`fetcher.artifact` in `internal/proxy/artifact.go`, after `admitBody`). A file begins there and ends when the fetch's
  result is known; the engine reports each to the tracker, which joins it to its unit.
- **What counts, whatever caused it and in every format:** a client's miss, each download of a remote that passes artifacts through
  included ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-044: completed when its client received the body whole,
  though nothing is stored); a row of the download queue
  ([remote-curation.md](remote-curation.md) R-CUR-011: a person's download ahead, a bulk's row, a probe's background download, the
  examination of a request or an allow, a sync's run); a mirror's pass (R-REPO-057); the vulnerability scanning's database fetched through
  its repository (`upstream/scanner-trivy`, [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-044). The repositories of the
  project `upstream` (R-REPO-066) count like every remote repository.
- **What is no file of a download:**
  - a metadata document (a package document, an index, a tag);
  - a `HEAD`, a `304`, an answer without success;
  - the upstream catalogue's calls (R-CUR-008: they store nothing), a shadowing probe (R-REPO-048);
  - an artifact answered from the cache;
  - a request that waited for another request's fetch (R-REPO-026: the fetch is one file whoever waits for it);
  - the fetches of a Bastion from this installation ([bastion.md](bastion.md): no remote repository of this installation; a
    Bastion's request that makes this installation fill a remote counts here as a client's miss);
  - the ClamAV updater's fetches ([malware-scanning.md](malware-scanning.md) R-MAL-032: its pod fetches by itself, Quader stores the set
    it hands over);
  - the advisory sources' sync ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-004), webhooks, and every other outbound
    call of R-OPS-011.
- **A download that fetched nothing is none.** A unit is shown from its first file on: an image whose every file is cached, or a queue
  row's run that found everything stored, shows nowhere. A unit whose files partly came from the cache is still the whole unit: its row
  names the image or the version, and its bytes are the bytes it fetched
  ([Q-OPS-432](#q-ops-432--the-outcome-of-a-download-is-its-files-the-runs-failure-decides-before-them-and-cached-files-are-no-files)).
- Two fetches of one file on two replicas (the flight lock bypassed, [architecture.md](architecture.md) R-ARCH-033) are two files. A
  client that waits for a background fill of the same file sees that fill under the fill's origin: only the request that leads the
  flight reaches the upstream.

**The unit per format** ([Q-OPS-427](#q-ops-427--the-unit-of-a-download-is-the-works-for-background-work-and-the-formats-for-a-clients)).
What caused the download decides first: a queue row's run, a mirror pass's version and the database task's run are one unit each in every
format; for a client's fetches the format's declaration decides (`formats.Descriptor.DownloadUnit`, R-OPS-053). A new format answers
this table before it lands:

| Format | Declared unit | A client's download | A queue row (R-CUR-011) | A mirror pass (R-REPO-057) |
|---|---|---|---|---|
| OCI | `DownloadUnitImage` | the image one caller pulls by its name: its platform and attestation manifests by digest, their configs and layers, a signature it fetches; named by the tag whose manifest names its first file (a blob names no tag), else the image's digest when it was pulled by digest | the row's run: the tag's index, platform manifests, configs, layers and attestations, its signatures | the tag the pass fetches: the child manifests it reads for the tag while it plans, and the tag's configs and layers |
| npm | `DownloadUnitVersion` | a version's tarball | the row's run (the version's tarball) | the version's tarball |
| NuGet | `DownloadUnitVersion` | a version's `.nupkg`, with its symbols package where one caller fetches both at once | the row's run | the version's package |
| Ansible Galaxy | `DownloadUnitVersion` | a collection version's archive; a role's archive | the row's run | the version's archive |
| Debian | `DownloadUnitVersion` | one binary package's file (an `apt install` of ten packages is ten downloads); a source package's `.dsc` with its tarballs, which classify as the source's name and version | the row's run | the version's file |
| Terraform | `DownloadUnitFile` | one platform's zip of a provider version, the one a client installs (formats/terraform.md R-TF-016); the documents the remote verifies it by are metadata | the row's run | — (no mirror mode, formats/terraform.md Q-TF-46) |
| Hugging Face | `DownloadUnitVersion` | the files of one commit that one caller fetches at once (formats/huggingface.md R-HF-002); the model info, refs and listing it reads are metadata | the row's run | — (no mirror mode) |
| Ollama | `DownloadUnitImage` | the model one caller pulls by its name and tag: the manifest, a list's children, the configs and layers; named by the tag whose manifest names its first blob (formats/ollama.md R-OLL-016) | the row's run: the tag's manifest, children, configs and layers | — (no mirror mode) |
| generic | `DownloadUnitFile` | one file a client fetches (formats/generic.md R-GENERIC-023, Q-GENERIC-26) | the row's run (the file a probe named) | — |
| PyPI | `DownloadUnitVersion` | the files of one version one caller fetches at once: a wheel and its `.metadata`, which classify as the version's (formats/pypi.md R-PYPI-014); the project page is metadata | the row's run (every wheel and sdist of the version) | the version's wheels and sdist (formats/pypi.md R-PYPI-016) |
| Helm | `DownloadUnitVersion` | a chart version's archive, with its `.prov` where one caller fetches both at once (formats/helm.md R-HELM-013); the index is metadata | the row's run (the version's archive) | the version's archive (formats/helm.md R-HELM-016) |
| Go | `DownloadUnitVersion` | a version's `.mod` and zip one caller fetches at once (formats/go.md R-GO-001); the list, `@latest` and `.info` are metadata | the row's run (the version's `.mod` and zip) | the version's `.mod` and zip (formats/go.md R-GO-013) |
| Maven | `DownloadUnitVersion` | a version's POM, JAR and sources one caller fetches at once, a snapshot build's under its snapshot version (formats/maven.md Q-MVN-24); the documents and the upstream's checksum files are metadata | the row's run (the version's POM and the files it names, formats/maven.md Q-MVN-34) | the same of each version a pass keeps (formats/maven.md R-MVN-015) |
| apk | `DownloadUnitVersion` | one package file of a version in one architecture directory (formats/alpine.md R-APK-015); the indexes are metadata | the row's run (the version's file in each directory whose index lists it) | the same (formats/alpine.md R-APK-017) |
| Cargo | `DownloadUnitVersion` | a version's `.crate` (formats/cargo.md R-CARGO-017); the index files and `config.json` are metadata | the row's run (the version's `.crate`) | the version's `.crate` (formats/cargo.md R-CARGO-018) |
| Composer | `DownloadUnitVersion` | a version's archive, fetched from the address its entry's `dist` names (formats/composer.md R-COMPOSER-016); `packages.json` and a package's two documents are metadata | the row's run (the version's archive) | the version's archive (formats/composer.md R-COMPOSER-018) |
| RPM | `DownloadUnitVersion` | the package files of one version one caller fetches at once, its architectures (formats/rpm.md R-RPM-001); `repomd.xml`, its signature and the metadata files are metadata | the row's run (the package file a probe named) | — (no mirror mode) |
| pub | `DownloadUnitVersion` | a version's archive, fetched from the address its listing's `archive_url` names (formats/pub.md R-PUB-014); a listing is metadata | the row's run (the version's archive) | the archive of each version a pass keeps (formats/pub.md R-PUB-017) |
| Conan | `DownloadUnitVersion` | the files of a version's recipe and binaries one caller fetches at once (formats/conan.md R-CONAN-018); the JSON answers and `metadata/` files are metadata | the row's run (every recipe file of the newest recipe revision, `conan_sources.tgz` among them, by its `files` answer) | the same of each version a pass keeps (formats/conan.md R-CONAN-020, Q-CONAN-61) |
| CRAN | `DownloadUnitVersion` | one package file of a version one caller fetches: a source package, also from `Archive/` or below an entry's `Path`, or one binary (formats/cran.md R-CRAN-017); the indexes and `Meta/archive.rds` are metadata | the row's run (the version's source package) | the source package of each version a pass keeps (formats/cran.md R-CRAN-019) |
| Hex | `DownloadUnitVersion` | a release's tarball (formats/hex.md R-HEX-017); `packages/<name>`, the key lists and a documentation tarball are metadata or no download | the row's run (the release's tarball) | the tarball of each release a pass keeps (formats/hex.md R-HEX-018, Q-HEX-92) |
| RubyGems | `DownloadUnitVersion` | one platform's `.gem` of a version (formats/rubygems.md R-GEMS-015); `versions`, `names`, an info file, the specs files and the `.rz` are metadata or no download | the row's run (the version's pure `.gem`, else the `.gem` of each platform its info lists) | the `.gem` of each platform of each version a pass keeps (formats/rubygems.md R-GEMS-018) |
| VS Code extensions | `DownloadUnitVersion` | one target platform's `.vsix` of a version (formats/vsx.md R-VSX-012); an extension's document, its pages of versions, a `.sha256`, a `.sigzip` and a key are metadata | the row's run (the `.vsix` of every platform the version lists) | the `.vsix` of every platform of the version a pass keeps, the newest by default (formats/vsx.md R-VSX-018, Q-VSX-68) |
| the vulnerability database | (OCI) | — | — | the database task's run (origin `scanner_database`), one unit named as its image and tag |

**The key of a unit.** At its begin the engine gives every file the key of its unit (`proxy.DownloadStart.Unit`), and the tracker of the
replica joins the files of one key into one unit:

| Cause | Key | The unit stays running between its files |
|---|---|---|
| a queue row's run | `q\|<row>\|<job>`: the run; a second attempt is a second download | while the run holds it (`DownloadTracker.Hold`) |
| the database task | `s\|<job>` | while a file runs |
| a mirror pass | `m\|<job>\|<repository>\|<name>\|<version>`, the version of the plan item or of what the format reads for a tag (`discover.ForVersion`); none for a file of no version of a format whose unit is a version | an image: `proxy.UnitLinger` (5 s) after its last file; otherwise while a file runs |
| a client, image | `c\|<repository>\|<name>\|<caller>` | `proxy.UnitLinger` after its last file |
| a client, version | `c\|<repository>\|<name>\|<version>\|<caller>`; none for a file of no version | while a file runs |
| anything else | the file alone (`p\|<id>`) | — |

A unit never falls out of Running between two of its files: a queue row's run holds it while it runs
([Q-OPS-428](#q-ops-428--a-runs-unit-runs-while-the-run-holds-it-a-pull-lingers-five-seconds-after-its-last-file)).

**A client's pull of an image.** A blob names no tag. The unit takes the version of the first file that names one; where none does, the
publication asks the OCI data port once per interval, off the path of any fetch
([Q-OPS-430](#q-ops-430--a-pulls-version-is-the-newest-tag-whose-manifest-names-its-first-file-resolved-by-the-publication)): the tag of
the remote whose manifest is the unit's first file, names it, or names a manifest that names it, the most recently validated first; a tag
of the referrers tag schema and an attachment's tag are none; without such a tag the digest of the topmost stored manifest the file
belongs to. A unit is asked until its version is found and never after. Where two tags share the manifest (`latest` and `1.20.14`), the
row names the one validated last, which may not be the one the client asked for when that was answered from the cache. The key holds no
tag, so pulls of two tags of one name by one caller within `fills.MergeGap`, and those of several anonymous callers, are one download,
named by the tag found first, with the files and bytes of all.

**A client's files of a version.** Such a unit has no linger. Files fetched one after the other (a `.nupkg` and its symbols package, a
`.dsc` and its tarballs) are one download only where the next begins within `fills.MergeGap` of the end of the one before; through a
virtual repository the member's engine learns no version, so each file is a download of its own.

**A mirror pass's image.** The plan reads every kept tag's child manifests before the first layer is fetched. A tag's manifests, a few
kilobytes, stand among the finished until its layers begin; the read then takes them into the running download of the same key.

**Across replicas** ([Q-OPS-429](#q-ops-429--the-tracker-groups-a-replicas-files-into-units-the-read-merges-a-units-records-across-replicas)).
A pull whose layers several `packages` replicas serve is one unit on each of them; the read merges the records of one key into one
download: the records of a key of work (`q|`, `m|`, `s|`) whatever lies between them, those of a client's key (`c|`, which repeats when the
same caller fetches the same thing again) where the next begins at most `fills.MergeGap` (10 s) after the end of the ones before. A unit
with a running record runs. A record that ended without completing and that a later one of the same download continues (a run a drain
released, a client's fetch that resumed a stage) is not its outcome: a download cut by a rollout reads as one that runs on, its bytes
once.

**The facts of a download** (one unit):

| Fact | Value |
|---|---|
| `id` | UUIDv7 at the unit's begin on its replica; of a merged unit, the record that began first |
| repository | the repository's id; its format |
| `name`, `version` | the first file's package as the format classified its path; the version of the first file that names one, the cause's (a queue row's, a mirror item's) for a file of no version, or the resolved one (above); `""` while none is known |
| `path` | the repository path of the unit's first file; the row's name for a download of no package |
| `parts` | the number of the unit's files (each path once, the newest attempt of a path its outcome) |
| `bytes` | the sum of the bytes read from the upstream's bodies of its files, counted before the spool, also those of a file that failed and of an earlier attempt of a path |
| `resumed` | the bytes a file went on from that a cut fill had staged ([storage.md](storage.md) R-STOR-118), each once; kept apart from `bytes`, so the speed counts what is fetched now. The API's `bytes` is the sum of both, its `resumedBytes` this |
| `restarted` | of a running download: why a file whose fill was cut starts again from its first byte (`range_ignored`, `range_refused`, `changed`, `source_changed`, `too_old`); none otherwise |
| `waitsUntil` | of a running download none of whose files is read: until when it waits for its turn under the remote's pace ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-3270), the latest time where several replicas wait; none otherwise. A running download that waits for its turn under the remote's pace says until when, a queue row's run before its first file too: it is then published with no file, is not counted by `quader_remote_upstream_downloads_running` and leaves nothing behind where the run ends before that file. The API's `waitsForTurnUntil` |
| `total` | where it is known ([Q-OPS-431](#q-ops-431--a-downloads-total-is-what-its-run-named-or-its-one-files-length-a-pull-of-an-image-has-none)): for a run that names its files (a queue row's), the sizes it named, a file that began counting with its announced length and one found stored or refused leaving it; for a unit of files nobody names in advance (a client's pull of an image, a mirror pass's image), none, and the drawer shows bytes, speed and time without a bar; otherwise the sum of its files' announced lengths, none when one announced none |
| `startedAt`, elapsed | its first file's begin on the replica's wall clock; the time since then on its monotonic clock |
| `finishedAt`, duration | its last file's end; the time from the first file's begin |
| `origin` | `client`, `queue`, `mirror`, `scanner_database` |
| `queueOrigin`, `queueRow` | for `queue`: the row's origin (`person`, `request`, `allow`, `bulk`, `sync`, `probe`) and its id |
| `by` | the principal who caused it: a client's caller; the person who started the queue row, its bulk or its request; none for system work. An anonymous caller and a removed principal read as none. Who reads it is R-OPS-052's |
| `replica` | the pod name of the replica that reads its files; of the one whose record began first among those that run, and of the one that ended last for a finished download |

- **The outcome of a finished download** ([Q-OPS-432](#q-ops-432--the-outcome-of-a-download-is-its-files-the-runs-failure-decides-before-them-and-cached-files-are-no-files)),
  from the newest attempt of each of its files: `completed` when every file was stored (or a duplicate flight found it stored,
  R-REPO-026); `failed` when the queue row's run failed (`DownloadHold.Fail`, its failure's class, code and file) or a file failed, with
  that file's failure of R-CUR-011 with its step, side and sentence (`proxy.Describe`: the body broke off, the size limit, the integrity check, the format's
  inspection, the store, or the object store did not take the body and it went to its client unstored, class `storage`, code
  `object_store_unavailable`, or `quota_exceeded` where it is full) and its path (the failure's `file`); the failure is kept in the queue's form of
  [remote-curation.md](remote-curation.md) R-CUR-036 without what the upstream wrote
  ([Q-CUR-331](remote-curation.md#q-cur-331--the-version-row-and-the-top-bar-answer-a-failure-as-the-queues-list-does)); `cancelled` when a file's fetch was cancelled and none failed (its context
  ended before its result: a client's fetch pre-empted a background fill, R-REPO-055; the job was cancelled; the replica shut down);
  `interrupted` (the replica stopped publishing while it ran, R-OPS-051). The read of merged records takes failed before interrupted
  before cancelled before completed.

Acceptance criteria:

- Unit (`internal/proxy`, `TestR_OPS_049_TheEngineReportsEachArtifactBody`, a body of 64 KiB): the begin carries the facts, the cause
  and the unit's key (a client's by default, the cause's version for a request without one, no total without a length; the key of every
  cause and format); every byte read is counted; each result of a fetch maps to its outcome: stored `completed`, a pre-empted or cancelled
  fetch `cancelled`, a digest mismatch `failed` with class `integrity`, the size limit class `bound`, a refused spool class `storage`, a
  body passed to its client unstored class `storage` and code `object_store_unavailable`, or `quota_exceeded` where the store is full.
- Unit (`internal/fills`, `TestR_OPS_049_TheFilesOfOneKeyAreOneDownload`, `TestR_OPS_049_AQueueRowsRunIsOneDownload`,
  `TestR_OPS_049_APullsVersionIsResolvedByThePublication`, `TestR_OPS_049_TheReadMergesTheRecordsOfOneUnit`, a fake clock, milliseconds,
  31 parts of 10 bytes), `TestR_OPS_049_AUnitSaysUntilWhenItWaitsForItsTurn` and `TestR_OPS_049_TheReadKeepsTheLaterWait` (milliseconds: a
  wait before the first file, between two files and on two replicas), and `TestR_OPS_049_AContinuedDownloadCountsItsStagedBytesOnce` (milliseconds): a run cut twice counts its staged
  bytes once and its speed only what it fetches; a client's pull is one running unit between its layers and for the linger after the last, without a total, with
  the sum of its bytes and the count of its files, and fails with the file that failed; a version's two files at once are one unit that
  ends with the last; a queue row's run runs between its files, its total is what it named less what was found stored, the run's failure
  decides its outcome and its release ends it; a run that fetched nothing shows nowhere; the publication asks a pull's version until it
  is found; the read merges the records of one key across replicas, splits a client's key by `MergeGap`, ranks the outcomes and keeps
  the newest 100 units.
- Unit (`internal/formathost`, `TestR_OPS_049_TheCauseOfABackgroundFill`, milliseconds): a queue row of origin `person` started by a
  principal makes each of its fills carry `queue`, `person`, the row's id, its version, the principal and the run's key; a mirror's pass
  `mirror` with its job and the version of what it reads for; the image database task `scanner_database` with its run; a probe's row
  `queue`/`probe` without a principal.
- Integration (area `proxy`, in `TestR_OPS_050_TwoReplicasShowOneRunningDownload`, the real engine, bodies of 1 to 64 KiB): three
  concurrent misses of one item with `Content-Length` record one file with that total and `completed`; a hit, a `HEAD`, a `404` and a
  metadata document record none; a body without a length records no total; a digest mismatch records `failed` with class `integrity`.
  The engine's path is tested here because the unit tier of `internal/proxy` has no item store.
- Integration (area `ociremote`, `TestR_OPS_049_AnImageIsOneDownload`, the stub's image `acme/b:1.0`, an index of two platforms with an attestation manifest each, a few kilobytes, about 10 s):
  a client's pull of the image (its index's platform and attestation manifests, their configs and layers) is one finished download named
  `1.0`, origin `client`, with every file counted and no total; a download ahead of the tag on a remote of one platform is one download
  whose total is reached; both read through `GET /api/v1/system/upstream-downloads` on a replica of the role `api` while a replica of the
  role `all` serves the pull and runs the row.

### R-OPS-050 · The running downloads, across replicas
Priority: **P1** · Covers: quader-only

- **A tracker per replica.** Every serving replica (`api`, `packages`, `worker`, `web`, `all`) keeps one tracker for every remote engine
  it builds: the begin of each file, its unit, the count of bytes (one atomic addition per read of the body), the end, the holds of the
  queue's runs. No call to PostgreSQL or Valkey lies on the path of a fetch. The engine of `api` lends the upstream catalogue its upstream
  and fills nothing, so its tracker stays empty; it publishes nothing and only sweeps (R-OPS-051).
- **Publication** ([Q-OPS-420](#q-ops-420--a-replica-publishes-its-running-downloads-as-one-row-of-postgresql-every-two-seconds)):
  - Every `proxy.upstream_downloads.publish_interval` (2 s), a replica that has running downloads, or whose set changed since its last
    write, upserts its one row of `upstream_download_live`, keyed by its instance UID. A publication first ends the units whose linger
    passed, and asks the versions of the pulls it has not resolved (R-OPS-049).
  - The row holds the replica's pod name, the time of the write (PostgreSQL's `now()`), and its running downloads (units) as JSON: at
    most 200, the longest-running first, each with the facts of R-OPS-049, its key, its files so far, its bytes so far (fetched and
    resumed), its speed and the
    elapsed milliseconds at the write. It also holds the number of running downloads it left out.
  - The row also holds the replica's speed, all its downloads together, those left out of the list included
    ([Q-OPS-503](#q-ops-503--a-replicas-speed-is-counted-once-for-all-its-downloads-and-published-with-them)).
  - A replica with nothing running and nothing changed writes nothing. After its last running download ended, its row stays with an empty
    list while the last 10 s still give a speed, and is then deleted.
  - The close step of a clean shutdown ([architecture.md](architecture.md) R-ARCH-024) writes the finished downloads (R-OPS-051) and
    deletes the row.
  - **Cost bound:** at most one upsert of at most about 100 KiB per replica and interval, whatever the number of downloads and their
    files. Measured on 2026-11-25 with a download per file: a row of 200 downloads is about 49 KB of JSON, 10.6 KB stored, and its upsert
    about 22.5 KB of WAL; with the insert and trim of 100 ended downloads a publication writes at most about 78 KB of WAL
    ([upstream-downloads.md](../developer/upstream-downloads.md#the-write-load-measured)). A unit adds its key and the count of its files
    to an entry; a pull of 30 layers writes one entry where it wrote 30.
- **Speed** ([Q-OPS-421](#q-ops-421--the-speed-is-the-last-ten-seconds-the-average-is-bytes-over-duration)):
  - The unit's fetched bytes, never the resumed ones, of the last 10 s over those 10 s, from the samples taken at each publication by the replica that reads its files.
  - In the first 10 s: the bytes over the time since the begin. None in the first second. A merged unit's speed is the sum of its
    running records' speeds.
- **No total.** A download without a total has no share. It shows its bytes and its speed.
- **Freshness.** A reader takes a row whose write is at most 3 × `publish_interval` old and leaves out every older row: a replica that
  stalled, was killed or lost its database connection disappears from the list within three intervals.
- **No Valkey.** Valkey is not used; its absence or the loss of its data changes nothing here.
- **The table** (migration `00118_upstream_downloads.sql`, export class `transient`,
  [backup-and-restore.md](backup-and-restore.md) R-BAK-004):

  ```sql
  CREATE TABLE upstream_download_live (
    instance_uid uuid        PRIMARY KEY,   -- the replica (replica.instance_uid); no reference: the registry's prune is its own
    replica_name text        NOT NULL,
    written_at   timestamptz NOT NULL DEFAULT now(),
    downloads    jsonb       NOT NULL,      -- at most 200 units, the longest running first
    omitted      integer     NOT NULL DEFAULT 0,
    bytes_per_second bigint  NOT NULL DEFAULT 0 -- the replica's speed, all its downloads together (migration 00337)
  );
  ```

Acceptance criteria:

- Unit (`internal/fills`, `TestR_OPS_050_TheSpeedOfARunningDownload` and `TestR_OPS_050_APublicationWritesWhatRunsAndWhatEnded`, a
  fake clock and sink, milliseconds): the speed over the window, in the first window and after a stall; at most 200 entries with the
  count of the others; no write while idle; one deletion after the last end; ends kept for the next publication after a failure; the
  sweep at most every 30 s.
- Integration (area `proxy`, `TestR_OPS_050_TwoReplicasShowOneRunningDownload`, one artifact of 64 KiB): two replicas' publishers in
  process against the stack's PostgreSQL; a stub upstream sends 16 KiB of a 64 KiB artifact with its length and holds the rest.
  - Replica b's reader lists replica a's download with bytes ≥ 16,384, total 65,536 and a speed.
  - Released, the running list is empty within two intervals.
  - A live row whose write the test sets back by one minute is left out at once.

### R-OPS-051 · The last 100 finished downloads
Priority: **P1** · Covers: quader-only

- **The table** ([Q-OPS-422](#q-ops-422--the-last-100-are-a-table-trimmed-to-100-not-backed-up-a-stopped-replicas-downloads-end-interrupted)),
  one row per unit and replica (migrations `00118_upstream_downloads.sql`, `00140_upstream_download_units.sql`,
  `00331_upstream_download_failure.sql` and `00336_fill_stage.sql`):

  ```sql
  CREATE TABLE upstream_download_finished (
    id            uuid        PRIMARY KEY,          -- the unit's id on its replica (R-OPS-049)
    unit          text        NOT NULL,             -- the unit's key; the rows of one key are merged at the read
    repo_id       bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name          text        NOT NULL CHECK (char_length(name) <= 1024),
    version       text        NOT NULL CHECK (char_length(version) <= 256),
    path          text        NOT NULL CHECK (char_length(path) <= 4096),   -- the unit's first file
    parts         integer     NOT NULL CHECK (parts >= 1),
    bytes         bigint      NOT NULL,             -- fetched from the upstream
    resumed       bigint      NOT NULL DEFAULT 0 CHECK (resumed >= 0),  -- staged by a fill that was cut (00336)
    total         bigint      NULL,
    started_at    timestamptz NOT NULL,
    finished_at   timestamptz NOT NULL,
    duration_ms   bigint      NOT NULL,
    outcome       text        NOT NULL CHECK (outcome IN ('completed', 'failed', 'cancelled', 'interrupted')),
    failure       jsonb       NULL,                 -- the queue's failure without the upstream's answer (00331, Q-CUR-331), at most 16 KiB
    origin        text        NOT NULL CHECK (origin IN ('client', 'queue', 'mirror', 'scanner_database')),
    queue_origin  text        NULL CHECK (queue_origin IN ('person', 'request', 'allow', 'bulk', 'sync', 'probe')),
    queue_row     uuid        NULL,                 -- no reference: the queue's retention is its own
    by_principal  uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    replica_name  text        NOT NULL
  );
  CREATE INDEX upstream_download_finished_order ON upstream_download_finished (finished_at DESC, id DESC);
  CREATE INDEX upstream_download_finished_unit ON upstream_download_finished (unit, finished_at DESC);
  ```

  Export class `transient`: a backup holds neither table, and a restored installation starts with both empty. A name or a version
  longer than the bounds is cut to them; a download of a repository that was removed before its end is not written, and a principal
  that was removed before it reads as nobody. Migration 00140 removed the rows of single files that 00118's table held; 00331 replaced the
  failure's class, code and path by the failure and emptied the table.
- **Writing and trimming.** A replica keeps each ended unit in a buffer. Its next publication inserts them (at most 100, the newest;
  `ON CONFLICT (id) DO UPDATE`), then removes the rows of every unit older than the 100th newest unit by the newest end of its rows, or
  whose newest end is more than seven days old; the sweep below trims the same way, so a quiet installation drops them too
  ([Q-OPS-429](#q-ops-429--the-tracker-groups-a-replicas-files-into-units-the-read-merges-a-units-records-across-replicas)). The bound
  holds per unit across replicas: a pull three replicas served keeps its three rows while it is among the newest 100. The read takes the
  rows of the newest 100 units (at most 1,000 rows), merges them (R-OPS-049) and answers the newest 100.
- **The number is fixed.** 100 is the owner's number and is not configurable.
- **What is not kept:** the upstream's address (a query or user information can hold a credential), headers, the client's address.
- **Retention.** The newest 100, none older than seven days (the done rows of the download queue keep as long). A deleted repository's
  downloads leave the list with it; a deleted principal's read as nobody's.
- **A replica that stopped while it ran downloads:**
  - A replica's publication sweeps, at most every 30 s, the live rows older than 10 × `publish_interval` (at least 30 s). In one
    transaction (`DELETE … RETURNING`) it records their downloads as `interrupted`, ended at the row's last write, with the bytes and the
    elapsed time of that write. A sweep never overwrites a recorded end (`ON CONFLICT (id) DO NOTHING`).
  - A replica that only stalled and later ends such a download writes its end over the `interrupted` row (the same id).
- **Nothing removes a row for everybody.** The UI may hide the list on one device; no operation of the API clears it.

Acceptance criteria:

- Unit (`internal/fills`, `TestR_OPS_051_AStaleLiveRowEndsInterrupted` and the publication test above, milliseconds): the buffer keeps
  the newest 100; a stale live row becomes `interrupted` entries with its bytes and elapsed time.
- Integration (inside `TestR_OPS_050_TwoReplicasShowOneRunningDownload`, rows of a few bytes):
  - The 64 KiB download ends `completed` with its duration and an average of bytes over duration.
  - 101 ended downloads published leave 100, the oldest gone.
  - A swept stale row becomes `interrupted`, and its later end makes it `completed`.
  - 99 downloads and one written by three replicas are 100 units in 102 rows; a newer one removes the oldest unit and keeps the three
    rows, which the read merges into one download with the sum of their bytes and files.
  - A deleted repository's rows are gone.
  - A download that ended eight days ago leaves at the next sweep; one of three hours ago stays.

### R-OPS-052 · The API, who reads it, metrics and configuration
Priority: **P1** · Covers: quader-only

| Method | Path | Operation | Answers | Permission |
|---|---|---|---|---|
| GET | `/api/v1/system/upstream-downloads` | `listUpstreamDownloads` | the running and the finished downloads | `content:metadata-read` |
| GET | `/api/v1/system/upstream-downloads/summary` | `getUpstreamDownloadSummary` | `{"running": <n>, "pollSeconds": <s>}` | `content:metadata-read` |

```json
{
  "asOf": "2026-11-26T08:40:12Z",
  "pollSeconds": 2,
  "runningCount": 214,
  "running": [
    {
      "id": "01937d4e-…", "repository": {"project": "upstream", "key": "docker-hub", "format": "oci"},
      "name": "guidedtraffic/stackit-s3-provisioner", "version": "1.20.14",
      "path": "guidedtraffic/stackit-s3-provisioner/_manifests/sha256:1a2b…", "parts": 31,
      "bytes": 134217728, "resumedBytes": 0, "restarted": null, "waitsForTurnUntil": null, "total": 300847104, "bytesPerSecond": 12897484,
      "startedAt": "2026-11-26T08:39:30Z", "elapsedSeconds": 42.3,
      "origin": "queue", "queueOrigin": "person", "queueRow": "01937d4d-…",
      "by": {"id": "…", "name": "ada"}, "replica": "quader-worker-6f9c7-2xk4p"
    }
  ],
  "finished": [
    {
      "id": "…", "repository": {"project": "web", "key": "npm-remote", "format": "npm"},
      "name": "@angular/core", "version": "22.0.1", "path": "@angular/core/-/core-22.0.1.tgz", "parts": 1,
      "bytes": 2345678, "resumedBytes": 0, "total": 2345678, "bytesPerSecond": 1563785,
      "startedAt": "…", "finishedAt": "…", "durationSeconds": 1.5,
      "outcome": "completed", "failure": null,
      "origin": "client", "queueOrigin": null, "queueRow": null, "by": {"id": "…", "name": "sam"},
      "replica": "quader-packages-7d9f-abc12"
    }
  ],
  "waiting": [
    {
      "repository": {"project": "upstream", "key": "docker-hub", "format": "oci"}, "waiting": 206, "upstream": "Docker Hub",
      "since": "…", "until": "…", "hinted": false, "status": 429
    }
  ]
}
```

- **The schemas** of the API document: `UpstreamDownloadList`, `UpstreamDownloadSummary`, `UpstreamDownloadRunning`,
  `UpstreamDownloadFinished`, `UpstreamDownloadRepository`, `UpstreamDownloadPrincipal`, `UpstreamDownloadOrigin` and
  `UpstreamDownloadWaiting`. A finished download's `failure` is the queue's `RemoteDownloadFailure` in the list's form, drawn for the
  caller by the queue's line ([remote-curation.md](remote-curation.md) R-CUR-036,
  [Q-CUR-331](remote-curation.md#q-cur-331--the-version-row-and-the-top-bar-answer-a-failure-as-the-queues-list-does)): per repository,
  the caller reads what a holder of `manage`, a reader of its configuration or the starter of the queue row reads, so the panel says the
  sentence the tab **Downloads** says and withholds the address where the queue does (Q-CUR-325).
  Every entry is one download (R-OPS-049), with `parts`, the number of its files; no operation lists the files. A finished download's
  `bytesPerSecond` is its average over the bytes it fetched, null for a duration of 0.
  On an entry `refs` (at most three, the kind `former` included) and `committedAt` name a version that is a commit, as the version list names it
  ([api-and-ui.md](api-and-ui.md) R-API-029, [Q-UI-128010](api-and-ui.md#q-ui-128010--a-downloads-row-names-a-models-commit-by-the-refs-and-the-date-the-api-answers-with-it));
  absent for every other format and for a commit nothing names.
  The summary carries neither.
- **`waiting`** ([remote-curation.md](remote-curation.md) R-CUR-011,
  [Q-CUR-176](remote-curation.md#q-cur-176--the-top-bars-panel-lists-the-queues-a-limit-holds-from-the-limits-rows)): the download queues
  an upstream's rate limit holds at the read, the longest held first, at most 100: the repository, its waiting rows, the upstream's name
  (its preset's; else the host of the remote's address to who may read the addresses by Q-CUR-325, `null` to any other reader), since when, until when, whether the upstream named that time, and the status of
  its last answer. Their rows run nowhere, so `running` alone would read as nothing left to do. Read from `remote_download_limits` (a
  handful of rows) with an index count of each one's waiting rows.
- **Who** ([Q-OPS-423](#q-ops-423--the-holders-of-contentmetadata-read-see-the-downloads-of-every-repository-and-nobody-else)): the
  holders of `content:metadata-read`, which are the administrator and the auditor ([authorization.md](authorization.md) R-AUTHZ-010).
  A project's Owner or Maintainer, a `security-admin`, a `repository-admin` and a plain user get `403`; a caller without a session or
  token gets `401`. A token's scope is a ceiling (R-AUTHZ-013).
- **Bounds.** `running` holds at most 200 per live replica; `runningCount` counts the running downloads after the merge (R-OPS-049), the
  left-out ones included. `finished` holds at most 100, newest first. `running` is in the order of the begin, the oldest first. No paging
  and no filter on the server.
- **Resolved at the read.** The repository's current project, key and format are resolved by its id at the read, and an entry whose
  repository no longer exists is left out. `by.name` is the principal's current name.
- **Who caused a download** is told as the queue tells who started a row ([remote-curation.md](remote-curation.md) R-CUR-012): `by` is
  named to a holder of `manage` on the repository, the administrator among them, and to the person themselves; to any other reader it is
  `null` ([Q-API-15270](api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only)).
- **Any replica answers alike.** Every replica of `api`, `web` and `all` reads PostgreSQL only. `elapsedSeconds` is the elapsed time at
  the write plus the age of the write, on PostgreSQL's clock; of a download merged from several records, at least the time since its
  first record's begin.
- **The answer** is `Cache-Control: no-store`. `pollSeconds` is `publish_interval`.
- **No audit event** for a read (R-OPS-015 records changes and refusals).
- **Metrics** (R-OPS-008; `repo` capped by R-OPS-007); the first two count downloads (units) per replica, the third counts bytes:

  | Name | Type | Labels | Meaning |
  |---|---|---|---|
  | `quader_remote_upstream_downloads_running` | gauge | — | the replica's running downloads |
  | `quader_remote_upstream_downloads_total` | counter | `repo`, `outcome` | ended downloads |
  | `quader_remote_upstream_download_bytes_total` | counter | `repo` | bytes read from the upstreams' artifact bodies |
  | `quader_upstream_downloads_publish_failures_total` | counter | — | publications that failed; a failure logs a warning at most once a minute |

- **Configuration** (R-OPS-028, [Q-OPS-424](#q-ops-424--one-key-the-publication-interval-the-list-holds-100)):

  ```yaml
  proxy:
    upstream_downloads:
      publish_interval: 2s   # default; 1s to 30s; how often a replica writes its running downloads, and the open panel refreshes
  ```

Acceptance criteria:

- Unit (`internal/api/v1`, `TestR_OPS_052_TheDownloadsFromUpstreams`, an in-memory store): the administrator gets `200` with the shape
  above, and so does the auditor; a `security-admin`, the Owner of a project and a plain user get `403`, an anonymous caller `401`; a
  stale live row is left out; `elapsedSeconds` adds the age of the write; a removed repository's entries are left out; the summary
  counts the listed and the left-out downloads; a pull two replicas served is one running download with the sum of their bytes and
  files, counted once; a failed download names the file it failed at.

### R-OPS-053 · A format declares what one download is
Priority: **P1** · Covers: quader-only

- Every format with the class `remote` declares its download unit in its descriptor (`formats.Descriptor.DownloadUnit`,
  [architecture.md](architecture.md) R-ARCH-008, contract version 15): `DownloadUnitFile` (each file a client fetches), `DownloadUnitVersion`
  (the files of one version one caller fetches at once) or `DownloadUnitImage` (an image one caller fetches by its name, OCI).
  `formats.Register` refuses a format with the class `remote` that declares none, a format without the class that declares one, and a
  value outside the list.
- The declarations are the table of R-OPS-049 "The unit per format"; a new format adds its row there and in the test below.

Acceptance criteria:

- Unit (`internal/formats`, `TestR_OPS_053_RegisterRefusesARemoteFormatThatDoesNotSayWhatADownloadIs`, milliseconds): the three refusals,
  and a remote format with a declaration registers.
- Unit (`internal/formats/all`, `TestR_OPS_053_EveryRemoteFormatDeclaresWhatOneDownloadIs`, milliseconds): every registered format's
  declaration is its row of the table.

## Metrics

### R-OPS-006 · Metrics endpoint
Priority: **MVP** · Covers: OPS-011, API-033

Every replica MUST expose `GET /metrics` on the operations listener in the
[Prometheus text format 0.0.4](https://prometheus.io/docs/instrumenting/exposition_formats/). When
the request's `Accept` header asks for `application/openmetrics-text`, it uses the
[OpenMetrics 1.0](https://openmetrics.io/) format, which carries exemplars (R-OPS-018).

- Each replica exposes only its own process. Prometheus scrapes every `web` and `worker` pod,
  through a ServiceMonitor rendered by the chart ([ha-and-helm.md](ha-and-helm.md) R-HA-045), never
  through the client Service or the Ingress. A `backup` pod exposes `/metrics` only while its run
  lasts ([backup-and-restore.md](backup-and-restore.md) R-BAK-014); every backup fact that alerts
  need is also a gauge on the replicas, read from PostgreSQL, because a finished Job cannot be
  scraped.
- **Role and pool of a series** (Q-OPS-13, Q-OPS-161). The process reports its role in
  `quader_build_info{role}`, one of `api`, `packages`, `worker`, `web` and `all`. Every other series gets `role` and, for the pools of
  [ha-and-helm.md](ha-and-helm.md) R-HA-062, `pool` as *target labels*: the chart's ServiceMonitor
  copies them from the pod's labels by relabeling. The process does not add them itself. On
  `quader_build_info` the exposed `role` and the target label collide; with `honor_labels: false`,
  the ServiceMonitor default, Prometheus keeps the target label and stores the exposed one as
  `exported_role` ([scrape configuration](https://prometheus.io/docs/prometheus/latest/configuration/configuration/#scrape_config)).
  Both carry the same value on chart-deployed pods.
- Metrics stay readable without PostgreSQL and without Valkey: a scrape touches neither
  (Q-OPS-18).
- `metrics.auth: none` (default) relies on the NetworkPolicy of INV-13 to keep the listener
  cluster-internal (H-41). `metrics.auth: static` requires `Authorization: Bearer <value>`, where the
  value is read from `metrics.bearer_token_file` and compared in constant time.
- Scraping deliberately does not use Quader tokens (TOK-014). Validating one needs PostgreSQL, and
  metrics must stay readable during exactly the database outage they are needed for.
- Metrics are not offered on the client listener.
- **On by default.** With the shipped defaults (`metrics.enabled: true`) every family of R-OPS-008
  is exposed, the database-pool families included; there is no second switch for database metrics.
  Only the per-query histograms are opt-in (`metrics.db_query_histograms`). With
  `metrics.enabled: false`, `/metrics` answers `404`.
- **Plain exposition.** Samples carry no timestamps, and the output contains no comment lines
  other than those of the format (`# HELP`, `# TYPE`, and in OpenMetrics `# UNIT` and `# EOF`).
- The default Go runtime and process collectors (`go_*`, `process_*`) are exposed unchanged. These
  are the only families without the `quader_` prefix.

```yaml
metrics:
  enabled: true                   # default (proposed)
  auth: none                      # default (proposed); none | static
  bearer_token_file: ""           # example /var/run/secrets/quader/metrics-token
```

**Acceptance criteria:**

- `curl -s http://127.0.0.1:8081/metrics | promtool check metrics` exits `0`. `promtool` is
  Prometheus' own linter.
- `curl -s -H 'Accept: application/openmetrics-text; version=1.0.0' http://127.0.0.1:8081/metrics | tail -1`
  prints `# EOF`.
- With `auth: static`, a scrape without the bearer value gets `401`. Scrapes keep succeeding while
  PostgreSQL is unreachable, and while Valkey is unreachable.
- In a Prometheus scraping through the chart's ServiceMonitor, `count by (role) (quader_build_info)`
  returns the replica count of each Deployment, and `quader_db_pool_connections` carries the target
  label `role` with the values `web` and `worker`.

### R-OPS-007 · Metric naming, labels and cardinality
Priority: **MVP** · Covers: OPS-012

Rules for every metric family, including families that format pages and other spec pages add:

- **Names** follow the [Prometheus naming practices](https://prometheus.io/docs/practices/naming/):
  - prefix `quader_`, then the subsystem;
  - base units in the name (`_seconds`, `_bytes`);
  - `_total` on counters;
  - format-specific families are named `quader_<format>_…`.
- **Types** match semantics. Counters are monotonic. Values read from PostgreSQL are gauges.
  Durations are histograms. A total never becomes a gauge and a median never becomes a counter.
- **Allowed labels.** These are the only labels permitted. Each has a bounded value set, defined by
  code or by configuration.

  | Label | Values |
  |---|---|
  | `listener` | `client`, `ops`; on the TLS families also `client:<endpoint>` and the links' `vuln-scanner-trivy`, `malware-scanner-clamav` and `scan` |
  | `endpoint` | Configured endpoint names and `default`, at most 17 ([endpoints.md](endpoints.md) R-EP-001, R-EP-009); bounded by configuration; only on client-listener series |
  | `certificate` | 0-based position of a pair in an endpoint's certificate set ([endpoints.md](endpoints.md) R-EP-004); bounded by configuration |
  | `handler` | Registered handler names (`npm.packument`, `nuget.push`, `files.get`, `api.repositories.list`, `unmatched`, …) |
  | `method` | Standard HTTP methods; anything else becomes `OTHER` |
  | `code` | HTTP status code, on counters |
  | `code_class` | `1xx` to `5xx`, on histograms |
  | `format` | Registered format names |
  | `class` | `local`, `remote`, `virtual` |
  | `repo` | Repository, as its qualified name `<projectKey>/<repoKey>` (`web/npm-all`); capped, see below. Format pages that write `repository` in a label set (for example [formats/nuget.md](formats/nuget.md) R-NUGET-028) mean this label (cross-page) |
  | `subscription` | Webhook subscription key; capped, see below |
  | `issuer` | Configured CI issuer names ([ci-federation.md](ci-federation.md) R-CI-002); bounded by configuration |
  | `connection` | Configured object-store connection ids, at most eight ([storage.md](storage.md) R-STOR-050); bounded by configuration |
  | `operation`, `kind`, `result`, `outcome`, `task`, `cache`, `state`, `status`, `direction`, `auth_method`, `query`, `name`, `reason`, `mode`, `family`, `label`, `source`, `check`, `action`, `trigger`, `via`, `limit` | Enumerations fixed in code; `action` takes the repository actions and capabilities of [authorization.md](authorization.md) (INV-9, R-AUTHZ-010) |
  | `area` | Change and signal areas registered in `internal/cluster/areas.go` ([architecture.md](architecture.md) R-ARCH-018) |
  | `db_pool` | `request`, `control`, `lease`; `backup` on backup pods ([architecture.md](architecture.md) R-ARCH-019) |
  | `command` | Valkey commands of the allowed command list ([architecture.md](architecture.md) R-ARCH-031) |
  | `mechanism` | Valkey uses of [architecture.md](architecture.md) R-ARCH-030 (`flight_lock`, `negative_cache`, `rate_limit`, `upstream_pace`, `change_message`, `signal`, `probe`, `bastion_signs` for the counters of what a Bastion takes, R-BAS-9350, and `bastion_state` for the Bastion's block list, timeouts, answers and sweep lease, R-BAS-034) |
  | `limiter` | Registered rate limiters ([architecture.md](architecture.md) R-ARCH-034); `limits` for the counters of [usage-and-limits.md](usage-and-limits.md) |
| `figure` | The figures of [usage-and-limits.md](usage-and-limits.md) R-LIM-004 by their API names, and `ceiling`; fixed in code |
  | `key_id` | Key IDs of the stored-secret key ring and key IDs that sealed values still reference ([architecture.md](architecture.md) R-ARCH-021); bounded by configuration |
  | `ecosystem`, `severity` | From M4b ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-024): the OSV ecosystem names of the formats with the vulnerability adapter (`npm`, `NuGet`), `""` for a source without ecosystems; the severity levels `critical`, `high`, `medium`, `low`, `none`, `unknown` |
  | `origin` | What caused a row of a remote repository's download queue ([remote-curation.md](remote-curation.md) R-CUR-011, R-CUR-019): `person`, `request`, `allow`, `bulk`, `probe`, `client`; fixed in code |
  | `bastion` | Bastion registration names ([bastion.md](bastion.md) R-BAS-004), bounded by `bastions.max_registrations`; the one principal name a label may carry ([storage.md](storage.md) Q-STOR-430) |
  | `tool` | The tools of the assistant's registry ([agent.md](agent.md) R-AGENT-010), and `unknown` for a name the registry does not hold; fixed in code |
  | `version`, `revision`, `goversion`, `role` | Only on `quader_build_info` |

  Target labels that the scraper attaches (`role`, `pool`, `namespace`, `pod`, Q-OPS-13) are
  outside this list: the process never emits them on other families.
- **Forbidden labels.** User names, principal or token IDs, IP addresses and host names, request
  paths, package names, versions, trace IDs and error messages MUST NOT appear as label values.
  Valkey and PostgreSQL addresses are therefore never labels; the registry and system information
  show them (R-OPS-003, R-OPS-004).
- **Repository cap** (Q-OPS-10). A family with a `repo` label gives at most
  `metrics.label_limits.repository` distinct repositories their own series per replica. Which repositories get one
  is decided from the repository snapshot ([architecture.md](architecture.md) R-ARCH-018), so every
  replica decides the same: repositories matching `metrics.repository_label_include` first, in the order of
  the selectors, then the other repositories in creation order (ascending repository ID). Every
  further repository is reported as `repo="_other"` on every replica. `repository_label_include` takes the selectors
  of an instance context of [authorization.md](authorization.md) R-AUTHZ-004 (`web/npm-*`, `*/nuget-*`, `@any-remote`);
  a bare key stops startup and names the entry. The selection follows the snapshot,
  so a deleted repository frees its place on every replica within the change-area bound. A repository that leaves the snapshot, deleted or renamed by a move, also takes its own series with it: the families with a
  `repo` label, gauges, counters and histograms alike, delete the series of its old name when the snapshot is rebuilt, so that no gauge
  keeps reporting a repository that no longer exists and no counter keeps a series of a name that is gone. A family that is
  keyed by the repository name and does not delete its series is a defect. A mirror pass that still runs for a moved repository
  records nothing more under its old name (Q-OPS-176). The same
  rule applies to `subscription`, in subscription creation order. Each overflow increments
  `quader_metrics_label_overflow_total{family,label}`. Requests reach replicas at random
  (INV-12), so a selection made per replica, for example by first observation, would give each
  replica a different set and make `sum by (repo)` across replicas wrong.
- **Budget.** With default settings, 500 repositories and 50 subscriptions, one replica SHOULD
  expose fewer than 25,000 series. The series a Prometheus server stores grow with the replica
  count; an installation that scales `web` far out lowers `metrics.label_limits.repository` or
  narrows `repository_label_include` (Q-OPS-10).
- **Values read from PostgreSQL** (Q-OPS-18). Inventory, queue, backup-run and registry gauges, and
  the CI gauges `quader_ci_tokens_active{issuer}` and `quader_ci_signing_keys_age_seconds{issuer}`
  ([ci-federation.md](ci-federation.md) R-CI-020), are
  read from PostgreSQL by every `web` and `worker` replica, so every replica reports the same value.
  Dashboards and alerts aggregate them with `max`, not `sum`, and their help text says so. A replica
  evaluates them in the background once per `metrics.db_gauge_interval`, on its request pool and
  with a deadline, and a scrape returns the last evaluated values without touching PostgreSQL.
  `quader_metrics_db_gauges_last_success_timestamp_seconds` tells their age. The database load of
  these gauges thus depends on the replica count and the interval, never on the scrape rate or on
  how many Prometheus servers scrape.
- **Absent, not zero.** A family that describes a subsystem a role does not run
  ([architecture.md](architecture.md) R-ARCH-001) is absent on that role: the client-listener
  families on `worker`; on `web`, the families that count this process's own job work
  (`quader_jobs_running`, `quader_jobs_completed_total`, `quader_jobs_duration_seconds`,
  `quader_lease_held`, `quader_lease_lost_total`, `quader_webhook_deliveries_total` and the two
  webhook duration histograms). Gauges read from PostgreSQL
  describe the installation, not the process, and both roles export them.

```yaml
metrics:
  label_limits:
    repository: 500               # default (proposed)
    subscription: 100             # default (proposed)
  repository_label_include: []    # default (proposed); example ["*/npm-*", "web/nuget-*"]
  db_query_histograms: false      # default (proposed); see R-OPS-008
  native_histograms: false        # default (proposed); also expose native histograms
  db_gauge_interval: 30s          # default (proposed); evaluation interval of gauges read from PostgreSQL (Q-OPS-18)
```

**Acceptance criteria:**

- A load test against 600 repositories, sent at random over three `web` replicas, yields on every
  replica the same 500 distinct `repo` values plus `_other` in `quader_repository_requests_total`,
  and a non-zero overflow counter.
- With a scrape every second for 5 minutes from two Prometheus servers, `pg_stat_statements` shows
  the gauge queries of each replica at most once per `metrics.db_gauge_interval`.
- `curl -s …/metrics | grep -c '^quader_'` stays below 25,000 in the reference load test.
- A unit test over the registry rejects any family with a label outside the allowed list.

### R-OPS-008 · Metrics catalog
Priority: **MVP** · Covers: OPS-012, OPS-013

Quader MUST expose the families below. Other spec pages MAY add families under R-OPS-007, and
SHOULD list them on their own pages.

HTTP duration histograms use the buckets 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
30, 60 and 300 s. The long tail exists because the duration includes body transfer.

<details>
<summary>Metric families</summary>

| Family | Type | Labels | Meaning |
|---|---|---|---|
| `quader_build_info` | gauge (=1) | `version`, `revision`, `goversion`, `role` | Build and process role (`web`, `worker`, `all`) of the running binary (Q-OPS-13) |
| `quader_ready` | gauge | — | 1 while `/readyz` answers `200`, degraded included (R-OPS-001) |
| `quader_http_requests_total` | counter | `listener`, `endpoint` (client listener), `handler`, `method`, `code` | Completed requests |
| `quader_http_request_duration_seconds` | histogram | `listener`, `endpoint` (client listener), `handler`, `method`, `code_class` | Time from first byte received to last byte sent |
| `quader_http_requests_in_flight` | gauge | `listener`, `endpoint` (client listener) | Requests in progress |
| `quader_http_requests_shed_total` | counter | `endpoint`, `reason` (`in_flight`, `memory_slots`, `work_share`, `heap`, `kernel`) | Requests step 4 of the chain answered `503 server_busy`: beyond the endpoint's `max_in_flight`, beyond the replica's memory slots, beyond the share of them one Bastion registration's catalogue reads may hold ([bastion.md](bastion.md#q-bas-37540--what-the-catalogue-reads-of-one-registration-hold-is-a-share-of-the-replicas-work-memory) Q-BAS-37540), while the heap gate was closed, or while the kernel gate was (Q-ARCH-500) ([architecture.md](architecture.md) R-ARCH-005, Q-ARCH-240) |
| `quader_http_memory_slots` | gauge | — | Downloads of a large object the replica's memory admits beside the bytes its caches hold now, in units of the request bytes (R-ARCH-005, Q-ARCH-328); `0` when no memory limit is known |
| `quader_http_memory_slots_in_use` | gauge | — | What admitted requests are charged now, in the same unit and rounded up; only present while the replica knows a memory limit (R-ARCH-005) |
| `quader_http_received_bytes_total` | counter | `handler` | Request body bytes |
| `quader_http_sent_bytes_total` | counter | `handler` | Response body bytes |
| `quader_http_transfers_cut_total` | counter | `direction` | Transfers cut at the shutdown deadline ([architecture.md](architecture.md) R-ARCH-024, Q-ARCH-18) |
| `quader_repository_requests_total` | counter | `repo`, `format`, `class`, `operation` (download, upload, metadata, delete, search), `outcome` (success, not_found, denied, error) | Package-protocol and raw-file operations per repository |
| `quader_repository_transferred_bytes_total` | counter | `repo`, `format`, `class`, `direction` (in, out) | Bytes per repository |
| `quader_remote_cache_lookups_total` | counter | `repo`, `kind` (metadata, artifact, query), `result` (hit, miss, stale, negative_hit, refused_hit: a refusal the replica remembers, R-REPO-040) | Pull-through cache outcomes (INV-11) |
| `quader_remote_upstream_requests_total` | counter | `repo`, `code` (status code or `error`) | Requests sent to an upstream |
| `quader_remote_upstream_request_duration_seconds` | histogram | `repo` | Upstream response time including body |
| `quader_remote_upstream_up` | gauge | `repo` | 1 while the upstream counts as reachable, 0 while it is treated as unreachable ([repositories-and-proxy.md](repositories-and-proxy.md)) |
| `quader_remote_staged_fills_continued_total`, `quader_remote_staged_fills_restarted_total` | counter | —; `reason` (`range_ignored`, `range_refused`, `changed`, `source_changed`, `too_old`) | Large fills that went on from the stage of a cut one, and stages dropped because the file could not be continued ([storage.md](storage.md) R-STOR-118) |
| `quader_remote_staged_fill_resumed_bytes_total` | counter | — | Bytes a continued fill did not fetch again |
| `quader_remote_staged_window_readers_total` | counter | `outcome` (`read`, `continued`, `stored`, `none`) | Requests for a large file that arrived, without its first client's: served by the window its fetch keeps in the spool for as long as the fetch ran; let go by it before the file was stored, after their first byte (`continued`) or before it (`stored`); and fills the spool had no room for a window for ([storage.md](storage.md) R-STOR-118) |
| `quader_remote_takeovers_total` | counter | `outcome` (`cut`, `finished`, `overdue`, `failed`) | Background fetches whose file a client asked for while it arrived, on the replica that ran them: cut at once; waited for and stored; waited for in vain (not done in time, or no longer moving) and then cut; waited for and ended without the file for another reason ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-078) |
| `quader_remote_takeover_discarded_bytes_total` | counter | — | Bytes those background fetches had received and that no stage kept |
| `quader_storage_fill_stage_bytes` | gauge | — | Bytes the stages of large fills hold in the object store, running and waiting, set after each collection run; aggregate with `max` |
| `quader_remote_secret_unresolved` | gauge | `repo` | 1 while the credential of a remote repository that is read from a file (a `secretRef`, a declared account) cannot be resolved on this replica, 0 once it can; set by the background check every 10 s, never part of readiness ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-033, Q-REPO-497) |
| `quader_remote_collapsed_requests_total` | counter | `repo` | Cache misses that waited for an in-flight fetch instead of fetching themselves, whether the fetch ran on this replica or on another one (INV-11) |
| `quader_remote_source_network_unavailable_total` | counter | `repo` | Fetches answered `502` `source_network_unavailable` because this replica has no interface address inside the remote's `sourceNetwork` prefix ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-024, R-REPO-047, Q-REPO-9); a non-zero rate on some replicas only means their pods sit outside the prefix |
| `quader_flight_lock_bypass_total` | counter | `reason` (`valkey_unavailable`, `wait_timeout`, `holder_long`, `draining`) | Fetches that went ahead without the cross-replica lock ([architecture.md](architecture.md) R-ARCH-033, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-026, R-REPO-047) |
| `quader_flight_lock_lost_total` | counter | — | Holds whose lock key was gone or taken when extended (R-ARCH-033) |
| `quader_shadow_checks_total` | counter | `repo` (the local repository), `outcome` (`no-exposure`, `clear`, `shadowing-approved`, `refused`, `undetermined-approved`, `unavailable`) | Shadowing checks on first publishes of a name; it counts checks, not names: a check repeated in a job or in a transaction that runs again counts again ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048) |
| `quader_blobstore_operations_total` | counter | `connection`, `operation` (put, get, head, delete, list, multipart), `outcome` | Object-storage calls; the code's name is storage.md's `quader_storage_s3_requests_total` (R-STOR-033) |
| `quader_blobstore_operation_duration_seconds` | histogram | `connection`, `operation` | Object-storage latency |
| `quader_blobstore_transferred_bytes_total` | counter | `connection`, `direction` | Bytes to and from object storage |
| `quader_storage_copies` | gauge | `connection`, `state` (`present`, `missing`, `corrupt`) | Copies per connection and state, from the storage summary ([storage.md](storage.md) R-STOR-052, R-STOR-060) |
| `quader_storage_copies_damaged_total` | counter | `connection`, `status` | Damaged copies detected (storage.md R-STOR-055, R-STOR-027) |
| `quader_storage_reads_fallen_over_total` | counter | `connection`, `reason` | Reads that left a copy for the next (R-STOR-055) |
| `quader_storage_reads_unavailable_total` | counter | `connection` | Reads no copy could serve, answered `503 content_unavailable`, on the connection of the last copy tried ([storage.md](storage.md) R-STOR-055, R-STOR-110; Q-OPS-471) |
| `quader_storage_writes_fallen_over_total` | counter | `connection`, `reason` | Writes of an upload the next writable connection took, by the connection that failed and the failure's code (`timeout`, `http_5xx`, `throttled`, …; [storage.md](storage.md) R-STOR-053, R-STOR-110; Q-OPS-471) |
| `quader_storage_uploads_unavailable_total` | counter | — | Uploads refused with `503` because fewer than `storage.replication.min_copies` copies were written ([storage.md](storage.md) R-STOR-053, R-STOR-110) |
| `quader_storage_reconcile_queue`, `quader_storage_reconcile_queue_oldest_seconds` | gauge | `connection` | The reconciliation's queue and its oldest row, from PostgreSQL (R-STOR-056) |
| `quader_storage_connection_filling` | gauge | `connection` | 1 while the connection is `filling`, from `storage_connections` (R-STOR-051, R-STOR-056); `QuaderStorageReplicationBacklog` leaves such a connection out ([ha-and-helm.md](ha-and-helm.md) Q-HA-393) |
| `quader_storage_connection_backlog_blobs`, `quader_storage_connection_backlog_bytes`, `quader_storage_connection_fill_ratio` | gauge | `connection` | From the storage summary (R-STOR-056) |
| `quader_storage_reconcile_copied_total`, `quader_storage_reconcile_copied_bytes_total` | counter | `connection`, `mode` (`server`, `stream`) | Copies the reconciliation made (R-STOR-056) |
| `quader_storage_reconcile_failures_total` | counter | `connection`, `reason` | Failed copies (R-STOR-056) |
| `quader_storage_scrub_copies_total` | counter | `connection`, `result` (`ok`, `corrupt`, `missing`, `error`) | Copies the scrub read (R-STOR-027) |
| `quader_storage_scrub_read_bytes_total` | counter | `connection` | Bytes the scrub read, its repairs' reads included |
| `quader_storage_scrub_repairs_total` | counter | `connection`, `outcome` (`repaired`, `failed`, `no_source`) | Damaged copies the scrub tried to replace from another connection ([storage.md](storage.md) R-STOR-027, Q-STOR-265) |
| `quader_storage_scrub_overdue_copies` | gauge | `connection` | Present copies whose last verification, or their write when never verified, lies more than their connection's `scrub_period` and one day back, from PostgreSQL on every replica that has the connection (R-STOR-027, Q-STOR-266) |
| `quader_storage_connection_detached` | gauge | `connection` | 1 while the connection is `detached` (R-STOR-051) |
| `quader_gc_copies_released_total` | counter | `connection` | Copies collection left to the orphan sweep of their connection (R-STOR-057) |
| `quader_blobstore_dedup_hits_total` | counter | — | Uploads whose content address already existed (INV-4) |
| `quader_spool_used_bytes`, `quader_spool_free_bytes` | gauge | `kind` on the first | Local temporary spool: the budget held on it by `kind`: `upload`, `fetch`, `window` (what readers of a staged file have before them), `other` (a scanner's files); the first three on `api`, `packages`, `worker` and the development roles (R-STOR-004), `other` for the images being scanned and the analyses of detections on `vuln-scanner-trivy` ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-036). The free space of the spool volume is read at the start, at every reservation and at every release ([ha-and-helm.md](ha-and-helm.md) R-HA-045 `QuaderSpoolNearlyFull`, grouped by the scrape's label `role`, which names the unit, Q-OPS-237; the sum over `kind` is the budget held, [Q-OPS-21280](#q-ops-21280--the-spools-used-bytes-say-what-holds-them-and-the-log-names-who)) |
| `quader_storage_blobs`, `quader_storage_blob_bytes`, `quader_storage_logical_bytes` | gauge | — | From the storage summary (R-OPS-023); same value on every replica |
| `quader_repository_files`, `quader_repository_bytes` | gauge | `repo`, `format`, `class` | From the storage summary |
| `quader_repositories` | gauge | `format`, `class` | Number of repositories |
| `quader_storage_summary_age_seconds` | gauge | — | Age of the cached storage summary |
| `quader_storage_quota_used_ratio` | gauge | — | The live blobs' plain bytes over the smallest `capacity` a connection without `drain` states, from PostgreSQL on every replica with the main pool against its own configuration; no series without a stated capacity ([storage.md](storage.md) R-STOR-029). The warning and the refusal level are percent of it |
| `quader_storage_blobs_damaged_total` | counter | `status` (`missing`, `corrupt`) | Damaged blobs detected by the scrub or by download verification ([storage.md](storage.md) R-STOR-013, R-STOR-027) |
| `quader_storage_blobs_damaged` | gauge | `status` (`missing`, `corrupt`) | Current number of damaged blobs, from the latest storage summary (R-OPS-023, [storage.md](storage.md) R-STOR-028); same value on every replica |
| `quader_gc_runs_total` | counter | `outcome` | Garbage-collection runs of the tasks `gc` and `gc-full` ([storage.md](storage.md) R-STOR-025) |
| `quader_gc_deleted_blobs_total`, `quader_gc_reclaimed_bytes_total` | counter | — | Garbage-collection effect |
| `quader_gc_candidates_kept_total` | counter | — | Candidates kept because the reference check found a reference ([storage.md](storage.md) R-STOR-024) |
| `quader_gc_deleting_rows` | gauge | — | Blob rows in state `deleting` (from PostgreSQL); a value that does not fall back to zero means interrupted deletions are not finishing (R-STOR-024) |
| `quader_gc_last_success_timestamp_seconds` | gauge | — | End of the last run of this replica that ended without error and was neither paused nor a dry run; no series until there was one ([ha-and-helm.md](ha-and-helm.md) R-HA-045 `QuaderGCStale`, with `max`) |
| `quader_deletions_paused_since_timestamp_seconds` | gauge | — | When the deletion pause was set ([ha-and-helm.md](ha-and-helm.md) R-HA-025), from PostgreSQL on every `web` and `worker` replica through the database gauge source; no series while deletions run, 0 for a pause whose time cannot be read ([backup-and-restore.md](backup-and-restore.md) Q-BAK-130; R-HA-045 `QuaderDeletionsPaused`, with `max`) |
| `quader_gc_candidates_held_total` | counter | — | Collection candidates kept by a backup's hold ([backup-and-restore.md](backup-and-restore.md) R-BAK-007) |
| `quader_secrets_sealed_values` | gauge | `key_id` | Sealed values per key ID over every sealed column (from PostgreSQL; [api-and-ui.md](api-and-ui.md) R-API-049); a non-zero value under a retired key ID means re-encryption has not finished |
| `quader_secrets_key_rings_compatible` | gauge | — | 1 while every live replica's ring holds every key ID that is active on any live replica or referenced by a sealed value, else 0 (from the replica registry, R-OPS-003; R-API-049) |
| `quader_db_pool_connections` | gauge | `db_pool`, `state` (acquired, idle, constructing) | Connection state per pool of this replica; `db_pool` is `request` and `control` on every replica and `lease` on `worker` ([architecture.md](architecture.md) R-ARCH-019). Summed by the target label `role`, it shows the connections each role holds (Q-OPS-13) |
| `quader_db_pool_max_connections` | gauge | `db_pool` | Pool size |
| `quader_db_pool_acquire_duration_seconds` | histogram | `db_pool` | Wait for a connection (pgxpool `AcquireTracer`, failed acquisitions included); for `control` it is the headroom of the readiness-critical loops (Q-HA-20). The bounds 0.1 s and 1 s of the alerts are bucket bounds |
| `quader_db_pool_empty_acquires_total` | counter | `db_pool` | Acquisitions that had to wait (pgxpool `EmptyAcquireCount`) |
| `quader_db_pool_canceled_acquires_total` | counter | `db_pool` | Acquisitions given up because the caller's deadline ended (pgxpool `CanceledAcquireCount`); the precursor of `503` `database_timeout` |
| `quader_db_pool_connections_opened_total` | counter | `db_pool` | New connections (pgxpool `NewConnsCount`); a jump after a failover or a credential rotation is a reconnect storm |
| `quader_db_retries_total` | counter | `kind` (`connection`, `shutdown`, `read_only`, `serialization`, `too_many_connections`) | Repeats of a transaction or read after a retryable error, one per repeat ([ha-and-helm.md](ha-and-helm.md) R-HA-009) |
| `quader_db_retries_exhausted_total` | counter | — | Writes that lost all three repeats against other changes and answered `503 unavailable` ([architecture.md](architecture.md) R-ARCH-019) |
| `quader_db_pool_resets_total`, `quader_db_commit_unknown_total` | counter | — | Pool resets and commits with unknown outcome (R-HA-009) |
| `quader_db_slow_queries_total` | counter | `query` (name of the query in code) | Statements slower than `metrics.slow_query_threshold` on any pool of the replica, a failed one included, timed from the start of the statement until its result is closed (a streamed cursor counts while it is read); `0` counts none. A statement written inline in code is `unnamed`, pgx's own transaction statements are `begin`, `commit` and `rollback`, a pipeline's batch `pipeline`; `COPY` bypasses the tracer (Q-OPS-188) |
| `quader_db_query_duration_seconds` | histogram | `query` | Only with `metrics.db_query_histograms: true`, which registers the family; buckets 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10 and 30 s (Q-OPS-188) |
| `quader_jobs_queued` | gauge | `kind` | Queued jobs (from PostgreSQL) |
| `quader_jobs_oldest_queued_age_seconds` | gauge | `kind` | Age of the oldest queued job that is due (`run_at` has passed; a back-off or delayed start is not waiting); the primary alerting signal for a stuck queue. Read from PostgreSQL by `web` replicas too, so it keeps reporting while no `worker` runs |
| `quader_jobs_running` | gauge | `kind` | Jobs this replica executes (`worker`) |
| `quader_jobs_slots` | gauge | `queue` | The jobs of the queue this replica may run at once: the number an administrator chose for a long queue, at most the replica's maximum, else the configured count (`worker`; [Q-OPS-507](#q-ops-507--the-slots-in-force-and-the-busy-ones-are-gauges-per-queue-and-a-replicas-bytes-are-the-counter-there-is)) |
| `quader_jobs_slots_busy` | gauge | `queue` | The jobs of the queue this replica runs; above `quader_jobs_slots` while the runs of a lowered number finish (`worker`) |
| `quader_jobs_completed_total` | counter | `kind`, `outcome` (succeeded, failed, retried, waited, cancelled, released) | Job executions; `released` counts jobs handed back at shutdown, `waited` those that wait for the object store, both without counting the attempt (R-ARCH-016) |
| `quader_jobs_duration_seconds` | histogram | `kind` | Job execution time |
| `quader_task_last_success_timestamp_seconds` | gauge | `task` | Last successful run of a scheduled task (R-OPS-019) |
| `quader_lease_held` | gauge | `name` | 1 on the `worker` replica that holds a singleton lease (INV-12) |
| `quader_lease_lost_total` | counter | `task` | Leases lost while held ([ha-and-helm.md](ha-and-helm.md) R-HA-006) |
| `quader_health_check_passing` | gauge | `name` (check name) | 1 while the check passes, gating or reported (R-OPS-001); `valkey` and `objectStore` at 0 mean degraded, not unready, and so do `vulnScannerGrype`, `vulnScannerTrivy` and `malwareScannerClamav` where they are reported |
| `quader_cluster_poll_last_success_timestamp_seconds` | gauge | — | End of the last successful change-log poll; the `invalidation` check compares its age with `cluster.epoch_max_staleness` ([architecture.md](architecture.md) R-ARCH-018) |
| `quader_cluster_applied_epoch` | gauge | `area` | The epoch of the change area up to which the replica's change-log poll applied every change, 0 before the first poll; a replica whose value stays below the database's `cluster_epoch` of the area has not applied a change yet ([architecture.md](architecture.md) R-ARCH-018, [ha-and-helm.md](ha-and-helm.md#q-ha-570--a-replica-reports-the-applied-epoch-of-every-change-area) Q-HA-570) |
| `quader_cluster_changes_applied_total` | counter | `area`, `source` (`poll`, `message`) | Changes applied from the change log, and early evictions from Valkey messages; a `message` count near the `poll` count shows the fast path working |
| `quader_cluster_signals_published_total`, `quader_cluster_signals_dropped_total` | counter | `area` | Signals sent to Valkey after the coalescer, and signals dropped while Valkey is unavailable (R-ARCH-018) |
| `quader_cache_requests_total` | counter | `cache`, `result` (hit, miss) | In-process caches ([architecture.md](architecture.md)) |
| `quader_cache_entries` | gauge | `cache` | Entries per in-process cache |
| `quader_cache_flushes_total` | counter | `cache`, `reason` (`change`, `change_log_gap`, `unknown_payload`, `epoch_regressed`, `admin`, `size`) | Cache flushes: a change-area entry, a gap in the change log, a payload version this binary does not know, an epoch that went backwards after a failover or restore (R-ARCH-018, [ha-and-helm.md](ha-and-helm.md) R-HA-004), the cache flush of R-OPS-047, the size bound |
| `quader_valkey_available` | gauge | — | 1 while the `valkey` check passes on this replica ([ha-and-helm.md](ha-and-helm.md) R-HA-057, R-OPS-045) |
| `quader_valkey_circuit_open` | gauge | — | 1 while this replica's Valkey circuit is open (R-HA-057) |
| `quader_valkey_sentinels_reachable` | gauge | — | Sentinels that answered this replica's last query (R-HA-057) |
| `quader_valkey_primary_changes_total` | counter | — | Primary changes this replica's client followed: failovers seen (R-HA-057) |
| `quader_valkey_pubsub_subscribed` | gauge | — | 1 while the Pub/Sub connection is subscribed on the current primary (R-OPS-045) |
| `quader_valkey_primary_views` | gauge | — | Distinct non-null `valkey.primary` values over the live replicas of the registry (from PostgreSQL, R-OPS-003; live is `system.heartbeat_stale_after`); above 1 for longer than a reconciliation means replicas write to different primaries (R-OPS-045) |
| `quader_valkey_command_duration_seconds` | histogram | `command` | Round trip of a Valkey command or pipeline ([architecture.md](architecture.md) R-ARCH-031) |
| `quader_valkey_errors_total` | counter | `kind` (`timeout`, `connection`, `readonly`, `auth`, `tls`, `oom`, `no_primary`) | Failed Valkey calls (R-HA-057); `no_primary` counts Sentinel queries that named no primary for `valkey.sentinel.primary_name` (cross-page to R-HA-057) |
| `quader_valkey_degraded_total` | counter | `mechanism` | Calls that ran their fallback instead of Valkey (R-ARCH-031) |
| `quader_valkey_cache_lookups_total` | counter | `cache` (`negative`), `result` (`hit`, `miss`, `rejected`, `unavailable`) | Lookups in Valkey after an L1 miss; `rejected` counts entries that were malformed (the store deletes them) and entries that reader validation refused (such an entry is counted as `hit` first: the store cannot know the reader's window) ([architecture.md](architecture.md) R-ARCH-030). The L1 is counted in `quader_cache_requests_total{cache="negative_l1"}` (R-OPS-045) |
| `quader_ratelimit_decisions_total` | counter | `limiter`, `mode` (`cluster`, `fallback`, `replica`), `outcome` (`admitted`, `refused`) | Rate-limit checks of the limiter of [architecture.md](architecture.md) R-ARCH-034 |
| `quader_ratelimit_fallback` | gauge | `limiter` | 1 while a cluster-scoped limiter answers from per-replica shares (R-ARCH-034) |
| `quader_ratelimit_valkey_failures_total` | counter | `limiter` | Calls of a cluster-scoped limiter to Valkey that were made and failed (a take, a read, a count, an estimate, a give-back), each of which held its request for at most `valkey.command_timeout` before the replica's share decided (R-ARCH-031, R-ARCH-034); a check made while the circuit is open does not call Valkey and is not counted. The take a class of R-API-016 shares with the download limits' windows on a protocol path is the limits engine's call and is not counted here |
| `quader_auth_attempts_total` | counter | `method` (`bearer`, `basic`, `nuget_apikey`, `galaxy_token`, `bare_token`, `grant`, `session`, `client_certificate`, `link`, `oidc`, `breakglass`; empty for a request of the scan listener without a credential), `outcome` (`success`, `failure`), `reason` (empty for a success; for a failure why, such as `invalid`, `expired`, `revoked`, `unknown`, `malformed`, `throttled`, `csrf`, `invalid_credentials`, `security_key_required`) | Authentication outcomes; `method="breakglass",outcome="success"` is a sign-in of the local administrator, which `QuaderLocalAdministratorSignedIn` reports ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-048), and a replica with the account enabled creates that series at 0 at its start |
| `quader_auth_cache_bypassed_total` | counter | `reason` (`changes_stale`) | Credential lookups sent to PostgreSQL instead of the in-process caches because the replica's last change-log poll is older than `auth.revocation_bound` ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-023); a rate without a database incident means a replica's poll lags |
| `quader_auth_throttle_exempt_total` | counter | `via` (`cache`, `marker`) | Requests of recently validated credentials exempted from the credential-failure throttle, by the replica's own cache or by a Valkey exemption marker ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-038); a marker only lets a credential be validated, never authenticates it |
| `quader_auth_security_key_counter_stalled_total` | counter | — | Sign-ins of the local administrator whose security key reported a signature counter that did not grow; `QuaderSecurityKeyCounterStalled` reports them ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-048) |
| `quader_bastion_sign_open` | gauge | `bastion`, `reason` (`forbidden_call`, `token_elsewhere`, `no_handshake`, `switched_off`, `over_limits`, `over_throughput`, `checks_refused`, `address`, `names_walked`, `credentials_tried`), `kind` (`certain`, `likely`, `through`) | 1 while a sign on a Bastion's registration is open ([bastion.md](bastion.md) R-BAS-9350), from PostgreSQL; the same value on every replica, no series for a closed sign |
| `quader_auth_lastused_flush_failures_total` | counter | — | Flushes of the token last-used buffer that failed; the batch is dropped and the next use records the token again ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-031, Q-AUTH-178) |
| `quader_auth_cli_logins_total` | counter | `kind` (`npm`, `device`), `outcome` (`started`, `approved`, `denied`, `issued`) | Command-line logins by step ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-034, R-AUTH-036); `issued` counts the tokens the clients collected |
| `quader_auth_cli_poll_refused_total` | counter | — | Polls of npm's web login refused by the address binding (R-AUTH-034): how often the network defeats the binding |
| `quader_scim_requests_total` | counter | `resource` (`User`, `Group`, `discovery`), `operation` (`list`, `get`, `create`, `replace`, `patch`, `delete`), `status` (the answered HTTP status) | The identity provider's SCIM requests ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-039); a run of `401` or `403` is a provider with a wrong or revoked token, a run of `409` a provider whose names collide with Quader's |
| `quader_auth_session_touch_failures_total` | counter | — | Session `last_seen_at` writes that failed; they never fail the request ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-010, R-AUTH-041) |
| `quader_auth_ratelimited_total` | counter | `limit` (`credential_failures`, `flow_starts`, `flow_callbacks`, `device_code_failures`, `break_glass_lockout`, `break_glass_verifications`, `pending_flows`) | Authentication requests refused by one of the limits of [identity-and-authentication.md](identity-and-authentication.md) (R-AUTH-014, R-AUTH-038) |
| `quader_authz_decisions_total` | counter | `outcome` (allow, deny), `reason` (the reason codes of [authorization.md](authorization.md) R-AUTHZ-029), `action` | Authorization decisions (INV-9); every answer counts, also those whose audit event is deduplicated |
| `quader_authz_epoch` | gauge | — | `authz` epoch of the grant index this replica has installed ([authorization.md](authorization.md) R-AUTHZ-028); it never decreases on a replica |
| `quader_authz_index_staleness_seconds` | gauge | — | Time since the installed grant index was last confirmed by a change-log poll or its own build (R-AUTHZ-028); it never grows because Valkey is unavailable |
| `quader_authz_index_rebuilds_total` | counter | `trigger` (`startup`, `poll`, `message`, `flush`, `safety`, `min_epoch`) | Grant-index builds and why they ran (R-AUTHZ-028, R-AUTHZ-032); forged Valkey messages do not raise `message` |
| `quader_authz_stale_waits_total` | counter | `outcome` (`decided`, `refused`) | Decisions that waited for a fresh grant index, and those that ended `503` `authz_stale` (R-AUTHZ-028) |
| `quader_authz_min_epoch_total` | counter | `outcome` (`current`, `waited`, `unknown`, `timeout`) | Requests that named a minimum `authz` epoch, by how they were served ([authorization.md](authorization.md) R-AUTHZ-032) |
| `quader_audit_events_total` | counter | `kind` (category), `outcome` | Audit events recorded |
| `quader_audit_events_dropped_total` | counter | `reason` (`buffer_full`, `refused`, `shutdown`), every series from the first scrape | Access events that never reached the audit table and are in the log stream only (R-OPS-015, `QuaderAuditEventsDropped`) |
| `quader_webhook_deliveries_total` | counter | `subscription`, `outcome` (succeeded, failed, retrying, abandoned) | Delivery attempts, on `worker` replicas |
| `quader_webhook_delivery_duration_seconds` | histogram | — | Receiver response time |
| `quader_webhook_render_duration_seconds` | histogram | — | Time to prepare a request (template, signing) |
| `quader_webhook_pending_deliveries` | gauge | — | Deliveries waiting or retrying (from PostgreSQL) |
| `quader_events_undispatched` | gauge | — | Outbox rows not yet dispatched (R-OPS-035) |
| `quader_tracing_spans_dropped_total` | counter | — | Spans lost to a full export queue |
| `quader_outbound_requests_total` | counter | `kind` (purpose), `code` | Requests sent to other systems, by purpose and result code (Q-OPS-26) |
| `quader_outbound_egress_denied_total` | counter | `kind` (purpose) | Connections refused by the egress address policy ([security/egress.md](../security/egress.md)) |
| `quader_tls_certificate_expiry_timestamp_seconds` | gauge | `kind` (`listener`, `client` for the pair a process presents on a link between Quader's pods, `database`, `valkey`, `objectstore`, `outbound`), `listener` (`client`, `client:<endpoint>`, `ops`; on a link, at both of its ends, the unit or listener it reaches: `vuln-scanner-trivy`, `malware-scanner-clamav` or `scan`, [architecture.md](architecture.md) R-ARCH-038, [ha-and-helm.md](ha-and-helm.md#q-ha-373--every-name-an-operator-or-an-auditor-reads-of-a-scanner-unit-carries-its-tool) Q-HA-373; empty for another outgoing connection), `name` (the configured file) | notAfter of the served leaf of a pair, or the earliest of a CA bundle ([security/transport-encryption.md](../security/transport-encryption.md)) |
| `quader_client_certificate_expiry_timestamp_seconds` | gauge | `name` (the client certificate's name) | notAfter of the leaf of a named client certificate for upstreams; a deleted certificate's series goes ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-034); the chart's `QuaderClientCertificateExpiring` reads it ([Q-OPS-485](#q-ops-485--one-alert-warns-of-a-client-certificate-14-days-before-its-end-and-after-it)) |
| `quader_upstream_keys_expiry_timestamp_seconds` | gauge | `format`, `repo` | When the last valid upstream key of a remote ends. No series for a remote with a key without an end. The chart's `QuaderUpstreamKeysExpiring` reads it ([formats/debian.md](formats/debian.md) Q-DEB-76180) |
| `quader_tls_reloads_total` | counter | `kind`, `listener`, `name` | Changed TLS material that loaded and replaced the previous one; the first load is not counted |
| `quader_tls_reload_errors_total` | counter | `kind`, `listener`, `name` | TLS material that did not load; counted once per distinct content, exported at 0 from the start |
| `quader_tls_revocation_list_next_update_timestamp_seconds` | gauge | `kind`, `listener`, `name` | The earliest next update of the revocation lists in a listener's `client_crl_file`; no series while none states one ([architecture.md](architecture.md) R-ARCH-035); the chart's `QuaderTLSRevocationListStale` reads it |
| `quader_tls_client_certificates_refused_total` | counter | `listener`, `reason` (`none`, `expired`, `unknown_ca`, `usage`, `invalid`, `name`, `revoked`, `revocation_list`) | Handshakes refused for their client certificate, on every listener that asks for one; exported at 0 from the start ([Q-ARCH-10763](architecture.md#q-arch-10763--the-reason-of-a-refused-handshake-is-read-from-the-servers-own-line)) |
| `quader_endpoint_listener_up` | gauge | `endpoint` | 1 while this replica's listener of the endpoint accepts connections ([endpoints.md](endpoints.md) R-EP-009) |
| `quader_endpoint_misdirected_total` | counter | `endpoint` | `421` answers of the host check |
| `quader_endpoint_forwarded_host_ignored_total` | counter | `endpoint` | Forwarded hosts outside the endpoint's host set |
| `quader_outbound_request_duration_seconds` | histogram | `kind` (purpose) | Time of an outbound request including the body, by purpose |
| `quader_outbound_egress_denied_total` | counter | `kind` (purpose) | Connections refused by the egress address policy, by purpose |
| `quader_metrics_label_overflow_total` | counter | `family`, `label` | Values folded into `_other` |
| `quader_metrics_db_gauges_last_success_timestamp_seconds` | gauge | — | End of the last successful evaluation of the gauges read from PostgreSQL (Q-OPS-18) |
| `quader_maintenance_mode` | gauge | `mode` | 1 for the current mode (R-OPS-024) |
| `quader_backup_last_success_timestamp_seconds`, `quader_backup_last_failure_timestamp_seconds`, `quader_backup_expected_interval_seconds`, `quader_backup_last_duration_seconds`, `quader_backup_last_database_bytes`, `quader_backup_last_blob_bytes`, `quader_backup_last_copied_bytes`, `quader_backup_running_seconds`, `quader_backup_pinned_blobs`, `quader_backup_snapshot_open_seconds`, `quader_backup_source_blobs_damaged`, `quader_backup_last_verify_timestamp_seconds`, `quader_backup_last_verify_findings`, `quader_backup_verified_snapshot_timestamp_seconds`, `quader_backup_verify_expected_interval_seconds` | gauge | — | Backup runs and verifications, read from `backup_run` and `backup_verification` by every `web` and `worker` replica under the rule of R-OPS-007; [backup-and-restore.md](backup-and-restore.md) R-BAK-014 and Q-BAK-85 own their semantics. `quader_backup_expected_interval_seconds` is `backup.expected_interval` from the replica's configuration, the threshold source of `QuaderBackupStale`, `quader_backup_verify_expected_interval_seconds` is `backup.verify_expected_interval`, that of `QuaderBackupVerifyStale` |
| `quader_backup_running` | gauge | `operation` (`create`, `delete`), `state` | 1 for the operation and state of the active run with a valid lease, if any (R-BAK-014) |
| `quader_backup_gc_hold` | gauge | `mode` (`all`, `pinned`) | 1 while a valid garbage-collection hold of that kind exists (R-BAK-007, R-BAK-014) |
| `quader_backup_check_ok` | gauge | `check`, `connection` | Result of the platform backup checks, the bucket checks per connection (empty for the others) ([ha-and-helm.md](ha-and-helm.md) R-HA-023), written by the `backup-check` task |
| `quader_revocation_journal_pending` | gauge | `connection` | Revocation-journal backlog per connection without drain ([ha-and-helm.md](ha-and-helm.md) R-HA-054, [storage.md](storage.md) R-STOR-059) |
| `quader_revocation_journal_quarantined_total` | counter | — | Outbox rows that could not be encoded and were set aside in `system_state.journal_quarantined`; any increase means a change is missing from the journal (R-HA-054, `QuaderRevocationJournalQuarantined`) |
| `quader_oci_sweep_blobs_removed_total` | counter | — | Blob items removed by the task `oci-sweep` ([formats/oci.md](formats/oci.md) R-OCI-019, R-OCI-034, Q-OCI-71); exported by the `worker` replicas |
| `quader_oci_sweep_manifests_removed_total` | counter | — | Manifests no tag reached for the untagged-manifest retention, removed by the task `oci-sweep` with their cascade ([formats/oci.md](formats/oci.md) R-OCI-018); exported by the `worker` replicas |
| `quader_ollama_sweep_blobs_removed_total` | counter | — | Files of an Ollama model name that no manifest named, removed by the task `ollama-sweep` ([formats/ollama.md](formats/ollama.md) R-OLL-020); exported by the `worker` replicas |
| `quader_maven_sweep_builds_removed_total` | counter | — | Superseded snapshot builds removed with their files by the task `maven-sweep` ([formats/maven.md](formats/maven.md) R-MVN-009); exported by the `worker` replicas |
| `quader_conan_sweep_uploads_removed_total` | counter | — | Unfinished uploads moved to the trash can by the task `conan-sweep` ([formats/conan.md](formats/conan.md) R-CONAN-014); exported by the `worker` replicas |
| `quader_remote_cache_files_removed_total` | counter | — | Cached files of remote repositories removed by the task `remote-cache-cleanup` after their repository's unused period ([storage.md](storage.md) R-STOR-045); exported by the `worker` replicas |
| `quader_nuget_push_replayed_total` | counter | `repo` | Pushes of the identical bytes of a stored NuGet version, answered as accepted without a new event ([formats/nuget.md](formats/nuget.md) R-NUGET-006, R-NUGET-028, Q-NUGET-6; that page's label `repository` is `repo` here) |
| `quader_nuget_remote_unparseable_packages_total` | counter | `repo` | Packages a NuGet remote repository cached that could not be read as a NuGet package and were served without NuGet rows ([formats/nuget.md](formats/nuget.md) R-NUGET-015, R-NUGET-028, Q-NUGET-53; that page's label `repository` is `repo` here) |
| `quader_nuget_search_withheld_total` | counter | `repo` | Searches a NuGet remote repository answered from its cache because a name of the query is protected by an exclude pattern, a claim or a pin rule ([formats/nuget.md](formats/nuget.md) R-NUGET-016, R-NUGET-028, Q-NUGET-80; that page's label `repository` is `repo` here) |
| `quader_nuget_search_forward_failures_total` | counter | `repo` | Forwarded searches of a NuGet remote repository that failed upstream (a failure, an open circuit, no search resource, an answer that is no search document) and were answered from the cache ([formats/nuget.md](formats/nuget.md) R-NUGET-016, R-NUGET-028, Q-NUGET-79; that page's label `repository` is `repo` here) |
| `quader_nuget_symbol_index_lag_seconds` (P1) | gauge | — | Age of the oldest symbol package not yet indexed (R-NUGET-021, R-NUGET-028) |
| `quader_nuget_symbol_index_failures_total` (P1) | counter | `repo`, `reason` | Symbol packages whose indexing ended with an error (R-NUGET-021, R-NUGET-028) |
| `quader_composer_remote_entries_left_out_total` | counter | `repo`, `reason` (`name`, `version`, `stability`, `no_dist`, `dist_type`, `dist_url`) | Entries of upstream documents a Composer remote repository left out of what it serves, counted at each fill of a document: versions Composer cannot install through Quader ([formats/composer.md](formats/composer.md) R-COMPOSER-015, H-4220) |
| `quader_vuln_source_last_success_timestamp_seconds` (M4b) | gauge | `source`, `ecosystem` | Last sync run of the advisory source that ended changed or unchanged; read from PostgreSQL ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-024) |
| `quader_vuln_source_records` (M4b) | gauge | `source`, `ecosystem` | Stored advisory records; read from PostgreSQL (R-VULN-024) |
| `quader_vuln_source_consecutive_failures` (M4b) | gauge | `source`, `ecosystem` | Consecutive failed sync runs (`vuln_source_state.failures`); read from PostgreSQL (R-VULN-024) |
| `quader_vuln_sync_runs_total` (M4b) | counter | `source`, `ecosystem`, `kind` (`full`, `incremental`), `outcome` (`changed`, `unchanged`, `failed`, `cancelled`) | Advisory sync runs (R-VULN-004, Q-VULN-80). A run whose worker was cut off and that ran again can count twice; `quader_vuln_source_consecutive_failures` is exact. |
| `quader_vuln_sync_records_total` (M4b) | counter | `source`, `ecosystem`, `result` (`written`, `skipped`, `rejected`, `deleted`) | Advisory records per sync result (R-VULN-004) |
| `quader_vuln_unevaluable_ranges_total` (M4b) | counter | `ecosystem` | Advisory ranges the format's version order cannot evaluate (R-VULN-009) |
| `quader_vuln_evaluations_total` (M4b) | counter | `trigger` (`publish`, `fill`, `miss`, `advisory`, `full`, `rescan`) | Evaluations of stored versions (R-VULN-011) |
| `quader_vuln_evaluation_duration_seconds` (M4b) | histogram | `trigger` | Duration of an evaluation (R-VULN-011) |
| `quader_vuln_findings` (M4b) | gauge | `severity`, `status`, `kind` | Findings; read from PostgreSQL (R-VULN-012) |
| `quader_vuln_downloads_blocked_total` (M4b) | counter | `format`, `reason` (`malicious`, `triage`, `missing_data`), `mode` (`enforce`, `report`) | Downloads refused, or counted only in report mode (R-VULN-015) |
| `quader_vuln_audit_requests_total` (M4b) | counter | `format`, `mode`, `outcome` | Client audits answered (R-VULN-017, R-VULN-018, formats/composer.md R-COMPOSER-021) |
| `quader_vuln_claimed_name_matches` (M4b) | gauge | `ecosystem`, `kind` | Public advisories for claimed names; read from PostgreSQL (R-VULN-010) |
| `quader_mirror_passes_total` (6b) | counter | `repo`, `kind` (`full`, `incremental`), `outcome` (`complete`, `partial`, `bound_reached`, `offline`, `stopped`, `failed`, `deferred`) | Pass attempts of mirrored remotes by how they ended ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-057); exported by the process that runs the pass |
| `quader_mirror_items_total` (6b) | counter | `repo`, `result` (`stored`, `present`, `bounded`, `failed`, `preempted`, `refused`) | Artifacts of the passes' plans (R-REPO-057) |
| `quader_mirror_bytes_total` (6b) | counter | `repo` | Bytes the passes stored (R-REPO-057) |
| `quader_mirror_rate_limited_total` (6b) | counter | `repo`, `reason` (`too_many_requests`, `slow_down`, `retry_after`, `quota_header`) | Rate-limit answers to the passes (R-REPO-054) |
| `quader_mirror_rate_limit_wait_seconds_total` (6b) | counter | `repo` | Seconds the passes waited for rate limits, the waits before a limit is reached included (R-REPO-054) |
| `quader_mirror_concurrency` (6b) | gauge | `repo` | The running pass's window in the process that runs it (R-REPO-054) |
| `quader_mirror_preempted_total` (6b) | counter | `repo` | Background fetches pre-empted by clients (R-REPO-055) |
| `quader_mirror_first_item_seconds` | gauge | `repo` | Seconds from the start of a pass to its first stored artifact (R-REPO-057) |
| `quader_mirror_pending_packages` (6b) | gauge | `repo` | Pending names of the pass in progress; read from PostgreSQL (R-REPO-057) |
| `quader_mirror_last_complete_pass_timestamp_seconds` (6b) | gauge | `repo` | End of the last complete pass; read from PostgreSQL (R-REPO-057) |
| `quader_mirror_interval_seconds` (6b) | gauge | `repo` | The configured `remote.mirror.intervalSeconds`; read from the repository snapshot (R-REPO-057) |
| `quader_mirror_consecutive_failures` (6b) | gauge | `repo` | Failed pass attempts in a row; read from PostgreSQL; none for a paused mirror (R-REPO-057, Q-OPS-171) |
| `quader_mirror_next_pass_timestamp_seconds` (6b) | gauge | `repo` | When the mirror next acts (a due pass, or the last write of the pass in progress); read from PostgreSQL; none for a paused mirror (R-REPO-057, Q-OPS-171) |
| `quader_remote_downloads_total` | counter | `repo`, `origin`, `outcome` (the ends of the queue's runs `completed`, `bounded`, `refused`, `skipped`, `failed`, `cancelled`; the decisions on probes, origin `probe`: `started`, `off`, `stored`, `local`, `not_admitted`, `active`, `queue_full`, `limited`, `busy`, `failed`) | The ends of the download queue's rows and the decisions on probes ([remote-curation.md](remote-curation.md) R-CUR-013, R-CUR-019) |
| `quader_remote_downloads` | gauge | `repo`, `state` | Rows of the download queues by state, set by the task `remote-downloads-dispatch` every minute on the worker that runs it (R-CUR-019) |
| `quader_remote_download_failures_total` | counter | `repo`, `class` | Failed attempts of the download queue's rows by failure class (R-CUR-011, R-CUR-019) |
| `quader_remote_delivery_requests_open` | gauge | `repo` | Open entries of the delivery requests, set by the task `remote-downloads-dispatch` every minute on the worker that runs it; a repository without one has no series ([remote-curation.md](remote-curation.md) R-CUR-015, R-CUR-019, Q-CUR-271) |
| `quader_remote_upstream_downloads_running` | gauge | — | Downloads from upstreams that run on the replica now, each the unit a person asked for (an image, a version's package, a queue row's run; R-OPS-049, R-OPS-050) |
| `quader_remote_upstream_downloads_total` | counter | `repo`, `outcome` (`completed`, `failed`, `cancelled`) | Downloads from upstreams the replica ended, units as above (R-OPS-049); `interrupted` is recorded by the sweep of another replica and not counted |
| `quader_remote_upstream_download_bytes_total` | counter | `repo` | Bytes read from the upstreams' artifact bodies, also those of downloads that failed (R-OPS-049) |
| `quader_upstream_downloads_publish_failures_total` | counter | — | Publications of the running and finished downloads that failed (R-OPS-050, R-OPS-051) |

</details>

**Acceptance criteria:**

- After a cold `npm install express --registry https://quader.example.com/api/npm/web/npm-all/`,
  `quader_remote_cache_lookups_total{repo="web/npm-remote",kind="artifact",result="miss"}` is greater
  than zero.
- After `npm cache clean --force` and a second install in a fresh directory, the `result="hit"`
  series of the same family grows instead.
- `quader_jobs_oldest_queued_age_seconds` rises on the `web` replicas when the `worker` Deployment is
  scaled to 0 and a task is triggered.
- With Valkey stopped, `quader_valkey_available` is 0, `quader_ratelimit_fallback` is 1 for every
  cluster-scoped limiter and `quader_valkey_degraded_total` grows on every replica, while
  `quader_ready` stays 1.
- A unit test over the registry fails on a family of this table that a role exports although the
  role does not run the subsystem (R-OPS-007, "absent, not zero").

### R-OPS-045 · Valkey and coordination observability
Priority: **MVP** · Covers: quader-only

Valkey is part of every production topology (INV-12), and its outage must be visible although it
never makes a replica unready. [ha-and-helm.md](ha-and-helm.md) R-HA-057 owns the degraded-mode
contract and [architecture.md](architecture.md) R-ARCH-031 the client; this requirement fixes what
an operator sees of them. The families are in R-OPS-008.

| Question | Signal |
|---|---|
| Can this replica use Valkey? | `quader_valkey_available`, `quader_valkey_circuit_open`, the `valkey` check (R-OPS-001) |
| How fast is it? | `quader_valkey_command_duration_seconds{command}`, with the buckets 0.0005, 0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25 and 0.5 s, because no call waits longer than `valkey.command_timeout` (500 ms by default) |
| What fails? | `quader_valkey_errors_total{kind}` |
| Which failovers did it follow? | `quader_valkey_primary_changes_total`; the registry's `valkey.primary` and `quader_valkey_primary_views` (R-OPS-003) |
| Is the fast path of the change log up? | `quader_valkey_pubsub_subscribed`, `quader_cluster_changes_applied_total{source="message"}` |
| What does the degradation cost? | `quader_valkey_degraded_total{mechanism}`, `quader_flight_lock_bypass_total`, `quader_ratelimit_fallback`, `quader_cluster_signals_dropped_total`, and the upstream request rate in `quader_remote_upstream_requests_total` |
| Does the shared negative cache pay off? | `quader_valkey_cache_lookups_total{cache="negative"}` |
| Can the Sentinels still fail over? | `quader_valkey_sentinels_reachable` |

- **Hit ratio.**
  `sum(rate(quader_valkey_cache_lookups_total{cache="negative",result="hit"}[5m])) / sum(rate(quader_valkey_cache_lookups_total{cache="negative",result=~"hit|miss"}[5m]))`
  is the share of L1 misses that Valkey answered. `rejected` counts entries that reader validation
  refused: a creation time outside the window, or a newer covering invalidation
  ([architecture.md](architecture.md) R-ARCH-030). A steady `rejected` rate without recent
  invalidations points at writes from outside Quader (H-49).
- **Transitions are logged, failed calls are counted.** One `WARN` record (`component: cluster`)
  when the `valkey` check turns degraded, with the reason, and one `INFO` record when it passes
  again, with the duration. One `INFO` record per primary change, with the old and the new address,
  so that a failover shows up in the log stream next to the requests it slowed. One `ERROR` record
  for a configuration error (R-OPS-001). A failed call writes no record, so an outage adds two
  records per replica to the log, not one per request.
- **No audit events.** Valkey availability is operational state, not an actor's action.
- **The server side is not Quader's view.** Quader's ACL user may run only the commands of
  [architecture.md](architecture.md) R-ARCH-031, which exclude `INFO`, so Quader reports what its
  client sees. Memory, evictions, replication offsets and Sentinel state come from an exporter
  that whoever runs Valkey runs next to it, for example the Prometheus exporter for Valkey and Redis
  ([redis_exporter](https://github.com/oliver006/redis_exporter)).
  [ha-and-helm.md](ha-and-helm.md) R-HA-056 names the server settings worth watching (`maxmemory`,
  the eviction policy).
- **Deleting Quader's keys is always safe.** Every key under `valkey.key_prefix` is disposable
  (INV-3, R-ARCH-030). An operator who suspects poisoned entries may delete the keys of the current
  keyspace (`<key_prefix><keyspace>:*`, the keyspace from R-OPS-004) with an administrative
  credential, or flush the database where no other application or installation shares it
  (R-ARCH-030's shared prefixes); Quader only loses cache warmth. Quader itself never deletes keys by
  pattern (R-OPS-047, Q-OPS-16).

Acceptance criteria, under the load of [ha-and-helm.md](ha-and-helm.md) R-HA-052 on the local
profile:

- `SENTINEL FAILOVER quader`: `quader_valkey_primary_changes_total` rises by one on every replica;
  each replica writes one `INFO` record that names the old and the new primary;
  `quader_valkey_pubsub_subscribed` is 1 again within `valkey.sentinel.refresh_interval` plus 1 s;
  `quader_valkey_primary_views` is back to 1 within `system.heartbeat_interval` plus
  `metrics.db_gauge_interval`.
- Valkey scaled to 0 for 5 minutes: `quader_valkey_available` is 0 on every replica,
  `quader_valkey_degraded_total` grows for `flight_lock`, `negative_cache` and `rate_limit`, and each
  replica writes exactly one `WARN` record and, after the return, one `INFO` record for the
  transition.
- A fault proxy delays every Valkey command by 2 s: `quader_valkey_errors_total{kind="timeout"}`
  grows, the circuit opens, and no observation of `quader_valkey_command_duration_seconds` exceeds
  `valkey.command_timeout` plus 50 ms.
- After an upstream `404` for one path of a remote repository, requests for that path on the other
  replicas increment `quader_valkey_cache_lookups_total{result="hit"}`. A negative entry written into
  Valkey with a creation time in the future increments `result="rejected"`.
- `valkey-cli --scan --pattern 'quader:<keyspace>:*' | xargs valkey-cli del`, run with an
  administrative credential in the middle of the load, makes no client request fail.

The failover, outage and slow-Valkey criteria run in the profile `alerts` as metric assertions (`TestAlerts_R_OPS_046_ValkeyFailoverFlapping`,
`TestAlerts_R_OPS_046_ValkeyOutage`, `TestAlerts_R_OPS_045_SlowValkey`, [alerts_test.go](../../test/e2e/alerts_test.go)); the injection of the last is
`CLIENT PAUSE` and not a fault proxy, and the 50 ms bound is not read from the histogram ([Q-OPS-197](#q-ops-197--the-slow-valkey-criterion-of-r-ops-045-is-injected-with-client-pause-and-asserts-the-timeout-counter-and-the-circuit-not-the-50-ms-bound)).

### R-OPS-046 · Operational signals for availability, horizontal scale and backup
Priority: **MVP** · Covers: quader-only

The owner's constraints (HA PostgreSQL, HA Valkey with Sentinel and S3; load beyond one replica;
node drains without outage; a backup job) each name a way Quader can fail. This requirement maps
each of them to the signal that shows it and the alert that reports it.
[ha-and-helm.md](ha-and-helm.md) R-HA-045 renders the alerts as a PrometheusRule; this page owns
the metrics they read, and [backup-and-restore.md](backup-and-restore.md) R-BAK-014 owns the
backup alerts' expressions.

| Constraint | What goes wrong | Signal | Alert (R-HA-045) |
|---|---|---|---|
| HA PostgreSQL | Primary unreachable beyond the retry budget | `quader_db_retries_total{kind="connection"}`, `quader_health_check_passing{name="database"}` | `QuaderDatabaseUnreachable` |
| HA PostgreSQL | Change log stalled on a replica | `quader_cluster_poll_last_success_timestamp_seconds`, the `invalidation` check | `QuaderReplicasNotReady` once a role is short |
| HA PostgreSQL | Access events never reach the audit table: the buffer filled while the primary was away, the table refused a row, or a drain ran out of time (R-OPS-015) | `quader_audit_events_dropped_total{reason}` | `QuaderAuditEventsDropped` (new): `sum by (reason) (increase(quader_audit_events_dropped_total[1h])) > 0`, critical, no `for`; a drain with PostgreSQL reachable drops nothing, so maintenance stays quiet |
| Load beyond one replica | Request pool saturated | `quader_db_pool_acquire_duration_seconds{db_pool="request"}`, `quader_db_pool_canceled_acquires_total` | `QuaderDatabasePoolSaturated`; its expression selects `db_pool="request"`, so the control connection's waits stay with the next row (cross-page R-HA-045) |
| Load beyond one replica | Readiness-critical loops wait for the control connection ([ha-and-helm.md](ha-and-helm.md) Q-HA-20) | `quader_db_pool_acquire_duration_seconds{db_pool="control"}` | `QuaderControlConnectionWaits` (new): p95 above 1 s for 5 minutes, before the `invalidation` and `database` checks start failing on every replica; the rule counts the five minutes on the waits, `for: 10m` on the five-minute window ([Q-OPS-425](#q-ops-425--quadercontrolconnectionwaits-fires-on-waits-that-go-on-for-five-minutes-for-10m-on-the-five-minute-window)) |
| Load beyond one replica | Connections growing with the replica count (INV-12) | `sum by (role, db_pool) (quader_db_pool_connections)` against the budget of [ha-and-helm.md](ha-and-helm.md) R-HA-016 | none: the migration Job's budget check refuses a deployment that would exceed it |
| Load beyond one replica | Job queue falling behind | `quader_jobs_oldest_queued_age_seconds` | `QuaderJobsStuck` |
| HA Valkey with Sentinel | Valkey unavailable for every replica | `quader_valkey_available` | `QuaderValkeyUnavailable` |
| HA Valkey with Sentinel | Valkey unavailable for one replica | `quader_valkey_available` | `QuaderValkeyUnavailableSingleReplica` |
| HA Valkey with Sentinel | Sentinel majority lost | `quader_valkey_sentinels_reachable` | `QuaderValkeySentinelsDegraded` |
| HA Valkey with Sentinel | Failovers repeating (Q-OPS-15) | `quader_valkey_primary_changes_total` | `QuaderValkeyFailoverFlapping` (new): `max(max_over_time(quader_valkey_primary_changes_total[1h]) - min_over_time(quader_valkey_primary_changes_total[1h])) > 2` |
| HA Valkey with Sentinel | Replicas writing to different primaries (Q-OPS-15) | `quader_valkey_primary_views` | `QuaderValkeyPrimaryDisagreement` (new): `max(quader_valkey_primary_views) > 1` for 5 minutes |
| HA S3 | Store unreachable | `quader_storage_s3_circuit_open{connection}` | `QuaderObjectStoreUnreachable` (every connection), `QuaderObjectStoreConnectionUnreachable` (one of several), `QuaderObjectStoreUnreachableSingleReplica` ([storage.md](storage.md) R-STOR-060) |
| HA S3 | A blob on fewer connections than configured for long | `quader_storage_reconcile_queue_oldest_seconds` | `QuaderStorageReplicationBacklog` (R-STOR-056) |
| Drain without outage | A role below two ready replicas | kube-state-metrics, `quader_ready` | `QuaderReplicasNotReady` |
| Drain without outage | Transfers cut at shutdown | `quader_http_transfers_cut_total` | none: the revisit trigger of [architecture.md](architecture.md) Q-ARCH-18 |
| Drain without outage | Jobs handed back at shutdown | `quader_jobs_completed_total{outcome="released"}` | none: a release is the designed drain path |
| Backup job | Last run failed | `quader_backup_last_failure_timestamp_seconds` | `QuaderBackupFailed` |
| Backup job | Backup overdue: its age exceeds the expected interval | `time() - max(quader_backup_last_success_timestamp_seconds)` against `quader_backup_expected_interval_seconds` | `QuaderBackupStale` (R-BAK-014) |
| Backup job | A run hangs | `quader_backup_running_seconds` | `QuaderBackupRunningLong` |
| Backup job | Garbage collection held by a run | `quader_backup_gc_hold{mode="all"}` | `QuaderBackupGlobalHoldLong` |
| Backup job | Platform protection missing | `quader_backup_check_ok` | `QuaderBackupCheckFailed` |
| Backup job | PostgreSQL's newest base backup is older than the declared recovery window, the oldest point one can recover to moved inside it, or one of the two is not known | the backup tool's metrics, `metrics.prometheusRule.baseBackupTimestamp` and `firstRecoverabilityPoint` | `QuaderDatabaseBaseBackupStale`, `QuaderDatabaseRecoveryWindowShort`, `QuaderDatabaseBaseBackupUnwatched` ([ha-and-helm.md](ha-and-helm.md) R-HA-023) |
| Backup job | A backup is complete but not whole: its snapshot references blobs that were missing or corrupt in the source | `quader_backup_source_blobs_damaged` | `QuaderBackupSourceDamage` (R-BAK-014) |
| Backup job | A stored backup no longer matches its manifest, or the target holds no complete backup | `quader_backup_last_verify_findings` | `QuaderBackupVerifyFindings` (R-BAK-014) |
| Backup job | No verification of the target was recorded within 1.5 verify intervals | `quader_backup_last_verify_timestamp_seconds`, `quader_backup_verify_expected_interval_seconds` | `QuaderBackupVerifyStale` (Q-BAK-85) |
| Backup job | The newest backup in the target is older than the run table's bound when it is verified | `quader_backup_verified_snapshot_timestamp_seconds`, `quader_backup_expected_interval_seconds` | `QuaderBackupTargetBehind` (Q-BAK-85) |
| Mirror mode (phase 6b) | A mirror's passes fail again and again ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-053) | `quader_mirror_consecutive_failures` | `QuaderMirrorFailing` (new, Q-OPS-160, Q-OPS-171): `max by (repo) (quader_mirror_consecutive_failures) >= 3`, the threshold of the status's `failing` |
| Mirror mode (phase 6b) | A mirror is behind its schedule (no process claims the queue `mirror`, a pass stuck behind rate limits, a lost job, a mirror that never completed a pass) | `quader_mirror_next_pass_timestamp_seconds` | `QuaderMirrorStale` (new, Q-OPS-160, Q-OPS-171): `time() - max by (repo) (quader_mirror_next_pass_timestamp_seconds) > 3600` for 30 minutes |
| Remote repositories | Fetches keep waiting in vain for a slot ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-040) | `quader_remote_fetch_slot_refusals_total` | `QuaderFetchQueueFull` ([ha-and-helm.md](ha-and-helm.md) R-HA-045) |

- **Metrics only.** Every alert reads families of R-OPS-008, families of the owning pages (the
  object-store circuit `quader_storage_s3_circuit_open` of [storage.md](storage.md)), or
  kube-state-metrics where the row says so. No alert parses logs.
- **`max` over gauges read from PostgreSQL** (R-OPS-007), so the alert does not change with the
  replica count.
- **Maintenance stays quiet.** The designed maintenance paths fire no alert: a node drain of
  [ha-and-helm.md](ha-and-helm.md) R-HA-059 (variants A to E), a planned Valkey failover, a backup
  run interrupted by a drain (R-BAK-012), and a rolling upgrade. The `for` durations are chosen for
  that; Valkey degradation during an unplanned failover lasts `down-after-milliseconds` plus a few
  seconds, below `QuaderValkeyUnavailable`'s 2 minutes.
- **One name and one threshold for the backup age.** This page uses R-BAK-014's alert
  `QuaderBackupStale` with its threshold of 1.5 × `backup.expected_interval`, and
  [ha-and-helm.md](ha-and-helm.md) R-HA-045 lists it the same way. Its earlier name
  `QuaderBackupTooOld`, with 1.1 ×, is retired.

Acceptance criteria:

- `promtool test rules` holds one test per row that names an alert: the alert fires on the
  row's failure input and stays silent on a healthy input.
- The drain test of R-HA-059, variants A to E, and the planned failover of R-HA-057 end without a
  firing alert in the Prometheus that scrapes the profile.
- Each failure scenario of R-HA-052 that a row names fires that row's alert: PostgreSQL outage,
  Valkey outage, one replica's Valkey path blocked, three Valkey failovers within an hour, a backup
  run that exits `1`, and the backup CronJob suspended with `backup.expected_interval: 1h`.

Evidence: the set `alerts` ([alerts_test.go](../../test/e2e/alerts_test.go), `TestAlerts_R_OPS_046_...`) runs the drain variants A, B, C and E, the planned failover
and the rolling restarts with a Prometheus that scrapes through the ServiceMonitor and requires no firing alert in the window, and fires
`QuaderValkeyUnavailable`, `QuaderValkeyUnavailableSingleReplica`, `QuaderValkeyFailoverFlapping`, `QuaderDatabaseUnreachable`, `QuaderReplicasNotReady`,
`QuaderBackupFailed` and `QuaderBackupStale`. The failed backup is a run killed with kill -9, not one that exits `1`, and the interval is a minute, not an
hour ([Q-OPS-196](#q-ops-196--the-failed-backup-scenario-kills-the-runs-process-with-kill--9-the-run-is-left-abandoned-which-the-gauge-counts-as-a-failure)).
`QuaderValkeyPrimaryDisagreement` and `QuaderControlConnectionWaits` are tested by their rule tests only, and drain variant D (the pooler) is not part of the quiet scenario: whether a drain of a pooler instance fires an alert is not shown ([Q-HA-509](ha-and-helm.md#q-ha-509--drain-variant-d-stays-out-of-the-set-alerts-which-runs-without-the-poolers)).

## Logs

### R-OPS-009 · Log stream and record format
Priority: **MVP** · Covers: OPS-017, OPS-018

Quader MUST write logs only to standard output, one JSON object per line, through Go's
[`log/slog`](https://pkg.go.dev/log/slog) (INV-16). It writes no log files, so it does no rotation
and no archiving: collecting, rotating and shipping logs is the platform's job (HA-055,
[ha-and-helm.md](ha-and-helm.md)). The field `log` separates four record streams in the one
output. A dependency can still write a line of its own to standard error. One is known, of the library
that judges a Sigstore certificate's signature:
`Failed to verify signature with default verifier, trying compatibility verifier`. It is no verdict:
Quader's check had found the signature to match. It goes with a release of the library that no longer
writes it
([Q-SIG-14380](signatures.md#q-sig-14380--a-key-gives-a-sigstore-signature-one-answer-wherever-it-is-known)).

| `log` | Content | Requirement |
|---|---|---|
| `app` | Application messages of every component | this one |
| `request` | One record per completed HTTP request | R-OPS-010 |
| `upstream` | One record per outbound request: remote repositories, webhook deliveries, OIDC discovery and JWKS fetches | R-OPS-011 |
| `audit` | A copy of every recorded audit event | R-OPS-015 |

Fields present in every record:

| Field | Content |
|---|---|
| `time` | RFC 3339, UTC, millisecond precision |
| `level` | `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `msg` | Message text; a constant per call site, with variable data in attributes |
| `log` | Stream, see above |
| `component` | Registered component name (R-OPS-012) |
| `replica` | Pod name: the replica, or the pod of a backup, restore or migration Job |
| `role` | `web`, `worker` or `all` for `quader serve`; `backup` for `quader backup`; `migrate` and `admin` for those commands |
| `trace_id`, `span_id` | Present whenever the record belongs to a request, a job or a backup run (R-OPS-018) |
| `error` | Error text, when the record reports an error |
| `source` | `file:line`, only with `log.add_source: true` |

- **Attribute keys** are `snake_case` and stable. A renamed key is a breaking change for log
  pipelines, and the release notes MUST name it.
- **`log.format: text`** switches to slog's text handler for local development. Field names stay
  the same.
- **The ring buffer.** Every replica of the main installation keeps its last `log.ring_buffer_records` records in memory,
  after redaction, and never more than `log.ring_buffer_bytes` bytes (default `8MiB`); the oldest records go
  first when either bound is reached. A record above 16 KiB is kept as the JSON stub
  `{"ring_truncated":true,"original_bytes":N,"head":"…"}`, so the line stays valid JSON and the bundle shows
  where the cut was. Standard output carries the whole record, which is
  [H-70](../security/data-and-secret-flow.md#h-70--the-standard-output-log-carries-every-record-in-full).
  Support bundles (R-OPS-027) take their logs from the ring, because Quader itself
  holds no log files; no bundle reads a Bastion, so a Bastion keeps no ring. The buffer dies with its pod; a drained or deleted replica's records exist
  only in the platform's log stack from then on.

```yaml
log:
  format: json                    # default (proposed); json | text
  level: info                     # default (proposed); debug | info | warn | error
  levels: {}                      # default (proposed); example {proxy: debug, auth: warn}
  add_source: false               # default (proposed)
  ring_buffer_records: 5000       # default (proposed)
  ring_buffer_bytes: 8MiB         # default (proposed); the bytes the ring holds at most
```

**Acceptance criteria:** `kubectl -n quader logs deploy/quader-packages | jq -e 'has("time") and has("level") and has("log") and has("replica") and has("role")'`
succeeds for every line, and so does the same check over `deploy/quader-worker` and over the pod of
a completed backup Job, whose records carry `"role":"backup"`.

### R-OPS-010 · Request log
Priority: **MVP** · Covers: OPS-019

Every completed request on the client listener MUST produce one `log: request` record at `INFO`,
whatever `log.level`, `log.levels` or an override (R-OPS-012) says; `log.request.enabled: false` alone switches the request log off
([Q-OPS-550](#q-ops-550--the-request-log-and-the-log-copy-of-the-audit-trail-follow-no-level)), at a Bastion too.
The field set is fixed. A field that does not apply is `null`, and an unknown length is `-1`, so
consumers can rely on every key being present. A request whose answer was cut, because its client left or its upstream broke
after the status line, or whose handler panicked, gets the same record with the message `request aborted`, the status that was
sent (`500` when none was and the client still waited) and the bytes that left, and is counted in `quader_http_requests_total` like any
other (measured on 2026-12-16: a download a client abandoned through a Bastion had left no record at the Bastion nor at the main
installation).

A request whose client left before the answer began is recorded with the status `499`, which is never sent. It counts as no error: the
metric's `code`, the replica's window (Q-OPS-175) and the span carry the same status. An answer below `500` keeps its status, a refusal
among them, and so does every answer of a replica that drains (R-ARCH-023). The status follows the client alone: a failure of Quader's
own whose client had left is recorded as `499` too, and keeps its line at `error`. A `499` does not say that nothing changed: a write that
was committed before the client left stays, with its audit event.

<details>
<summary>Fields of the request log record (34)</summary>

| Field | Content |
|---|---|
| `time` | Completion time |
| `trace_id` | Trace ID; also sent to the client as `X-Request-Id` |
| `listener` | `client` or `ops` |
| `endpoint` | Name of the endpoint whose listener accepted the connection ([endpoints.md](endpoints.md) R-EP-002); `null` on the ops listener |
| `host` | Effective host of the request, at most 255 bytes ([endpoints.md](endpoints.md) R-EP-003); `null` on the ops listener |
| `remote_addr` | Client address after the trusted-proxy rule (R-OPS-005) |
| `peer_addr` | TCP peer address |
| `method` | HTTP method |
| `path` | URL path, plus a query string in which every parameter of `log.request.redact_query_params` is redacted |
| `handler` | Registered handler name (the same values as the metrics label) |
| `status` | Response status; `499` when the client left before the answer began |
| `request_bytes` | Body bytes received, `-1` if unknown |
| `response_bytes` | Body bytes sent, `-1` if unknown |
| `duration_ms` | Processing time, with microsecond fraction |
| `user_agent` | Client user agent |
| `principal` | User name, service-account name, `ci:<CI issuer name>/<mapping name>` ([ci-federation.md](ci-federation.md) R-CI-009), a client certificate's subject as an RFC 4514 string of at most 255 bytes ([formats/clamav.md](formats/clamav.md) R-CLAMAV-010) or `anonymous` |
| `principal_type` | `user`, `service_account`, `ci`, `breakglass`, `certificate`, `anonymous` |
| `principal_id` | Opaque principal ID, `null` for anonymous callers |
| `token_id` | ID of the token used (never the token), `null` if none |
| `auth_method` | `bearer`, `basic`, `nuget_apikey`, `galaxy_token`, `bare_token`, `session`, `client_certificate`, `none` |
| `client_cert_serial` | The serial of the client certificate of a certificate subject, lowercase hexadecimal; `null` for every other request |
| `client_cert_issuer` | The issuer of that certificate as an RFC 4514 string of at most 255 bytes; `null` for every other request |
| `project`, `repo`, `format` | Project key, repository as its qualified name `<projectKey>/<repoKey>`, and format, if the request addressed one; filled for every request on a protocol path ([usage-and-limits.md](usage-and-limits.md) R-LIM-030) |
| `cache` | `hit`, `miss`, `stale`, `negative_hit` or `null` (remote and virtual reads) |
| `deny_reason` | For a `401` or `403`: why, as a short code. The reason of the permission decision (`deny.no-grant`, `deny.scope`, `deny.unauthenticated`, …, [errors.go](../../internal/authz/errors.go)), else the code of the answer's problem (`invalid_token`, `credentials_required`, `session_required`, …), else `unauthenticated` or `forbidden`. A Bastion's own refusal has the reason of [bastion.md](bastion.md) R-BAS-042, for other statuses too. Else `null` ([Q-OPS-20110](#q-ops-20110--the-reason-of-a-401-or-403-comes-from-the-error-and-one-function-reports-it)) |
| `limiter` | For a `429`: the name of the rate limiter that refused the request ([architecture.md](architecture.md) R-ARCH-034); else `null` |
| `limit_mode` | For a `429`: `cluster` (the cluster-wide counter in Valkey), `fallback` (the per-replica share while Valkey is unavailable), `replica` (a limit that protects this replica) or `bastion` (a limit of a Bastion, [bastion.md](bastion.md) R-BAS-035 to R-BAS-037 and R-BAS-096); else `null` |
| `limits_subject` | The subject a request on a protocol path is charged to ([usage-and-limits.md](usage-and-limits.md) R-LIM-001): `user:<id>`, `technical_token:<id>`, `ci:<issuer>:<project ID>`, `certificate:<subject>`, `anonymous:<prefix>`, `system`; else `null` |
| `limits_place` | The place whose rule applied: `instance`, `project:<key>`, `repository:<projectKey>/<repoKey>`; else `null` |
| `limits_rule` | The ID of the rule that applied, or `builtin:<kind>`; else `null` |
| `limits_outcome` | `admitted`, `limited:<figure>`, `would_limit:<figure>` (mode `audit`), `paced`, `blocked`; else `null` |
| `bytes_cached` | Cached bytes of the request (R-LIM-006), `0` when none; `null` off the protocol paths |
| `bytes_uncached` | Uncached bytes charged to the request as a leader (R-LIM-006), `0` when none; `null` off the protocol paths |
| `delivery` | `link` for a download answered with a signed link of the object store, status `307` ([storage.md](storage.md) R-STOR-073; built: `RequestInfo.SetDelivery`, [requestlog.go](../../internal/observability/requestlog.go)); `handover` for a download a Bastion's forward was answered with a handover, status `200` without a body ([storage.md](storage.md) R-STOR-095; built for plain copies: `downloadlinks.Links.HandoverOptions`); `null` for every other request |

</details>

Requests reach replicas at random (INV-12), so one client's requests are spread over the records
of several replicas; `trace_id`, `principal_id` and `token_id` join them, never `replica`.

Requests on the operations listener are logged only with `log.request.ops_listener: true`. Request
and response bodies and headers other than `User-Agent` are never logged (R-OPS-013).

Length limits of the request-log fields and of the matching span attributes: `user_agent` at most 512 bytes,
`path` (with its query string) at most 2 KiB, `host` at most 255 bytes, `deny_reason` at most 64 bytes. A longer value is cut at a UTF-8
boundary and ends with the marker `…[truncated]`. The redaction of [R-OPS-013](#r-ops-013--secret-redaction) runs
before the cut, so a secret is never cut into a fragment that no pattern recognises. A field that the code
writes with no limit is outside this rule; the rule covers the four fields above and their spans.

```yaml
log:
  request:
    enabled: true                 # default (proposed)
    ops_listener: false           # default (proposed)
    redact_query_params: [token, access_token, password, secret, sig, signature, X-Amz-Signature, X-Amz-Credential, X-Amz-Security-Token, X-Goog-Signature, X-Goog-Credential, validate_token, verify, jwt, hmac, cf_sign]   # default (proposed)
```

**Acceptance criteria:**

- `npm view express version --registry https://quader.example.com/api/npm/web/npm-all/` produces a
  record with `"handler":"npm.packument"`, `"project":"web"`, `"repo":"web/npm-all"` and `"status":200`.
- A `dotnet nuget push … --api-key <token>` produces a record whose `token_id` is set and which
  does not contain the token.

### R-OPS-011 · Upstream request log
Priority: **MVP** · Covers: OPS-020

Every request Quader sends to another system MUST produce one `log: upstream` record when it
completes or fails. The same conventions as R-OPS-010 apply.

| Field | Content |
|---|---|
| `time`, `trace_id` | Completion time; trace of the request or job that caused the call |
| `purpose` | `remote` (pull-through fetch, or the probe of a shadowing check), `webhook`, `oidc_discovery`, `jwks`, `mail`, `vuln_source` (the advisory sources of the vulnerability scanning, [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-004; a purpose the sync declares, Q-VULN-32), `objectstore` (the S3 requests of the object store, its readiness check's included), `agent_model` and `docs_search` (the assistant's model endpoint and the manual's search, [agent.md](agent.md) R-AGENT-001, R-AGENT-020) |
| `repo` | Remote repository as its qualified name `<projectKey>/<repoKey>` (`remote`), else `null` |
| `subscription` | Webhook subscription key (`webhook`), else `null` |
| `method` | HTTP method |
| `url` | Target URL in the form of R-OPS-013 rule 7: no user information, no fragment, the query's names, the values of the parameters Quader writes itself only on the first hop; a redirect's target keeps no value (Q-OPS-426) |
| `status` | Upstream status, `0` on a transport error |
| `error` | Transport or TLS error text, else `null`; for a request its caller ended, who ended it (a client that took the background fetch over, R-REPO-078), and `context canceled` where the caller gave no cause |
| `request_bytes`, `response_bytes` | `-1` if unknown |
| `duration_ms` | Total time including body; a `304` or `404` has none, so its record ends when the fetch closes the response, before it writes the renewal or the negative entry |
| `attempt` | Attempt number for retried calls, else `1` |
| `on_behalf_of` | Principal whose request caused the call, or `system` for jobs |
| `collapsed_waiters` | Number of concurrent misses on this replica that this fetch served (INV-11). Waiters on other replicas wait through the Valkey flight lock ([architecture.md](architecture.md) R-ARCH-033) and are not counted here; they send no upstream request, answer with the `collapsed` parameter of `Cache-Status` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-047) and count in `quader_remote_collapsed_requests_total` on their own replica |

[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-047 adds the fields `flight_role`,
`cache_status`, `slot_wait_ms` (the wait for the fetch slot before the request was sent, Q-REPO-236) and `pace_wait_ms` (the wait for a
turn of the remote's pace, R-REPO-3270) to records with `purpose: remote`. `flight_role` is `leader`, `follower` or
`waiter` for pull-through fetches, `probe` for the upstream request of a shadowing check
(R-REPO-048), which stores nothing, and `mirror` for a background request of a mirror's pass (R-REPO-057), whose
`on_behalf_of` is `system` and whose record names the pass's job in the field `job_id`, which no other record has (Q-REPO-154). The role says how the request that sends the upstream request
came to send it: a `leader` fetches without having joined or waited first (it holds the flight
lock, or no lock exists), a `follower` first joined a flight of its replica that ended with
nothing to read and then fetched itself, a `waiter` first waited for another replica's flight
that ended without an entry and then fetched (Q-REPO-92).

A record is at `info`, a request the egress policy refused at `warn` (R-REPO-038), and the readiness check's own `HEAD` on
`<prefix>/_probe/health` at `debug` while it passes (the store answers `200` or `404`); a failing one is at `info`
([Q-OPS-492](#q-ops-492--a-readiness-checks-own-request-that-passes-is-logged-at-debug)).

The upstream log has no switch of its own ([Q-OPS-9800](#q-ops-9800--the-upstream-log-has-no-switch-of-its-own-the-level-of-the-component-governs-it)).
Every record carries the component that made the request, and that component's level (R-OPS-012) decides whether it is written:

| `component` | `purpose` |
|---|---|
| `proxy` | `remote`, and every purpose without a component below |
| `storage` | `objectstore` |
| `auth` | `oidc_discovery`, `jwks` |
| `webhooks` | `webhook` |
| `agent` | `agent_model`, `docs_search` |
| `release-check` | `release_check` |

```yaml
log:
  levels: {storage: warn}         # example: none of the object store's requests, failed ones included
```

At `warn` a component still records a connection the egress policy refused. The object store is the operator's own configuration and not
under that policy.

**Acceptance criteria:** a cold `npm install left-pad --registry …/web/npm-all/` produces at least one
`"purpose":"remote"` record with `"repo":"web/npm-remote"`, and the `trace_id` of the client request
that caused it.

### R-OPS-012 · Log levels and temporary overrides
Priority: **P1** · Covers: OPS-025, OPS-026, ADMAPI-080

Every log call belongs to a registered component
([Q-OPS-481](#q-ops-481--the-registry-of-log-components-is-every-name-the-code-logs-under)): the registry is
[components.go](../../internal/observability/components.go), every name the code logs under; an archtest fails on a constant name that
is not in it. Each component has a level made of three parts:

1. `log.levels[<component>]` if set, else `log.level`;
2. raised or lowered by an active temporary override;
3. evaluated per record through a `slog.LevelVar` per component, so a change needs no restart.

The levels govern the streams `app` and `upstream`. The records of the streams `request` and `audit` are written whatever a level or an
override says (Q-OPS-550); an override of `http` changes the messages of that component alone.

API:

| Method and path | Request | Response | Permission |
|---|---|---|---|
| `GET /api/v1/system/log-levels` | — | `200` `log.level`, every registered component with its configured level, the override in force or `null` | `settings:read`; `setBy` only for an internal account ([Q-API-15270](api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only)) |
| `PUT /api/v1/system/log-levels/override` | `{"levels":{"auth":"debug","proxy":"debug"},"duration":"15m"}` | `200` the stored override with `expiresAt`, `setAt`, `setBy` | `settings:write` ([Q-API-544](api-and-ui.md#q-api-544--the-log-level-override-is-written-with-settingswrite-and-never-by-a-ci-token)) |
| `DELETE /api/v1/system/log-levels/override` | — | `204` | `settings:write` |

- **One override at a time.** A new override replaces the active one. Unlike the catalog
  behaviour, Quader does not require clearing it first.
- **Validation.** An unknown component or level, no component, or a duration outside `1m` to `log.override_max_duration` answers
  `422 validation_failed` with each fault at its pointer (R-API-009), so a typo is never accepted silently.
- **Propagation** ([Q-OPS-482](#q-ops-482--the-override-travels-in-the-area-cache-and-its-expiry-is-the-databases-time)). The
  override is stored under the `system_state` key `log_level_override` (R-OPS-024) and noted in the change area `cache` with the kind
  `log_levels` ([architecture.md](architecture.md) R-ARCH-018), so it is in force on every `web` and `worker` replica within
  `cluster.epoch_poll_interval` plus 1 s, with or without Valkey. `expiresAt` is the database's time of the write plus the duration.
  A replica that starts later reads it at start-up and again at least once a minute; each replica reverts it locally at `expiresAt`,
  so no timer needs coordinating. Each replica logs at `info`, component `log-levels`, when an override comes into force on it and
  when it ends. `quader backup` and `quader migrate` use the configured levels.
- **Read-only mode.** Both writes are allowed while the installation is read-only (R-OPS-024), when an operator needs them most.
- **Audit.** Each set, and each clear of an override in force, writes `system.log_levels_changed`.
- **Redaction.** Debug output follows R-OPS-013 like every other level.

```yaml
log:
  override_max_duration: 24h      # default
```

```mermaid
sequenceDiagram
  participant A as Administrator
  participant W as web replica
  participant P as PostgreSQL
  participant R as every replica
  A->>W: PUT /api/v1/system/log-levels/override
  W->>P: key log_level_override, epoch of cache + 1 (kind log_levels), audit event: one transaction
  P-->>R: change-log poll (a Valkey message only makes it faster)
  R->>P: read log_level_override
  R->>R: levels in force until expiresAt, then reverted locally
```

**Acceptance criteria:** with three `web` and two `worker` replicas, `PUT …/override` with
`{"levels":{"proxy":"debug"},"duration":"2m"}` makes `"component":"proxy","level":"DEBUG"` records
appear on all five within 5 s, also with Valkey stopped. They stop after 2 min without further
calls.

Built: the override, its validation and its local revert `TestR_OPS_012_ATemporaryLogLevelOverride`
([logger_test.go](../../internal/observability/logger_test.go)), the faults at their pointers `TestR_OPS_012_AnOverrideIsRefusedAtItsPointer`
([log_levels_test.go](../../internal/sysstate/log_levels_test.go)), the registry `TestR_OPS_012_EveryLogComponentIsRegistered`
([logcomponents_test.go](../../internal/archtest/logcomponents_test.go)); an override set through the `web` replica comes into force on
the `worker` and ends there, with its two events, in `TestReplicas` ([test/integration/server](../../test/integration/server/diagnostics_test.go)).
The criterion's five replicas with Valkey stopped are not run: the propagation is the change log's, tested in
[test/integration/coordination](../../test/integration/coordination/).

### R-OPS-013 · Secret redaction
Priority: **MVP** · Covers: quader-only

No secret may leave the process through a log record, an audit record, a span, a support bundle, a
delivery-log entry or an error message. These rules are mandatory, and code review checks them
([docs/developer/](../developer/)).

1. **Secret-typed values.** Every secret held in memory (tokens, passwords, client secrets, webhook
   secrets, the object-store secret key, the Valkey and Sentinel passwords, the backup target's
   keys) uses a dedicated type whose `LogValue()`
   ([`slog.LogValuer`](https://pkg.go.dev/log/slog#LogValuer)), `String()` and `MarshalJSON()`
   return `[REDACTED]`.
2. **Key-based redaction.** A handler-level `ReplaceAttr` replaces the value of any attribute whose
   key contains `password`, `secret`, `token`, `authorization`, `cookie`, `api_key`, `apikey`,
   `private_key` or `credential` (case-insensitive). The ID fields `token_id` and `token_type` are
   exempt. The key `quader_bastion_handover` (the header `Quader-Bastion-Handover`, with `-` read as
   `_`) is replaced as a whole key, not as a part, so that a field such as `bastion_handover` that
   holds an outcome stays readable ([bastion.md](bastion.md) R-BAS-073).
3. **Pattern scrubbing** of string values:
   - the value of `Quader-Bastion-Handover` after the header's name becomes `[REDACTED]`, except the
     Bastion's offer `accept; …`, and so does a bare handover value, recognised by its start
     `eyJsaW5rIjoi` (the base64url of `{"link":"`, R-BAS-073);
   - Quader token formats (`qdr_pat_`, `qdr_sat_`, `qdr_cit_`, `qdr_bst_`, `qdr_lnk_` and `qdr_rgt_`, followed by the token's body,
     INV-8) become `qdr_<type>_[REDACTED]`; other text that starts with `qdr_`, such as the name `qdr_demo_packages`, stays.
     A name that itself has a token's form, a type Quader issues and five letters or digits behind it as in `qdr_pat_images`, reads as
     a token. So does `qdr_`, any other three letters, `_` and 43 or more letters and digits (the random part of a token has 43): a
     token whose type is mistyped, or one of a type a newer version issues. A token's public hint (the prefix and four characters,
     R-AUTH-022) stays, so `token.rejected` names the token it refused; the same token in the Hugging Face Hub's spelling (`hf_qdrpat…`,
     [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-022) becomes `hf_qdr<type>[REDACTED]` by the same rule;
   - `Bearer <value>` becomes `Bearer [REDACTED]`;
   - user information in URLs becomes `user:[REDACTED]@`;
   - query parameters on the redaction list are redacted;
   - the value of `qdr_sig`, the signature of a download grant ([endpoints.md](endpoints.md) R-EP-021), becomes `[REDACTED]` whatever
     the redaction list holds; `qdr_tid` and `qdr_exp` stay
     ([Q-OPS-480](#q-ops-480--a-grants-signature-is-redacted-by-a-fixed-rule));
   - the path segment after `/auth/cli/` (the poll secret of the npm web login,
     [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-034) becomes
     `[REDACTED]`;
   - the query of an OIDC callback, `/auth/oidc/<provider>/callback?…` (the authorization code,
     `state`, `session_state`), becomes `[REDACTED]`, and so does the value of `id_token_hint`
     wherever it appears (Q-OPS-91), and the query of a connect's start and callback, `/auth/connect/<provider>/…`
     ([Q-AUTH-58710](identity-and-authentication.md#q-auth-58710--a-connect-starts-only-at-the-address-its-session-was-given)).
4. **Bodies and headers.** Request and response bodies are never logged. Of the headers, only
   `User-Agent`, `Content-Type`, `Content-Length` and `Accept` may be logged.
5. **Spans.** Span attributes follow rules 1 to 3. Database spans carry statement text with
   placeholders only, never bound values.
6. **Errors passed on to clients** go through the same scrubbing. A pull-through fetch error never
   returns upstream credentials embedded in a URL.
7. **Addresses of other systems** (Q-OPS-426). An address Quader sends a request to, or an upstream hands back, is held
   in one form wherever a log record, a span, a stored record, an audit event, an API answer or a screen holds it: scheme,
   host, port and path, no user information, no fragment, and the names of the query's parameters. A value is kept only
   for a parameter Quader writes into its own requests (a search term, a page, a filter, the scope of a registry token, the
   object store's listing; `ProductQueryParams` of [redact.go](../../internal/observability/redact.go)) and only when Quader
   built the address; every value of an address an upstream handed back (a redirect's target, a `Location`) reads
   `[REDACTED]` on every host, since a signed address carries its credential there. A name that does not look like one is
   redacted whole. An absolute address in free text gets the same treatment, the list's values kept. The exchange of a failed
   connection test follows this rule in its head, its body and its sentence (Q-OPS-1230). A record whose
   screen says that it shows no query keeps the stricter form without the query (the failure of a download, Q-CUR-20; the
   connection test, Q-REPO-489). The functions of `internal/observability` build every such address
   (`ScrubURL`, `ScrubHandedURL`, `ScrubRequestURL`, `ScrubURLPath`), and a log field `url` takes its value from one of
   them (the check `CheckURLLogFields` of [internal/archtest](../../internal/archtest/urlfield.go)).
8. **Audit events.** The audit writer runs the same scrubber over every string value and every member's name of an event's details and
   over its user agent, path, endpoint and reason before it stores them ([row.go](../../internal/audit/row.go)). The names of the event
   (who acted, what it concerns, the CI job) pass the rules that know a token by its form, so that a group called "Basic Developers"
   keeps its name ([Q-OPS-34420](#q-ops-34420--a-name-in-an-audit-event-passes-the-token-rules-alone)). The repository and the project
   are stored as they are named when they are a repository's qualified name and a project's key: the Bastion's feed and the formats
   find the events of a repository by that name. Any other text in the two passes the token rules. A member's name in the details
   passes every rule, as a value does. In the log copy every text of the event passes every rule, a name too, as each string of a log
   record does. A value the scrubber does not recognise stays
   ([H-3630](../security/data-and-secret-flow.md#h-3630--a-credential-of-an-unknown-shape-in-free-text-reaches-a-support-bundle-or-an-audit-event)).
   The event's journal entry ([ha-and-helm.md](ha-and-helm.md) R-HA-054) is not scrubbed: it is stored as its producer wrote it, and
   its producer leaves secrets out. What a replay prints and reports passes the scrubber
   ([Q-OPS-5530](#q-ops-5530--a-journal-entry-is-stored-as-its-producer-wrote-it)).
9. **Stored failure texts.** A record that keeps the error text of another system's answer or of a transport passes the scrubber where
   the row is written, whichever producer made the text: a job's error (the worker), the signature database's failure, an image
   scan's failure detail, a blob copy's last error, a backup run's error and report. Of a JSON record (`ScrubJSON`, the audit details of
   rule 8 too) every string value and every member's name passes it, decoded, however the producer escaped it; of two names that become
   the same the second gets ` (2)` behind it
   ([Q-OPS-551](#q-ops-551--the-scrubber-reads-the-decoded-strings-of-a-stored-record-and-nothing-decides-before-it)). A producer that
   names an address in a stricter form (rule 7) still does so itself.

**Acceptance criteria:** a test suite logs in, publishes with `npm publish` and with
`dotnet nuget push --api-key "$TOKEN"`, creates a templated webhook with a secret, and creates a
support bundle. Afterwards, `grep -E 'qdr_(pat|sat|cit)_[0-9A-Za-z]{10,}|hf_qdr(pat|sat|cit)[0-9A-Za-z]{10,}'` over the collected log
output, the audit export, the exported spans, the support bundle and the delivery log finds
nothing.

## Audit

### R-OPS-014 · Event registry
Priority: **MVP** · Covers: quader-only

Audit events and webhook event types share one registry in code. Every entry declares:

- **name**: `<domain>.<event>` or `<domain>.<object>.<event>`, each segment lower snake case and
  the last in past tense, for example `repository.created`, `package.published` or
  `system.backup.completed`;
- **category**: `auth`, `token`, `identity`, `authz`, `repository`, `content`, `system`, `config`,
  `webhook`;
- **audit mode**: `transactional`, `async` or `none` (R-OPS-015);
- **webhook**: whether subscriptions may select the event (R-OPS-037);
- **journal**: `revocation` or absent (see "Journal flag" below);
- **data schema**: a JSON Schema of the event data, published through R-OPS-037.

Names are a public contract: audit exports, SIEM rules and webhook receivers parse them. A name is
never reused. A rename keeps the old name as an alias, emitted next to the new one for at least one
minor release, and the release notes MUST list it. Other spec pages add their events to the
registry under these rules; [storage.md](storage.md), for example, adds `retention_policy.*`,
[repositories-and-proxy.md](repositories-and-proxy.md) adds the security event
`repository.remote_package_shadowed` (R-REPO-048), and [formats/npm.md](formats/npm.md) R-NPM-044
adds the npm events, among them `npm.unpublish` and the dist-tag changes with the journal flag. The MVP ones among these are listed in R-OPS-016.

**Bounded arrays.** Every array in a data schema declares `maxItems` of at most 1,000, and the
producer of an event keeps to it. Templated webhooks rely on that bound (R-OPS-041). A change whose lists the data bounds higher is cut
into several events, each complete in itself ([Q-REPO-5220](repositories-and-proxy.md#q-repo-5220--a-change-of-claims-is-recorded-whatever-its-size-in-as-many-events-as-it-needs)).

**Journal flag** (Q-HA-9 on [ha-and-helm.md](ha-and-helm.md)). MVP since 2026-10-28: the
revocation journal of [ha-and-helm.md](ha-and-helm.md) R-HA-054 is MVP, because every restore of a
Quader backup replays it ([backup-and-restore.md](backup-and-restore.md) R-BAK-024, INV-19), and
NuGet relies on it for version numbers from the MVP on ([formats/nuget.md](formats/nuget.md)
R-NUGET-033). An entry declares `journal: revocation` when its event does one of these:

- removes access or updates an access-bearing object (R-HA-054);
- withdraws published content that a restore would otherwise bring back (npm: `npm.unpublish`,
  [formats/npm.md](formats/npm.md) Q-NPM-134), or steers clients away from it (npm's dist-tag changes and `npm.deprecate`, Q-NPM-14280;
  `package.metadata_changed`, [Q-HA-63450](ha-and-helm.md#q-ha-63450--one-handler-repeats-the-marks-of-every-format));
- reserves or withdraws version numbers beside the files' own entries (NuGet: `package.published` and `package.deleted` of local
  repositories, [formats/nuget.md](formats/nuget.md) Q-NUGET-10, R-NUGET-033).

Every other entry leaves the attribute out. Only an entry with audit mode `transactional` may
declare it, because the journal row is written in the transaction of the change (R-OPS-015).
Without the journal, a database restore revives what such an event removed
([ha-and-helm.md](ha-and-helm.md) H-37). R-HA-054 lists the access events that MUST carry the flag
and replays them after a restore. The owning page sets the flag and defines what the entry
carries. An event type added later joins the journal through the flag alone, without new emission
code.

- **The flag is per event type; the entry comes from the producer.** The flag means "journaled
  when the producer supplies an entry". The audit writer journals an event of a flagged type when
  its producer passes a journal entry with it, and writes no `revocation_outbox` row without one
  (R-OPS-015).
- **Required or optional entry.** A flagged entry declares `journal_entry: required` (the
  default) or `optional`. Every type that one page owns alone is `required`: an event of it
  written without an entry fails its transaction, so a producer bug can never drop a revocation
  silently. `optional` is reserved for event types that several producers share and not all of
  them journal: `package.published` and `package.deleted` carry `journal: revocation` with
  `journal_entry: optional`, because npm journals neither (it journals `npm.unpublish` instead,
  Q-NPM-134) and NuGet supplies the entry of R-NUGET-033 for its local repositories, but none for a deletion its replay repeats; `package.metadata_changed` carries an entry in every format with such an act, and none for a version without a live file; `npm.dist_tag.set`
  carries none for the `latest` a restore from the trash can gives (Q-NPM-14280); `artifact.deleted` and `artifact.restored` carry the
  item store's entry of a person's removal and restore and none for a cascade or a system removal
  ([storage.md](storage.md) Q-STOR-792); `artifact.deployed`, `artifact.copied` and `artifact.moved` carry it for a person's overwrite,
  naming the content it replaced (Q-STOR-800), and for each stored file of a format that asks for it ([Q-ARCH-1523](architecture.md#q-arch-1523--a-format-may-ask-the-platform-to-journal-each-stored-file)), and none for any other write;
  `artifact.moved` carries beside it the move's removal of its source (Q-STOR-801).

**Acceptance criteria:** a test fails when a registry entry has no data schema, when two entries
share a name, or when an array in a data schema has no `maxItems` or one above 1,000. It also
fails when an entry declares `journal` with a value other than `revocation` or with an audit mode
other than `transactional`, when an entry declares `journal_entry` without `journal`, when an
entry outside the list of shared types in the registry code (`package.published`, `package.deleted`, `package.metadata_changed`, `npm.dist_tag.set`, `artifact.deleted`, `artifact.restored`, `artifact.deployed`, `artifact.copied`, `artifact.moved` and the two finding events of the vulnerability scanning) declares `journal_entry: optional`, or when an event listed in
R-HA-054 lacks the flag, is optional or is missing from the registry. Every event an integration test writes validates against its type's
schema ([Q-OPS-34430](#q-ops-34430--the-tests-hold-every-event-to-its-schema-where-it-becomes-a-row)). An integration test writes
`token.revoked` without an entry through a test hook and finds the revocation rolled back; an npm
publish writes `package.published` and no `revocation_outbox` row, and a NuGet push to a local
repository writes both.

### R-OPS-015 · Audit recording
Priority: **MVP** · Covers: OPS-022, OPS-023

Audit events are stored in PostgreSQL and copied to the log stream (INV-16).

- **Transactional events** record state changes: configuration, identities, tokens, permissions and
  content writes. They MUST be inserted in the same database transaction as the change. When the
  insert fails, the change rolls back. No change exists without its audit record. An invalid event fails its caller at once; the rows are
  written in the last step before the commit and carry the database's clock of that step, so `occurred_at` says when the change took effect
  ([Q-BAS-52670](bastion.md#q-bas-52670--an-audit-event-is-written-in-the-last-step-before-its-commit-and-carries-the-time-of-that-step)).
- **Text the database refuses** (U+0000, bytes that are no UTF-8, half a surrogate pair) becomes U+FFFD in an event's details, so that no
  request keeps itself out of the trail. A journal entry is stored as its producer wrote it or, with such text, fails its change; it is
  never changed ([Q-OPS-5530](#q-ops-5530--a-journal-entry-is-stored-as-its-producer-wrote-it),
  [architecture.md](architecture.md#q-arch-1596--what-quader-reads-out-of-a-package-is-cleaned-where-it-is-written) Q-ARCH-1596).
- **Asynchronous events** record access: logins, denials, rejected tokens, failed CI exchanges.
  They go through a bounded in-process buffer (`audit.async_buffer`), written in batches every
  second or every 500 events. When the buffer is full, the event is still written to the log
  stream, and `quader_audit_events_dropped_total{reason="buffer_full"}` is incremented. A burst of denials can
  therefore never block request handling. On `SIGTERM` the replica flushes the buffer before it
  exits (step 4 of the shutdown in R-OPS-001, which is step 6 of
  [architecture.md](architecture.md) R-ARCH-024), so a drain or a rollout loses no event while
  PostgreSQL is reachable. What the shutdown deadline leaves unwritten counts as `reason="shutdown"`, and one app-log warning
  names how many, because the replica exits before most scrapes read the counter. Every drop fires `QuaderAuditEventsDropped`
  ([ha-and-helm.md](ha-and-helm.md) R-HA-045).
- **Log copy.** After the commit, each event is also written as a `log: audit` record with the same fields, whatever log level is set
  (Q-OPS-550); no setting switches it off. The database copy is authoritative. A crash between commit and log write can lose the log
  copy, not the record. No line is longer than `audit.log_line_max_bytes`. An event that needs more is written as several lines with
  the same `id`: each has every field of the event and, in `details`, a part of the details as a JSON object, numbered by
  `details_part` (from 1) and `details_parts`. The details in the log hold every member the table holds: the logger passes their
  strings and names through its scrubber and judges no member by its name (R-OPS-013 rule 8). Put together, objects by their names and
  lists one after the other, the parts are the details. A value that fits no line alone is replaced by its size and its SHA-256,
  `{"bytes": n, "sha256": "…"}`: a string, an item of a list, an object below the fourth level and an object with a member's name
  longer than 256 bytes. The digest is over the bytes of a string, and over the compact JSON with sorted names of anything else, its
  numbers as the producer wrote them. A member of that form in a long event is a replacement or the member itself; the table says which
  ([Q-OPS-34470](#q-ops-34470--a-long-audit-event-is-several-whole-lines-of-the-log)).
- **Deduplication without updates.** Audit rows are never updated (Q-OPS-4). `authz.denied` is
  deduplicated per replica, principal, action, repository, path and name of the
  resource within `audit.denial_dedup_window`; the name tells the changes of two projects or two
  policies apart (Q-AUTHZ-15550). `token.rejected` is deduplicated per replica and token ID within
  `audit.token_rejection_dedup_window`, and `auth.registry_token.denied` per replica, client
  address, endpoint, reason and form of the credential within the same window
  ([formats/oci.md](formats/oci.md) R-OCI-034, Q-OCI-53).
  - The first occurrence is written at once, with `details.count` = 1.
  - Further occurrences within the window are counted in memory. When the window closes they are
    written as one summary event, with `details.count` = the number of repeats and
    `details.repeat_of` = the ID of the first event.
  - A replica that shuts down writes its open summaries before it exits.
  - Requests reach replicas at random (INV-12). With n replicas, one burst therefore yields up to
    n first events and n summaries per key and window, and the sum of `details.count` over them is
    exact (Q-OPS-14). Deduplication state never lives in Valkey: an audit record must not depend
    on shared ephemeral state (INV-3).
- **Anonymous denials** are recorded only with `audit.record_anonymous_denials: true`. Otherwise
  they appear only in the request log and the metrics, so anonymous scanning cannot flood the
  table. When they are recorded, they are deduplicated per replica and client address (after
  trusted-proxy processing, R-OPS-005), not per principal, action, repository and path, so a
  scanner that probes many paths still collapses into one key. With n `web` replicas, one address
  yields at most n first events and n summaries per window, and the sum of `details.count` stays
  exact ([authorization.md](authorization.md) R-AUTHZ-029).
- **Successful downloads** are recorded only with `audit.record_downloads: true`, as asynchronous
  `artifact.downloaded` events, one per item served, a range only when it starts at byte 0, and none for a body the client cuts
  ([H-5064](../security/audit.md#h-5064--a-download-that-leaves-out-the-first-byte-or-is-cut-writes-no-download-event)), each naming the unit it
  belongs to (R-OPS-054); the audit log's screen shows
  the items of one download as one row (R-OPS-055). A body a remote delivers whole without storing it (a pass-through, a commit the
  object store refused) is one too, with its path, digest and size, and counts on no item
  ([repositories-and-proxy.md](repositories-and-proxy.md) Q-REPO-605). The request log holds them in every case.
- **Allow decisions.** Every authorization decision can be traced (INV-9). With the `authz`
  component at `debug` level, allow decisions are logged, though never stored as audit events.
- **Order of the events of one operation.** The events a transaction records carry the same `occurred_at`
  (the time of its last step), so the order the listing and the export show them in is the order of their `id`.
  Within one replica the IDs are strictly increasing in creation order (Q-OPS-62): the events of one operation
  appear in the order the producer recorded them. Events of different replicas, or recorded more than one second
  apart from their ID's time, carry no promised order.
- **Change details.** For an update, `details.changes` lists the changed fields as
  `{"field": "<path in the API representation>", "from": …, "to": …}`. A secret field appears only
  as `{"field": "…", "change": "set" | "changed" | "cleared"}`.
- **Revocation journal** (MVP with R-HA-054). When the audit writer inserts a transactional event
  whose registry entry declares `journal: revocation` (R-OPS-014) and whose producer supplied a
  journal entry, it also inserts a `revocation_outbox` row ([ha-and-helm.md](ha-and-helm.md)
  R-HA-054) in the same transaction.
  - No entry, no row. For a type with `journal_entry: required`, a missing entry fails the
    transaction instead, like a failed audit insert. For a type with `journal_entry: optional`
    (`package.published`, `package.deleted`, `vulnerability.finding.status_changed`, `vulnerability.finding.reopened`), a missing entry means the producer does not journal
    it: an npm publish writes no row, a push to a local NuGet repository writes one with the entry
    of [formats/nuget.md](formats/nuget.md) R-NUGET-033.
  - The row takes the event's `id`, its `occurred_at` as `at` and its registry name as `event`.
  - When that insert fails, the change rolls back, exactly as for a failed audit insert. A
    committed change therefore always has its journal row, and a rolled-back change never has one.
  - For an update event, the entry carries the object's access-bearing state before and after the
    change; the owning page defines which fields that state holds. Its producer leaves secrets out as in
    `details.changes`: a secret field carries its value in neither state, only `set`, `changed` or
    `cleared`, and the entry holds no token hashes.
  - Asynchronous events never write a journal row, because R-OPS-014 allows the flag only on
    transactional events.

```sql
CREATE TABLE audit_event (
  id            uuid        NOT NULL,          -- UUIDv7
  occurred_at   timestamptz NOT NULL,
  action        text        NOT NULL,          -- registry name, e.g. 'repository.created'
  category      text        NOT NULL,
  outcome       text        NOT NULL CHECK (outcome IN ('success','denied','failure','warning')),  -- warning: identity R-AUTH-041
  actor_type    text        NOT NULL,          -- user | service_account | ci | breakglass | system | anonymous
  actor_id      uuid,
  actor_name    text,
  token_id      uuid,
  auth_method   text,
  source_ip     inet,
  user_agent    text,
  trace_id      text,
  replica       text,
  endpoint      text,                          -- endpoint of the request (endpoints.md R-EP-009); NULL for jobs
  resource_type text,                          -- repository | user | group | token | permission_policy | …
  resource_id   text,
  project       text,                          -- key of the project the event concerns (authorization.md Q-AUTHZ-209); NULL for none
  repository    text,                          -- qualified name <projectKey>/<repoKey>
  path          text,
  reason        text,                          -- denial or failure code
  details       jsonb       NOT NULL DEFAULT '{}'::jsonb,
  PRIMARY KEY (occurred_at, id)
) PARTITION BY RANGE (occurred_at);            -- one partition per calendar month (UTC)

CREATE INDEX audit_event_actor_idx      ON audit_event (actor_id, occurred_at DESC);
CREATE INDEX audit_event_action_idx     ON audit_event (action, occurred_at DESC);
CREATE INDEX audit_event_project_idx    ON audit_event (project, occurred_at DESC) WHERE project IS NOT NULL;
CREATE INDEX audit_event_repository_idx ON audit_event (repository, occurred_at DESC) WHERE repository IS NOT NULL;
CREATE INDEX audit_event_trace_idx      ON audit_event (trace_id) WHERE trace_id IS NOT NULL;
```

Partitions use [declarative partitioning](https://www.postgresql.org/docs/current/ddl-partitioning.html).

**Append-only rows and partition maintenance** (Q-OPS-4). Quader's runtime role can insert and read
audit events, but it can neither change nor delete them, and it cannot shorten their retention.

- **Privileges.** The migration revokes `UPDATE`, `DELETE` and `TRUNCATE` on `audit_event` from the
  runtime grant role of [ha-and-helm.md](ha-and-helm.md) R-HA-014, so the schema's default
  privileges do not reach this table. The runtime role holds no privilege on the partitions
  themselves and reaches them only through the parent table.
- **One maintenance function.** Partitions are created and dropped only by
  `audit_maintain_partitions()`. The migration creates it as the schema owner, with
  `SECURITY DEFINER` and a fixed `search_path`
  ([guidance](https://www.postgresql.org/docs/current/sql-createfunction.html#SQL-CREATEFUNCTION-SECURITY)).
  The runtime role holds only `EXECUTE` on it.
  - It creates the partitions for the current month and the next three months, and revokes the
    runtime role's privileges on each new partition.
  - It drops partitions whose upper bound is older than `audit_policy.retention_days`. `0` keeps
    every partition.
  - Concurrent calls from several replicas are serialised by locking the `audit_policy` row
    (`SELECT … FOR UPDATE`), so no advisory-lock category is needed.
- **Partitions for a given time range.** A restore loads audit events of months that the current
  month's window does not cover ([backup-and-restore.md](backup-and-restore.md) R-BAK-021 step 4).
  The owner's companion function `audit_create_partitions(range_from, range_to)` creates every
  missing monthly partition that overlaps the range, with the same attach procedure, lock timeout
  and privilege revocation as `audit_maintain_partitions()`, and drops nothing, so a restore never
  loses a loaded month to the retention step. It refuses a range longer than 1,200 months or one
  whose end lies before its start. The runtime role holds no `EXECUTE` on it; the restore Job runs
  it as the schema owner for the time range of the audit rows it loads.
- **Short locks.** Every transactional write inserts into `audit_event`, so partition DDL must
  never queue writes behind it ([partition maintenance](https://www.postgresql.org/docs/current/ddl-partitioning.html)).
  - The function sets `lock_timeout` to 2 s through its own `SET` clause, which applies only
    while it runs. A session-level `SET` is forbidden on the main pool, because that pool may run
    through a transaction-mode pooler ([architecture.md](architecture.md) R-ARCH-019).
  - It creates each new partition as a standalone table and attaches it with `ATTACH PARTITION`,
    which takes only a `SHARE UPDATE EXCLUSIVE` lock on the parent; that lock does not conflict
    with inserts or reads. `CREATE TABLE … PARTITION OF` would take `ACCESS EXCLUSIVE`.
  - Dropping an expired partition still takes `ACCESS EXCLUSIVE` on the parent. When a lock is
    not granted within the timeout, for example behind the snapshot transaction of a running
    backup, which holds `ACCESS SHARE` on every table it exports
    ([backup-and-restore.md](backup-and-restore.md) R-BAK-005), the function catches
    the `lock_not_available` error (`55P03`) for that partition, skips it, and the next call
    retries it.
  - Writes therefore wait at most the timeout, and a skipped call costs nothing, because
    partitions exist three months ahead.
  - An audit export is not such a reader: it reads in short keyset batches and holds no
    transaction between them (R-OPS-017), so the backup's snapshot transaction is the only long
    reader the function has to wait out.
- **Retention is owner data.** `audit_policy` is owned by the schema owner and only readable by the
  runtime role. `quader migrate` writes `audit.retention_days` into it on every run, so a
  compromised replica cannot shorten retention. A replica whose configured value differs from the
  stored one logs a warning that names `quader migrate`.
- **When it runs.** There is no default partition: attaching a month beside one would scan it
  under `ACCESS EXCLUSIVE` and fail once it held a row of that month. A row whose month has no
  partition is refused (`23514`), so the partitions are kept ahead by every party that writes.

  | Caller | When | Calls the function |
  |---|---|---|
  | `quader migrate` | after writing `audit_policy` | always |
  | Every replica, at startup | before the `startup` readiness check (R-OPS-001) passes | always; ready only once the current and the next month exist |
  | Every replica's audit writer | every hour, and at once after an insert met a missing partition | when the current or the next month is missing; it logs a warning naming `audit-retention` |
  | `audit-retention` task (R-OPS-019) | daily | always |

  The writer's own check makes the table independent of the scheduler: a replica that runs for
  months while the task is switched off or no worker runs still finds the next month's partition
  before the month begins. An asynchronous batch that meets a missing partition is written again
  after the writer created it; only a row that still has none (a clock months off) is dropped
  and counted in `quader_audit_events_dropped_total{reason="refused"}`.
- **First migration.** The migration that creates the table seeds `audit_policy` with the default of
  `audit.retention_days` (365) and calls `audit_maintain_partitions()` once, so the table accepts
  inserts from the first migration on (Q-OPS-38). The shared attach procedure is a third function,
  `audit_attach_partition(instant)`, executable by the owner only.
- **Single-role mode.** In the database-role setup of [ha-and-helm.md](ha-and-helm.md) R-HA-014
  that uses one login for everything (not a process role of INV-2), the runtime role owns the
  schema, so these protections do not apply, and the replica writes `audit_policy` itself at
  startup (H-39).
- **Writers.** `web` and `worker` replicas write events of the requests and jobs they run; the
  `backup` role writes its own run events with the grant of
  [backup-and-restore.md](backup-and-restore.md) R-BAK-015 (`EXECUTE` on `backup_record_event()`, which writes the four backup events and no other).

```sql
CREATE TABLE audit_policy (
  id              smallint    PRIMARY KEY CHECK (id = 1),
  retention_days  integer     NOT NULL CHECK (retention_days >= 0),
  updated_at      timestamptz NOT NULL DEFAULT now()
);

-- Run by the migration as the schema owner. Schema and role names: R-HA-014 (example values).
CREATE FUNCTION audit_maintain_partitions() RETURNS void
  LANGUAGE plpgsql SECURITY DEFINER SET search_path = quader, pg_temp SET lock_timeout = '2s'
  AS $$ … $$;
REVOKE ALL ON FUNCTION audit_maintain_partitions() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION audit_maintain_partitions() TO quader_app;
-- Owner only: creates the partitions a restore needs (R-BAK-021 step 4); drops nothing.
CREATE FUNCTION audit_create_partitions(range_from timestamptz, range_to timestamptz) RETURNS void
  LANGUAGE plpgsql SECURITY DEFINER SET search_path = quader, pg_temp SET lock_timeout = '2s'
  AS $$ … $$;
REVOKE ALL ON FUNCTION audit_create_partitions(timestamptz, timestamptz) FROM PUBLIC;
REVOKE UPDATE, DELETE, TRUNCATE ON audit_event FROM quader_app;
REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON audit_policy FROM quader_app;
```

```yaml
audit:
  async_buffer: 10000                    # default (proposed)
  log_line_max_bytes: 64KiB              # default (proposed); at least 32KiB
  denial_dedup_window: 1m                # default (proposed)
  token_rejection_dedup_window: 5m       # default (proposed)
  record_anonymous_denials: false        # default (proposed)
  record_downloads: false                # default (proposed)
```

**Acceptance criteria:**

- `dotnet nuget push Acme.Lib.1.0.0.nupkg --source https://quader.example.com/api/nuget/web/nuget-local/v3/index.json --api-key "$TOKEN"`
  yields one `package.published` event with outcome `success`, the token's `token_id` and
  project `web` and repository `web/nuget-local`. The same event appears in `kubectl logs` as `"log":"audit"`.
- A repository update whose audit insert is forced to fail (fault injection) leaves the repository
  unchanged.
- Revoking a token commits one `revocation_outbox` row whose `id` and `at` equal the `id` and
  `occurred_at` of its `token.revoked` event. With the outbox insert forced to fail (fault
  injection), the revocation rolls back: the token still authenticates and no `token.revoked` event
  exists. Removing `deploy` from a policy entry yields an `authz.policy.updated` row whose entry
  holds that policy entry's actions before (`deploy`, `read`) and after (`read`).
- An event whose details hold 1,000 long names is several `log: audit` lines with one `id`, none longer than `audit.log_line_max_bytes`;
  the lists of the parts, one after the other, are the event's list.
- Ten pushes with a read-only token within one minute, all through one replica, yield two
  `authz.denied` events: the first with `details.count` = 1, then one summary with
  `details.count` = 9 and `details.repeat_of` naming the first.
- The same ten pushes sent at random over three `web` replicas yield at most six `authz.denied`
  events, and their `details.count` values sum to 10.
- In two-role mode, `psql -U quader_app_a -c 'DELETE FROM quader.audit_event'` and
  `psql -U quader_app_a -c "UPDATE quader.audit_event SET outcome = 'success'"` fail with `42501`
  (insufficient privilege), and so does the same `DELETE` against one partition. So does an
  `UPDATE` of `quader.audit_policy`.
- After a replica starts, `pg_inherits` lists partitions of `audit_event` for the current month and
  the next three months.
- While a second session holds an open transaction that has read `audit_event` (as the snapshot
  transaction of a running backup does), a call of `audit_maintain_partitions()` that has an
  expired partition to drop returns within 3 s without dropping it, and repository updates issued
  meanwhile commit without waiting for it.
- `SELECT audit_create_partitions('2025-01-15Z', '2025-04-02Z')` as the schema owner creates the
  partitions for January to April 2025 and drops none; the same call as `quader_app_a` fails with
  `42501`.
- A long audit export read with `curl --limit-rate` leaves no `idle in transaction` session, and a
  partition drop due meanwhile succeeds on its first call.
- With `audit.record_anonymous_denials: true`, 1,000 anonymous requests from one client address
  to 1,000 different paths, sent at random over three `web` replicas, yield at most six denial
  events with `actor_type` `anonymous` for that address, and their `details.count` values sum to
  1,000.

### R-OPS-016 · Audit event catalog
Priority: **MVP** · Covers: OPS-022, OPS-023

The MVP registry MUST contain at least the events below. Mode is **T** for transactional, **A** for
asynchronous. "Hook" marks events that webhooks may select (R-OPS-037).

<details>
<summary>Audit events</summary>

| Event | Mode | Hook | Recorded when | Key fields in `details` |
|---|---|---|---|---|
| `auth.login.succeeded` | A | — | Browser OIDC login or local administrator login succeeded (INV-7) | `method` (`oidc`, `breakglass`), `issuer`, `session_id` |
| `auth.login.failed` | A | — | Browser OIDC login failed; the reason is the event's ([R-AUTH-006](identity-and-authentication.md#r-auth-006--callback-handling-and-id-token-validation)) | `method`, `provider`, `issuer`, `purpose`, `idp_error`, `idp_endpoint`, `idp_status`, `idp_error_code`, `idp_failure` |
| `auth.logout` | A | — | Session ended by the user | `session_id` |
| `ci.exchange.succeeded`, `.denied`, `.replayed`, `.repeated` | T, A, A, A | — | A CI token exchange (INV-10): issued, refused, a used single-use `jti`, a `jti` exchanged more often than `ci.replay.warn_after_exchanges`; the full table is [ci-federation.md](ci-federation.md) R-CI-020 (it replaces the earlier `auth.ci_exchange_denied`) | `issuer`, `reason`, `token_id`, `mappings`, the claim snapshot after verification |
| `token.rejected` | A | — | A well-formed Quader token (valid checksum) was unknown, revoked or expired | `token_id` if known, `token_type`, `reason`, `count`, `repeat_of` (summaries only) |
| `auth.registry_token.denied` | A | — | The OCI token service refused a token request with 401 ([formats/oci.md](formats/oci.md) R-OCI-034); the endpoint in the event's column; deduplicated per client address, endpoint, reason and credential | `reason`, `credential`, `count`, `repeat_of` (summaries only) |
| `token.created` | T | — | Any Quader token was issued, including CI exchanges | `token_type`, `scope`, `expires_at`, `ci_mapping`, `ci_claims` |
| `token.revoked` | T | — | A token was revoked | `token_type`, `revoked_by` |
| `auth.session.ended` | T | — | An administrator ended another user's session (`details.reason` `admin`); the sessions the end withdrew after they had ended are named apart, as `withdrawn_ids` and `withdrawn_count` (Q-AUTHZ-262) | `session_id`, `reason`, `withdrawn_ids` |
| `user.created` | T | — | A user was created (just in time from ID-token claims, or by an administrator) | `source` (`jit`, `api`) |
| `user.updated` | T | — | Profile or group membership changed, including changes from claims at login; carries the journal flag with the pending identity links the update removed ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-041, Q-AUTH-205) | `changes` |
| `user.disabled`, `user.enabled`, `user.deleted` | T | — | User state change | — |
| `user.external_changed` | T | — | An administrator set or cleared a user's `external` flag ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-044); journal flag when it was set | `before`, `after` |
| `group.external_changed` | T | — | An administrator turned a group's switch that marks its members external on or off (R-AUTH-044); the members are not each logged; journal flag when it was turned on | `before`, `after` |
| `settings.visibility.changed` | T | — | The installation's default visibility level or its restricted levels changed ([api-and-ui.md](api-and-ui.md) R-API-056, R-API-075); journal flag when the default was lowered or a level restricted | `before`, `after` |
| `settings.registry_presets.changed` | T | — | The installation's registry presets changed ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-076); no journal entry: they decide only the buttons of a form | `before`, `after` (each the list of presets: format, displayName, url, extraHosts) |
| `authz.project.visibility_changed` | T | — | A project's visibility level changed ([authorization.md](authorization.md) R-AUTHZ-033, R-AUTHZ-036); journal flag; each repository it lowered records `authz.settings.changed` with the cause `project` | `before`, `after`, `lowered` |
| `user.avatar.set`, `user.avatar.removed` | T | — | A user set or removed their avatar or changed its cut, or an administrator removed it ([api-and-ui.md](api-and-ui.md) R-API-055, Q-AUTH-197); no journal entry | `source` (`self`, `admin`), `sha256`; for a set also `size` and `change` (`picture`, `cut`) |
| `authz.project.avatar_set`, `authz.project.avatar_removed` | T | — | A project's picture was set, its cut changed, or it was removed (R-API-055, [Q-API-627](#q-api-627--a-picture-has-events-of-its-own-for-each-kind-of-owner)); no journal entry | `project`, `projectId`, `sha256`, `size`; for a set also `change` (`picture`, `cut`) |
| `repository.avatar_set`, `repository.avatar_removed` | T | — | The same for a repository's picture | `project`, `sha256`, `size`; for a set also `change` |
| `group.created`, `group.updated`, `group.deleted` | T | — | Group record change ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-018). Claim-to-group rules are part of the login provider in the configuration file and change with a rollout, not through an event (Q-OPS-6). `group.updated` carries the journal flag with the auto-join flag before and after and the name before a rename (R-AUTH-019, Q-AUTH-198, Q-AUTH-206) | `changes` |
| `serviceaccount.created`, `serviceaccount.updated`, `serviceaccount.disabled`, `serviceaccount.deleted` | T | — | Service-account change; names as [identity-and-authentication.md](identity-and-authentication.md) registers them | `changes` |
| `technicaltoken.created`, `technicaltoken.updated`, `technicaltoken.deleted` | T | — | A technical token of a service account ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-045); its secrets are `token.*` | `changes` |
| `bastion.created`, `bastion.updated`, `bastion.disabled`, `bastion.enabled`, `bastion.deleted` | T | — | A Bastion registration was created, given a new description or new networks its Bastion connects from (`fields` names `description` or `egress`, [bastion.md](bastion.md) R-BAS-017), disabled soft or hard, enabled or deleted ([bastion.md](bastion.md) R-BAS-004, R-BAS-133, Q-BAS-61, Q-BAS-145); `resource_type` is `bastion`; `bastion.disabled` and `bastion.deleted` carry the journal flag, `bastion.updated` an optional entry when it removed networks; a Bastion token's `token.created` and `token.revoked` carry the same resource type | `source`, `description`, `egress`, `fields`, `egressBefore`, `egressAfter`, `tokensRevoked`, `mode` |
| `bastion.handover.enabled`, `bastion.handover.disabled` | T | `bastion.handover.disabled` | A Bastion registration's handover per blob was switched on or off ([bastion.md](bastion.md) R-BAS-071); `resource_type` is `bastion`; the switch-off's entry `{principalId, name}` switches the member off again after a restore ([ha-and-helm.md](ha-and-helm.md) R-HA-054) | none |
| `bastion.configuration.changed` | T | — | A Bastion registration's configuration changed ([bastion.md](bastion.md) R-BAS-093): `details.parts` names the parts (`switches.handover`, `switches.gui`, `switches.docs`, `mode`, `preset`, `flood`, `slots`, `throughput`, `anonymousCeiling`, `rules`, `profile`), `before` and `after` their values for the registration's own members, `rule` or `profile` the rule of its place or the profile whose change reached it; `resource_type` is `bastion`; the feed maps it to `settings` | none |
| `bastion.deployments.changed` | T | — | A Bastion replica's contact raised its registration's live deployments above one ([bastion.md](bastion.md) R-BAS-138), written in the contact's transaction; category `system`, not journaled; the actor is the registration; the feed maps it to `settings` | `before`, `after` (the counts), `responseBaseUrl`, `replica` |
| `bastion.sign.opened` | T | — | A Bastion did what no Bastion does and the rule had no open sign ([bastion.md](bastion.md) R-BAS-9350), written with the sign's row; category `system`, not journaled, no feed entry; the actor is the registration | `rule`, `kind` (`certain`, `likely`, `through`), `seen`, `expected`, `replica`, `address`, `firstAt` |
| `bastion.sign.continued` | T | — | An open sign was seen again; at most once an hour per registration and rule | `rule`, `count` since the last event, `lastAt` |
| `bastion.sign.closed` | T | — | A sign was closed: by an administrator, who is the actor then, or because it was quiet for 24 hours, never one of the kind `certain`; the actor is the registration then | `rule`, `firstAt` (its opening), `count`, `reason` (`acknowledged`, `quiet`) |
| `bastion.project.allowed`, `bastion.project.removed` | T | `bastion.project.removed` | An administrator allowed a project for a Bastion or took it off its list ([bastion.md](bastion.md) R-BAS-134); `resource_type` is `bastion`, `project` the project; the removal names the repositories whose choice of the Bastion went with it, and its entry `{bastionId, projectId, name, project}` takes the project off again after a restore (Q-BAS-521); the feed maps the allow to `settings`, the removal to `grants` and `settings` | `project`, `projectId`, `repositories` |
| `bastion.data_key.handed` | T | — | The main installation handed a Bastion the data key of one copy on an encrypted connection with a handover ([storage.md](storage.md) R-STOR-095, R-STOR-096): written in a transaction of its own before the answer leaves, whatever `audit.record_downloads` says, and a failed insert streams the download; category `content`, not journaled; the actor is the forward's caller (`anonymous` without a credential), the source the caller's address, `resource_type` `bastion` with the registration's principal ID, `repository`, `project` and `path` the item's; never the key, the wrap or the link | `bastion`, `replica`, `sha256`, `connection`, `storageKeyId`, `linkExpiresAt`; from 2026-11-26 `package`, `version` and `unit` where the format names them (R-OPS-054) |
| `admin_role.granted`, `admin_role.revoked` | T | — | System administration role or delegated system permission changed | `permission` |
| `authz.policy.created`, `authz.policy.updated`, `authz.policy.deleted` | T | — | Permission policy change (INV-9); names as [authorization.md](authorization.md) registers them | `changes` |
| `endpoint.exposure.created`, `endpoint.exposure.updated`, `endpoint.exposure.deleted` | T | — | Exposure rule change of an endpoint ([endpoints.md](endpoints.md) R-EP-016); updates and deletions carry the journal flag (R-EP-020) | `changes`, `endpoint`, `before`, `after` |
| `endpoint.host_roots.changed` | T | — | A replica started with `host_roots` of the default endpoint other than the ones the database recorded ([bastion.md](bastion.md) R-BAS-057, Q-BAS-579); category `config`, not journaled; the actor is `system:configuration`; the feed maps it to `settings` | `endpoint`, `before`, `after` (host to qualified repository name) |
| `endpoint.access.changed` | T | — | A replica started with other values than the database recorded for whom the default endpoint answers (`phase` `start`), or stopped with wider ones (`stop`) ([bastion.md](bastion.md) R-BAS-012, Q-BAS-69360); category `config`, not journaled; the actor is `system:configuration`; the feed maps a narrowing to `grants` or `settings` | `endpoint`, `phase`, `before`, `after` (`exposure`, `cacheFill`, `surface`, `tokenTypes`, `boundTokensOnly`, `anonymous`, `basic`, `registryTokenSeconds`, `registryKeys`: the opaque ID of each key of the ring, as the registry tokens it signs show it) |
| `authz.denied` | A | — | An authenticated principal was refused an action; with `audit.record_anonymous_denials`, also an anonymous caller, deduplicated per client address (R-OPS-015) | `operation`, `required_action`, `count`, `repeat_of` (summaries only) |
| `oidc_provider.created`, `oidc_provider.updated`, `oidc_provider.deleted` | T | — | Trusted issuer change | `changes` |
| `ci.issuer.created`, `.updated`, `.disabled`, `.enabled`, `.deleted`, `ci.mapping.created`, `.updated`, `.disabled`, `.enabled`, `.deleted` | T | — | CI issuer and identity mapping change ([ci-federation.md](ci-federation.md) R-CI-020; they replace the earlier `oidc_provider.*` and `identity_mapping.*` rows for CI); `.updated`, `.disabled` and `.deleted` carry the journal flag | `before`, `after` |
| `ci_account.connected`, `.disconnected` | T | — | An account at a CI provider connected or forgotten ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-047); `by` user, admin or configuration | `provider`, `accountId`, `login`, `how`, `by` |
| `ci_account.used`, `ci_account.provider_revocation` | A | — | A call made with a connected account's access (R-CI-038), an end of an access at the provider (logout, disconnect) with its `outcome` | `provider`, `accountId`, `call`, `count`, `trigger`, `outcome`, `status` |
| `repository.created`, `repository.updated`, `repository.deleted` | T | — | Repository configuration change; `repository.deleted` carries the journal flag ([authorization.md](authorization.md) R-AUTHZ-031, Q-AUTHZ-239). For a well-known repository of the project `upstream` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-067 to R-REPO-069): the reconcile's create and update with the actor `system:catalog` and `reason: catalog` (`accountRemoved` when it removed an account), an administrator's switch-on with `reason: switched_on`, a bulk write with `bulkId`; the removal of a system repository the catalog no longer declares, both events of the deletion with `reason: retired` and the actor `system:catalog` (R-REPO-067 step 5, Q-REPO-490); `quader migrate` applying an account of `repositories.upstream_accounts` with the actor `system:configuration`, `reason: configuration` or `configuration_removed` and `account: {source: configuration, authMode}` (R-REPO-077), never a value or a fingerprint. An update that added a member to a virtual repository, or that gave a remote another upstream address, is a `grants` entry of a Bastion's feed ([bastion.md](bastion.md) R-BAS-015) | `changes`; `membersAdded`, the qualified names of the repositories an update added to a virtual repository (at most 1000); `anotherAddress`, true when an update gave a remote another upstream address, with `upstream`: the scheme, host and port it had and has (`from`, `to`), and `pathChanged` where the path alone differs; never the path itself, which may hold a secret; `repository.created` of a remote names its server the same way, `to` alone; for a well-known repository `reason`, `accountRemoved`, `bulkId`, `account` |
| `repository.disabled` | T | — | An update set `disabled` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-004), recorded next to its `repository.updated`; journal flag (R-AUTHZ-031, Q-AUTHZ-238). A well-known repository switched off (`reason: switched_off`, with `listedBy`, the qualified names of the virtual repositories that reach it, nested ones included, at most 100, and `listedByCount`) or retired by the reconcile (`reason: retired`, actor `system:catalog`) (R-REPO-067, R-REPO-068) | `class`, `format`, `project`, and for a well-known repository `reason`, `listedBy`, `listedByCount`, `bulkId` |
| `repository.narrowed` | T | — | An update narrowed what the repository serves (patterns, `autoClaim`, virtual members, pin rules, a stronger `vulnerabilities` member, upstream keys taken out, a setting of the upstream or of uploads tightened), recorded next to its `repository.updated`; journal flag ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-061, Q-REPO-245) | `class`, `format`, `project`, `parts` |
| `repository.claims_changed` | T | — | The claims of a repository changed, through the API or by the auto claim of a first publish (R-REPO-023); journal flag with the added claims (R-REPO-061, Q-REPO-250). A change one event would not hold is several of one `claimsVersion` ([Q-REPO-5220](repositories-and-proxy.md#q-repo-5220--a-change-of-claims-is-recorded-whatever-its-size-in-as-many-events-as-it-needs)) | `source`, `added`, `removed`, `claimsVersion`; `reservations` when one changed: `reserved`, `unreserved`, `ownersAdded` and `ownersRemoved` as `{pattern, owners}`; `part` and `parts` in a change of several events |
| `repository.bastion.added`, `repository.bastion.removed` | T | `repository.bastion.removed` | A Bastion was added to or taken off a repository's member `bastions` ([bastion.md](bastion.md) R-BAS-134, [repositories-and-proxy.md](repositories-and-proxy.md) Q-REPO-491), by its Owner or by a move to another project (cause `move`); the removal's entry `{repositoryId, bastionId, name}` takes it off again after a restore (Q-BAS-521); the feed maps both to `grants` and `settings` | `bastion`, `bastionId`, `cause` |
| `repository.cache_invalidated` | T | — | R-OPS-021 | `path`, `scope`, `count` |
| `repository.cache_deleted` | T | — | A person asked to delete the cache of a disabled remote ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-045, Q-REPO-505), written with the job it queued; each file the job removes is an `artifact.deleted` with the same actor | `files`, `bytes` (what the cache held), `job` |
| `repository.upstream_account.credential_changed` | T | — | A replica read a value of a declared account's file that no replica had read before ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-077, Q-REPO-495); written in the transaction that inserts its keyed fingerprint, so a rotation is one event however many replicas read it; actor `system:configuration`; never the value or its fingerprint | `file` (`username`, `password`), `secretName`, `replaced` |
| `repository.remote_package_shadowed` | T | — | Security event: a caller holding `manage` (or `content:bypass`) gave a local repository its first version of a name that a remote member of a containing virtual repository serves ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-048); written in the commit transaction. The local repository is the `repository` column | `package`, `exposure` (the pairs `{virtual, remote}`) |
| `proxy.upstream_gone` | T | — | The upstream answered 404 or 410 for a stored document; the first such answer marks it, and the stored copy stays served, except in an npm remote with `serveRemovedVersions` false ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-029); written in the marking transaction | `path`, `variant` |
| `mirror.pass_requested` | T | — | A pass of a mirror was requested through the API ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-056); written in the transaction that records it, the caller as actor | `full`, `job` |
| `mirror.pass_completed` | A | — | A pass attempt of a mirror ended `complete`, `partial`, `bound_reached`, `offline` or `stopped` (R-REPO-053); the system as actor | `kind`, `method`, `outcome`, `packages`, `packagesFailed`, `itemsStored`, `bytesStored`, `discoveryComplete`, `job`, `versionsSkipped` (the versions the attempt's plans left out) |
| `mirror.pass_failed` | A | — | A pass attempt failed; the next one follows after the back-off (R-REPO-053) | `code`, `failures`, `nextPassAt`, `job` |
| `mirror.bound_reached` | A | — | A mirror reached its byte bound, quota or the capacity guard, once per transition (R-REPO-052) | `bound`, `usedBytes`, `limitBytes` |
| `mirror.rate_limited` | A | — | The upstream answered a pass with a rate limit; at most once per pass and hour (R-REPO-054) | `status`, `reason`, `waitSeconds`, `hinted`, `host` |
| `proxy.upstream_digest_changed` | A | — | Security event: an artifact is cached and the upstream's metadata now announces another digest, or two fetches of one artifact returned different bytes; the cached artifact is kept (R-REPO-041, R-REPO-026); at most once an hour per path and announced digest | `path`, `cachedSha256`, `announced`, `fetchedSha256` |
| `proxy.upstream_replaced` | T | — | Security event: the upstream put another file in the place of one the remote held: a Hex release, as its verified `Package` proves ([formats/hex.md](formats/hex.md) Q-HEX-74, Q-HEX-112), or a generic remote's file ([formats/generic.md](formats/generic.md) R-GENERIC-021); the held file is removed for good and the new one fetched at the next request; written in the fill's transaction, the system as actor | `path`, `cachedSha256`; `announcedSha256` where the upstream states a digest; Hex: `package`, `version`; generic, as far as each side stated them: `cachedEtag`, `upstreamEtag`, `cachedLastModified`, `upstreamLastModified`, `cachedSize`, `upstreamSize`, and `target` where the path names another file now |
| `proxy.integrity_mismatch` | A | — | Security event: a fetched artifact does not match the digest the upstream announced, or the digest its format records of it (a Go version's `h1:` hashes from its checksum database); nothing is stored (R-REPO-041) | `path`, `announced`, `computedSha256` |
| `proxy.tls_untrusted` | A | — | Security event: the certificate of the upstream is not trusted, or with `via: outbound_proxy` that of the outbound proxy on the way to it, whose name and address the event does not hold; at most once a minute per repository and host (R-REPO-047, Q-REPO-131440) | `host` (the upstream's), `via` |
| `proxy.egress_denied` | A | — | Security event: the egress address policy refused the upstream's address; at most once a minute per repository and host (R-REPO-038) | `host` |
| `package.published` | T | yes | A package version was accepted (npm publish, NuGet push, Ansible Galaxy publish, an OCI tag or the first manifest of an image name pushed by digest, a Debian package file uploaded, a Terraform module archive or provider version published, R-REPO-048; [formats/terraform.md](formats/terraform.md) R-TF-010). Journal flag with `journal_entry: optional` (R-OPS-014): journaled for local NuGet repositories only ([formats/nuget.md](formats/nuget.md) R-NUGET-033). Every producer writes the one shape `audit.Published` ([published.go](../../internal/audit/published.go)), held to the schema by `TestR_OPS_014_PackagePublishedDataIsItsSchema` | `package`, `version`, `files` (each `path`, `sha256`, `size`); `claim` and `shadowCheck` of a first version (R-REPO-048); `format` and `unit` (R-OPS-056); `copiedFrom` of a copy (R-STOR-019); a Go version's `zipHash`, `modHash` and `leftOut` ([formats/go.md](formats/go.md) R-GO-006) |
| `package.deleted` | T | yes | A package version was deleted or unpublished. Journal flag with `journal_entry: optional`, as for `package.published` | `package`, `version`; from 2026-11-26 `unit` (R-OPS-056); from 2026-12-04 `job` for a removal of a run of the system |
| `oci.manifest.deleted` | T | — | A manifest of an OCI image name was deleted, with the cascade of [formats/oci.md](formats/oci.md) R-OCI-018. Not journaled since [Q-OCI-358](formats/oci.md#q-oci-358--an-images-files-follow-the-platforms-journal-and-a-push-is-journaled-by-the-file-it-was-about): the files ride in the entry of `artifact.deleted`; written for every manifest a deletion or its cascade removes, by the system actor `removal` when no principal asked for it | `name`, `digest`, `deleted`; from 2026-11-26 `unit` (R-OPS-056) |
| `ollama.manifest.deleted` | T | — | A manifest of an Ollama model or model list was deleted, with the cascade of [formats/ollama.md](formats/ollama.md) R-OLL-005: written for every manifest that leaves the name, a list's child included, by the system actor `removal` when no principal asked for it. Not journaled since [Q-OLL-77](formats/ollama.md#q-oll-77--a-models-files-follow-the-platforms-journal-and-a-push-is-journaled-by-its-tag): the files ride in the entry of `artifact.deleted` | `name`, `digest`, `deleted`, `unit` |
| `package.metadata_changed` | T | yes | Deprecate, undeprecate, unlist, relist, yank, unyank, dist-tag set or removed | `package`, `version` (absent for a whole package: an Ansible collection), `change`; a deprecation's `reasons`, `message` (at most 1,024 characters) and `alternatePackage` (`id` and `range` for NuGet, `name` for pub and Composer), a yank's `reason` (at most 512 characters) (R-API-085) and, of a gem's yank of one platform, its `platform` (formats/rubygems.md R-GEMS-012) |
| `artifact.deployed` | T | yes | A file was stored in a local repository by any upload path. Journal flag with `journal_entry: optional`: the item store journals a person's overwrite with the content it replaced ([storage.md](storage.md) Q-STOR-800) | `path`, `sha256`, `size`, `overwritten`; from 2026-11-26 `package`, `version` and `unit` where the format names them (R-OPS-056) ; `properties` where the deploy carried any ([storage.md](storage.md) R-STOR-009), `propertiesTruncated` past the bound of Q-STOR-623 |
| `artifact.deleted` | T | yes | A file was removed or went to the trash can. Journal flag with `journal_entry: optional`: the item store journals a person's removal in a local repository on the last file of each slice ([storage.md](storage.md) Q-STOR-792); `artifact.restored` likewise for a restore from the trash can | `path`, `sha256`, `size`; from 2026-11-26 `package`, `version` and `unit` where the format names them (R-OPS-056); from 2026-12-04 `job` for a removal of a run of the system (R-OPS-056); from 2026-12-13 `trashed: true` and `operation` (the trash operation's id) for a file that went to the trash can ([storage.md](storage.md) R-STOR-022, Q-STOR-748); from 2026-12-22 `reason: unreferenced` for a file a sweep removed because no manifest names it any more ([architecture.md](architecture.md) Q-ARCH-1545) |
| `artifact.copied`, `artifact.moved` | T | yes | A file was copied or moved by the copy, the move or a version's copy ([storage.md](storage.md) R-STOR-019, R-STOR-119); repository and path are the source's; a copy that found the target unchanged records none, a move records no `artifact.deleted` of a moved file. Journal flag with `journal_entry: optional`: `{removed, replaced, stored}`, as on `artifact.deployed`: a move's removal of its source, the target's overwrite, and the stored file for a format that asks for it ([storage.md](storage.md) Q-STOR-801, [architecture.md](architecture.md) Q-ARCH-1523) | `source` (`repository`, `path`), `target` (`repository`, `path`), `sha256`, `size` |
| `artifact.delete_stopped` | A | — | The job of a large delete stopped because a batch was refused or the subject that asked was withdrawn ([storage.md](storage.md) R-STOR-018, Q-STOR-193); the subject as actor, the reason code as `reason`, outcome `denied`; what earlier batches removed stays removed | `path` (the root the request named), `reason`, `job`, `removed` |
| `artifact.downloaded` | A | — | Only with `audit.record_downloads`, one per item served (R-OPS-054), and one per body a remote delivered whole without storing it ([repositories-and-proxy.md](repositories-and-proxy.md) Q-REPO-605), and one on the file whose content a deploy by checksum linked ([storage.md](storage.md) Q-STOR-36060), and one on the blob a mount from another repository linked ([formats/oci.md](formats/oci.md) R-OCI-012); none for a file a format fetched for itself (R-STOR-015) | `path`, `sha256`; from 2026-11-26 `size`, and `package`, `version` and `unit` where the format names them (R-OPS-054); `delivery` (`link`) and `linkExpiresAt` for a download handed to a signed link of the object store ([storage.md](storage.md) R-STOR-073); `delivery` (`handover`), `linkExpiresAt`, `bastion`, `connection` and `encrypted` for one handed over to a Bastion (R-STOR-095); `delivery` (`mount`) for the blob of a mount, without a time and without the target's name. A download through a link to a stored file has the actor type `link`, the link's ID as `token_id` and its hint as the name ([storage.md](storage.md) R-STOR-113) |
| `artifact.properties_changed` | T | yes | The properties of a file or folder changed through the API, once per request whatever the number of items ([storage.md](storage.md) R-STOR-020, Q-STOR-623), or a deploy carried properties to a file whose content did not change (R-STOR-009) | `path`, `recursive`, `items`, `set` (each key with its values), `removed`; `deploy` for a deploy; `truncated` when the data hold less than the change wrote |
| `property_set.created`, `property_set.updated`, `property_set.deleted` | T | — | An administrator created, replaced or deleted a property set (R-STOR-021) | `name` |
| `property_set.repositories_changed` | T | — | The repositories a property set is assigned to changed, through the set or through a repository's settings (R-STOR-021, Q-STOR-625) | `name`, `added`, `removed` (qualified names) |
| `outbound_proxy.created`, `outbound_proxy.updated`, `outbound_proxy.deleted` | T | — | An administrator created, changed or deleted a named outbound proxy ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-037); never a value of its password | `name`; `changes` on `updated` (`proxyUrl`, `username`, `password`, `bypassHosts`, `defaultScopes`) |
| `file.link.created`, `file.link.revoked` | T | — | A link to a stored file was created, or revoked by its publisher (`reason` `revoked`) or by the delete of its file (`file_deleted`, written in the removing transaction for the links of the removed files) ([storage.md](storage.md) R-STOR-112); `resource_type` `link`; `file.link.revoked` carries the journal flag with the links' IDs; no event names the link itself | `linkId`, `hint`, `path`; `linkIds`, `reason` |
| `system.config_applied` | T | — | Configuration document applied (R-OPS-030, R-OPS-031) | `document`, `digest`, `summary`, `source` |
| `system.config_exported` | A | — | R-OPS-032 | `kinds` |
| `system.maintenance_mode_changed` | T | — | R-OPS-024 | `from`, `to`, `message` |
| `system.worker_slots_changed` | T | — | R-ARCH-016 | `from`, `to`: the chosen numbers by queue, without the queues at their maximum |
| `system.banner_changed` | T | — | R-OPS-025 | `changes` |
| `system.time_format_changed` | T | — | R-UI-251 | `from`, `to` |
| `system.release_check_changed` | T | — | R-OPS-1080 | `from`, `to` |
| `system.upstream_contact_changed` | T | — | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-11280 | `from`, `to` |
| `system.log_levels_changed` | T | — | R-OPS-012 | `levels`, `expires_at` |
| `system.task_triggered` | T | — | Manual task run, garbage collection, storage-summary refresh (a reindex records its job instead, R-REPO-016) | `task`, `job_id`, `parameters` |
| `system.support_bundle_created`, `system.support_bundle_downloaded`, `system.support_bundle_deleted` | T | — | R-OPS-027 | `bundle_id`, `include` |
| `system.caches_flushed` | T | — | R-OPS-047 (P1) | `inProcess`, `negativeRepositories` |
| `system.backup.completed` | T | revocation | A `quader backup create` run ended `completed` (outcome `success`) or `completed_with_warnings` (outcome `warning`, Q-BAK-61) ([backup-and-restore.md](backup-and-restore.md) R-BAK-014); actor `system:backup`, `replica` = the backup pod | `backupId`, `outcome`, `databaseBytes`, `blobsCopied`, `damaged`, `snapshotAt`, `manifestSha256` |
| `system.backup.failed` | T | — | A create run ended `failed` (R-BAK-014); an `interrupted` run writes none; actor `system:backup` | `backupId`, `code` |
| `system.backup.deleted` | T | — | A backup was deleted by retention or by `quader backup delete` (R-BAK-016); actor `system:backup` | `backupId`, `reason` (`retention`, `manual`) |
| `system.backup.target_adopted` | T | — | A run adopted a target of an earlier incarnation (R-BAK-002); actor `system:backup` | `previousIncarnation` |
| `system.restored` | T | — | A restore finished; written into the restored database ([backup-and-restore.md](backup-and-restore.md) R-BAK-021, [ha-and-helm.md](ha-and-helm.md) R-HA-025 for a point-in-time restore) | `source` (`backup`, `pitr`), `backupId`, `snapshotAt`, `journal` (`replayed`, or `skipped` with `--skip-revocation-journal`); a restore of a backup also `signature`, `signatureKeyId`, `acceptedUnauthenticated` (R-BAK-035), `backupRecord` (`same`, `none`, `different`) and `newerBackups` (R-BAK-020 check 8), `existingBlobs` (`refuse`, `reuse`) and `blobs` (`kept`, `copied`, `rewritten`; absent when an earlier pod ran step 3), with `reuse` `deletionsPaused` and `connections` (per connection `adopted`, `marked`, `orphans`, `orphanBytes`, `foreignKeys`, R-BAK-025) |
| `system.restore.journal_replayed` | T | — | The revocation journal was replayed after a restore (R-BAK-024, [ha-and-helm.md](ha-and-helm.md) R-HA-054) | counts per outcome, `warnings` |
| `system.deletions_paused` | T | — | The deletion pause was set by hand with `quader admin maintenance pause-deletions` ([ha-and-helm.md](ha-and-helm.md) R-HA-025, Q-HA-271); actor `system:admin`; none when it was already set | `reason` |
| `system.deletions_resumed` | T | — | The deletion pause was cleared (R-HA-025 step 7): by `quader admin maintenance resume-deletions` as the actor `system:admin`, or by **Resume deletions** on Settings › Storage as the instance administrator, subject `system/deletions` ([backup-and-restore.md](backup-and-restore.md) Q-BAK-130); none when it was not set | `pausedAt`, `reason` |
| `system.storage.connection_added` | T | — | A replica saw a connection id for the first time ([storage.md](storage.md) R-STOR-051); actor `system:replica` | `connection`, `bucket`, `prefix` |
| `storage.blob.rechecked` | T | — | An administrator had every copy of a blob read whole now (`POST /api/v1/storage/damaged-blobs/{sha256}/recheck`, [storage.md](storage.md) R-STOR-027); written in a transaction of its own before the answer, which is `500` when the insert fails ([api-and-ui.md](api-and-ui.md) Q-API-477, [Q-OPS-473](#q-ops-473--the-recheck-of-a-blob-is-an-event-of-the-registry)) | `sha256`, `contentStatus`, `copies` (each `connection`, `state`) |
| `storage.finding.acknowledged` | T | — | An administrator acknowledged an unresolved finding of a damaged copy (`POST /api/v1/storage/findings/{id}/acknowledge`, [storage.md](storage.md) R-STOR-111); written in the transaction of the acknowledgement, which resolves nothing ([Q-OPS-472](#q-ops-472--the-acknowledgement-of-a-finding-is-an-event-of-the-registry)) | `finding`, `connection`, `sha256`, `note` |
| `storage.download_links.changed` | T | when switched off | The switch of the delivery by signed links of the object store or its details changed ([storage.md](storage.md) R-STOR-014): the store of [internal/downloadlinks](../../internal/downloadlinks/store.go) records it in the transaction of the change, also for `quader admin post-restore`, which switches the delivery off unless it found every copy in its store (actor `post-restore`, Q-STOR-9110); the entry `{"enabled": false}` switches the delivery off again after a restore | `before`, `after` (each `enabled`, `minSize`, `linkLifeSeconds`, `publicAddresses`) |
| `system.storage.connection_drained` | T | — | A draining connection holds no copy any more (R-STOR-056); actor `system:worker` | `connection`, `copiesDeleted` |
| `system.storage.connection_forgotten` | T | — | `quader admin storage forget-connection` gave a connection up (R-STOR-051); actor `system:admin` | `connection`, `copies`, `queued`, `blobsMissing`, `releasedLeft` (the released copies listed for the operator, Q-STOR-543) |
| `system.storage.blob_damaged` | A | — | A read, the scrub, its recheck or the reconciliation's source found that no connection holds a blob whole any more: its content state left `ok` ([storage.md](storage.md) R-STOR-027, R-STOR-052); actor `system:replica`, outcome `warning`, reason `content_missing` or `content_corrupt`; asynchronous, written after the mark's transaction | `sha256`, `status` |
| `system.storage.keys_exported` | T | — | `quader admin storage keys export` printed the rows of `storage_keys`, sealed ([storage.md](storage.md) R-STOR-085); written in the transaction that read them, before the document leaves; actor `system:admin` | `connection` (empty for every connection), `keys`, `rootKeyIds`, `keyIds` (the identifiers the document lists, [storage.md](storage.md) R-STOR-103) |
| `system.storage.keys_imported` | T | — | `quader admin storage keys import` added the missing rows of an export and kept the equal ones (R-STOR-085); actor `system:admin` | `connections`, `inserted`, `kept`, `destroyed` (the sealed keys skipped because the database holds their connection destroyed), `stillSealed` (the destroyed keys of the file left because the database holds them, or their connection's keys, sealed), `sourceInstallation`, `otherInstallation` (R-STOR-103, Q-STOR-460) |
| `system.storage.key_generation_added` | T | — | `quader admin storage keys new-generation` made generation n + 1 of a connection's storage key active and retired generation n (R-STOR-083); actor `system:admin` | `connection`, `keyId`, `generation`, `retiredKeyId` |
| `system.storage.keys_destroyed` | T | — | `quader admin storage keys destroy` destroyed every key of a retired connection (R-STOR-099); actor `system:admin`. Journal flag with a required entry `{"connection", "keyIds", "destroyedAt"}`, so a restore destroys the keys again ([ha-and-helm.md](ha-and-helm.md) R-HA-054) | `connection`, `keyIds`, `exports` (`count`, `lastAt`), `backupListing` (`runId`, `listedAt`, `target`, or null), `retainedHoldingSealed` |
| `system.storage.versions_restored` | T | — | `quader admin storage restore-versions` removed delete markers from the blob bucket (R-HA-025 step 5, Q-HA-270); actor `system:admin`; none for a dry run or a run that removed nothing | `before`, `markersRemoved`, `restored`, `remaining` |
| `audit.exported` | T | — | R-OPS-017 | `from`, `to`, `filters`, `format` |
| `audit.read` | T | — | A read of the trail: the list of events or rows, the strip, one event, one row's events; once per principal and query in 15 minutes, the rows and the strip of one query being one look ([Q-OPS-474](#q-ops-474--a-read-of-the-trail-is-an-event-once-per-reader-query-and-window)) | `read`, `from`, `to`, `filters`, `event`, `row` |
| `webhook.created`, `webhook.updated`, `webhook.deleted` | T | — | R-OPS-038 | `changes` |
| `webhook.secret_rotated`, `webhook.tested`, `webhook.redelivered` | T | — | R-OPS-040, R-OPS-041, R-OPS-043, R-OPS-044 | `secret_name` |
| `webhook.disabled_by_receiver`, `webhook.suspended` | T | — | R-OPS-042, R-OPS-039 | `status`, `reason` |
| `vulnerability.finding.status_changed` | T | — | From M4b: a triager changed a finding's status ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-013); a change that sets or lifts a download block carries `block` | `finding`, `package`, `version`, `advisory`, `from`, `to`, `reason`, `bulk`, `block` |
| `vulnerability.finding.reopened` | T | — | From M4b: Quader returned a dismissed finding to `needs_triage` on a material advisory change (R-VULN-012) | `finding`, `advisory`, `change`, `block` |
| `vulnerability.download_blocked` | A | — | From M4b, security event: a download was refused, or counted in report mode (R-VULN-015, R-VULN-016); at most once a minute per repository, version and client address | `package`, `version`, `advisory`, `reason`, `enforced`, `stored`, `missingData`, `scanError` |
| `vulnerability.claimed_name_match` | A | — | From M4b, security event: a public advisory names a claimed internal name, once per advisory and name (R-VULN-010) | `package`, `advisory`, `kind`, `claimRepository` |
| `vulnerability.source.failed` | A | — | From M4b: an advisory sync run failed; at most once an hour per source and ecosystem (R-VULN-004) | `source`, `ecosystem`, `code` |
| `vulnerability.source.imported` | T | — | From M4b: a sync run in mode `repository` imported an item (R-VULN-005) | `source`, `ecosystem`, `sha256`, `deployedBy`, `acceptShrink` |
| `malware.found` | T | — | A scan made a blob `infected`, or named another signature for it ([malware-scanning.md](malware-scanning.md) R-MAL-026); actor `system:malware-scan`, subject the blob; journal flag with a required entry (Q-MAL-35), whose replay sets the verdict again | `sha256`, `signature`, `part`, `database`, `repositories` (up to 100 qualified names of the repositories that hold it), `repositoryCount` |
| `malware.cleared` | T | — | A rescan made an `infected` blob `clean` (R-MAL-026); actor `system:malware-scan` | `sha256`, `signature` (the old one), `database` |
| `malware.release.granted` | T | — | An instance auditor released a blob (R-MAL-021); not journaled, it widens | `sha256`, `state` (`infected`, `unscannable`, `failed`), `signature` (a find) or `reason_code` (an unscannable or failed verdict), `reason` |
| `malware.release.withdrawn` | T | — | The release of a blob was withdrawn (R-MAL-021); journal flag with a required entry `{"sha256"}`, whose replay removes the release again | `sha256`, `reason` (the release's) |
| `malware.download_blocked` | A | — | Security event: the malware gate refused a download (R-MAL-013, R-MAL-014); at most once a minute per repository, path and client address on each replica, every refusal counted in `quader_malware_downloads_refused_total`; outcome `denied`, subject the addressed repository | `path`, `sha256`, `reason` (`infected`, `not_checked`, `pending`) |
| `malware.settings.changed` | T | — | The switch **Only checked artifacts can be downloaded** changed (R-MAL-019); journal flag with an entry when it is switched on, none when it is switched off (Q-MAL-35) | `before`, `after` (each `onlyChecked`) |
| `malware.database.imported` | T | — | The task stored a new version of the signature database (R-MAL-010); actor `system:malware-database` | `version`, `files`, `builtAt` |
| `malware.database.failed` | A | — | A run of the task failed, at most once an hour per code on each worker (Q-MAL-85), or the scanners' `clamd` refused the version in use and the previous one is in use again (`database_invalid`, every time, R-MAL-010), or one scanner alone refused it and it stays (`refused_by_one_scanner`, at most once an hour per version and scanner); actor `system:malware-database`, outcome `failure` | `code`, `detail` |
| `signature.invalid` | T | — | A check made a signature invalid, once per signature ([signatures.md](signatures.md) R-SIG-006, R-SIG-039); actor `system:signatures` | `object`, `subject`, `scheme`, `role`, `reason`, `signer`, `repositories` (up to 100), their count |
| `signature.anchor.created`, `signature.anchor.updated`, `signature.anchor.removed` | T | — | A trust anchor of any scope changed (R-SIG-015 to R-SIG-019); the anchors of the Helm values by the actor `system:configuration`, the shipped ones an upgrade changed by `system:signatures`; the journal flag on a removal, and on an update that does more than add, neither for an upgrade's | `id`, `scope`, `project`, `kind`, `title`, `fingerprints`; of an update `before` and `after`; of both a new anchor and an update `narrows`, which a Bastion hears (R-BAS-015) |
| `signature.settings.changed` | T | — | The switch for project Owners changed (R-SIG-019); the journal flag when it is switched off | `before`, `after` |
| `signature.signer.blocked`, `signature.signer.unblocked` | T | — | A signer was blocked or the block lifted (R-SIG-020); the journal flag on a block | `id`, `kind`, `value`, `reason` |
| `signature.trust_root.updated`, `signature.trust_root.failed` | T, A | — | The task `signature-trust-root` or an upgrade stored a newer public Sigstore root, or the task failed, at most once a day (R-SIG-017); the journal flag when the refresh or the upgrade took something from the root or npm's keys, or let a kept version go (R-SIG-039) | `source` (`refreshed` or `release`), `tufVersion`, `targets`, `letGo` (role and version of each kept version whose key was replaced), `narrowed` (the targets it took something from); `code`, `detail` |
| `signature.attestation_refused` | A | — | Security event, outcome `denied`: an upload was refused because an attestation failed its check while the upload waited ([signatures.md](signatures.md) R-SIG-081, R-SIG-083); once per upload, naming the first refused attestation; actor the uploader | `repository`, `path`, `attestation`, `reason`, `publisher`, `identity` |
| `signature.download_refused` | A | — | Security event: a repository's gate of signatures refused a download, or answered it pending after its wait ([signatures.md](signatures.md) R-SIG-068, R-SIG-075); at most once a minute per repository, path and client address on each replica | `repository`, `path`, `sha256`, `reason` |
| `signature.download_by_writer` | A | — | Security event, outcome `warning`: a repository's gate of signatures served a download without an accepted signature only because the caller may write to the repository ([signatures.md](signatures.md) R-SIG-064, R-SIG-075, Q-SIG-240); at most once a minute per repository, path, caller and client address on each replica | `repository`, `path`, `artifact`, `sha256`, `reason` |
| `signature.release.granted`, `signature.release.withdrawn` | T | — | A holder of the triage right released an artifact for one repository's signature gate, or withdrew the release ([signatures.md](signatures.md) R-SIG-070, R-SIG-075); the withdrawal carries the journal flag, and the replay withdraws it again after a restore (R-SIG-076) | `repository`, `sha256`, `refusedReason` (the grant), `reason` |
| `signing.identity.key_created`, `signing.identity.installed`, `signing.identity.switched` | T | — | Quader's signing identity: a pending key made, an identity announced or current from an upload, an import or the files, an announced one switched ([signatures.md](signatures.md) R-SIG-047, R-SIG-048, R-SIG-057); the files' and the job's by the actor `system:signing` | `id`, `subject`, `names`, `keySha256`, `keyType`; `source`, `state`, `issuer`, `notAfter`, `fingerprint`, `keyType`, `npmKeyId` (a P-256 key only); `previous` |
| `signing.identity.removed`, `signing.identity.retired` | T | — | The current identity removed, a previous one retired (R-SIG-048); both carry the journal flag, and the replay withdraws the identity again after a restore (R-SIG-059) | `id`, `fingerprint`; `signatures` (their count) |
| `signing.identity.refused`, `signing.failed` | A | — | A pair of the files failed R-SIG-045, once per content; work of the job `signing` reached its last attempt, at most once an hour per kind and code (R-SIG-046, R-SIG-049) | `reason`, `check`, `fingerprint`; `kind`, `code`, `count` |
| `limits.profile.created`, `limits.profile.updated`, `limits.profile.deleted` | T | — | A profile of the download limits changed ([usage-and-limits.md](usage-and-limits.md) R-LIM-031) | `key`, `changes` |
| `limits.assignment.created`, `limits.assignment.updated`, `limits.assignment.deleted` | T | — | A rule at the instance, a project or a repository changed, by the API or by the task `limits-cleanup` (R-LIM-032) | `place`, `who`, `profile`, `overrides`, `capped` |
| `limits.ceiling.changed` | T | — | A remote repository's ceilings changed (R-LIM-015) | `repository`, `before`, `after` |
| `limits.project_maximum.changed` | T | — | A project's maximum was set, changed or removed (R-LIM-016) | `project`, `before`, `after` |
| `storage.quota.changed` | T | — | A project's storage quota was set, changed or removed by an instance administrator ([storage.md](storage.md) R-STOR-029); a repository's quota is a member of its document and changes with `repository.updated` | `project`, `before`, `after` (bytes, `null` for none) |
| `storage.quota.reached` | T | — | The task `quota-watch` found a repository or a project at or above its storage quota, once per transition (R-STOR-029); actor `system:worker`, outcome `warning` | `scope`, `quota`, `limitBytes`, `usedBytes` |
| `storage.quota.cleared` | T | — | The task found the scope below its quota again, once per transition (R-STOR-029); actor `system:worker` | `scope`, `quota`, `limitBytes`, `usedBytes` |
| `storage.capacity.changed` | T | — | An administrator changed the capacity guard's levels (`PUT /api/v1/settings/storage`, [storage.md](storage.md) R-STOR-029); only when a level changed | `warnPercent`, `limitPercent` (each `from`, `to`) |
| `storage.trash.changed` | T | — | An administrator changed the trash can's settings (`PUT /api/v1/settings/storage`, [storage.md](storage.md) R-STOR-022, Q-STOR-749); only when the member changed | `enabled`, `retentionDays` (each `from`, `to`) |
| `storage.capacity.warning` | T | — | The task `quota-watch` found the stored bytes at or above the guard's warning level, coming from below or from the refusal level, once per transition (R-STOR-029); actor `system:worker`, outcome `warning` | `capacityBytes`, `usedBytes`, `levelBytes`, `warnPercent`, `limitPercent` |
| `storage.capacity.limit_reached` | T | — | The task found them at or above the refusal level, once per transition; uploads and new cache fills are refused (R-STOR-029); outcome `warning` | `capacityBytes`, `usedBytes`, `levelBytes`, `warnPercent`, `limitPercent` |
| `storage.capacity.cleared` | T | — | The task found them below the warning level again, or no capacity stated any more, once per transition (R-STOR-029) | `capacityBytes`, `usedBytes`, `warnPercent`, `limitPercent` |
| `limits.mode.changed` | T | — | The mode switched between `audit` and `enforce` (R-LIM-026) | `before`, `after` |
| `limits.settings.changed` | T | — | The block time changed (R-LIM-025) | `before`, `after` |
| `limits.block.started` | A | — | A budget key was blocked after too many refused requests (R-LIM-025) | `subject`, `place`, `until`, `refused`, `limit` |
| `limits.block.lifted` | T | — | A block was lifted (R-LIM-025) | `subject`, `place`, `block` |
| `limits.usage.set_aside` | A | — | A row of the usage store that the store refused for its data, such as a sum past the range of `bigint`, was dropped by the usage buffer's flush or not folded by `limits-cleanup`, so that it holds no other row (R-LIM-028); actor `system`, outcome `failure` | `table`, `error`; a row's `bucketStart`, `subject`, `place`, `repository`, `counts` or `figure`, `mode`, `count`; a group's `day`, `repository`, `subjectKind` |
| `technicaltoken.created`, `technicaltoken.updated`, `technicaltoken.deleted` | T | — | A technical token of a service account changed ([identity-and-authentication.md](identity-and-authentication.md) R-AUTH-045) | `account`, `name` |
| `vulnerability.advisory.kind_changed` | T | — | The kind of an advisory alias group changed because its canonical record changed (R-VULN-006, Q-VULN-61) | `ecosystem`, `advisory`, `previous`, `from`, `to`, `members` |

</details>

P1 features add their events when they ship, under R-OPS-014: `artifact.cached` (webhook only, no
audit),
`container.tag_pushed`, `container.tag_deleted`, `build.uploaded`, `build.deleted`,
`build.promoted`, and the retention events of [storage.md](storage.md).

**Acceptance criteria:** for every row, an integration test performs the triggering action and
finds exactly one matching event, with `actor_type`, `outcome` and the listed keys filled in.

### R-OPS-017 · Audit query, export and retention
Priority: **MVP** · Covers: OPS-023

API (requires `audit:read`, the capability of R-AUTHZ-010; a system administrator holds it implicitly):

| Method and path | Parameters | Response |
|---|---|---|
| `GET /api/v1/audit/events` | `from`, `to` (default: the last 24 h), `action` (exact, or a prefix ending in `.*`), `category`, `outcome` (`success`, `failure`, `denied`, `warning`), `actor` (a UUID is a principal's ID, anything else an actor's name; Q-OPS-452), `token` (the ID of the token the actor presented), `address` (an IPv4 or IPv6 address or a network in CIDR notation that holds the client's address, `<<=`; host bits ignored), `project`, `repository` (qualified name `<projectKey>/<repoKey>`), `resourceType`, `resourceId`, `traceId`, `limit` (≤ 1000, default 100), `cursor` | `200 {"items":[…],"nextCursor":"…"}`, newest first; `422` naming `token` or `address` for a malformed one |
| `GET /api/v1/audit/events/{id}` | — | `200` one event; `404` |
| `GET /api/v1/audit/events/export` | `from`, `to` (both required, range ≤ 400 days), the same filters, `format=jsonl` (default) or `csv`; or `row` (the first event of one row of several events, R-OPS-055) with `format` alone | `200` streamed as [JSON Lines](https://jsonlines.org/) (`application/x-ndjson`) or CSV, oldest first, one line per event (a download one line per item, R-OPS-054); with `row` every event of that row; `400` for a missing or oversized range; `422` for a range or a filter beside `row`; `404` for a row that does not exist |
| `GET /api/v1/audit/rows` | the filters, `limit` and `cursor` of the query | `200 {"items":[{"event":…,"group":…}],"nextCursor":"…"}`, the rows of the screen: one act of several items (a download, a push or a publish, a delete) is one row (R-OPS-055, R-OPS-056) |
| `GET /api/v1/audit/rows/{id}/events` | `limit`, `cursor` | `200` the events of the row whose first event is `id`, oldest first (R-OPS-055, R-OPS-056); `404` |
| `GET /api/v1/audit/timeline` | the range (at most 400 days) and the filters of the query | `200 {"from","to","cellSeconds","cells":[{"start","events"}]}`: the events of the filters per cell, every cell present, oldest first, the last ending at `to`; a cell is the shortest of 1 and 5 min, 15 min, 1 h, 6 h, 1 day, 3 days, 1 week and 30 days that cuts the range into at most 52 (the screen's strip, R-UI-037) |

```json
{
  "id": "01933b1e-7c2a-7f4e-9d1b-6a2f0c9e8b11",
  "occurredAt": "2026-10-28T11:58:02.417Z",
  "action": "package.published",
  "category": "content",
  "outcome": "success",
  "actor": {"type": "ci", "id": "5f0e…", "name": "ci:gitlab-internal/acme-publish", "tokenId": "c41d…", "authMethod": "bearer"},
  "source": {"ip": "10.12.4.7", "userAgent": "npm/11.6.0 node/v24.11.0 linux x64 workspaces/false"},
  "traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
  "replica": "quader-packages-6f9c7d8b5-x2v4q",
  "resource": {"type": "package", "id": "web/npm-local/@acme/ui@2.4.0", "name": "web/npm-local/@acme/ui"},
  "project": "web",
  "repository": "web/npm-local",
  "details": {"package": "@acme/ui", "version": "2.4.0", "files": [{"path": "@acme/ui/-/ui-2.4.0.tgz", "sha256": "…", "size": 48213}]}
}
```

- **The resource's name.** An event keeps the name its producer gave the resource beside its identifier (`resource.name`, the column
  `resource_name` of migration 00197: a user's username beside its ID, a repository's `<project>/<key>`), as it was when the event was
  written, so the screen links a target by the name its page takes; an event written before has none.
- **The search's indexes.** The token and the address are columns of every event (`token_id`, `source_ip inet`); migration 00197 gives
  each an index of its own, newest first within it (`audit_event_token_idx`, `audit_event_address_idx`), so the list, the export and the
  strip read the events of a token, an address or a network and no other: PostgreSQL turns `<<=` into the bounds of the network on the
  B-tree over `inet`, for either family. Measured in [developer/audit.md](../developer/audit.md#the-search-and-the-strip).
- **The strip's counts** are one aggregate (`date_bin` over the range, grouped by cell) through the index of the filter that is set,
  or through the time of every event where none is. Without a filter its cost grows with the events of the range; a count that the
  request's statement bound (`database.request_statement_timeout`, R-ARCH-019) ends is `503 database_timeout`, and the screen says so.
- **Exports are audited.** Every export writes `audit.exported` with its range and filters, or its `row`.
- **Reads are audited.** A read of the list of events or of rows, of the strip, of one event or of one row's events that answers writes `audit.read`
  with the reader, the query (the range and filters as given, or the event or row) and the time, before the answer is sent; a read that
  cannot be recorded is not answered. It is written once per principal and query in 15 minutes, across the replicas, so the next page
  and the screen's live refresh (R-UI-213) write nothing new; the range counts at the grain of a quarter of an hour, so a range that
  moves with the clock is a new query each quarter of an hour ([Q-OPS-474](#q-ops-474--a-read-of-the-trail-is-an-event-once-per-reader-query-and-window)).
  The rows and the strip of the same filters and range are one look, which the screen makes by reading both when it opens: the first of
  the two writes the event with its own `read`, the other adds nothing (Q-OPS-474, follow-up of 2026-12-05).
  Built: [reads.go](../../internal/audit/reads.go), `recordRead` in [audit_api.go](../../internal/api/v1/audit_api.go);
  `TestR_OPS_017_AReadsWindowKeysThePrincipalAndTheQuery` (unit, [reads_test.go](../../internal/audit/reads_test.go)),
  `TestR_OPS_017_AReadOfTheTrailIsAnEventOncePerQueryAndWindow` ([reads_test.go](../../test/integration/audit/reads_test.go)).
- **Long exports and drains** follow [api-and-ui.md](api-and-ui.md) R-API-017 and the streamed
  downloads of R-API-051. The export is ordered by `(occurred_at, id)`, which the primary key of
  `audit_event` already indexes, and read in keyset batches. Each batch is one short query on a
  main-pool connection, and the connection is returned before the batch is written to the client
  ([architecture.md](architecture.md) R-ARCH-019). No export therefore holds a connection or a
  long transaction while the client reads, concurrent exports add no connections (INV-12), and
  partition maintenance never waits behind an export (R-OPS-015). The answer is sent with chunked
  transfer coding (or as an HTTP/2 stream), so a cut export is visibly incomplete. A drain cuts an
  export at most once per evicted replica; the client resumes on any replica with an inclusive
  `from` set to the `occurredAt` of its last complete line and drops the lines whose `id` it
  already has. Each batch is its own snapshot: an event whose transaction commits after the batch
  that covers its time is not in that export, so a range that ends further back than the longest
  write transaction is complete (R-API-051).
- **Push to a SIEM** goes through the `log: audit` stream and the platform's log shipping. The
  export endpoint covers pulls and backfills.
- **Retention.** The `audit-retention` task calls `audit_maintain_partitions()` (R-OPS-015), which
  drops whole partitions whose newest possible timestamp is older than the stored
  `audit.retention_days`. `0` keeps events for ever. Values below 90 log a warning at startup. A
  changed value takes effect after the next `quader migrate`, which the chart runs on every upgrade.
- **Restore.** Audit events live in PostgreSQL with the backup export class `data`, so a Quader
  backup and a point-in-time restore bring them back as of their snapshot
  ([backup-and-restore.md](backup-and-restore.md) R-BAK-001, [ha-and-helm.md](ha-and-helm.md)
  R-HA-025). Events written after the snapshot exist only in the `log: audit` stream, which is one
  more reason to ship it outside Quader (H-39).
- **UI.** The UI offers an audit view backed by this API ([api-and-ui.md](api-and-ui.md)).

```yaml
audit:
  retention_days: 365             # default (proposed); 0 = keep for ever
```

**Acceptance criteria:**

- `curl -s -H "Authorization: Bearer $AUDITOR_TOKEN" 'https://quader.example.com/api/v1/audit/events/export?from=2026-10-01T00:00:00Z&to=2026-11-01T00:00:00Z' | jq -c .action | sort | uniq -c`
  lists the month's actions. The export itself appears as `audit.exported`.
- An export of 200,000 events read with `curl --limit-rate 200K` is cut by deleting the serving
  pod. A second request with `from` set to the last complete line's `occurredAt`, with the IDs
  already received dropped, completes it, and the union holds each event of the range exactly
  once. Meanwhile `pg_stat_activity` shows no connection of the pod `idle in transaction` and none
  held for longer than one batch query.
- With `retention_days: 30` and a test clock advanced by 62 days, the oldest month's partition is
  gone after the task runs.
- A token without `audit:read` gets `403`.

### R-OPS-054 · A download is audited per item, and its events name their unit
Priority: **P1** · Covers: quader-only

The owner, 2026-11-26, about 10:33 (W33), asked whether the audit log should keep one event per item served or one per download, after
his rule of the morning (W31, R-OPS-049: "Alle Downloads sind überall in Quader zu logischen Einheiten zusammen zu fassen"): "Option A,
klarer Fall". Option (a) was: store per item as before, show a download as one row on the audit log's screen with its items folded under
it. Record: [Q-OPS-437](#q-ops-437--the-audit-keeps-one-event-per-item-served-and-shows-a-download-as-one-row),
[ADR-297](../decisions.md#adr-297--the-audit-log-shows-a-download-as-one-row-and-keeps-one-event-per-item).

- **What is stored does not change.** With `audit.record_downloads: true` an `artifact.downloaded` is written for every item served
  (R-OPS-015): a pull of an image writes one per manifest and one per blob, as before. Its columns, its export (one line per item), the
  read of one event, its retention and its webhook-free registry entry are those of R-OPS-014 to R-OPS-017. An audit record is evidence,
  and it stays as fine as the act was: every item a caller received is an event of its own with its path and its SHA-256, which an
  auditor can still prove one by one. The owner's rule is about what a person reads; R-OPS-055 is that.
- **The event names its unit**, from 2026-11-26 on, in four new members of `details` that the host sets for every format
  ([Q-OPS-440](#q-ops-440--an-event-of-a-transfer-names-its-unit-and-its-size-from-now-on)):
  - `size`: the item's size in bytes;
  - `package`, `version`: the package and the version the repository's format classifies the item's path in; where the path names no
    version, the version the request was allowed to read (the tag of a remote's manifest, whose fetch is counted on the manifest's
    digest, R-API-079); none of the two for an item of no package;
  - `unit`: the unit of R-OPS-049 the item belongs to, by the format's declaration (R-OPS-053): an image's name for `DownloadUnitImage`
    (OCI), `<name>@<version>` for `DownloadUnitVersion` (npm, NuGet, Debian, Ansible Galaxy), none for a format whose unit is a file
    (generic), for an item of no package and for a download by path through the files API (`/api/v1/files/…`).
- The same four are written on `bastion.data_key.handed` (the trace of a data key handed to a Bastion, R-STOR-096), and `package`,
  `version` and `unit` on a download a Bastion reports (R-BAS-016), classified by the repository's format on the main installation.
- **An event written before** names none of them. It is shown as a row of its own, as before.

Acceptance criteria:

- Unit (`internal/items`, `TestR_OPS_054_ADownloadEventNamesItsUnitAndSize`, milliseconds): `artifact.downloaded` carries `path`, `sha256`,
  `size`, `package`, `version` and `unit` as the host named them, and no `package`, `version` or `unit` for an item of no package.
- Unit (`internal/formathost`, `TestR_OPS_054_TheUnitOfADownloadIsTheFormats`, milliseconds): an OCI blob and a manifest name the image as
  their unit and no version, a tag's item names its tag, a manifest fetched by a tag names the tag the request was allowed to read; an npm
  tarball names `<name>@<version>`; a generic file names no unit.
- Integration (area `audit`, `TestR_OPS_055_ADownloadIsOneRowAndItsEventsStayOnePerItem`, about 2 s): the events list holds every item of
  every download that was written.

### R-OPS-055 · The audit log shows a download as one row
Priority: **P1** · Covers: quader-only

- **A row is an event, or a download.** The audit log's screen (R-UI-037) reads `GET /api/v1/audit/rows`: every event of the filter is a
  row of its own, except that the events of one download are one row
  ([Q-OPS-438](#q-ops-438--the-rows-are-a-read-of-the-server-over-the-stored-events)). R-OPS-056 extends the mechanism to a push, a
  publish, a delete and the allowed writes: what this requirement says of a download holds for every act there, by the act's key.
- **A download** is the events of one action of a transfer (`artifact.downloaded`, and `bastion.data_key.handed`, whose keys of one pull are
  a row of their own beside its download, [Q-OPS-445](#q-ops-445--the-data-keys-handed-for-a-pull-are-a-row-of-their-own)) that name
  one unit and were written for one caller, each within a minute of the one before
  ([Q-OPS-439](#q-ops-439--a-download-is-one-unit-one-caller-and-items-at-most-a-minute-apart)):
  - its key is the act (for a download its action), the repository, `details.unit` and the caller: the actor's kind, its principal, its
    name, the token it used and the address it came from (`audit_row_key`, migration 00144, which replaced 00142's `audit_download_key`);
  - its items are the events of its key from its first one on, each at most `audit.DownloadGap` (60 s) after the one before; a pause of
    more ends it, and the next event of the key begins another. No client sends an ID of its act, so the time decides: two downloads of
    one unit by one caller less than a minute apart are one row, with the items of both, and a pull in which no item ends for more than a
    minute (one layer of several gigabytes on a slow link) is two. No event is lost by it: the events list, the row's events and the
    export hold every item with its time and trace ID;
  - an event of a refusal (`malware.download_blocked`, `signature.download_refused`, `vulnerability.download_blocked`,
    `remote.delivery.refused`, `authz.denied`) and every event that is not a transfer stay rows of their own
    ([Q-OPS-442](#q-ops-442--a-refusal-and-every-event-of-another-kind-stays-a-row-of-its-own));
  - an event that names no unit (written before R-OPS-054, or of a format whose unit is a file) is a row of its own.
- **Stable.** The rows are a function of the stored events alone: the same events form the same rows, read now or a year later, on any
  replica, whichever replicas served the items (the items of one pull are served by several). No window of the read's time and no
  state of a process is part of it ([Q-OPS-439](#q-ops-439--a-download-is-one-unit-one-caller-and-items-at-most-a-minute-apart)).
- **Order and paging** ([Q-OPS-441](#q-ops-441--a-row-stands-at-its-first-event-and-no-page-cuts-it)). Rows are newest first by
  their first event's `(occurredAt, id)`; the cursor is that of the last row's first event. A page holds `limit` rows, however many
  events its downloads hold, and **Load more** counts rows. A page never cuts a download: its items are read from its first event on,
  whichever page holds the row. A download that goes on grows in its row, which stays where it began.
- **Filters** are those of `GET /api/v1/audit/events`; they choose the events, and the rows join what they chose. The filters that are
  the same for every item of a download (action, category, outcome, actor, repository, resource) keep its row whole; a filter by trace ID
  leaves the one item of that request. A range whose start lies inside a download shows its items from its first one in the range; a
  range's end ends a download's items.
- **What a download's row carries** (`AuditGroup`, `act` `download`): its first event; `unit`, `package` and `version` (the first version
  or tag any of its items names; without one the digest of its first item, Q-OPS-444: the index's where the client resolved the tag with
  `HEAD`, which is no download, and a blob's where the row begins with one) and `versions` (how many distinct ones they name); `items`,
  the number of its items, at most 1,000
  (`more` when the download goes on beyond them); `size`, the sum of its items' sizes (null when one carries none); `lastAt`, its last
  item's time; `first`, its first ten items with their event's ID, time and action, path, SHA-256, version, size, replica and delivery.
- **One download's events**: `GET /api/v1/audit/rows/{id}/events` (until R-OPS-056 `…/downloads/{id}/events`), `id` the first event's,
  lists every event of the download, whole, oldest first, paged; an ID that begins no row of several events answers `404`
  ([Q-OPS-443](#q-ops-443--a-downloads-events-are-read-from-its-first-event-oldest-first)).
- **What stays single.** `GET /api/v1/audit/events`, `GET /api/v1/audit/events/{id}` and `GET /api/v1/audit/events/export` are
  unchanged: one event per item, the export one line per item. The rows are an addition for the screen.
- **Access.** Both operations take `audit:read`, the capability of the events (R-OPS-017), enforced before the handler: a reader of a row
  may read every event in it, and nobody reads an item through a row whom the events list would refuse.
- **The statements** read the index `audit_event_row_idx` (the key, `occurred_at`, `id`, only the events of a grouped action that name a
  unit; until R-OPS-056 `audit_event_download_idx`): the page's rows are the events of the filter newest first that have no predecessor of their key within the gap (one index probe
  each), and each download's items one probe per item. A page costs its events and its downloads' items, never the table.

Acceptance criteria:

- Integration (area `audit`, `TestR_OPS_055_ADownloadIsOneRowAndItsEventsStayOnePerItem`, two writers of two replicas, 33 events of a few
  hundred bytes, about 2 s): a pull of 13 items served alternately by two replicas is one row named by its tag, with 13 items, their summed
  size, its first ten and its last time; an anonymous pull of the same image beside it, each package of an npm install and a pull of the
  same image by the same caller 90 s later are rows of their own; a refusal, an event before the unit and any other event are single
  rows; page sizes of 1, 2, 3, 5 and 100 give the same rows; the filters by actor, outcome and trace and a range that starts inside the
  pull; the same rows after newer events, and a download that grows grows in its row; a download's events, paged by five, are its
  13 events oldest first, any other ID is not found, and a cursor of another download is refused; the data keys handed for a pull are a
  row of their own beside its download.
- Integration (area `audit`, `TestR_OPS_017_PermissionAndFilters`): a caller without `audit:read` is refused on both operations (403, 401
  without credentials), the auditor and the administrator read them; an event that begins no download is a row without a download, and
  its ID is no download.
- Integration (area `ociremote`, in `TestR_OPS_049_AnImageIsOneDownload`, the stub's image `acme/b:1.0`, a few kilobytes): a client's pull
  served by a replica of the role `all` writes one `artifact.downloaded` per item, its tag's manifest among them; read on a replica of the
  role `api`, the rows hold one row of the pull named `1.0` with every item, and the download's events are all of them.
- Unit (`web`, [audit-log.spec.ts](../../web/src/app/features/audit/audit-log.spec.ts), the describe "R-OPS-055 a download is one row",
  milliseconds): see R-UI-037.

### R-OPS-056 · The audit log shows a push, a publish and a delete as one row too
Priority: **P1** · Covers: quader-only

The owner's rule of 2026-11-26 (W31, R-OPS-049: "Alle Downloads sind überall in Quader zu logischen Einheiten zusammen zu fassen … Einen
Download in vielen kleinen Dateien anzuzeigen, macht den gesamten prozess unübersichtlich") and his choice for the downloads (R-OPS-054,
"Option A, klarer Fall") hold for the changes too: the stored events stay one per file and per version, and the screen shows one act of a
person on one unit as one row ([Q-OPS-446](#q-ops-446--a-push-a-publish-and-a-delete-are-one-row-and-their-events-stay-one-per-file)).
Nothing an auditor can prove gets weaker: `GET /api/v1/audit/events`, `GET /api/v1/audit/events/{id}` and the export are unchanged, one
event and one line per file, per version and per decision.

- **The acts** ([Q-OPS-447](#q-ops-447--the-key-of-a-row-holds-the-act-so-a-pushs-files-and-its-version-are-one-row)). The key of a row
  (`audit_row_key`, migration 00144, since 00196 over the event's details, since 00357 of SHA-256) holds the act an action is
  part of, not the action, so that the events of different actions of one act join:

  | Act (`group.act`) | Its actions | The row's word |
  |---|---|---|
  | `download` | `artifact.downloaded` | Downloaded |
  | `datakeys` | `bastion.data_key.handed` (a row beside its download, Q-OPS-445) | Data keys handed |
  | `push`, `publish`, `upload` | `artifact.deployed`, `package.published`, `npm.publish` | Pushed (the version published by a format whose clients push: OCI, NuGet), Published (npm, Ansible Galaxy, Debian), Uploaded (files that published no version) |
  | `delete` | `artifact.deleted`, `oci.manifest.deleted`, `deb.package.deleted`, `npm.unpublish`, `package.deleted`, `ansible.version.deleted`, `ollama.manifest.deleted` | Deleted |
  | `writes` | `authz.write.allowed` (a row beside the act it decided, [Q-OPS-448](#q-ops-448--the-allowed-writes-of-an-act-are-a-row-of-their-own-beside-it)) | Writes allowed |
  | `reads` | `authz.read.allowed`, recorded with `authz.audit.reads: all` (a row beside the download it decided, as the writes are; since 2026-12-04) | Reads allowed |

  A row's facts are R-OPS-055's: its first event, its unit, package and first version, `versions` (the distinct versions its items name),
  its items (at most 1,000, `more` beyond), `size` (the sum of its files' sizes: the events of a version, a manifest or a decision carry
  none of their own and are not counted), its last item's time and its first ten items, each with its action, path, digest (a file's, a
  manifest's, a version's first file's) and version. `package.published` names its `format`, which decides between Pushed and Published.
  `units` counts the distinct units its items name and `job` names a run's job (below).
- **The unit of a change**, written from 2026-11-26 on as `details.unit` with `package` and `version` where the format names them:
  - a push: the unit of R-OPS-049 by the format's declaration (an image's name, a version's `<name>@<version>`), on the files' events by
    the item store (`items.Options.Units`, the format's classification and declaration as a download names it) and on the version's event
    by the format's producer, the same string;
  - a delete: the package ([Q-OPS-449](#q-ops-449--the-unit-of-a-delete-is-the-package-so-a-delete-of-a-package-is-one-row)), so that a
    delete of a package of several versions is one row naming them ("3 versions");
  - a file of a format whose unit is a file (generic): its folder, `<folder>/` (`/` for the root): the folder an upload wrote it into, the
    folder a delete named ([Q-OPS-450](#q-ops-450--a-change-of-a-format-whose-unit-is-a-file-names-its-folder));
  - an allowed write and, since 2026-12-04, an allowed read: its package, else the folder of its path.
  A file of no package in a package format names none and stays a row of its own. As for a download (R-OPS-055), two changes of one unit by
  one caller less than a minute apart are one row: deletes of two versions of one package, pushes of two tags of one image, the allowed
  writes of a push and a delete on one package. A tree of files a client uploads is a row per folder it writes into.
- **A run of the system is one row** (since 2026-12-04, migration 00196). The job worker names the job in its handler's context
  (`audit.WithJob`), and the writer adds `details.job` to every event of a delete that a system actor writes there; the key takes the job in
  place of the unit, so a retention run, the cleanup of a remote's examined versions or the sweep of a registry that removes 500 packages
  is one row naming the first and "and 499 more"; a run that removes nothing for more than a minute goes on in a row of its own, and a system
  actor's removal outside a job names no job and joins by its unit. A person's delete that runs as a job stays a row per package, as the
  same delete run at once does.
- **The filters choose the events, and a row joins what they chose**
  ([Q-OPS-451](#q-ops-451--the-filters-apply-to-a-rows-every-event-and-the-callers-name-is-part-of-its-key)): the filters of the action,
  its prefix, the category, the outcome, the resource and the trace apply to the predecessor test and the walk as to the event (the
  repository and the actor are parts of the key), so that a filter by `package.published` shows a push's version as a row of one item and a
  filter by `category=authz` shows the writes. The key holds the caller's name besides its principal, so that two system actors without a
  principal (a retention run and the purge of the trash) are two callers. The events of one row are read by
  `GET /api/v1/audit/rows/{id}/events` (R-OPS-055's read, renamed from `…/downloads/{id}/events`), whole and without a filter.
- **What stays single**: a refusal (Q-OPS-442), an allowed read written before 2026-12-04, the claim of a namespace by a
  first version (`repository.claims_changed`), every other change (a dist-tag, a deprecation, an unlist), and an event written before
  2026-11-26.
- **What one act writes, per format**, measured by doing it (integration area `audit`,
  `TestR_OPS_056_APushAndADeleteAreOneRowInEveryFormat`, two replicas, the protocol's own requests with payloads of a few hundred bytes):

  | Format, act | Events | Rows |
  |---|---|---|
  | OCI, a push of an image of *n* layers by its tag (one request per blob, then the manifest) | `artifact.deployed` *n* + 3 (the config, the layers, the manifest, the tag), `authz.write.allowed` *n* + 3, `package.published` 1; the first version of a name `repository.claims_changed` 1 | Pushed (*n* + 4 items), Writes allowed (*n* + 3) |
  | OCI, the delete of a manifest by its digest | `artifact.deleted` 2 (the manifest, its tag), `oci.manifest.deleted` 1, `authz.write.allowed` 1 | Deleted (3), named by the tag |
  | npm, a publish | `artifact.deployed` 1 (the tarball), `npm.publish` 1, `authz.write.allowed` 2 | Published (2), Writes allowed (2) |
  | npm, the delete of a package of three versions from its screen (the items API on the package's folder) | `artifact.deleted` 3, `npm.unpublish` 3, `authz.write.allowed` 1 | Deleted (6, "3 versions") |
  | NuGet, a push | `artifact.deployed` 2 (the `.nupkg`, the `.nuspec`), `package.published` 1, `authz.write.allowed` 2 | Pushed (3), Writes allowed (2) |
  | NuGet, its symbols pushed after it | `artifact.deployed` 1 (the `.snupkg` at its version's path, the same unit) | joins the push's row (`TestR_NUGET_020_ASymbolPushIsStoredLinkedAndQueuedForIndexing`) |
  | NuGet, a delete (`deleteMode: delete`) | `artifact.deleted` 2, `package.deleted` 1, `authz.write.allowed` 3 | Deleted (3) |
  | Debian, an upload of a package file | `artifact.deployed` 1, `package.published` 1, `authz.write.allowed` 1 | Published (2), Writes allowed (1) |
  | Debian, the delete of the file | `artifact.deleted` 1, `deb.package.deleted` 1, `authz.write.allowed` 1 | Deleted (2) |
  | Ansible Galaxy, a publish | `artifact.deployed` 1, `package.published` 1, `authz.write.allowed` 1 | Published (2), Writes allowed (1) |
  | Ansible Galaxy, the delete of a version | `artifact.deleted` 1, `ansible.version.deleted` 1, `authz.write.allowed` 1 | Deleted (2) |
  | generic, three files uploaded into one folder one after another | `artifact.deployed` 3, `authz.write.allowed` 3 | Uploaded (3, the folder), Writes allowed (3) |
  | generic, the delete of a folder | `artifact.deleted` 3, `authz.write.allowed` 1 | Deleted (3, the folder) |

  W33's "about one `artifact.deployed` per blob and manifest" for a `docker push` is *n* + 3 for an image of *n* layers: the config and
  the tag's item are files too. A NuGet symbols package is pushed to the symbols endpoint and classified by no package: its file is a row
  of its own. A Debian source package is not uploaded to a local repository; its files reach the log only as downloads from a remote.

Acceptance criteria:

- Integration (area `audit`, `TestR_OPS_056_APushAndADeleteAreOneRowInEveryFormat`, a replica of the role `all` that serves the
  protocols and writes the events, a replica of the role `api` that reads, about 4 s): the table above, the events counted by action and
  the rows by act, unit, version and items; no event of a push or a delete is a row of its own; a push's row's events are every event of
  it; a reader of the repositories without `audit:read` is refused the rows, a row's events and the events (403).
- Integration (area `audit`, `TestR_OPS_056_AChangeIsOneRowAndTheFiltersChooseItsEvents`, 16 events inserted with their times, about
  1 s): a push is one row with its version, its writes another; two system actors' deletes of one package at once are two rows; the
  allowed reads of a pull are one row; a retention run's removals of three packages are one row naming three units and the job; a filter
  by action, by category, by kind of resource and by an actor's name keeps what it chose of an act as a row; a row's events are every
  event of its act whatever filter showed it; the second file of a push begins no row.
- Unit (`internal/audit`, `TestR_OPS_056_TheStatementsNameTheGroupedActions`, `TestR_OPS_056_AGroupNamesItsActAndItsUnit`,
  milliseconds): the statements, the index and the key's act name the actions of `GroupedEvents`; a group names its act, unit, versions,
  units, job and the bytes of its files; `TestR_OPS_056_ARunsRemovalsNameItsJob`: a system actor's delete in a job's run names the job, a
  person's delete in a job and a removal outside a job name none. Unit (`internal/items`, `TestR_OPS_056_AChangeNamesItsUnit`; `internal/formathost`,
  `TestR_OPS_056_APushsFilesNameTheUnitOfItsVersion`; `internal/authz`, `TestR_OPS_056_AnAllowedWriteAndReadNameTheirUnit`,
  microseconds): the unit of a push's file equals its version's event's, a delete names the package, a generic file its folder, a write
  and a read their package.
- Unit (`web`, [audit-log.spec.ts](../../web/src/app/features/audit/audit-log.spec.ts), the describe "R-OPS-056 a push, a publish and
  a delete are one row", milliseconds): see R-UI-037.

## Tracing

### R-OPS-018 · Trace context and OpenTelemetry export
Priority: **MVP** · Covers: quader-only

**Trace IDs always exist.** Every request and every job has a
[W3C Trace Context](https://www.w3.org/TR/trace-context/) trace ID, whether or not export is
enabled. The ID correlates request log, audit events, upstream log and spans, and the client
receives it as `X-Request-Id`.

**Incoming context.** An incoming `traceparent` is continued according to
`tracing.incoming_context`:

- `trusted_peers` (default): continued only from a TCP peer that lies in `tracing.trusted_peers`. The list
  is empty by default, so no incoming context is continued until an operator names a peer, such as a mesh
  sidecar or an internal caller. The peer is the TCP peer of the connection, never a forwarded address.
  `server.trusted_proxies` grants no trace trust: the edge forwards the client's own `traceparent`
  unchanged, so trusting the edge would let a client choose the trace ID that `X-Request-Id` and the audit
  trail carry. A catch-all prefix in `tracing.trusted_peers` is refused. The decision is
  [Q-OPS-32](#q-ops-32--trace-trust-for-an-incoming-traceparent).
- `all`: continued from every client. Use only where every client is trusted.
- `none`: never continued.

A context that is not continued becomes a span link, so the incoming trace stays visible without
choosing the ID that the request carries.

**Export** (`tracing.enabled: true`). Spans go over OTLP (gRPC or HTTP/protobuf) through a bounded
queue of the process (Q-OPS-25). The collector endpoint is `https://` (INV-20); an `http://` endpoint, or
`OTEL_EXPORTER_OTLP_INSECURE=true`, is refused at load unless `tracing.allow_insecure: true`, and `tracing.ca_file` is
refused next to an `http://` endpoint, where it would have no effect ([Q-OPS-35](#q-ops-35--tls-to-the-span-collector)). When the Quader keys are unset, the standard `OTEL_EXPORTER_OTLP_*` variables of the
[OTLP exporter specification](https://opentelemetry.io/docs/specs/otel/protocol/exporter/) apply.
Resource attributes:

- `service.name=quader`;
- `service.version`;
- `service.instance.id` = pod name;
- `quader.role` = the process role (`web`, `worker`, `all`, `backup`);
- Kubernetes attributes, where the downward API provides them.

**Spans:**

- One server span per request, named and attributed after the
  [HTTP semantic conventions](https://opentelemetry.io/docs/specs/semconv/http/http-spans/), with
  `http.route` set to the handler template.
- Child spans for authentication, authorization, database queries (statement with placeholders
  only), object-storage calls, Valkey commands and upstream fetches.
- **Valkey spans.** One client span per command or pipeline, with `db.operation.name` set to the
  command and `db.system.name` set to `valkey`. The registry of the database conventions lists
  `redis` but no `valkey` value (checked 2026-10-28,
  [database attributes](https://opentelemetry.io/docs/specs/semconv/registry/attributes/db/)), and
  Valkey is not Redis. Keys, values and channel names are never attributes. While the circuit is
  open no span is created; the fallback is recorded as the span event `valkey.fallback`.
- **Collapsed cache misses.** A waiter on the same replica adds a span link to the leader's trace.
  A waiter on another replica adds one when the flight's outcome message carries the leader's trace
  context ([architecture.md](architecture.md) R-ARCH-033, cross-page); it always carries the
  attribute `quader.flight.role`.
- A job's run is a span of its own (`job <kind>`, kind consumer, with `quader.job.kind` and `quader.job.id`) in the trace its enqueue
  stored: an enqueue keeps the `traceparent` of the request or the run that enqueued it, so a job run on a `worker` replica continues the
  `web` request that started it, and a job enqueued without one (a schedule's task) starts a new trace
  ([Q-OPS-501](#q-ops-501--a-jobs-run-is-a-child-of-its-enqueues-span-not-a-link)). Every log line of the run written with its context
  or through its logger carries that `trace_id`, and so do the upstream log's records of its requests and the worker's lines that settle it
  ([Q-OPS-502](#q-ops-502--a-runs-lines-without-its-context-carry-its-trace-through-the-runs-logger)), so a failure of the download queue
  names the trace of its attempt ([remote-curation.md](remote-curation.md) R-CUR-035,
  [Q-OPS-500](#q-ops-500--a-jobs-run-is-a-span-of-its-own-and-every-log-line-of-it-carries-its-trace-id)). Built: `Tracer.RunJob` of
  [jobtrace.go](../../internal/observability/jobtrace.go) is the worker's `Wrap` ([wire_coordination.go](../../internal/app/wire_coordination.go)).
- Webhook deliveries get a span per attempt.
- A `quader backup` run is one trace, with the run ID as `quader.backup.run_id`.

**Attributes.** Quader-specific attributes use the `quader.` namespace:
`quader.repository.key`, `quader.repository.format`, `quader.repository.class`,
`quader.cache.result`, `quader.principal.type`. User names, e-mail addresses and tokens are never
span attributes (R-OPS-013).

**Outgoing context.** Context is not propagated to remote upstreams or webhook receivers unless
`tracing.propagate_to_upstreams: true`. Their trace IDs would otherwise reveal internal request
correlation to third parties.

**Sampling.** Parent-based, with a trace-ID ratio (`tracing.sample_ratio`). Errors cannot be
favoured in head sampling; tail sampling belongs in the collector.

**Exemplars.** Histogram observations made inside a sampled span carry the trace ID as an
OpenMetrics exemplar.

**Dropped spans.** A full export queue drops spans and increments
`quader_tracing_spans_dropped_total`. Request handling never waits for export.

```yaml
tracing:
  enabled: false                         # default (proposed)
  endpoint: ""                           # example https://otel-collector.observability:4318
  allow_insecure: false                  # default (proposed); true accepts an http:// endpoint and OTEL_EXPORTER_OTLP_INSECURE
  protocol: http/protobuf                # default (proposed); grpc | http/protobuf
  ca_file: ""                            # example /etc/quader/tls/otel-ca.pem
  headers_file: ""                       # example /var/run/secrets/quader/otel-headers (one "Name: value" per line)
  sample_ratio: 0.1                      # default (proposed)
  incoming_context: trusted_peers        # default (proposed); trusted_peers | all | none
  trusted_peers: []                      # default (proposed); example ["10.42.0.0/24"] (a mesh sidecar's range)
  propagate_to_upstreams: false          # default (proposed)
  queue_size: 2048                       # default (proposed)
```

**Acceptance criteria:**

- With an OpenTelemetry Collector using the `debug` exporter, `QUADER_TRACING_ENABLED=true`,
  `QUADER_TRACING_ENDPOINT=https://otel-collector:4318` and `QUADER_TRACING_SAMPLE_RATIO=1`, a
  cold `npm install lodash --registry …/web/npm-all/` yields one trace containing:
  - a server span with `http.route`;
  - database spans;
  - a `PutObject` span;
  - a Valkey span for the flight lock (`SET`), without a key attribute;
  - a client span to the npm upstream.
- The trace ID equals the response's `X-Request-Id` and the request log's `trace_id`.
- No exported attribute matches `qdr_`.
- A request sent directly from outside the trusted proxies with a forged `traceparent` gets a new
  trace ID.
- Unit (`internal/app`, `TestR_OPS_018_AJobsRunContinuesTheTraceOfItsEnqueue`, milliseconds): a job with its enqueue's `traceparent` and
  one without; every line of the run, with and without its context, carries one `trace_id`: the enqueue's, else a new one.

## Maintenance and administrative operations

### R-OPS-019 · Scheduled maintenance tasks and job visibility
Priority: **MVP** · Covers: OPS-065, ART-051

**Why MVP** (Q-OPS-9). The queue and the scheduler are MVP ([architecture.md](architecture.md)
R-ARCH-016), and MVP operations return job references that must be pollable from the first
release: garbage collection (R-OPS-020) and every long-running API operation
([api-and-ui.md](api-and-ui.md) R-API-015). A task exists from the release that ships its owning
requirement: the MVP registers `gc`, `gc-full`, `audit-retention`, `replica-registry-prune`,
`secrets-reencrypt`, `cluster-change-prune`, `backup-check` and the MVP tasks of other pages
(among them `session-cleanup`, `token-cleanup` and `token-expiry-notice` of
[identity-and-authentication.md](identity-and-authentication.md) R-AUTH-043, and
`ci-keys-refresh`, `ci-replay-cleanup` and `ci-issuance-retention` of
[ci-federation.md](ci-federation.md) R-CI-030, and from M4b the four tasks of
[vulnerability-scanning.md](vulnerability-scanning.md)); P1 requirements add theirs when they ship (the download queue of remote
repositories adds `remote-downloads-dispatch`, [remote-curation.md](remote-curation.md) R-CUR-011, and the requests for an allow
`remote-examination-cleanup`, R-CUR-016).

**Tasks and leases.** A *task* is a named maintenance job, recurring or manual-only. A singleton
scheduler enqueues due tasks into the job queue. The scheduler runs on the `worker` replica that
holds the `scheduler` lease, a session-level advisory lock on its lease pool (INV-12,
[architecture.md](architecture.md) R-ARCH-017), and any ready `worker` replica executes the job
([architecture.md](architecture.md) R-ARCH-016 owns the queue). The trigger API runs on `web`
replicas and only enqueues. On `SIGTERM` the holder stops its scheduler tick and releases the
`scheduler` lease at once (R-OPS-001, shutdown step 1), not after its running jobs, which may take
the whole `worker` grace period. A drain of the scheduler's node therefore moves the lease to
another `worker` within `cluster.lease_retry_interval`. Leases that fence a running singleton job
stay with that job until it ends or is released ([ha-and-helm.md](ha-and-helm.md) R-HA-006). The
`(task, scheduled_for)` key below keeps the hand-over from enqueuing a slot twice.

**Backups are not a task.** `quader backup create` runs as the Kubernetes CronJob of
[ha-and-helm.md](ha-and-helm.md) R-HA-060, in the `backup` role: it needs the backup target's
credentials, which `web` and `worker` replicas never hold
([backup-and-restore.md](backup-and-restore.md) R-BAK-015), and its schedule is evaluated by
Kubernetes (Q-OPS-7). Its runs appear in `GET /api/v1/system/backups` (R-BAK-014), not in the task
or job lists.

**Manual-only tasks.** A task registered as manual-only has no schedule: it has no
`maintenance.tasks.<name>` entry, the scheduler never enqueues it, and it runs only through
`POST /api/v1/system/tasks/{name}/run`. A `maintenance.tasks.<name>` entry for such a task stops
startup with an error that names the key (R-OPS-028). `secrets-reencrypt` is the first one. A
manual-only task may declare a precondition that the trigger checks before it enqueues the job; a
failed precondition answers `409` with a problem that names it, and nothing is enqueued.

**Exactly-once enqueue.** Each due run carries the key `(task, scheduled_for)`. A unique constraint
on that key means a lease hand-over can never enqueue the same run twice.

**Missed runs** after a full outage are not caught up. Only the latest missed slot runs, once.

**Mutual exclusion.** A task does not start while another run of the same task, or of a task that
shares its exclusion key, is queued or running. [storage.md](storage.md)'s `gc` and `gc-full`
share the exclusive dedup key `gc` (Q-STOR-10, R-STOR-025), through the `exclusive` enqueue mode
of R-ARCH-016, so at most one collection run is queued or running, whichever task started it. A
scheduled slot refused by the shared key is offered again on the next scheduler tick, so it is
postponed, never lost (R-STOR-025).

**Run now.** The manual trigger queues a run and answers `202` with its job. Where a job of the task
waits for a later time (the retry after a failed attempt, a delayed run), the trigger moves that job
to now and answers `202` with it
([Q-OPS-12670](#q-ops-12670--run-now-moves-the-tasks-waiting-job-to-now)): the job keeps its attempts,
and the event `system.task_triggered` names the caller. It answers `409` with the existing job, and
changes nothing, where that job runs (for a task of the Coalesce mode, a run behind the running one is
queued instead), is due already, belongs to another task of the shared key, or has other parameters
than the trigger asks for.

| Task | Semantics owned by | Default schedule |
|---|---|---|
| `gc` | [storage.md](storage.md) R-STOR-024 and R-STOR-025: incremental collection (R-OPS-020 is the trigger); dedup key `gc` | `*/30 * * * *` (storage.md) |
| `gc-full` | [storage.md](storage.md) R-STOR-025: full sweep (R-OPS-020 is the trigger); shares the dedup key `gc` | `0 2 * * 0` (storage.md) |
| `orphan-sweep` | [storage.md](storage.md) R-STOR-026 | `0 5 * * 6` (storage.md) |
| `scrub` | [storage.md](storage.md) R-STOR-027: reads every copy whole once per connection's period | `7 * * * *` (hourly, storage.md) |
| `storage-reconcile` | [storage.md](storage.md) R-STOR-056: copies to the connections that lack a blob, fills, drains | `* * * * *` (every minute, storage.md) |
| `storage-summary` | R-OPS-023 | `17 * * * *` |
| `storage-history` | [storage.md](storage.md) R-STOR-110: deletes the history of the stored content older than `storage.history.retention`, ends the intervals of a replica that is gone, resolves the findings no copy holds; queue `maintenance`, exclusive, not mutating (Q-OPS-470) | `37 * * * *` (storage.md) |
| `audit-retention` | R-OPS-015 and R-OPS-017: calls `audit_maintain_partitions()`, which creates partitions ahead and drops expired ones | `30 3 * * *` |
| `webhook-retention` | R-OPS-044 and the outbox of R-OPS-035; specified, not built | `*/15 * * * *` (proposed) |
| `support-bundle-expiry` | R-OPS-027: deletes the support bundles whose `expires_at` passed; their parts' blobs follow after the grace period of garbage collection; queue `maintenance`, exclusive, not mutating (a bundle is no content, and read-only mode allows bundles, R-OPS-024) | `0 4 * * *` |
| `release-check` | R-OPS-1080: reads the public chart repository's index and stores the newest released version; queue `maintenance`, exclusive, not mutating; off while `system.release_check` is `never` | `38 4 * * *` |
| `replica-registry-prune` | R-OPS-003 | `*/10 * * * *` |
| `oci-sweep` | [formats/oci.md](formats/oci.md) R-OCI-018, R-OCI-019: in local repositories, removes the manifests no tag reached for the untagged-manifest retention and then the blob items of an image name that no manifest of the name references after `oci.unreferenced_blob_grace`; `{"dryRun": true}` counts and changes nothing; queue `maintenance`, exclusive | `0 * * * *` (formats/oci.md) |
| `ollama-sweep` | [formats/ollama.md](formats/ollama.md) R-OLL-020: in local repositories, removes the configs, the layers and the lists' children of a model name that no manifest of the name names, one in the trash can included, after `oci.unreferenced_blob_grace`; `{"dryRun": true}` counts and changes nothing; queue `maintenance`, exclusive, mutating | `45 * * * *` (formats/ollama.md) |
| `maven-sweep` | [formats/maven.md](formats/maven.md) R-MVN-009: in the local repositories that turned `maven.snapshotBuildSweep` on, removes the snapshot builds superseded and not downloaded for the repository's `maven.snapshotBuildRetentionDays`, at most 10,000 files a run; `{"dryRun": true}` counts and changes nothing; queue `maintenance`, exclusive, mutating | `30 * * * *` (formats/maven.md) |
| `conan-sweep` | [formats/conan.md](formats/conan.md) R-CONAN-014: in local repositories, moves the files of an unfinished upload to the trash can seven days after its last file arrived, at most 10,000 files a run; `{"dryRun": true}` counts and changes nothing; queue `maintenance`, exclusive, mutating | `35 3 * * *` (formats/conan.md) |
| `ansible-import-task-sweep` | [formats/ansible.md](formats/ansible.md) R-ANS-009: deletes the import tasks of publishes older than `ansible.import_task_keep` and keeps the versions; queue `maintenance`, exclusive; the job kind `ansible-reindex` (queue `index`, coalesce) is enqueued by the reindex endpoint | `17 3 * * *` (formats/ansible.md) |
| `deb-index-refresh` | [formats/debian.md](formats/debian.md) R-DEB-010: enqueues a `deb-index` job for a repository whose retention is due, a virtual repository whose check is due, a remote repository's housekeeping and a judgement of its releases' dates that no run finished (Q-DEB-105950), and deletes nothing itself (Q-DEB-33); queue `dispatch` ([architecture.md](architecture.md) Q-ARCH-1106), exclusive | `* * * * *` (formats/debian.md) |
| `rpm-index-refresh` | [formats/rpm.md](formats/rpm.md) R-RPM-021: enqueues an `rpm-index` job for every virtual RPM repository whose last build or check is older than `rpm.virtual_index_interval`, so that its remote members' metadata whose period passed are looked at; builds nothing itself; queue `dispatch` ([architecture.md](architecture.md) Q-ARCH-1106), exclusive | `* * * * *` (formats/rpm.md) |
| `describe` | [formats/npm.md](formats/npm.md) R-NPM-050 and [formats/debian.md](formats/debian.md) R-DEB-037: queues the job that describes a package a remote cached (`npm-remote-describe`, `deb-remote-describe`, and [formats/rpm.md](formats/rpm.md) R-RPM-026 `rpm-remote-describe`) for every package that holds a cached version or file without its row, and `deb-contents` for every package of a local or remote Debian repository that holds a file whose data archive the current reader has not read (R-DEB-039, Q-DEB-144), and `conda-link-scripts` for every package of a Conda repository that holds a file with a link script whose text is not read ([formats/conda.md](formats/conda.md) R-CONDA-11570), and `oci-describe` for every manifest of a local or remote OCI repository with a stored configuration, chart content layer or build cache config not read ([formats/oci.md](formats/oci.md) R-OCI-040, Q-OCI-349), and `ansible-reindex` for every local or remote Ansible Galaxy repository with a version whose documentation or changelog an older generator made or never read ([formats/ansible.md](formats/ansible.md) R-ANS-044, Q-ANS-99), and `terraform-provider-docs` for every remote Terraform provider version whose documentation set holds fewer pages than it lists, at most five times without progress ([formats/terraform.md](formats/terraform.md) R-TF-024, Q-TF-116), and `remote-reread` for every file a remote marked unread that this release or its limits have not read ([storage.md](storage.md) [Q-STOR-8750](storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed); npm's through `npm-remote-describe`), and writes in the run the rows of who depends on what ([api-and-ui.md](api-and-ui.md) R-API-086) for every version of npm, NuGet, Debian, Ansible Galaxy, PyPI, Helm, Go and Maven whose dependencies the current extractor has not read, from the stored rows (a batch of 100 versions per transaction, no job), in batches of 100, at most 1,000 a run and none while 200 such jobs wait (the run after it follows in 5 minutes with its cursor); requests nothing of an upstream itself. A worker that starts queues a run while such a package exists; queue `maintenance`, coalesce | `23 4 * * *` (formats/npm.md) |
| `mirror-dispatch` | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-053: starts the passes of the remote repositories in mode `mirror` that are due; queue `dispatch` ([architecture.md](architecture.md) Q-ARCH-1106), exclusive | `* * * * *` (repositories-and-proxy.md) |
| `remote-downloads-dispatch` | [remote-curation.md](remote-curation.md) R-CUR-011: lets the running rows whose job ended wait again, starts the waiting rows of a remote repository's download queue whose next attempt came, goes one step on with every bulk that expands, ends the bulks whose rows all ended, removes finished rows after their retention and sets the gauges `quader_remote_downloads`, `quader_remote_download_syncs` and `quader_remote_delivery_requests_open`; queue `dispatch` ([architecture.md](architecture.md) Q-ARCH-1106), exclusive | `* * * * *` (remote-curation.md) |
| `remote-examination-cleanup` | [remote-curation.md](remote-curation.md) R-CUR-016: removes what was fetched for examination and not delivered after the repository's `remote.delivery.examinedRetentionDays`, drops the examination rows of versions the rules deliver now, and removes the request entries without an asker after `proxy.delivery.request_retention` (R-CUR-015); ends with `paused` while deletions are paused (R-HA-025); mutating | `0 4 * * *` (remote-curation.md) |
| `quota-watch` | [storage.md](storage.md) R-STOR-029: reads every repository and project with a storage quota and its gross size, and records each transition to and from the quota once (`storage.quota.reached`, `storage.quota.cleared`, decided by the row of `storage_limit_state` it inserts or deletes); and the capacity guard's state, each transition once (`storage.capacity.warning`, `storage.capacity.limit_reached`, `storage.capacity.cleared`, decided by the swap of the `system_state` key `storage_capacity_state`, Q-STOR-604), with a log line; queue `maintenance`, exclusive, mutating | `* * * * *` (storage.md) |
| `sidecar-sweep` | [storage.md](storage.md) R-STOR-010: removes the checksum files that waited longer than `storage.sidecars.pending_ttl` for their file, in batches of 10,000; queue `maintenance`, exclusive, mutating | `*/10 * * * *` (storage.md) |
| `cleanup-dispatch` | [storage.md](storage.md) R-STOR-040: fails the cleanup runs whose worker was lost, queues a run of every enabled cleanup rule whose time came and an execution of every rule with marks whose time came, starts the runs that wait for one of `cleanup.max_concurrent_runs` slots, removes the runs and their items after `cleanup.history_retention` and `cleanup.item_detail_retention`, and sets the gauge `quader_cleanup_versions_marked`; queue `dispatch` ([architecture.md](architecture.md) Q-ARCH-1106), exclusive, mutating | `* * * * *` (storage.md) |
| `remote-cache-cleanup` | [storage.md](storage.md) R-STOR-045: removes the cached files and metadata entries of a remote repository unused for its `remote.cache.unusedRetentionHours` (none while it is 0, the default); the setting belongs to [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-046; queue `maintenance`, exclusive | `0 3 * * *` (storage.md) |
| `token-cleanup`, `session-cleanup` | [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-043 (R-AUTH-023; R-AUTH-010, R-AUTH-034) | `40 3 * * *` and `*/10 * * * *` (identity-and-authentication.md) |
| `token-expiry-notice` | [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-043, R-AUTH-032: writes `token.expiring` for tokens entering the notice period | `0 6 * * *` (identity-and-authentication.md) |
| `user-dormancy` | [identity-and-authentication.md](identity-and-authentication.md) R-AUTH-043, R-AUTH-021: disables dormant users and emits the dormancy warnings | `30 4 * * *` (identity-and-authentication.md) |
| `idempotency-cleanup` | [api-and-ui.md](api-and-ui.md) R-API-014: deletes the expired rows of `api_idempotency_keys` | `13 * * * *` |
| `ci-keys-refresh` | [ci-federation.md](ci-federation.md) R-CI-030, R-CI-003 | `*/5 * * * *` (ci-federation.md) |
| `ci-replay-cleanup` | [ci-federation.md](ci-federation.md) R-CI-030, R-CI-018 | `7 * * * *` (ci-federation.md) |
| `ci-issuance-retention` | [ci-federation.md](ci-federation.md) R-CI-030, R-CI-020 | `40 3 * * *` (ci-federation.md) |
| `secrets-reencrypt` | [architecture.md](architecture.md) R-ARCH-021: re-seals every stored secret with the active key; its job kind has the same name ([api-and-ui.md](api-and-ui.md) R-API-049) | manual only; precondition: the key rings of all live replicas are compatible (R-OPS-003), else `409` `key_ring_incompatible` |
| `cluster-change-prune` | [architecture.md](architecture.md) R-ARCH-016 and R-ARCH-018: deletes change-log rows older than `cluster.change_retention` | `*/10 * * * *` (architecture.md) |
| `proxy-invalidation-fold` | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-045: folds the cache invalidations into the metadata entries and deletes the rows that no reader needs any more (Q-OPS-153); one run at a time | `*/5 * * * *` |
| `backup-check` | [ha-and-helm.md](ha-and-helm.md) R-HA-023: the checks of `quader admin backup check`, exported as `quader_backup_check_ok{check,connection}` | `40 5 * * *` |
| `vuln-sync-osv` | From M4b, [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-004, R-VULN-005: incremental advisory sync per ecosystem, full when the state requires it; dedup key `vuln-sync-osv`; task parameter `{"acceptShrink": true}` for a manual run | `*/15 * * * *` (vulnerability-scanning.md) |
| `vuln-sync-osv-full` | From M4b, R-VULN-004: full advisory sync, which also removes records the source no longer has; shares the dedup key `vuln-sync-osv` | `17 3 * * 0` (vulnerability-scanning.md) |
| `vuln-sync-kev` | From M4b, R-VULN-008: the known-exploited catalog | `41 */6 * * *` (vulnerability-scanning.md) |
| `vuln-sync-eol` | R-VULN-056: the end-of-life data of the runtimes package versions declare; compares the lines that have ended with the day | `29 */6 * * *` (vulnerability-scanning.md) |
| `vuln-sync-epss` | R-VULN-030: FIRST's daily EPSS file, checked every six hours with `If-None-Match`, while the source `epss` is on; with it off, removes stored scores and requests nothing | `37 */6 * * *` (vulnerability-scanning.md) |
| `vuln-sync-trivy-db` | [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-035, R-VULN-044: resolves Trivy's database through its repository and records the layer in use while the tool is `trivy` (R-VULN-057); queue `vuln`, exclusive | `23 */6 * * *` (vulnerability-scanning.md) |
| `vuln-sync-grype-db` | [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-057, R-VULN-035, R-VULN-044: fetches Grype's listing and archive into the generic repository `upstream/scanner-grype`, checks the archive's digest and records the archive in use while the tool is `grype`, the default; queue `vuln`, exclusive | `53 */6 * * *` (vulnerability-scanning.md) |
| `vuln-image-scan` | [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-033: finds a manifest whose wake-up was lost, one stored before the image scanning was switched on and those of a restored installation; queue `vuln`, coalesce | `*/5 * * * *` (vulnerability-scanning.md) |
| `limits-cleanup` | [usage-and-limits.md](usage-and-limits.md) R-LIM-028: folds hourly usage rows older than 30 days into the daily sums, deletes expired usage rows, sums and blocks, and the rules and usage of deleted users, groups and technical tokens | `25 3 * * *` (usage-and-limits.md) |
| `agent-usage-cleanup` | [agent.md](agent.md) R-AGENT-009: deletes the days of the assistant's usage counters before the setting's retention (`limits.usageRetentionDays`, 90 days by default); queue `maintenance`, exclusive | `35 3 * * *` (agent.md) |
| `vuln-findings-retention` | From M4b, R-VULN-014: deletes findings resolved longer than `vulnerabilities.findings.resolved_retention` ago | `50 3 * * *` (vulnerability-scanning.md) |
| `vuln-dismissal-expiry` | [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-031: returns every dismissed finding whose end has passed to the status it had before it was dismissed, a block set in triage with it; queue `maintenance`, exclusive | `13 * * * *` (hourly, vulnerability-scanning.md) |
| `malware-scan` | [malware-scanning.md](malware-scanning.md) R-MAL-004: discovery of blobs without a verdict, orphans, the cycle's marks; enqueues the job of the same name on the queue `malware` | `*/5 * * * *` (malware-scanning.md) |
| `malware-sync-db` | [malware-scanning.md](malware-scanning.md) R-MAL-010: asks the updater `malware-updater-freshclam` for a new set of ClamAV's database and stores it in `upstream/clamav`, or reads it from the repository an installation names | `*/30 * * * *` (malware-scanning.md) |
| `signature-verify` | [signatures.md](signatures.md) R-SIG-011: the discovery of the job of the same name, which asks the formats for the signatures of items in batches from a cursor; queue `signatures`, coalesce | `*/5 * * * *` (signatures.md) |
| `signature-trust-root` | [signatures.md](signatures.md) R-SIG-017: fetches the public Sigstore root through the outbound client and stores a newer one; queue `signatures`, exclusive; asked for every hour while a restore holds the root | `17 4 * * *` (signatures.md) |
| `signing` | [signatures.md](signatures.md) R-SIG-049: the discovery of the job of the same name, the npm versions without a served signature and the attestation subjects without an attestation of the current identity | `*/10 * * * *` (signatures.md) |
| `bastion-catalogue` | [bastion.md](bastion.md) R-BAS-105: the reconciliation of the Bastions' public catalogues by fingerprints; the job of the same name also runs 5 s after a change (Coalesce key `bastion-catalogue`, queue `default`) | `41 * * * *` (hourly, bastion.md) |
| `status-badges` | [api-and-ui.md](api-and-ui.md) R-API-087: reads every kept status badge live and rewrites the ones whose state moved or whose picture this release draws otherwise; the job of the same name also runs 5 s after a change, while a badge is kept (Coalesce key `status-badges`, queue `default`) | `23 * * * *` (hourly, api-and-ui.md) |

Cleanup rules ([storage.md](storage.md) R-STOR-037) carry their own schedules: the task `cleanup-dispatch` starts their runs, each a
job `cleanup-run` of the job list, not a task of its own.

**The table is the registry.** Every task a replica registers is a row of the table, with the schedule it runs when its key is
absent, and a row that says "specified, not built" names a task no replica registers yet. The unit test
`TestR_OPS_019_TheTaskTableIsTheRegistry` (`internal/app`) reads the table and holds both ways: a registered task without a row, a row
of no registered task that does not say so, a row that says so of a registered task, and a default schedule that differs from the
code's fail it ([Q-OPS-418](#q-ops-418--a-maintenance-task-the-version-does-not-have-stops-the-start-and-the-task-table-is-held-to-the-registry)).

**Schedules are configuration.** They live in `maintenance.tasks.<name>`, not in the database. The
API shows them and can trigger a run, but it cannot edit them. A task's default schedule applies
when its key is absent; the owning page of a task sets that default, and the table above repeats
it. A key that names a task the version does not have stops startup with an error that names the key and lists the tasks
there are (Q-OPS-418): a misspelt name would otherwise be ignored, and the task it meant would run on its default. The one exception
is a task the specification puts into the configuration's default before a replica registers it (none at present; the last,
`remote-examination-cleanup` of R-CUR-020, is registered since package R2b of the remote curation): its key is accepted and has no
effect until the task is registered.

API:

| Method and path | Request | Response | Permission |
|---|---|---|---|
| `GET /api/v1/system/tasks` | `limit`, `cursor` (Q-OPS-48) | `200` per task: `name`, `schedule`, `enabled`, `nextRunAt`, `running`, `lastRun{jobId,startedAt,finishedAt,outcome,replica}`; `schedule` and `nextRunAt` are `null` for a manual-only task | `system.read` |
| `POST /api/v1/system/tasks/{name}/run` | optional task parameters, e.g. `{"dryRun":true}` | `202 {"job":{…}}` with `Location` of the job ([api-and-ui.md](api-and-ui.md) R-API-015); `409 {"job":{…}}` if a run of the task, or of a task sharing its dedup key, runs or is queued and cannot be moved to now (**Run now** above); `409` problem when the task's precondition fails (`key_ring_incompatible` for `secrets-reencrypt`); `404` unknown task; `503` in read-only mode for mutating tasks (R-OPS-024) | system administrator |
| `GET /api/v1/system/jobs` | `kind`, `state` (the job states of R-ARCH-016: `queued`, `running`, `succeeded`, `failed`, `cancelling`, `cancelled`), `limit`, `cursor` | `200` jobs with `id`, `kind`, `state`, `replica`, `enqueuedAt`, `startedAt`, `finishedAt`, `attempt`, `progress`, `error`, `triggeredBy` | `system.read`; any other caller sees only the jobs it started (R-API-015); `triggeredBy` is `null` for a caller who did not start the job and is not internal or asks through a Bastion ([Q-API-15270](api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only)) |
| `GET /api/v1/system/jobs/{id}` | — | `200` one job, including its result summary | `system.read`, or the caller started the job (R-API-015) |
| `POST /api/v1/system/jobs/{id}/cancel` | — | `202`; the job turns `cancelling` and stops at its next checkpoint; `409` if finished | system administrator, or the caller started the job (R-API-015) |

A job's `error` is `null` until an attempt failed or the job was cancelled, and then an object with the stable `code`
(`job_failed`, `job_timeout`, `attempts_exhausted`, `cancelled`, `superseded`, `waiting_for_store`), the `detail` when the writer has one,
and the `attempt` the detail belongs to when a worker wrote it (Q-OPS-186). `waiting_for_store` is a `queued` job that waits for the object
store (R-ARCH-016): `reason` is `store_full` or `store_unavailable`, `since` the first failure and `tries` the number of runs since then.
The `detail` is the text of the failed attempt's error as the handler returned it, passed through the log scrubber of R-OPS-013 by the worker for every job kind and then cut to 2,000 bytes, so
user information, a signed address's query values and a Quader token never reach the row; a handler that names an upstream still
reduces its URLs to hosts itself, as the mirror's does. The first problem of R-API-009 (an `errs.Error`) in the error's chain shows its `code` and its `detail` only,
never the operation or the cause behind it, which can hold a database's text; a wrapper's own words before it stay, and the cause is
in the replica's log ([storage.md](storage.md) Q-STOR-193). A job that returns to `queued` for another attempt keeps the `error` of the attempt that failed, also while
the next attempt runs, so its `attempt` member and the job's `attempt` differ then.

A job's `result` is `null` until the job succeeded and then a JSON object, the same shape for every kind: `vuln-sync-osv`
answers `{"ecosystems":[…]}` with one entry per ecosystem (Q-OPS-187).

A job reference returned by any trigger on this page has this shape:

```json
{"job": {"id": "01933b2a-…", "kind": "gc", "state": "queued", "href": "/api/v1/system/jobs/01933b2a-…"}}
```

```yaml
maintenance:
  tasks:
    gc: {enabled: true, schedule: "*/30 * * * *"}                  # default (proposed); owned by storage.md R-STOR-025
    gc-full: {enabled: true, schedule: "0 2 * * 0"}                # default (proposed); owned by storage.md R-STOR-025
    orphan-sweep: {enabled: true, schedule: "0 5 * * 6"}           # default (proposed); owned by storage.md R-STOR-026 (P1)
    scrub: {enabled: true, schedule: "7 * * * *"}                  # default; owned by storage.md R-STOR-027 (P1)
    storage-reconcile: {enabled: true, schedule: "* * * * *"}      # default; owned by storage.md R-STOR-056 (P1)
    storage-summary: {enabled: true, schedule: "17 * * * *"}       # default (proposed)
    audit-retention: {enabled: true, schedule: "30 3 * * *"}       # default (proposed)
    replica-registry-prune: {enabled: true, schedule: "*/10 * * * *"}  # default (proposed)
    cluster-change-prune: {enabled: true, schedule: "*/10 * * * *"}    # default (proposed); owned by architecture.md R-ARCH-018
    backup-check: {enabled: true, schedule: "40 5 * * *"}              # default (proposed); owned by ha-and-helm.md R-HA-023
    session-cleanup: {enabled: true, schedule: "*/10 * * * *"}         # default (proposed); owned by identity-and-authentication.md R-AUTH-043
    token-cleanup: {enabled: true, schedule: "40 3 * * *"}             # default (proposed); owned by identity-and-authentication.md R-AUTH-043
    token-expiry-notice: {enabled: true, schedule: "0 6 * * *"}        # default (proposed); owned by identity-and-authentication.md R-AUTH-043
    user-dormancy: {enabled: true, schedule: "30 4 * * *"}             # default; owned by identity-and-authentication.md R-AUTH-021
    idempotency-cleanup: {enabled: true, schedule: "13 * * * *"}      # default (proposed); owned by api-and-ui.md R-API-014
    ci-keys-refresh: {enabled: true, schedule: "*/5 * * * *"}          # default (proposed); owned by ci-federation.md R-CI-030
    ci-replay-cleanup: {enabled: true, schedule: "7 * * * *"}          # default (proposed); owned by ci-federation.md R-CI-030
    ci-issuance-retention: {enabled: true, schedule: "40 3 * * *"}     # default (proposed); owned by ci-federation.md R-CI-030
    vuln-sync-osv: {enabled: true, schedule: "*/15 * * * *"}           # default (proposed); from M4b, owned by vulnerability-scanning.md R-VULN-025
    vuln-sync-osv-full: {enabled: true, schedule: "17 3 * * 0"}        # default (proposed); from M4b, owned by vulnerability-scanning.md R-VULN-025
    vuln-sync-kev: {enabled: true, schedule: "41 */6 * * *"}           # default (proposed); from M4b, owned by vulnerability-scanning.md R-VULN-025
    vuln-sync-eol: {enabled: true, schedule: "29 */6 * * *"}           # default; owned by vulnerability-scanning.md R-VULN-025, R-VULN-056
    vuln-sync-epss: {enabled: true, schedule: "37 */6 * * *"}          # default; owned by vulnerability-scanning.md R-VULN-025, R-VULN-030
    vuln-findings-retention: {enabled: true, schedule: "50 3 * * *"}   # default (proposed); from M4b, owned by vulnerability-scanning.md R-VULN-025
    vuln-dismissal-expiry: {enabled: true, schedule: "13 * * * *"}     # default; owned by vulnerability-scanning.md R-VULN-031
    # secrets-reencrypt is manual-only: no entry; one here stops startup
    remote-cache-cleanup: {enabled: true, schedule: "0 3 * * *"}       # default; owned by storage.md R-STOR-045
    maven-sweep: {enabled: true, schedule: "30 * * * *"}               # default; owned by formats/maven.md R-MVN-009
    ollama-sweep: {enabled: true, schedule: "45 * * * *"}              # default; owned by formats/ollama.md R-OLL-020
    conan-sweep: {enabled: true, schedule: "35 3 * * *"}               # default; owned by formats/conan.md R-CONAN-014
    sidecar-sweep: {enabled: true, schedule: "*/10 * * * *"}           # default; owned by storage.md R-STOR-010
    support-bundle-expiry: {enabled: true, schedule: "0 4 * * *"}      # default; owned by R-OPS-027
    release-check: {enabled: true, schedule: "38 4 * * *"}             # default; owned by R-OPS-1080
    # webhook-retention is specified, not built: until a replica registers it, a key here
    # stops startup as any name of no task does (Q-OPS-418)
```

**Acceptance criteria:**

- With three `web` and two `worker` replicas, each scheduled run of `storage-summary` appears
  exactly once in the job list over 24 h, and its `replica` is always a `worker` pod. A
  `POST …/tasks/storage-summary/run` answered by a `web` replica is executed by a `worker` replica.
- During a `kubectl drain` of the node of the `worker` that holds the `scheduler` lease, every
  slot of a task scheduled `* * * * *` is enqueued exactly once.
- `GET /api/v1/system/tasks` lists `secrets-reencrypt` with `"schedule": null` and
  `"nextRunAt": null`. Setting `maintenance.tasks.secrets-reencrypt` stops startup with an error
  that names the key. While `quader_secrets_key_rings_compatible` is `0`,
  `POST …/tasks/secrets-reencrypt/run` answers `409` with code `key_ring_incompatible` and no job is
  enqueued.
- Setting `maintenance.tasks.gc_full` (a misspelt `gc-full`) stops startup with an error that names `maintenance.tasks.gc_full`
  and lists the tasks there are.
- Deleting the pod that holds the `scheduler` lease moves `quader_lease_held{name="scheduler"}`
  to another `worker` replica within `cluster.lease_retry_interval` plus 1 s, with no duplicate
  runs.
- `POST …/tasks/storage-summary/run` twice in a row returns `202`, then `409` with the same job ID.
- A task whose job waits for its retry: the trigger answers `202` with that job, which is due then and has the attempts it had, and the
  audit log names the caller; asked with other parameters it answers `409` and the job waits as before
  (`TestR_OPS_019_RunNowTakesTheWaitingJob`, integration area `api`).

### R-OPS-020 · Garbage-collection trigger
Priority: **MVP** · Covers: API-113

Garbage collection itself is specified in [storage.md](storage.md) (R-STOR-024, R-STOR-025). This
page specifies how it is started and observed.

- **Two tasks.** `POST /api/v1/system/tasks/gc/run` (R-OPS-019) starts an incremental run.
  `POST /api/v1/system/tasks/gc-full/run` starts the full sweep, which also finds unreferenced
  blobs that never reached the collection queue. Both take the body `{"dryRun": false}` (default).
  A dry run reports what it would delete and changes nothing, the trash purge included.
- **One run at a time.** Both tasks share the exclusive dedup key `gc`, so a trigger of either
  while a run of either is due or running answers `409` with that job; a run that waits for its retry
  is moved to now as R-OPS-019 says.
- **Result.** The job result carries the fields of [storage.md](storage.md) R-STOR-025:
  `dryRun`, `trashPurged`, `trashFailed`, `candidates`, `kept`, `deleted`, `bytesReclaimed` and `errors`. In a
  dry run, `deleted` and `bytesReclaimed` count what a real run would delete. These figures feed
  the `quader_gc_*` families (R-OPS-008).
- **Observation and stop.** Runs are listed through `GET /api/v1/system/jobs?kind=gc` and
  `?kind=gc-full` and stopped through `POST /api/v1/system/jobs/{id}/cancel`, after the current
  batch.
- Starting a run writes `system.task_triggered`.
- Permission: system administrator.

**Acceptance criteria:**

- With the trash can disabled (P1, [storage.md](storage.md) R-STOR-022), delete a package version,
  wait for the grace period ([storage.md](storage.md)), then run `POST …/tasks/gc/run` with
  `{"dryRun":true}`. The job result shows `"dryRun": true` and counts the blob in `deleted`, and
  the object still exists in the bucket (`aws s3api head-object --bucket … --key <prefix>/sha256/…`
  succeeds). A real run then removes it, and `quader_gc_deleted_blobs_total` grows.
- `POST …/tasks/gc-full/run` while a `gc` run waits or runs answers `409` with the `gc`
  job's ID.

### R-OPS-021 · Remote cache invalidation
Priority: **MVP** · Covers: API-028

MVP because [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-045, which specifies the
semantics, is MVP and names this operation as its surface, and because the negative cache now lives
in Valkey (INV-3, [architecture.md](architecture.md) R-ARCH-030): this call is the one way to cut
a wrong or forged negative entry short without a Valkey credential (H-49).

`POST /api/v1/projects/{projectKey}/repositories/{repoKey}/cache/invalidate`

```json
{"path": "left-pad", "scope": "metadata"}
```

- `path` is a path or package-name prefix within the repository. Empty means the whole repository.
  It is whole segments, without a leading or trailing slash, an empty segment or a dot segment, and
  at most 256 bytes; anything else answers `422 validation_failed` with the pointer `/path`
  ([repositories-and-proxy.md](repositories-and-proxy.md) Q-REPO-100). An unknown `scope` answers the
  same with `/scope`.
- `scope` is one of:
  - `metadata` (default): cached metadata expires now, and the next request revalidates it against
    the upstream. The stale copy is still served if the upstream fails (INV-11).
  - `negative`: cached misses no longer count. They live in Valkey, are not deleted and expire on
    their own ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-028).
  - `all`: both of the above.
- Cached binaries are content-addressed and immutable, so invalidation never removes them.
  Removing them is a delete ([repositories-and-proxy.md](repositories-and-proxy.md)).
- On a **virtual** repository, the merged metadata cached for the path prefix is dropped. Its
  remote members are not touched.
- On a **local** repository, the call returns `422 not_applicable`.
- **Mechanism.** The call inserts one invalidation row in PostgreSQL (R-REPO-045), and the
  inserting transaction records the change in the change area `cache_invalidation`
  ([architecture.md](architecture.md) R-ARCH-018). It is in force on every replica within
  `cluster.epoch_poll_interval` plus 1 s (2 s with the defaults), with or without Valkey, and
  within milliseconds while Valkey is available. No `NOTIFY` is involved. The bounds are tails,
  enforced by the nightly performance run as P-13's are; per change the poll, or with Valkey the
  message, carries at least nine invalidations in ten
  ([Q-ARCH-1394](architecture.md#q-arch-1394--a-tail-or-a-median-of-an-integration-test-is-enforced-with-the-switch-and-a-push-checks-the-mechanism)).
- **Negative entries in Valkey are not deleted.** Their keys are hashes and cannot be found by
  prefix, and a deleted key could come back from a primary that missed the delete (R-HA-057 rule 2).
  Readers ignore every negative entry older than a covering invalidation (R-ARCH-030), so the call
  works while Valkey is unavailable and needs no Valkey permission beyond Quader's own.
- Response: `200 {"invalidated": 12}`. The count covers metadata entries only: the covered
  metadata entries in PostgreSQL at the time of the call. Negative entries in Valkey are not
  counted, because counting them would need a scan of the keyspace; the scope `negative` therefore
  answers 0, and so does a virtual repository.
- Permission: repository action `manage` on the repository (a Maintainer or Owner of its project holds it, [authorization.md](authorization.md) R-AUTHZ-026), or system administrator.
- Audit: `repository.cache_invalidated`.
- Allowed in read-only mode (R-OPS-024).

**Acceptance criteria:**

- After
  `curl -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' -d '{"path":"left-pad"}' https://quader.example.com/api/v1/projects/web/repositories/npm-remote/cache/invalidate`,
  the next `npm view left-pad --registry …/web/npm-remote/` produces a `"purpose":"remote"` upstream
  record. A second view within the metadata cache period produces none.
- With Valkey stopped, an invalidation with scope `negative` through one replica makes a request
  for a negatively cached path reach the upstream on every replica within
  `cluster.epoch_poll_interval` plus 1 s. After Valkey returns with the old negative entry still
  present, the entry is ignored (`quader_valkey_cache_lookups_total{result="rejected"}` grows).

### R-OPS-047 · Installation-wide cache flush
Priority: **P1** · Covers: quader-only

An administrator drops every cache that could hold a wrong answer, on every replica, in one call:
after a direct database repair, while diagnosing a suspected cache bug, or after an operator
closed a path that let someone write into Valkey (H-49). It never deletes Valkey keys (Q-OPS-16).

`POST /api/v1/system/caches/flush`

```json
{"inProcess": true, "negative": true}
```

- **`inProcess`** (default `true`): writes a flush entry to the change area `cache`
  ([architecture.md](architecture.md) R-ARCH-018). Every `web` and `worker` replica flushes every
  registered in-process cache through its `OnFlush` hook within `cluster.epoch_poll_interval` plus
  1 s, with or without Valkey, and counts `quader_cache_flushes_total{reason="admin"}`.
- **`negative`** (default `true`): inserts, in one transaction, one invalidation with an empty prefix
  and scope `negative` for every remote repository ([repositories-and-proxy.md](repositories-and-proxy.md)
  R-REPO-045). Readers then ignore every negative entry written before it (R-ARCH-030); the keys
  expire on their own.
- **Not touched:** flight locks and rate-limit counters, which end within their TTL and window
  (R-ARCH-033, R-ARCH-034); stored remote metadata and cached binaries, which R-OPS-021 and the
  repository delete handle.
- **Cost.** Every replica refills its caches from PostgreSQL, like a start-up (P-15 of
  [architecture.md](architecture.md) R-ARCH-027). The response says so.
- Response: `200 {"inProcess": true, "negativeRepositories": 12}`. Permission: system
  administrator. Audit: `system.caches_flushed`. Allowed in read-only mode (R-OPS-024).

**Acceptance criteria:**

- With three `web` and two `worker` replicas, a flush through one replica raises
  `quader_cache_flushes_total{reason="admin"}` on all five within `cluster.epoch_poll_interval`
  plus 1 s, also with Valkey stopped.
- A negative entry for `left-pad` is written into Valkey with a valid creation time before the
  flush. After the flush, `npm view left-pad --registry …/web/npm-remote/` reaches the upstream, and
  `valkey-cli EXISTS` still finds the key: Quader deleted nothing in Valkey.
- `MONITOR` on the Valkey primary during the flush shows no `SCAN`, `KEYS` or `DEL`.

Built: the flush entry `{"kind":"flush","id":…}` in the area `cache`, applied once per replica by the `FlushListener` of
[cache_flush.go](../../internal/sysstate/cache_flush.go) ([Q-OPS-483](#q-ops-483--a-flush-entry-carries-an-id-and-a-resynchronised-area-cache-flushes-every-cache)),
and the negative part as one statement and one change of the kind `reload`
([Q-OPS-484](#q-ops-484--the-negative-part-is-one-statement-and-one-reload-not-a-change-per-repository)); the body is optional and one
that drops nothing answers `422` ([Q-API-553](api-and-ui.md#q-api-553--the-cache-flushs-body-is-optional-and-one-that-drops-nothing-is-refused)),
and no screen offers it ([Q-UI-2099](api-and-ui.md#q-ui-2099--no-screen-offers-the-installation-wide-cache-flush)). Tests:
`TestR_OPS_047_AFlushEntryEmptiesEveryCacheOnce` and `TestR_OPS_047_TheFlushWritesWhatItIsAskedInOneTransaction`
([cache_flush_test.go](../../internal/sysstate/cache_flush_test.go)), the operation `TestR_OPS_047_TheCacheFlushOperation`
([system_caches_api_test.go](../../internal/api/v1/system_caches_api_test.go)); a cached miss gone on two replicas, each counting
`reason="admin"`, with its key still in Valkey, `TestR_OPS_047_TheFlushReachesEveryReplica`
([test/integration/proxy](../../test/integration/proxy/cache_flush_test.go)); the role `api` against PostgreSQL,
`TestR_OPS_047_CacheFlushOnTheRoleAPI` ([test/integration/api](../../test/integration/api/cache_flush_test.go)). The criteria's five
replicas with Valkey stopped and `MONITOR` are not run: the propagation is the change log's, tested in
[test/integration/coordination](../../test/integration/coordination/), and the code issues no Valkey command.

### R-OPS-023 · Storage summary
Priority: **P1** · Covers: API-031, API-032, STOR-039

*Built* with package F of the several connections ([storage.md](storage.md) R-STOR-028): the task and kind `storage-summary` (queue
`maintenance`, exclusive, not mutating, so that it also runs in read-only maintenance mode; [wire_storage_summary.go](../../internal/app/wire_storage_summary.go)),
the table `storage_summary` of migration 00109 (export class transient), the read path and the gauges of
[internal/blob/summary](../../internal/blob/summary/). The member `quota` is built with the capacity guard: read with the snapshot from the
levels in force and the answering replica's stated capacity ([storage.md](storage.md) R-STOR-029, Q-STOR-370).

The `storage-summary` task computes aggregates from PostgreSQL and stores the result. Readers
always get the cached result, never a live computation. This requirement owns the task, its
schedule, the snapshot table and the envelope (`computedAt`, `durationMs`).
[storage.md](storage.md) R-STOR-028 owns the figures and the read path (Q-STOR-10), and the task
is started like every other task, through R-OPS-019 (Q-OPS-9, [api-and-ui.md](api-and-ui.md)
R-API-020: one path per function).

- **Source of the counts.** The aggregates come from the metadata schema of
  [storage.md](storage.md): the task reads the folded counters of R-STOR-003 and the partial
  indexes on `blobs` instead of scanning items (R-STOR-028).
- **Response format.** Numbers are plain integers and ratios. They are not formatted strings,
  unlike the catalog's behaviour.
- **What is counted.** The figures cover what PostgreSQL references. `blobs` already includes
  content referenced only from the trash can and content awaiting collection. The bucket's billed
  usage still differs: it also holds objects of rows in state `deleting`, orphans, and versions
  kept by bucket versioning. S3-compatible stores report no capacity, so `quota` shows only the
  capacity the connections state (R-STOR-029), never a measured one.

```sql
CREATE TABLE storage_summary (
  id           smallint    PRIMARY KEY CHECK (id = 1),
  computed_at  timestamptz NOT NULL,
  duration_ms  integer     NOT NULL,
  summary      jsonb       NOT NULL
);
```

| Method and path | Response | Permission |
|---|---|---|
| `GET /api/v1/storage/summary` | `200` the latest snapshot (below; the figures and their definitions are owned by [storage.md](storage.md) R-STOR-028); `404` before the first computation; reads never compute | `storage.read` |
| `POST /api/v1/system/tasks/storage-summary/run` | `202 {"job":{…}}`, or `409` with the running job (R-OPS-019). There is no second refresh path | system administrator |

```json
{
  "computedAt": "2026-10-28T09:17:00.412Z",
  "durationMs": 412,
  "blobs": { "count": 412093, "bytes": 1893341184512 },
  "logical": { "files": 1203381, "folders": 98112, "bytes": 4120938391040 },
  "deduplicationRatio": 0.4594,
  "trash": { "items": 3210, "bytes": 9123012345 },
  "pendingCollection": { "blobs": 812, "bytes": 1029381233 },
  "damaged": { "missing": 0, "corrupt": 0 },
  "quota": { "capacityBytes": 5497558138880, "usedRatio": 0.3444, "warnPercent": 80, "limitPercent": 95 },
  "repositories": [
    { "project": "web", "key": "npm-local", "class": "local", "format": "npm", "files": 52011, "folders": 8812, "bytes": 81233920123, "packages": 812, "versions": 9120, "shareOfLogicalBytes": 0.0197 }
  ]
}
```

*(example values)* `computedAt` and `durationMs` are this requirement's envelope. Every other
member is defined in R-STOR-028: `deduplicationRatio` is `blobs.bytes / logical.bytes`,
`quota.usedRatio` is `blobs.bytes / capacityBytes` (`null` without a stated capacity), and
`shareOfLogicalBytes` is a repository's share of `logical.bytes` as a ratio from 0 to 1. The
`damaged` counts also feed the gauge `quader_storage_blobs_damaged{status}` (R-OPS-008).

**Acceptance criteria:** after publishing a 1 MiB package to `npm-local` and running
`POST /api/v1/system/tasks/storage-summary/run`, the `npm-local` entry's `bytes` in
`GET /api/v1/storage/summary` grows by the tarball size. `quader_storage_summary_age_seconds`
drops below 60, and a token without `storage.read` gets `403`. The OpenAPI document contains
neither `/api/v1/system/storage/summary` nor a `…/summary/refresh` path.

### R-OPS-024 · Read-only maintenance mode
Priority: **P1** · Covers: quader-only

A system-wide mode stops content and configuration writes while reads keep working, for example
during a storage migration, an incident, or a contract migration (INV-3).

The mode is stored in the key-value table `system_state`, which this requirement defines. The
table itself is MVP, whatever this requirement's priority: the first migration creates it, because
MVP requirements keep keys in it from the first release:

- `installation_id` (R-OPS-004), seeded by the first migration with a random UUID and kept by
  every restore;
- `keyspace_id` ([architecture.md](architecture.md) R-ARCH-030) and `incarnation`
  ([backup-and-restore.md](backup-and-restore.md) R-BAK-002), each seeded by a migration with a
  random UUID (`gen_random_uuid()`), so every installation has both before its first replica
  starts; a restore replaces both with new random UUIDs (R-BAK-022);
- `restore_in_progress`, present only while a restore runs, and `restored_from`, written by a
  restore ([backup-and-restore.md](backup-and-restore.md) R-BAK-021, R-BAK-022);
- `restored_at` ([ci-federation.md](ci-federation.md) R-CI-018).

The keys `maintenance_mode` and `banner` are written by the operations of this requirement and R-OPS-025 (built for R-UI-033, [Q-OPS-207](#q-ops-207--the-banner-and-the-maintenance-mode-propagate-through-the-change-area-cache-and-no-migration-adds-an-area), [Q-OPS-208](#q-ops-208--the-read-only-mode-is-refused-at-four-places-by-a-default-of-refusal-and-the-banner-write-is-refused-with-the-rest)); `log_level_override` by R-OPS-012.
The owning page of a key defines its value.

```sql
CREATE TABLE system_state (
  key         text        PRIMARY KEY,   -- e.g. 'installation_id', 'keyspace_id', 'incarnation', 'restore_in_progress', 'restored_from', 'maintenance_mode', 'banner', 'log_level_override'
  value       jsonb       NOT NULL,
  updated_at  timestamptz NOT NULL DEFAULT now(),
  updated_by  uuid
);
```

API:

| Method and path | Request / response | Permission |
|---|---|---|
| `GET /api/v1/system/maintenance` | `200 {"mode":"read_only","cacheFill":true,"message":"Storage migration until 14:00 UTC","since":"…","by":"…"}` | any authenticated caller; `by` only for an internal account ([Q-API-15270](api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only)) |
| `PUT /api/v1/system/maintenance` | `{"mode":"read_only" \| "normal","cacheFill":true,"message":"…","retryAfterSeconds":300}` → `200` | system administrator |

In `read_only` mode:

- **Rejected with `503`.** These requests get `503` with `Retry-After` and the message, as RFC 9457
  problem details on the management API and as the format's own error body on package protocols
  ([formats/npm.md](formats/npm.md), [formats/nuget.md](formats/nuget.md)):
  - publish, push, unpublish, delete, deprecate, unlist and dist-tag changes;
  - writes to `/files/`;
  - every mutating `/api/v1` operation except those listed under "still allowed";
  - configuration-as-code apply.
- **Still allowed.** These continue, because people must keep authenticating and must be able to
  revoke a leaked credential during maintenance:
  - downloads and metadata reads;
  - logins, sessions and CI token exchange (INV-10);
  - just-in-time user creation;
  - token creation and revocation, an Ollama key's registration and revocation included;
  - this endpoint, log-level overrides, support bundles, remote cache invalidation (R-OPS-021) and
    the cache flush (R-OPS-047);
  - audit writes and webhook delivery state.
- **Backups continue.** `quader backup create` runs normally: it changes no content, its writes are
  its own run records, pins and audit events ([backup-and-restore.md](backup-and-restore.md)
  R-BAK-009), and a backup right before a maintenance window is a common reason to switch the
  mode on.
- **Pull-through caching** continues while `cacheFill: true`. With `cacheFill: false`, remote
  repositories serve only what they already cache, as in global offline mode
  ([repositories-and-proxy.md](repositories-and-proxy.md), RMT-031), and the fetches already running are cut as the switch cuts
  them: the moment a replica reads the mode, every upstream exchange of a remote running there ends and stores nothing; a new
  epoch begins when the mode ends or cache filling is switched on ([Q-OPS-495](#q-ops-495--read-only-maintenance-without-cache-filling-cuts-the-fetches-already-running),
  `MaintenanceFollower` of [maintenance_follower.go](../../internal/sysstate/maintenance_follower.go)).
- **Background work.** The scheduler does not enqueue mutating tasks (`gc`, `gc-full`,
  `orphan-sweep`, retention, reindex, `remote-cache-cleanup`, `remote-examination-cleanup`). Runs already in progress finish.
  A replica's scheduler that does not know the mode yet (its first tick can come before the start-up has read the system state)
  holds the mutating tasks back too; the next tick enqueues the same latest slot once the mode is known.
- **Readiness** is unaffected.
- **UI.** The UI shows the mode as a banner (R-OPS-025).
- **No route outside the doors.** A route that can take a write lies below `/api/v1/`, `/api/<format>/`, `/v2/` or `/files/`, where the
  doors refuse it, or it is named with its reason (the sign-in and sign-out, the UI and the documentation, which answer `405`, a scanner
  replica's report of itself); any other stops start-up (`httpserver.CheckDoors`).

The mode is stored under `system_state` key `maintenance_mode` and written to the change area
`cache` (kind `system_state`, Q-OPS-207) ([architecture.md](architecture.md) R-ARCH-018), so it is in force on every `web`
and `worker` replica within `cluster.epoch_poll_interval` plus 1 s, whether Valkey is available or
not. Its in-process copy is a registered cache with a `SafetyTTL` of 30 s. Each change writes
`system.maintenance_mode_changed`. `system_state` has the backup export class `data`
([backup-and-restore.md](backup-and-restore.md) R-BAK-004), and a restore rewrites only the keys
that R-BAK-022 lists, so a restore brings back the mode stored in its snapshot. A backup taken in
`read_only` mode, the common case before a maintenance window, therefore restores an installation
in `read_only` mode, and the operator switches it back with `PUT /api/v1/system/maintenance`
after verifying the restore. The restore's own verification runs before any replica starts.

**Acceptance criteria:**

- In `read_only` mode, `npm publish --registry …/web/npm-local/` fails with `503` and shows the
  message, and `dotnet nuget push …` fails with `503`.
- `npm install` through `npm-all` succeeds, a new personal access token can be created, and an
  existing one revoked.
- All replicas enforce the mode within 2 s of the `PUT`, also with Valkey stopped.
- A `quader backup create` started in `read_only` mode completes.

### R-OPS-025 · System banner
Priority: **P1** · Covers: OPS-055

An administrator sets a message that the UI shows at the top of every screen.

- **Shape.** `{"enabled": true, "severity": "info" | "warning" | "critical", "title": "…", "message": "…"}`.
- **Message format.** The message is plain text with links in Markdown inline syntax
  `[text](https://…)`. The UI renders only text and `https` links, never HTML.
- **Storage.** It is stored under `system_state` key `banner` and propagated through the change area
  `cache` (kind `system_state`, Q-OPS-207), like the maintenance mode (R-OPS-024).
- **Maintenance mode.** While read-only mode is on, the UI also shows the maintenance message with
  severity `warning`, whether or not a banner is set.

| Method and path | Response | Permission |
|---|---|---|
| `GET /api/v1/system/banner` | `200` banner, or `{"enabled":false}`; always served without a credential (R-AUTH-037), because the login page shows it | none |
| `PUT /api/v1/system/banner` | `200` | system administrator |

Audit: `system.banner_changed`.

**Acceptance criteria:**

- A banner with message `see [status](javascript:alert(1))` is stored, but the UI renders the link
  as plain text.
- A banner set through one replica is returned by every replica within 2 s, also with Valkey stopped.

Built: `TestR_OPS_025_SystemBanner` ([test/integration/api](../../test/integration/api/system_state_test.go)); the rendering of the link is `TestR_OPS_025` in [banner-text.spec.ts](../../web/src/app/shared/banner-text.spec.ts).

### R-OPS-026 · Coordination lock diagnostics
Priority: **P1** · Covers: ADMAPI-078, OPS-009

`GET /api/v1/system/locks?category=` (requires `settings:read`) shows the PostgreSQL
[advisory locks](https://www.postgresql.org/docs/current/explicit-locking.html#ADVISORY-LOCKS) held
or awaited by Quader, so stuck leases, a waiting migration or a contended configuration apply can be
diagnosed without database access. Since 2026-10-28 these are mutual exclusions whose failure
would corrupt data (INV-3); the cross-replica fetch lock lives in Valkey and is not part of this
view (Q-OPS-17).

- **How it is read.** The handler queries
  [`pg_locks`](https://www.postgresql.org/docs/current/view-pg-locks.html) (`locktype = 'advisory'`)
  joined with `pg_stat_activity`, in one transaction on the request pool, so it works through a
  transaction-mode pooler. It does not fan out to other replicas.
- **Requirements on [architecture.md](architecture.md)** (R-ARCH-017, R-ARCH-019), already
  specified there:
  - every Quader connection sets `application_name` to `quader:<replica>:<class>`, which maps a
    lock to its replica and connection class;
  - advisory locks use the two-key form, with the first key naming a registered category
    (`lease`, `migration`, `config`, `repository`, `deb_coordinates`, `deb_remote_directory`,
    `go_module_fold`, `repository_settings`). Category 2 (`fetch`) is retired and its number stays
    reserved; no lock of it appears in `pg_locks`, because flight locks are Valkey keys
    ([architecture.md](architecture.md) R-ARCH-017, R-ARCH-033), and the view never shows them.
- **What it shows:**
  - category;
  - key: the registered name for leases and configuration objects, the step for migrations, the
    repository's id for repository locks, for the lock of a repository's settings and for the coordinates of a Debian remote,
    `<repository id>:<name>` for the lock of a name (a Debian remote's release directory, the fold
    of a Go module path, read from `lock_names`), the number while the name's first lock has not
    committed its row and when the row is gone;
  - replica, connection class, backend PID, whether the lock is granted;
  - `waitStart` for waiters;
  - `heldSince` for leases, taken from the replica registry (R-OPS-003); `null` where PostgreSQL
    does not record it.
- **Filter.** `category` is `lease`, `migration`, `config`, `repository`, `deb_coordinates`, `deb_remote_directory`,
  `go_module_fold` or `repository_settings`; another value answers `422 validation_failed`.
- Leases are held only by `worker` replicas (on `lease` connections), the migration lock by the
  migration Job, the restore Job or a backup run in its database phase
  ([backup-and-restore.md](backup-and-restore.md) R-BAK-005), and the locks of every other category
  only for the length of one transaction.
- **Collapsed fetches** are observed through `quader_remote_collapsed_requests_total`, the
  `quader_flight_lock_*` families (R-OPS-008), the leader's upstream record with `flight_role` and
  `collapsed_waiters` and its trace (R-OPS-011), and the `collapsed` parameter of `Cache-Status`
  on the waiters' responses ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-047).
- **Limits.** The result is a point-in-time snapshot and not atomic.

```json
{
  "snapshotAt": "2026-10-28T12:01:00.000Z",
  "items": [
    {"category": "lease", "key": "scheduler", "replica": "quader-worker-7c4d9f6b8-m3k8p", "class": "lease", "pid": 4211, "granted": true, "heldSince": "2026-10-28T08:01:15.880Z", "waitStart": null},
    {"category": "migration", "key": "0", "replica": "quader-backup-29361600-q7x2d", "class": "backup", "pid": 4310, "granted": true, "heldSince": null, "waitStart": null}
  ]
}
```

**Acceptance criteria:**

- The `scheduler` lease appears exactly once, with the `worker` replica that `quader_lease_held`
  names, and no item names a `web` replica with class `lease`.
- While a backup run is in its database phase, its shared migration lock appears with class
  `backup`.
- Ten parallel cold `npm install` runs of the same package show no `fetch` item; the upstream log
  holds one record with `"flight_role":"leader"` for the tarball, and
  `quader_remote_collapsed_requests_total` grows.

Built: [lock_list.go](../../internal/cluster/lock_list.go) with [locks.sql](../../internal/meta/postgres/queries/locks.sql), read in one
transaction on the request pool; the naming of a row `TestR_OPS_026_ALockIsNamedWithItsReplicaAndClass`
([lock_list_test.go](../../internal/cluster/lock_list_test.go)); the scheduler lease listed once with its worker replica, class `lease`
and `heldSince`, no `web` replica with class `lease`, and the filter, in `TestReplicas`
([test/integration/server](../../test/integration/server/diagnostics_test.go)). No test runs the backup criterion (the backup's shared
migration lock is the query's `migration` row) or the `fetch` criterion (no code takes category 2, `locks_scan_test.go`).

### R-OPS-027 · Support bundle
Priority: **P1** · Covers: OPS-031, ADMAPI-081

A support bundle collects diagnostics from every live replica into one downloadable archive.
Quader has no log files, so logs come from each replica's ring buffer (R-OPS-009). Anything older
must be fetched from the platform's log stack.

| Method and path | Request / response | Permission |
|---|---|---|
| `POST /api/v1/system/support-bundles` | parameters below → `202 {"id":"…","job":{…}}` | system administrator |
| `GET /api/v1/system/support-bundles` | `200` list: `id`, `name`, `description`, `state`, `createdAt`, `createdBy` (`null` for a caller who is not internal or asks through a Bastion, as in the bundle's own read, [Q-API-15270](api-and-ui.md#q-api-15270--who-keeps-a-setting-of-the-installation-is-told-to-an-internal-caller-only)), `expiresAt`, `sizeBytes` | system administrator |
| `GET /api/v1/system/support-bundles/{id}` | `200` metadata, parameters and part list; `404` | system administrator |
| `GET /api/v1/system/support-bundles/{id}/download` | `200 application/x-tar` stream; `409` while collecting; `404` | system administrator |
| `DELETE /api/v1/system/support-bundles/{id}` | `204`; `404` | system administrator |

```json
{
  "name": "slow-npm-installs",
  "description": "Case 2026-10-28",
  "include": {
    "systemInfo": true,
    "effectiveConfig": true,
    "configExport": true,
    "logs": true,
    "goroutineDumps": 1,
    "goroutineDumpInterval": "0s",
    "heapProfile": true,
    "cpuProfileSeconds": 0,
    "metrics": true,
    "database": true,
    "slowQueries": false,
    "jobs": true
  }
}
```

**Collection.**

1. The request creates the bundle row and enqueues a collection job in one transaction, which also
   writes the change area `support` ([architecture.md](architecture.md) R-ARCH-018). The row
   records the expected parts: one `replica/<name>` per replica that the registry shows as live in
   that transaction (R-OPS-003). The set lives in PostgreSQL, so a collection job that a drain
   hands to another `worker` knows it too (INV-18).
2. Every live `web` and `worker` replica learns of the bundle through that area, within
   `cluster.epoch_poll_interval` plus 1 s, writes its own part and uploads it to the blob store:
   ring-buffer logs, goroutine dumps and profiles from
   [`runtime/pprof`](https://pkg.go.dev/runtime/pprof), a metrics snapshot, readiness details, its
   pool statistics and its Valkey client state (current primary, circuit state, Sentinels
   reachable, the last errors by kind; never credentials). Only the replica itself can capture
   these, so on a `web` replica this is background work that outlasts the request that started
   it: bounded by `support.max_cpu_profile_seconds` plus the upload and never past
   `support.collect_timeout`, abandoned at `SIGTERM` (R-OPS-001), and listed as a bounded
   exception of [architecture.md](architecture.md) R-ARCH-001 (cross-page). It holds no database
   connection while it captures or uploads.
3. The collection job, on a `worker` replica, adds the cluster part. The job is idempotent: a job
   released at a drain resumes on another `worker` and replaces the cluster part (an upsert on
   `(bundle_id, name)`). The cluster part holds:
   - system information;
   - effective configuration (R-OPS-028);
   - a configuration export without secrets (R-OPS-032);
   - replicas, tasks, the last 100 failed jobs, locks;
   - the backup runs of the last 30 days from `backup_run`, with their target as stored (bucket,
     prefix and endpoint host, no credentials; [backup-and-restore.md](backup-and-restore.md)
     R-BAK-009);
   - schema version, table sizes and Quader's sessions from `pg_stat_activity`;
   - with `slowQueries`, the top 20 statements from
     [`pg_stat_statements`](https://www.postgresql.org/docs/current/pgstatstatements.html) where
     that extension is installed.
4. The bundle turns `ready` when every expected part and the cluster part exist, or `partial`
   after `support.collect_timeout`. A replica that is drained during the collection makes the
   bundle `partial`; its logs are in the platform's log stack.

Any `web` replica serves the download, because the parts are blobs (INV-18).

**Parts as blobs.** Parts are content-addressed blobs (INV-4). Their references live in
`support_bundle_part`, and storage.md's garbage collection counts them. Deleting or expiring a
bundle drops the references, and the blobs follow.

**Manifest.** Every bundle carries a `MANIFEST.json` listing every included item, so an operator
can review the contents before handing them on.

**Never included:** audit events, user and group lists, token records, package content, request
bodies. Everything included passes through R-OPS-013; the profiles and goroutine dumps lose every
profiling label ([Q-OPS-494](#q-ops-494--a-bundle-drops-every-profiling-label-at-the-writer)).

```sql
CREATE TABLE support_bundle (
  id             uuid        PRIMARY KEY,
  name           text        NOT NULL,   -- 1 to 100 characters
  description    text        NOT NULL DEFAULT '',   -- at most 1,000
  parameters     jsonb       NOT NULL,   -- the resolved include object
  expected_parts text[]      NOT NULL,   -- 'replica/<name>' of every replica live at creation (R-OPS-003)
  state          text        NOT NULL DEFAULT 'collecting' CHECK (state IN ('collecting','ready','partial','failed')),
  created_by     uuid        NOT NULL,
  created_at     timestamptz NOT NULL DEFAULT now(),
  collect_until  timestamptz NOT NULL,   -- created_at + support.collect_timeout, the one deadline (Q-OPS-491)
  completed_at   timestamptz,
  expires_at     timestamptz NOT NULL    -- created_at + support.bundle_retention_days
);
CREATE TABLE support_bundle_part (
  id            bigint      GENERATED ALWAYS AS IDENTITY UNIQUE,   -- what blob_ref_release_update joins on (R-STOR-003)
  bundle_id     uuid        NOT NULL REFERENCES support_bundle (id) ON DELETE CASCADE,
  name          text        NOT NULL,   -- 'cluster' or 'replica/<name>'
  blob_sha256   bytea       NOT NULL REFERENCES blobs (sha256),   -- blob reference (INV-4), counted by garbage collection
  size_bytes    bigint      NOT NULL,
  items         jsonb       NOT NULL,   -- the part's files and their states, for the manifest and the part list
  collected_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (bundle_id, name)
);
```

```yaml
support:
  bundle_retention_days: 7        # default; 1 to 90
  collect_timeout: 2m             # default; 10s to 30m
  max_cpu_profile_seconds: 60     # default; 0 to 600, shorter than collect_timeout
```

**Acceptance criteria:**

- With three `web` and two `worker` replicas, a bundle reaches `ready` and its tar contains
  `MANIFEST.json`, `cluster.tar.gz` and five `replica/<name>.tar.gz` parts, also with Valkey
  stopped.
- `tar -xOf bundle.tar | grep -aE 'qdr_(pat|sat|cit)_[0-9A-Za-z]{10,}|hf_qdr(pat|sat|cit)[0-9A-Za-z]{10,}'` finds nothing: a token in
  the Hugging Face Hub's spelling (R-AUTH-022) is a token too.
- Eight days later the bundle is gone, and after the grace period its blobs are gone too.

**Parts.** A part is a gzip-compressed tar of its files; `MANIFEST.json` and the part list of `GET …/{id}` name every file with its
state: `included`, `excluded` by the parameters, `absent` with the reason, or `failed` with the redacted error.

| Part | Files |
|---|---|
| `cluster` | `system-info.json`, `effective-config.json`, `config-export.json` (absent until R-OPS-032 is built, Q-OPS-490), `replicas.json`, `locks.json`, `backup-runs.json`, `tasks.json`, `failed-jobs.json`, `database.json` (schema version, table sizes, sessions), `slow-queries.json` (absent without `pg_stat_statements`) |
| `replica/<name>` | `replica.json`, `logs.jsonl`, `goroutines-<n>.txt`, `heap.pb.gz`, `cpu.pb.gz`, `metrics.txt`, `readiness.json`, `pools.json`, `valkey.json` (the replica's view and `quader_valkey_errors_total` by kind) |

```mermaid
sequenceDiagram
  participant A as Administrator
  participant W as web replica
  participant DB as PostgreSQL
  participant R as every live replica
  participant J as collection job (worker)
  A->>W: POST /api/v1/system/support-bundles
  W->>DB: row + job + change of area support (one tx)
  W-->>A: 202 {id, job}
  DB-->>R: change of area support
  R->>DB: own part as blob, linked while collecting
  J->>DB: cluster part, then wait
  DB-->>J: last part turns the bundle ready, or partial at collect_until
  A->>W: GET …/{id}/download (any web replica)
  W-->>A: tar: MANIFEST.json, cluster.tar.gz, replica/<name>.tar.gz
```

Built: [internal/support](../../internal/support) (the store [store.go](../../internal/support/store.go), the redaction
[redact.go](../../internal/support/redact.go), the parts [replica.go](../../internal/support/replica.go) and
[cluster.go](../../internal/support/cluster.go), the replica's collector [collector.go](../../internal/support/collector.go), the job and the
task [job.go](../../internal/support/job.go), the download [download.go](../../internal/support/download.go)), migration
[00269_support_bundles.sql](../../internal/meta/postgres/migrations/00269_support_bundles.sql), the operations
[system_support_bundles_api.go](../../internal/api/v1/system_support_bundles_api.go), the wiring
[wire_support.go](../../internal/app/wire_support.go). The redaction by what a value is, the part lists, the parameters, a replica's
part and the download in the unit tests of [support_test.go](../../internal/support/support_test.go), the profiling labels
([Q-OPS-494](#q-ops-494--a-bundle-drops-every-profiling-label-at-the-writer)) in [profile_labels_test.go](../../internal/support/profile_labels_test.go); create, the `409` while collecting, the download
through another replica with the parts of four replicas, two of them `worker`s, and no token or credential in it, the profiles included,
delete and the expiry by the task in `TestReplicas`, and a bundle `ready` with Valkey stopped in
`TestR_OPS_027_ABundleIsReadyWithValkeyStopped` ([support_bundles_test.go](../../test/integration/server/support_bundles_test.go)). The
first criterion is held with two replicas of one role rather than three and two: every live replica writes its own part whatever its
role, so a sixth replica adds no case. Not run: the eight days (the test moves `expires_at`).

## Configuration

### R-OPS-028 · Configuration file and environment mapping
Priority: **MVP** · Covers: OPS-040, HA-036

Quader reads one YAML file at startup (INV-15). The default path is `/etc/quader/quader.yaml`.
The `--config` flag or the reserved variable `QUADER_CONFIG_FILE` overrides it.

**Precedence**, from lowest to highest:

1. built-in defaults;
2. the file;
3. environment variables;
4. the few command-line flags (`--config`, `--log-level`, and `--role` of `quader serve`, which
   overrides `process.role`; [architecture.md](architecture.md) R-ARCH-001).

One file serves every role: the chart renders one configuration for the `web` and `worker`
Deployments, the backup CronJob and the restore Job. Only the invocation differs: `--role` of
`quader serve` for the Deployments, the `quader backup` subcommand for the Jobs
([ha-and-helm.md](ha-and-helm.md) R-HA-002, R-HA-060). Every role validates the syntax of every key, but
opens only the secret files of the keys it uses: `web` and `worker` replicas never open the backup
target's credential files, which the chart mounts into backup and restore pods only
([backup-and-restore.md](backup-and-restore.md) R-BAK-011).

**Environment mapping.** Every key has exactly one variable: `QUADER_` followed by the key path,
upper-cased, with path segments joined by `_`. Example: `log.request.enabled` maps to
`QUADER_LOG_REQUEST_ENABLED`.

- **Ambiguity.** Keys contain underscores themselves, so a variable is never split naively. The
  names are generated from the configuration schema and matched exactly.
- **Value types.** Lists and maps in variables are JSON (`QUADER_LOG_LEVELS='{"proxy":"debug"}'`),
  booleans are `true`/`false`, durations are Go durations.
- **Values that differ per Deployment or Job.** The file is shared, so the few values that differ
  between the `web` and `worker` Deployments, their pools and the Jobs arrive as ordinary mapped
  variables that the chart sets ([ha-and-helm.md](ha-and-helm.md) R-HA-030): per Deployment
  `QUADER_RUNTIME_MEMORY_LIMIT_BYTES`, `QUADER_RUNTIME_TERMINATION_GRACE_PERIOD` and
  `QUADER_STORAGE_SPOOL_MAX_BYTES` (`storage.spool.max_bytes`, derived from the role's spool size
  unless `config.storage.spool.max_bytes` is set, R-HA-035); for the migration Job
  `QUADER_DATABASE_PREFLIGHT_EXPECTED_WEB_REPLICAS` and
  `QUADER_DATABASE_PREFLIGHT_EXPECTED_WORKER_REPLICAS` (`database.preflight.expected_web_replicas`
  and `database.preflight.expected_worker_replicas`, the connection budget check of
  [ha-and-helm.md](ha-and-helm.md) R-HA-016). They are schema keys like any other and pass strict
  validation.

**Strict validation.** An unknown key in the file or an unknown `QUADER_` variable stops startup
with an error that names it and the closest valid key. So does a type or range error. Every error
is reported in one pass. A mistyped override therefore fails loudly instead of being dropped. The
only exempt variables are the reserved ones: `QUADER_CONFIG_FILE`; `QUADER_POD_NAME`, `QUADER_POD_NAMESPACE`
and `QUADER_NODE_NAME`, which the chart sets in every Quader pod from the downward API
(`metadata.name`, `metadata.namespace`, `spec.nodeName`) for the replica registry, the `replica`
field of every log record and the trace resource (R-OPS-003, R-OPS-009, R-OPS-018); and
`QUADER_POOL_NAME`, which the chart sets on each pool Deployment: from the MVP on the endpoint
pools of [endpoints.md](endpoints.md) R-EP-008, whose processes open only the listeners of their
endpoints (R-EP-002), and from P1 the pools of [ha-and-helm.md](ha-and-helm.md) R-HA-062; it also
fills the registry's `pool` column (R-OPS-003). Without
the reservation, strict validation would stop every pod that carries them.

**Secrets.** Every secret-typed key `<name>` has a companion `<name>_file`, and both can be set
through the environment. A secret value written inline into the YAML file MUST stop startup with an
error, because the file is typically a ConfigMap (INV-15). Setting both the value and `_file` is an
error. A section owner MAY declare a secret *file-only*: it then has only the `<name>_file` key,
which is read again on every use, and no value key. The Valkey and Sentinel credentials are
file-only, so a rotated Secret applies without a restart ([ha-and-helm.md](ha-and-helm.md)
R-HA-056); the database credential follows R-HA-017.

**Changes take effect on restart.** The only live-adjustable item is the log-level override
(R-OPS-012). The chart rolls the pods of both Deployments when the rendered file changes
([ha-and-helm.md](ha-and-helm.md)); each Deployment rolls under its own disruption budget, so a
configuration change is a rolling restart without outage (R-HA-059).

**Commands and API:**

- `quader admin config validate [--config <file>]` validates the file plus the environment and
  prints the effective configuration, redacted, with each value's source.
- `GET /api/v1/system/config` returns the same data (`system.read`):
  `{"values": {"log.level": {"value": "info", "source": "default"}, "mail.password": {"value": "[REDACTED]", "source": "file:/var/run/secrets/quader/smtp"}}}`.

**Sections and their owners.** Each owner page lists its own keys. This page lists the keys of the
sections it owns, in the requirements above and below.

| Section | Owner |
|---|---|
| `server` | [architecture.md](architecture.md) (listeners, timeouts, shutdown, the content origin `content_base_url` of R-ARCH-029); this page (`base_url`, `trusted_proxies`, `additional_base_urls`, `replica_header`); [endpoints.md](endpoints.md) (`endpoints`, `endpoint_rate_limits`) |
| `database`, `migrate`, `runtime` | [ha-and-helm.md](ha-and-helm.md) |
| `valkey` | [ha-and-helm.md](ha-and-helm.md) R-HA-056; [architecture.md](architecture.md) R-ARCH-031 adds `valkey.sentinel.refresh_interval` |
| `backup` | [backup-and-restore.md](backup-and-restore.md) R-BAK-011; [ha-and-helm.md](ha-and-helm.md) adds `backup.recovery_window` and `backup.object_versioning` (R-HA-023) and `backup.revocation_journal` (R-HA-054) |
| `storage`, `retention` | [storage.md](storage.md) |
| `auth` | [identity-and-authentication.md](identity-and-authentication.md) |
| `authz` | [authorization.md](authorization.md) |
| `ci` | [ci-federation.md](ci-federation.md) |
| `proxy` (including `proxy.outbound`), `repositories` | [repositories-and-proxy.md](repositories-and-proxy.md) |
| `npm`, `nuget` | [formats/npm.md](formats/npm.md), [formats/nuget.md](formats/nuget.md) |
| `api`, `ui` | [api-and-ui.md](api-and-ui.md) |
| `process`, `jobs`, `cluster`, `cache`, `secrets` | [architecture.md](architecture.md); [ha-and-helm.md](ha-and-helm.md) specifies `jobs.background_migrations` (not built, R-HA-022) |
| `system`, `health`, `log`, `metrics`, `tracing`, `audit`, `maintenance`, `support`, `config_as_code`, `webhooks`, `mail`, `content_types` | this page |

<details>
<summary>Example file (keys of this page; other sections abbreviated)</summary>

```yaml
server:
  base_url: https://quader.example.com            # example
  trusted_proxies: ["10.42.0.0/16"]                # example
  additional_base_urls: []                         # default (proposed)
  replica_header: authenticated                    # default (proposed)
system:
  public_version: false                            # default (proposed)
  heartbeat_interval: 10s                          # default (proposed)
  heartbeat_stale_after: 30s                       # default (proposed)
health:
  check_interval: 5s                               # default (proposed)
  check_timeout: 2s                                # default (proposed)
  failure_threshold: 2                             # default (proposed)
  success_threshold: 1                             # default (proposed)
  require_object_store: false                      # default (proposed)
  watchdog_timeout: 2m                             # default (proposed)
  shutdown_drain_delay: 5s                         # default; must exceed the edge's endpoint removal time (R-HA-059, Q-HA-111)
  database_outage_grace: 20s                       # default (proposed)
log:
  format: json                                     # default (proposed)
  level: info                                      # default (proposed)
  levels: {}                                       # default (proposed)
  add_source: false                                # default (proposed)
  ring_buffer_records: 5000                        # default (proposed)
  override_max_duration: 24h                       # default (proposed)
  request: {enabled: true, ops_listener: false}    # default (proposed)
metrics:
  enabled: true                                    # default (proposed)
  auth: none                                       # default (proposed)
  bearer_token_file: ""                            # default (proposed)
  label_limits: {repository: 500, subscription: 100}  # default (proposed)
  repository_label_include: []                     # default (proposed)
  slow_query_threshold: 500ms                      # default (proposed)
  db_query_histograms: false                       # default (proposed)
  native_histograms: false                         # default (proposed)
  db_gauge_interval: 30s                           # default (proposed)
tracing:
  enabled: false                                   # default (proposed)
  endpoint: ""                                     # default (proposed)
  protocol: http/protobuf                          # default (proposed)
  sample_ratio: 0.1                                # default (proposed)
  incoming_context: trusted_peers                  # default (proposed)
  trusted_peers: []                                # default (proposed)
  propagate_to_upstreams: false                    # default (proposed)
audit:
  retention_days: 365                              # default (proposed)
  async_buffer: 10000                              # default (proposed)
  log_line_max_bytes: 64KiB                        # default (proposed); at least 32KiB
  denial_dedup_window: 1m                          # default (proposed)
  token_rejection_dedup_window: 5m                 # default (proposed)
  record_anonymous_denials: false                  # default (proposed)
  record_downloads: false                          # default (proposed)
maintenance:
  tasks:
    storage-summary: {enabled: true, schedule: "17 * * * *"}   # default (proposed)
support:
  bundle_retention_days: 7                         # default (proposed)
  collect_timeout: 2m                              # default (proposed)
config_as_code:
  files: []                                        # default (proposed); example ["/etc/quader/config.d/*.yaml"]
  mode: apply                                      # default (proposed); apply | create_only
  secrets_dir: /etc/quader/cac-secrets            # default (proposed)
  lock_managed_objects: true                       # default (proposed)
webhooks:
  enabled: true                                    # default (proposed); see R-OPS-042 for the rest
mail:
  enabled: false                                   # default (proposed)
  host: smtp.example.com                           # example
  password_file: /var/run/secrets/quader/smtp     # example
content_types:
  overrides: {}                                    # default (proposed)
```

</details>

**Acceptance criteria:**

- `QUADER_LOG_LEVL=debug quader serve` exits non-zero with a message naming `QUADER_LOG_LEVL`
  and suggesting `QUADER_LOG_LEVEL`.
- `mail.password: hunter2` in the file stops startup with an error that names `mail.password_file`
  and `QUADER_MAIL_PASSWORD`.
- `QUADER_METRICS_LABEL_LIMITS_REPOSITORY=50` is reported by `GET /api/v1/system/config` with
  source `env`.

### R-OPS-029 · Configuration-as-code document
Priority: **P1** · Covers: OPS-043, OPS-044, OPS-045

Not built: configuration as code is a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first); of its keys only
`config_as_code.secrets_dir` exists, for the secret references of R-REPO-033.

A configuration document declares the desired state of database-held configuration (INV-15). It
can be applied through the API (R-OPS-030), through the CLI, or at startup (R-OPS-031).

```yaml
apiVersion: quader/v1
kind: Configuration
metadata:
  name: platform-baseline          # document identity; owns every object it declares
  prune: true                      # delete owned objects that are no longer declared
spec:
  projects:                        # key, display name, description; members are set by Owners, never by a document
    - key: web
      displayName: Web
  ciIssuers:                       # trusted issuers for the CI exchange (ci-federation.md); not login providers
    - name: gitlab
      issuer: https://gitlab.example.com
      audiences: ["https://quader.example.com"]
  groups:                          # group records only; claim-to-group rules live in the configuration file
    - name: developers
      description: All developers
  serviceAccounts:
    - name: renovate
      description: Dependency update bot
  repositories:
    - project: web                 # the project the repository belongs to (path parameter of its API)
      key: npm-remote
      format: npm
      class: remote
      remote:
        url: https://registry.npmjs.org/
    - project: web
      key: npm-local
      format: npm
      class: local
    - project: web
      key: npm-all
      format: npm
      class: virtual
      virtual:
        members: [npm-local, npm-remote]   # keys of the same project
        deployTarget: npm-local
    - project: web
      key: nuget-remote
      format: nuget
      class: remote
      remote:
        url: https://nuget.partner.example.com/v3/index.json
        password: {secretRef: {file: nuget-upstream-token}}
  permissionPolicies:
    - name: developers-read
      principals: {groups: [developers]}
      resources: [{repositories: ["*/npm-*", "*/nuget-*"]}]   # an instance context: projectGlob/keyGlob
      actions: [read]
  ciMappings:
    - name: acme-publish
      issuer: gitlab               # the CI issuer the mapping belongs to (path parameter of its API)
      match: {namespace_path: acme, ref_protected: "true"}
      grants:
        - repositories: [web/npm-local]
          packages: ["@acme/*"]
          actions: [read, deploy]
  webhooks: []                     # R-OPS-038; secrets as secretRef
```

**Object bodies.** Every object in `spec` is the request representation of the matching create
operation in the OpenAPI document. Field names, validation and defaults are those of the owning
page:

| `spec` key | Owner |
|---|---|
| `projects` | [authorization.md](authorization.md) R-AUTHZ-026 |
| `repositories` | [repositories-and-proxy.md](repositories-and-proxy.md) |
| `permissionPolicies` | [authorization.md](authorization.md) |
| `groups`, `serviceAccounts` | [identity-and-authentication.md](identity-and-authentication.md) |
| `ciIssuers`, `ciMappings` | [ci-federation.md](ci-federation.md) |
| `retentionPolicies` | [storage.md](storage.md) |
| `webhooks` | R-OPS-038 |

So the document needs no second schema: the OpenAPI document generates its JSON Schema. A repository names its project in
`project`, the path parameter of its create operation. A project's members are not part of a document: the Owner
administers them on its own ([authorization.md](authorization.md)
[Q-AUTHZ-208](authorization.md#q-authz-208--four-project-roles-reader-developer-maintainer-owner)), and a document
that owned them would lock the Owner out of that.

**Login providers are not a document kind** (Q-OPS-6). The browser-login OIDC clients (INV-7) live
in the configuration file ([identity-and-authentication.md](identity-and-authentication.md)
R-AUTH-004), so login works before any document is applied and a broken apply cannot lock
administrators out. That covers the whole provider entry, including its claim mapping and its
claim-to-group rules (R-AUTH-008): a document declares group records, never which claim values
lead into them. A document that contains a `loginProviders` key, or a group with a claim-mapping
field, is rejected with `422`. The CI issuers of `spec.ciIssuers` are a different thing: they are
trusted for the CI token exchange only (INV-10) and never log anyone in.

**An object is the complete desired state of that object.** Omitted fields take their defaults and
are not merged with the stored values. This makes the result independent of history, and it is
what a Git review shows. There is no partial-patch form, and there is no `null`-means-delete
convention: an object is deleted by removing it from a document that has `prune: true`.

**Ownership.** Each object is owned by at most one document, recorded in
`config_managed_object`. The built-in project `upstream` and its repositories are the product's and never part of a document: a
document that declares them answers 422 `managed_by_product`, while a virtual repository it declares may list `upstream/<key>`
([Q-OPS-211](#q-ops-211--configuration-as-code-declares-no-part-of-the-project-upstream-and-managed-by-the-product-is-a-mechanism-of-its-own)).

- **Conflicts.** A document that declares an object owned by another document, or an existing
  unmanaged object with the same key, has a conflict (R-OPS-030), unless the apply request sets
  `adopt: true`.
- **Locking.** With `config_as_code.lock_managed_objects: true` (the default), the API and UI
  reject changes to a managed object's configuration with `409` and name the owning document
  (Q-OPS-8). The way to change a locked object, including in an emergency, is to apply a corrected
  document through the API or the CLI (R-OPS-030); the CLI's database mode works when no
  administrator can log in. `adopt: true` moves an object to another document.
- **Content is unaffected.** Publishing into a managed repository is not a configuration change and
  is not affected.

**Secrets.** A secret field takes `{"secretRef": {"file": "<domain>/<name>"}}`, resolved on the server.

- **Where files may live.** In a folder named after a domain (a host name in lower case or an IP address) directly under
  `config_as_code.secrets_dir`, and directly in it: no other path separator and no `..`. Quader's own secrets (database password,
  object-store key) live elsewhere and can never be routed into a remote repository's upstream credentials.
- **Where a value may go.** Only to the folder's domain and the hosts below it on a label boundary ([Q-REPO-493](repositories-and-proxy.md#q-repo-493--a-mounted-secret-goes-only-to-the-domain-whose-folder-holds-it)).
  A remote repository sends it over https only, plain http to a loopback address aside ([Q-REPO-810](repositories-and-proxy.md#q-repo-810--a-mounted-secret-is-sent-over-https-only)).
  Environment variables are not references: a variable's name cannot carry that binding.
- **Inline values.** A literal `{"value": "…"}` is accepted only through the API (R-OPS-030) and
  rejected in startup files.

```sql
CREATE TABLE config_document (
  name         text        PRIMARY KEY,
  digest       bytea       NOT NULL,     -- SHA-256 of the canonical document (secrets as fingerprints)
  applied_at   timestamptz NOT NULL,
  applied_by   uuid,                     -- null for startup and CLI-with-database applies
  source       text        NOT NULL CHECK (source IN ('api','startup','cli'))
);
CREATE TABLE config_managed_object (
  kind         text        NOT NULL,     -- 'repository', 'permissionPolicy', …
  object_key   text        NOT NULL,     -- the key or name; <projectKey>/<repoKey> for a repository
  document     text        NOT NULL REFERENCES config_document (name),
  fingerprint  bytea       NOT NULL,     -- HMAC-SHA-256 of the applied canonical object
  PRIMARY KEY (kind, object_key)
);
```

**Secret fingerprints.** Secret values are never compared in clear text. A diff compares an
HMAC-SHA-256 fingerprint, keyed with the installation's stored-secret key (IAM-045,
[architecture.md](architecture.md)), and reports only "secret changed". An unkeyed hash would let
anyone with database read access guess short secrets offline.

**Acceptance criteria:** the document above validates against the JSON Schema generated from the
OpenAPI document. A document with `secretRef: {file: ../db-password}` or
`secretRef: {env: QUADER_DATABASE_PASSWORD}` is rejected with `422`, and the error names the
field. So is a document with a `spec.loginProviders` key, or with `claimValues` on a group.
With the default lock, `PUT /api/v1/projects/web/repositories/npm-local` with the current `If-Match` on a
repository owned by `platform-baseline` answers `409`, and the problem names the document.

### R-OPS-030 · Diff and apply
Priority: **P1** · Covers: OPS-043, OPS-045, ADMAPI-073

Not built: configuration as code is a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

| Method and path | Request | Response | Permission |
|---|---|---|---|
| `POST /api/v1/config/diff` | the document (`application/yaml` or `application/json`); query `adopt`, `allowDestructive` | `200` plan; `422` validation errors with JSON pointers | `config.read` |
| `POST /api/v1/config/apply` | the document; query `adopt`, `allowDestructive`, `expectedPlanHash` | `200` applied plan; `409` plan has conflicts or blocked changes (nothing applied); `412` `expectedPlanHash` differs (fresh plan in body); `422` invalid; `503` read-only mode | system administrator |

```json
{
  "document": "platform-baseline",
  "planHash": "sha256:5d1f…",
  "changes": [
    {"kind": "repository", "key": "web/npm-remote", "action": "create"},
    {"kind": "repository", "key": "web/npm-all", "action": "update",
     "fields": [{"path": "/virtual/members", "from": ["npm-local"], "to": ["npm-local", "npm-remote"]}]},
    {"kind": "repository", "key": "web/nuget-remote", "action": "update",
     "fields": [{"path": "/remote/password", "change": "secret changed"}]},
    {"kind": "permissionPolicy", "key": "old-readers", "action": "delete"},
    {"kind": "repository", "key": "web/legacy-npm", "action": "delete", "blocked": "repository holds 1204 files; requires allowDestructive"},
    {"kind": "repository", "key": "web/npm-local", "action": "conflict", "reason": "exists and is not managed by this document; requires adopt"}
  ],
  "summary": {"create": 1, "update": 2, "delete": 2, "unchanged": 14, "conflict": 1, "blocked": 1}
}
```

**Validation.** The whole document is validated before any change: schemas, references between
objects (in the document or in the database), and cross-object rules such as virtual members of the
same format.

**The plan hash** is SHA-256 over the canonical list of changes. A pipeline can run `diff` in
review and `apply` with `expectedPlanHash` after approval. If anything changed in between, the apply
returns `412` instead of applying an unreviewed plan.

**Atomic apply.**

- Apply runs in one PostgreSQL transaction that first takes the transaction-scoped advisory lock of
  the category `config` with the object number registered for configuration documents
  (`pg_advisory_xact_lock(4, <n>)`, [architecture.md](architecture.md) R-ARCH-017, cross-page). Every
  change commits, or none does. The lock ends with the transaction, so the apply works through a
  transaction-mode pooler and holds no session connection.
- Creates and updates run in dependency order: `projects`, `ciIssuers`, `groups`, `serviceAccounts`, local
  and remote `repositories`, virtual `repositories`, `ciMappings`, `permissionPolicies`,
  `webhooks`, `retentionPolicies`. Deletes run in reverse order.
- Other replicas learn of the changes through the change areas of the changed objects
  ([architecture.md](architecture.md) R-ARCH-018), within `cluster.epoch_poll_interval` plus 1 s,
  with or without Valkey.

**Destructive safety.**

- Deleting a repository that holds content, or deleting a permission policy or identity mapping
  that is in use (granted in the last 30 days), is `blocked` unless `allowDestructive=true`.
- A document whose `spec` is empty while `prune: true` would delete everything the document owns.
  It is always `blocked` without `allowDestructive=true`.
- An empty or truncated document rendered by broken automation can therefore never wipe the
  configuration.

**Audit.** Every apply writes one `system.config_applied` event with the summary and digest, plus
the per-object events of R-OPS-016.

**CLI.** `quader admin config diff -f <file>` and `quader admin config apply -f <file> [--adopt]
[--allow-destructive] [--plan-hash <hash>]` work in two modes:

- with `--server <url> --token-file <path>`, through this API;
- with the database settings of the configuration file, directly against PostgreSQL. This mode is
  for bootstrap and recovery when no administrator can log in (INV-2), and it records `source: cli`.
  It writes the same change areas as the API, so running replicas apply the result within the same
  bound; it needs no Valkey.

**Acceptance criteria:**

- `curl -s -X POST -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/yaml' --data-binary @baseline.yaml https://quader.example.com/api/v1/config/diff | jq .summary`
  shows the expected counts. Applying with the returned `planHash` succeeds, and a second diff
  shows only `unchanged`.
- Diff and apply with `adopt=true`. Changing, through the UI, a repository that the document
  adopts (it is not managed yet, so it is not locked, Q-OPS-8) between diff and apply makes the
  apply return `412`.
- Applying a document with an empty `spec` and `prune: true` returns `409` and changes nothing.
- A fault injected in the middle of an apply leaves the database without any of its changes.

### R-OPS-031 · Startup bootstrap from configuration documents
Priority: **P1** · Covers: OPS-046, HA-037

Not built: configuration as code is a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

When `config_as_code.files` names files (glob patterns, applied in lexical order), each `web` and
`worker` replica does the following at startup, after the schema check and before it reports
ready:

1. **Lock and apply.** It applies each document in a transaction that takes the `config` lock of
   R-OPS-030 first and computes the diff under it. Replicas of both roles that start together
   therefore apply once, and the rest see an empty diff.
2. **Mode.**
   - `mode: apply` reconciles: create, update, and prune per document. Changes that need
     `allowDestructive` are never applied at startup.
   - `mode: create_only` creates missing objects and never updates or deletes. Objects created this
     way are not managed, which gives a seed for a fresh installation that is then maintained
     through the UI.
3. **Failure.** When a document is invalid, has conflicts or contains blocked changes, the replica
   logs the plan, keeps the `configBootstrap` readiness check failing, and retries every minute. In
   a rolling update the new pods of both Deployments never become ready, so both rollouts stall
   while the old replicas keep serving and keep claiming jobs. The operator resolves the problem
   with the CLI or API (R-OPS-030).

Documents come from a ConfigMap and secret references from Secrets mounted under `secrets_dir`, each in the folder of its domain
([ha-and-helm.md](ha-and-helm.md)). The local administrator (INV-7) is not part of a
document. Its credential comes from its own Kubernetes Secret
([identity-and-authentication.md](identity-and-authentication.md)).

**Acceptance criteria:**

- `helm install` with a ConfigMap holding the baseline document produces the repositories before
  the first pod reports ready, and `npm install --registry …/web/npm-all/` works without a manual step.
- Upgrading with a document that has a typo in a repository format leaves the old pods serving, and
  `kubectl rollout status` does not complete.

### R-OPS-032 · Configuration export
Priority: **P1** · Covers: ADMAPI-072, ADMAPI-084

Not built: configuration as code is a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

`GET /api/v1/config/export` (requires `config.read`) returns the current database-held
configuration as a document (R-OPS-029). It is a logical configuration backup, and the starting
point for moving an existing installation to configuration as code.

Query parameters:

- `kinds`: comma-separated; default all;
- `managedBy=<document>`: only that document's objects;
- `unmanaged=true`: only unmanaged objects.

The response:

- is `application/yaml` (or JSON through `Accept`);
- has `metadata.name: export-<timestamp>` and `prune: false`;
- replaces every secret with `{"secretRef": {"file": "<kind>-<key>-<field>"}}`; secret values are
  never exported.

Audit: `system.config_exported`.

**Acceptance criteria:**

- Export from an installation configured through the UI, then apply the export to an empty
  installation with matching secret files and `adopt=true`.
- A diff between the two installations' exports is empty.
- `grep -E 'qdr_|BEGIN .*PRIVATE KEY'` over the export finds nothing.

### R-OPS-033 · Outgoing mail
Priority: **P1** · Covers: OPS-060

Not built: outgoing mail comes with the notifications, a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

Quader sends mail through one SMTP relay for features that declare mail notifications. Token
expiry notices (TOK-023) are one example.

- **TLS.** Connections use STARTTLS by default. `tls: none` is accepted only together with
  `allow_insecure: true`, and logs a warning at startup.
- **Links.** Every link in a mail is built from `server.base_url`.
- **Test.** `POST /api/v1/system/mail/test` with `{"to":"ops@example.com"}` sends a test message.
  It answers `200 {"delivered":true}`, or `502` with the SMTP error, redacted. Permission: system
  administrator.

```yaml
mail:
  enabled: false                  # default (proposed)
  host: smtp.example.com          # example
  port: 587                       # default (proposed)
  tls: starttls                   # default (proposed); starttls | implicit | none
  allow_insecure: false           # default (proposed)
  username: quader               # example
  password_file: /var/run/secrets/quader/smtp   # example (or QUADER_MAIL_PASSWORD)
  from: "quader <quader@example.com>"          # example
  subject_prefix: "[quader] "    # default (proposed)
```

**Acceptance criteria:** against a test SMTP server (for example Mailpit) with STARTTLS, the test
endpoint delivers one message whose `From` and subject prefix match the configuration. With
`tls: none` and no `allow_insecure`, startup fails.

### R-OPS-034 · Content types for raw downloads
Priority: **P1** · Covers: OPS-050

Raw file downloads (`/files/<projectKey>/<repoKey>/<path>`, INV-6) and the UI's file viewer take their
`Content-Type` from one table, and a file's description (R-STOR-016) and its file search hit name the type a download serves.

**Building the table.** The table is Quader's own list, then `content_types.overrides` from the configuration file on top
(restart required). The own list names text a browser shows passively (`.md`, `.txt`, `.json`, `.yaml`, `.toml`, `.csv`, …) and
the archive and package types (`.tgz` and `.crate` → `application/gzip`, `.nupkg` and `.whl` → `application/zip`, `.jar` →
`application/java-archive`, …); it holds no type a browser renders or runs (HTML, SVG, XML, JavaScript) (Q-OPS-486). An override
is a suffix with its dot and a media type; a malformed one stops the start.

**Matching.** The longest matching suffix wins, compared without case, so `.tar.gz` beats `.gz`. At read, the type stored with
the file wins unless it is empty or `application/octet-stream`; then the table decides by the file's name; an unknown name gets
`application/octet-stream` (Q-OPS-487). The type a deploy without `Content-Type` stores is looked up in the same table
([generic.md](formats/generic.md) R-GENERIC-017).

```mermaid
flowchart LR
  A[raw download] --> B{stored type says something?}
  B -- yes --> T[stored type]
  B -- "empty or octet-stream" --> C{longest suffix in the table?}
  C -- yes --> U[table's type]
  C -- no --> O[application/octet-stream]
```

**Response headers.** Package content is uploaded by users and served from the same origin as the
UI, so every raw download MUST carry, whatever its content type:

- `X-Content-Type-Options: nosniff`;
- `Content-Security-Policy: sandbox; default-src 'none'`;
- `Cross-Origin-Resource-Policy: same-site`;
- `Content-Disposition: attachment; filename*=UTF-8''<percent-encoded file name>`, on every
  `/files/` response, not only for types a browser would render ([storage.md](storage.md)
  R-STOR-012).

These are the content headers of [architecture.md](architecture.md) R-ARCH-007. They are required
from the MVP by R-ARCH-007 and R-STOR-012, whatever this requirement's priority. The core sets them
through a response wrapper that no handler can weaken, and an override in this table cannot remove
them. With the separate content origin of R-ARCH-029 (P1), responses on the content host carry
`Cross-Origin-Resource-Policy: cross-origin` instead of `same-site` and add
`Referrer-Policy: no-referrer`; R-ARCH-029 owns that difference.

Package-protocol endpoints set the content types their clients expect (format pages), not this
table. They carry the content headers of R-ARCH-007 as well.

```yaml
content_types:
  overrides: {}                   # default; example {".nuspec": "application/xml", ".sbom.json": "application/json"}
```

**Acceptance criteria:**

- `curl -sI …/files/web/generic-local/docs/index.html` shows `Content-Disposition: attachment`,
  `Content-Security-Policy: sandbox; default-src 'none'`, `X-Content-Type-Options: nosniff` and
  `Cross-Origin-Resource-Policy: same-site`.
- `curl -sI …/files/web/npm-local/@acme/ui/-/ui-2.4.0.tgz` shows `Content-Type: application/gzip` and
  `Content-Disposition: attachment; filename*=UTF-8''ui-2.4.0.tgz`.
- With `content_types.overrides: {".txt": "text/plain"}`, `curl -sI …/files/web/generic-local/notes.txt`
  still shows `Content-Disposition: attachment` and the sandbox CSP.
- A file stored as `application/octet-stream` under the name `README.md` is served as `text/markdown` and its description says
  `text/markdown`; `index.html` stays `application/octet-stream`.

Built: `ContentTypes.Served` of [content_types.go](../../internal/items/content_types.go), read by `serveFile` of
[handler.go](../../internal/api/rawfiles/handler.go), `DescribeItem` of [links.go](../../internal/api/edge/links.go) and the file search's
hits; `content_types` in
[content_types.go](../../internal/config/content_types.go). A remote or virtual repository whose format's protocol is `/files/` (generic) is
answered by its format's route, which serves the type it stored and does not consult the table.

## Webhooks

Webhooks tell other systems what happened. They never influence the operation that caused the
event: delivery is asynchronous, a slow or failing receiver cannot delay or fail a publish, and a
receiver cannot change the outcome. Synchronous hooks that can block an operation are not planned
(see Deferred).

### R-OPS-035 · Event outbox and dispatch
Priority: **P1** · Covers: EVT-001

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

**Outbox row.** A state change whose registry entry is webhook-capable (R-OPS-014) MUST insert one
`event_outbox` row in the same transaction as the change. A rolled-back change therefore never
produces an event, and a committed change always does. Remote cache fills (`artifact.cached`)
write their row in the transaction that records the cached file.

**No subscriber, no row.** Each replica keeps the set of domains with an enabled subscription in
memory, as a registered cache of the change area `webhooks` ([architecture.md](architecture.md)
R-ARCH-018). When no subscription covers a domain, no outbox row is written, so webhooks cost
nothing until someone uses them. Outbox rows are written by the replica that commits the change:
`web` replicas for publishes and cache fills, `worker` replicas for changes their jobs make.

**When a new subscription starts.** A subscription receives events committed after it is enabled,
plus the propagation delay of the change area (`cluster.epoch_poll_interval` plus 1 s, with or
without Valkey). Earlier events are not delivered.

**Dispatch.**

- The dispatcher runs only on `worker` replicas ([architecture.md](architecture.md) R-ARCH-001),
  under the watched loop `webhooks.dispatch` (R-OPS-001). Any ready `worker` dispatches; no
  `worker` is special.
- After an outbox row commits, the writer sends a signal on the signal area `events`: it leaves
  through the coalescer to Valkey (R-ARCH-018), because publish and cache-fill transactions write
  outbox rows at client-traffic rates. Delivery is at most once and absent while Valkey is
  unavailable, so a five-second poll covers lost signals; while Valkey is unavailable, dispatch
  starts within that poll.
- The dispatcher claims undispatched rows with `FOR UPDATE SKIP LOCKED` in batches of up to 100, on
  the main pool in one short transaction (it works through a transaction-mode pooler).
- For each event it evaluates every enabled subscription (filter and owner permission, R-OPS-038
  and R-OPS-039).
- It inserts one `webhook_delivery` row and one delivery job per match, then marks the event
  dispatched, all in one transaction.
- A `worker` that is drained in the middle of a batch rolls its transaction back, so the rows stay
  undispatched and another `worker` claims them.

**Guarantees.** Delivery is at least once. Ordering is not guaranteed, not even per subscription.
Each event has a stable ID, carried in the envelope and in the `webhook-id` header (R-OPS-040), so
receivers can deduplicate.

**Retention.** Dispatched outbox rows are kept for `webhooks.outbox_retention_days` (for redelivery
and diagnosis), then deleted by `webhook-retention`.

```sql
CREATE TABLE event_outbox (
  id             uuid        PRIMARY KEY,       -- UUIDv7; envelope id and webhook-id
  type           text        NOT NULL,          -- registry name, e.g. 'package.published'
  domain         text        NOT NULL,
  occurred_at    timestamptz NOT NULL,
  repository     text,
  subject        text,                          -- path or package name used by filters
  envelope       jsonb       NOT NULL,          -- R-OPS-036
  traceparent    text,
  dispatched_at  timestamptz
);
CREATE INDEX event_outbox_pending_idx ON event_outbox (occurred_at) WHERE dispatched_at IS NULL;
```

**Acceptance criteria:**

- With no subscriptions, publishing 1,000 npm versions writes no `event_outbox` rows.
- With one subscription, scaling the `worker` Deployment to 0 for five minutes and back delivers
  every event published meanwhile exactly once or more, and never loses one.
- With Valkey stopped, an event is dispatched within 5 s plus one claim of its commit.
- A publish that fails after the outbox insert (fault injection) produces no delivery.

### R-OPS-036 · Event envelope
Priority: **P1** · Covers: EVT-002, EVT-003

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

The event body is a [CloudEvents 1.0](https://github.com/cloudevents/spec/blob/v1.0.2/cloudevents/spec.md)
event in the
[JSON format](https://github.com/cloudevents/spec/blob/v1.0.2/cloudevents/formats/json-format.md),
structured mode, with media type `application/cloudevents+json`. Receivers can use any CloudEvents
SDK.

```json
{
  "specversion": "1.0",
  "id": "01933b1e-7c2a-7f4e-9d1b-6a2f0c9e8b11",
  "source": "https://quader.example.com",
  "type": "quader.package.published",
  "subject": "web/npm-local/@acme/ui@2.4.0",
  "time": "2026-10-28T11:58:02.417Z",
  "datacontenttype": "application/json",
  "dataschema": "https://quader.example.com/api/v1/webhooks/event-types/package.published/schema",
  "quadersubscription": "gitlab-trigger-npm",
  "quaderreplica": "quader-worker-7d4b9c6f8-q8n2m",
  "quadertest": false,
  "data": {
    "repository": {"project": "web", "key": "npm-local", "format": "npm", "class": "local"},
    "package": {"name": "@acme/ui", "version": "2.4.0"},
    "files": [{"path": "@acme/ui/-/ui-2.4.0.tgz", "sha256": "9b74c9897bac770ffc029102a200c5de…", "size": 48213}],
    "actor": {
      "type": "ci",
      "id": "5f0e…",
      "name": "ci:gitlab-internal/acme-publish",
      "tokenAuthenticated": true,
      "authMethod": "bearer",
      "ci": {"issuer": "https://gitlab.example.com", "project_path": "acme/ui", "ref": "main", "pipeline_id": "184467", "job_id": "9921034"}
    }
  }
}
```

- **One envelope for every domain.** Every event type of every domain is delivered in this
  envelope, with `source` set. This includes the domains that later features add (curation,
  scanning, lifecycle and so on). No domain is delivered as a bare data object, and no domain
  omits `source`.
- **Standard attributes.**
  - `source` is `server.base_url`.
  - `type` is `quader.` followed by the registry name. The prefix is fixed from the first release
    that ships webhooks (Q-OPS-5).
  - `subject` is `<projectKey>/<repoKey>/<path or package@version>`.
- **Extension attributes** (lower-case, as CloudEvents requires):
  - `quadersubscription`: the matching subscription;
  - `quaderreplica`: the replica that committed the change, not the `worker` that delivers it;
  - `quadertest`: `true` only for test deliveries (R-OPS-043).
- **Actor.** `data.actor` names who caused the event: principal type, ID, name, whether a token
  was used, and the authentication method. For CI principals it adds the issuer and selected,
  non-secret claims of the exchanged ID token (INV-10). E-mail addresses and token IDs are not
  included.

**Acceptance criteria:**

- A standard-handler delivery parses with the CloudEvents Go SDK
  (`github.com/cloudevents/sdk-go/v2`) without errors.
- Its `data` validates against the schema at `dataschema`.

### R-OPS-037 · Webhook event types and discovery
Priority: **P1** · Covers: EVT-004, EVT-005, EVT-006, EVT-007, EVT-017

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

Subscriptions may select these types. Event types are always listed explicitly: there is no "all
types" wildcard, so high-volume types such as `artifact.cached` are only delivered when someone
selects them.

| Type | Fires when | Filter subject | `data` beyond repository and actor | Available |
|---|---|---|---|---|
| `package.published` | A package version is accepted (npm publish, NuGet push, Ansible Galaxy publish, an OCI tag, a Debian package file); one event per version | package name | `package{name,version}`, `files[{path,sha256,size}]` | P1 |
| `package.deleted` | A version is deleted or unpublished | package name | `package{name,version}` | P1 |
| `package.metadata_changed` | Deprecate or undeprecate, unlist or relist, yank or unyank, dist-tag set or removed | package name | `package{name,version}`, `change{kind,…}` (`deprecated`, `undeprecated`, `unlisted`, `relisted`, `yanked`, `unyanked`, `tag_set`, `tag_removed`) | P1 |
| `artifact.deployed` | A file is stored in a local repository by any upload path; one event per file | path | `path`, `name`, `sha256`, `size`, `overwritten` | P1 |
| `artifact.deleted` | A file is removed, or goes to the trash can | path | `path`, `name`, `sha256`, `size`; `trashed` and `operationId` for a file that went to the trash can ([storage.md](storage.md) Q-STOR-748) | P1; `trashed` with the trash can |
| `artifact.restored`, `artifact.purged` | A file comes back from the trash can, or a person removes it from there for good | path | `path`, `name`, `sha256`, `size`, `operationId` | with the trash can |
| `artifact.cached` | A remote repository stores a file fetched from its upstream | path | `path`, `name`, `sha256`, `size`, `upstreamUrl` (without credentials) | P1 |
| `artifact.copied`, `artifact.moved` | A file is copied or moved (ART-032, ART-033) | source path | `source{repository,path}`, `target{repository,path}`, `sha256`, `size` | built |
| `artifact.properties_changed` | Properties are set or removed (ART-021 to ART-025); one per request ([storage.md](storage.md) Q-STOR-623) | path | `path`, `recursive`, `items`, `set{key:[values]}`, `removed[keys]` | built |
| `container.tag_pushed`, `container.tag_deleted` | A Docker or OCI tag is created or deleted | image name | `image`, `tag`, `digest`, `mediaType`, `platforms[{os,architecture,variant}]` | with Docker and OCI |
| `build.uploaded`, `build.deleted`, `build.promoted` | Build information is stored, deleted or promoted | build name | `build{name,number,startedAt}`, promotion target | with build information |

- **Move and copy match the source.** Moved and copied files are matched against the source
  repository and path.
- **Location fields.** `source` and `target` are objects that hold the repository's qualified name
  `<projectKey>/<repoKey>` and the path inside that repository, for example
  `{"repository": "web/npm-local", "path": "@acme/ui/-/ui-2.4.0.tgz"}`. They are never one joined
  string.
- **Folders.** Deleting, moving or copying a folder emits one event per file it contains. There is
  no folder-level event. One npm publish emits one `package.published` and one
  `artifact.deployed`.
- **Discovery.** `GET /api/v1/webhooks/event-types` (requires `webhooks.read`) lists the domains, the
  types available in this installation, the filter shape per domain, and a schema link per type.
  `GET /api/v1/webhooks/event-types/{type}/schema` returns the JSON Schema of `data` and is public,
  because receivers need it.

```json
{
  "domains": [
    {
      "domain": "package",
      "filter": "repository",
      "types": [
        {"type": "package.published", "cloudEventsType": "quader.package.published", "schema": "/api/v1/webhooks/event-types/package.published/schema"}
      ]
    }
  ]
}
```

**Acceptance criteria:**

- `npm publish` emits exactly one `package.published` and one `artifact.deployed`.
- `npm dist-tag add @acme/ui@2.4.0 beta` emits one `package.metadata_changed` with `change.kind` =
  `tag_set`.
- `dotnet nuget delete Acme.Lib 1.0.0 --source … --api-key …` on a repository configured to unlist
  emits `package.metadata_changed` with `unlisted`.
- The discovery list contains no type of a format or feature that is not installed.

### R-OPS-038 · Webhook subscriptions and filters
Priority: **P1** · Covers: EVT-018, EVT-019, EVT-020, API-148, API-149, API-150, API-151, API-152, API-153

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

A subscription binds one domain, one or more event types of that domain, a filter and exactly one
handler.

```json
{
  "key": "gitlab-trigger-npm",
  "description": "Start the integration pipeline for new @acme packages",
  "enabled": true,
  "domain": "package",
  "eventTypes": ["package.published"],
  "filter": {
    "repositories": ["web/npm-local"],
    "anyLocal": false,
    "anyRemote": false,
    "include": ["@acme/*"],
    "exclude": ["@acme/internal-*"]
  },
  "handler": {"kind": "templated", "…": "R-OPS-041"},
  "recordSuccessfulDeliveries": false,
  "owner": {"type": "user", "id": "5f0e…", "name": "alice"},
  "state": "active"
}
```

- **Key.** Matches `^[a-z][a-z0-9_-]{1,99}$`, is unique, and is fixed after creation.
- **Reserved keys.** `test`, `deliveries` and `event-types` are reserved names of the collection
  ([api-and-ui.md](api-and-ui.md) R-API-004, Q-API-7), because `/api/v1/webhooks/test`,
  `/api/v1/webhooks/deliveries` and `/api/v1/webhooks/event-types` sit in the `{key}` position. A
  create with one of them, through the API or a configuration document (R-OPS-029), is rejected
  with `422` `reserved_name`. The key schema in the OpenAPI document lists them as
  `x-quader-reserved-names`, so R-API-004's CI check covers any literal sibling added later.
- **`enabled`** MUST be present on create, because subscriptions have no implicit default.
- **Filter.**
  - Repository selection is the union of `repositories`, qualified names `<projectKey>/<repoKey>`, and the
    `anyLocal` / `anyRemote` switches over every project. The switches include repositories created later. An empty selection is invalid.
  - `include` and `exclude` match the event's filter subject (R-OPS-037): a path for `artifact.*`,
    a package name for `package.*`, an image name for `container.*`. They use the pattern syntax of
    [authorization.md](authorization.md), so permission policies and webhooks read patterns the
    same way.
  - An empty `include` means every subject. `exclude` wins over `include`.
  - The build domain's filter is `{"builds": [...], "anyBuild": false, "include": [...], "exclude": [...]}`.
- **Owner and state.**
  - `owner` is the principal that created the subscription. Only a system administrator can
    reassign it.
  - `state` is `active`, `suspended` (R-OPS-039) or `disabled_by_receiver` (R-OPS-042). It is
    independent of `enabled`. An administrator returns a subscription to `active` with
    `POST /api/v1/webhooks/{key}/reactivate`.

API (permissions per R-OPS-039; secret handling per R-OPS-040 and R-OPS-041):

| Method and path | Response |
|---|---|
| `GET /api/v1/webhooks` | `200` subscriptions the caller may read, without secret values |
| `POST /api/v1/webhooks` | `201` stored subscription (with a generated signing secret, once); `400`/`422` invalid; `409` key exists |
| `GET /api/v1/webhooks/{key}` | `200` with `ETag: "<revision>"`; `404` |
| `PUT /api/v1/webhooks/{key}` | Full replacement of everything except `key` and `owner`; `If-Match` required ([api-and-ui.md](api-and-ui.md) R-API-012, Q-API-2; `If-Match: *` for a deliberate blind write); `200` with the new `ETag`; `404`; `412` `precondition_failed` on a revision mismatch; `428` `precondition_required` without `If-Match` |
| `DELETE /api/v1/webhooks/{key}` | `204`; pending deliveries are abandoned; `If-Match` optional |
| `POST /api/v1/webhooks/{key}/reactivate` | `200`; system administrator |

```sql
CREATE TABLE webhook_subscription (
  key              text        PRIMARY KEY CHECK (key ~ '^[a-z][a-z0-9_-]{1,99}$'),
  description      text        NOT NULL DEFAULT '',
  enabled          boolean     NOT NULL,
  domain           text        NOT NULL,
  event_types      text[]      NOT NULL CHECK (cardinality(event_types) > 0),
  filter           jsonb       NOT NULL,
  handler_kind     text        NOT NULL CHECK (handler_kind IN ('standard','templated')),
  handler          jsonb       NOT NULL,      -- url or url secret name, method, headers, template, proxy key; never secret values
  record_success   boolean     NOT NULL DEFAULT false,
  owner_id         uuid        NOT NULL,
  state            text        NOT NULL DEFAULT 'active' CHECK (state IN ('active','suspended','disabled_by_receiver')),
  revision         bigint      NOT NULL DEFAULT 1,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_at       timestamptz NOT NULL DEFAULT now()
);
```

Subscriptions can also be declared in configuration documents (`spec.webhooks`, R-OPS-029), with
secrets given as `secretRef`.

**Acceptance criteria:**

- A subscription with `anyLocal: true` receives `artifact.deployed` from a local repository created
  after it.
- `exclude: ["@acme/internal-*"]` suppresses `@acme/internal-tools`.
- A `POST` without `enabled` returns `422`.
- A `POST /api/v1/webhooks` with key `deliveries`, `test` or `event-types` returns `422` with code
  `reserved_name`.
- A `PUT /api/v1/webhooks/gitlab-trigger-npm` without `If-Match` returns `428` and changes
  nothing; with the `ETag` of a preceding `GET` it returns `200`, and a second `PUT` with the same
  tag returns `412`. Single-secret writes (`PUT …/secrets/{name}`, R-OPS-041) need no `If-Match`:
  they are write-only slots, exempt under R-API-012.

### R-OPS-039 · Webhook authorization
Priority: **P1** · Covers: EVT-030, ADMAPI-027

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

Event data reveals repository paths and package names. A subscription must therefore never become a
way to observe content its owner cannot read.

| Principal | May |
|---|---|
| System administrator | Everything, including `anyLocal`, `anyRemote` and reassigning owners |
| `webhooks.manage` (delegated system permission, IAM-007, [authorization.md](authorization.md)) | Create, update, delete and test subscriptions it owns. Every repository named in `repositories` must be one on which it holds `read`. `anyLocal` and `anyRemote` are refused (`403`) |
| `webhooks.read` | List and read every subscription and the delivery log, without secret values |
| Token with a webhook scope ([identity-and-authentication.md](identity-and-authentication.md), TOK-014) | As its principal, narrowed by the scope (INV-9) |

**The owner's permissions bound delivery.** At dispatch, an event is delivered only when the
subscription's owner currently holds `read` on the event's repository and on the event's path or
package (INV-9 evaluation, cached). Administrator owners always pass.

**Suspension.** When the owner is disabled or deleted, the subscription moves to `suspended`:
deliveries stop, and `webhook.suspended` is written. An administrator reassigns the owner and
reactivates it.

Changing a permission policy needs no webhook update: the next dispatch evaluates the owner again.

**Acceptance criteria:**

- A user with `webhooks.manage` and `read` on `npm-local` only gets `403` for a subscription
  naming `npm-secret`.
- After that user's `read` on `npm-local` is removed by a policy change, their existing
  subscription stops receiving `npm-local` events within the authorization cache period.
- Disabling the user suspends the subscription.

### R-OPS-040 · Request signing
Priority: **P1** · Covers: EVT-023, EVT-024

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

The **standard handler** POSTs the envelope unchanged:

```json
"handler": {
  "kind": "standard",
  "url": "https://hooks.example.com/quader",
  "proxy": null,
  "headers": [{"name": "X-Team", "value": "platform"}],
  "signing": {"enabled": true}
}
```

**Signing** follows the [Standard Webhooks](https://www.standardwebhooks.com/) specification for
both handler kinds, so receivers can use its reference libraries.

- **Headers.** Every signed attempt carries `webhook-id` (the event ID, the same on every attempt),
  `webhook-timestamp` (Unix seconds of this attempt) and `webhook-signature`.
- **Signature value.** `v1,` followed by the base64 HMAC-SHA-256 ([RFC 2104](https://www.rfc-editor.org/rfc/rfc2104))
  of `<webhook-id>.<webhook-timestamp>.<raw body bytes>`.
- **Byte-exact body.** The body is signed exactly as sent and never re-serialised after signing.
- **Replay.** The timestamp lets receivers reject replays. Five minutes of tolerance is the
  recommended receiver setting.
- **Secret format.** A signing secret is 32 random bytes, base64-encoded, prefixed `whsec_`.
- **Creation.** On create with `signing.enabled` and no supplied secret, Quader generates one and
  returns it once, in the `201` response (`"signingSecret": "whsec_…"`). Later reads show only
  `{"signing": {"enabled": true, "secretSet": true, "rotatedAt": "…"}}`.
- **Rotation.** `POST /api/v1/webhooks/{key}/signing-secret/rotate` returns a new secret once. For
  `webhooks.signing_rotation_overlap`, deliveries carry two signatures separated by a space (new
  and old), so receivers can switch without downtime.

Unlike the catalog's unsigned mode, Quader never sends a shared secret in a header by itself. A
receiver that needs a static token gets it through a templated header from a handler secret
(R-OPS-041).

**Headers Quader always sets:**

- `Content-Type: application/cloudevents+json; charset=utf-8` (standard handler);
- `User-Agent: quader-webhooks/<version>`;
- the three signature headers when signing is on.

**Reserved headers.** Custom headers cannot set `Host`, `Content-Length`, `Transfer-Encoding`,
`Connection`, `traceparent` or any `webhook-*` header (`422`).

**Acceptance criteria:**

- A receiver built on the Standard Webhooks reference library verifies a delivery, and rejects it
  after one byte of the body is changed.
- After a rotation, a receiver that still holds the old secret keeps verifying during the overlap.
- A `GET` of the subscription never contains `whsec_`.

### R-OPS-041 · Templated requests and handler secrets
Priority: **P1** · Covers: EVT-025, EVT-026, EVT-027, EVT-035

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

The **templated handler** shapes method, headers and body for a receiver's own API.

```json
"handler": {
  "kind": "templated",
  "url": "https://gitlab.example.com/api/v4/projects/42/trigger/pipeline",
  "method": "POST",
  "proxy": null,
  "headers": [{"name": "Content-Type", "value": "application/x-www-form-urlencoded"}],
  "template": "token={{ .secrets.trigger_token | urlquery }}&ref=main&variables[PACKAGE]={{ .data.package.name | urlquery }}&variables[VERSION]={{ .data.package.version | urlquery }}",
  "secrets": [{"name": "trigger_token", "value": "glptt-…"}],
  "signing": {"enabled": false}
}
```

**Template language** (Q-OPS-11). Go [`text/template`](https://pkg.go.dev/text/template),
executed with `missingkey=error`, restricted so that one render does a bounded amount of work.

- **Root fields.**
  - `.event`: the whole envelope (R-OPS-036);
  - `.data`: shortcut to `.event.data`;
  - `.actor`: shortcut to `.event.data.actor`;
  - `.secrets.<name>`: the handler secrets.
- **Template data.** The envelope is passed as decoded JSON, with numbers as
  [`json.Number`](https://pkg.go.dev/encoding/json#Number). Sizes therefore print exactly
  (`1073741824`, not `1.073741824e+09`), and no data value is an integer that a `range` could
  count up to. Every field that the type's data schema declares is present, `null` where it does
  not apply, so `missingkey=error` fires only for names outside the schema.
- **Allowed actions.**
  - text and `{{ pipeline }}` output, comments;
  - `if`, `else`, `else if`, `with`;
  - variables (`{{ $f := index .data.files 0 }}`);
  - `range` over a field path of the data, for example `{{ range .data.files }}`, with `break` and
    `continue`.
- **Rejected when the template is stored (`422`).**
  - `define`, `template` and `block`, so templates cannot recurse;
  - a `range` inside another `range`;
  - more than 16 `range` actions in one template;
  - a `range` whose pipeline is not a field path rooted at `.` or `$`, which refuses literals
    (`{{ range 1000000000 }}`), function results and user variables;
  - the `call` function.
- **Functions.** The `text/template` built-ins except `call` (`and`, `or`, `not`, `eq`, `ne`, `lt`,
  `le`, `gt`, `ge`, `len`, `index`, `slice`, `print`, `printf`, `println`, `urlquery`, `html`,
  `js`), plus the functions below.
  - **Number-aware comparisons.** `eq`, `ne`, `lt`, `le`, `gt` and `ge` are replaced (the
    template's function map overrides built-ins) by versions that compare two numbers numerically,
    whether each is a `json.Number` from the data or a numeric literal. The built-ins would compare
    two `json.Number` values as strings (`9` greater than `10`) and refuse a number against a
    literal. Comparing a number with a string is a render error.
  - `json`: encodes any value as JSON, including correct string escaping;
  - `yaml`;
  - `base64`;
  - `default`: `{{ .data.package | default "none" }}` returns the fallback for a `null` or empty
    value.

  No function reads files, the environment, the clock or the network. Template authors use `json`
  for values placed in JSON bodies. An unescaped scalar inside a JSON string is the author's error,
  and the test delivery shows it.
- **Bounded work.** Arrays in event data hold at most 1,000 items (R-OPS-014), loops cannot nest,
  and a template holds at most 16 of them, so one render runs at most 16,000 loop iterations. One
  `printf` produces at most about 10 MB, because Go's `fmt` refuses larger widths. Rendering stops
  with a render error at the first write past the body limit below.
- **Missing values.** A name outside the schema is a render error. Validation on save finds it
  against the sample event. At delivery it fails the attempt without a retry (R-OPS-042). A field
  that is `null` renders as `<no value>` when printed directly, which is `text/template`'s own
  output; templates print such fields through `default` or `json`.
- **Limits.**
  - template source ≤ 64 KiB;
  - rendered body ≤ 1 MiB;
  - header values are templates too: they are rendered with the same data, under the same
    restrictions, and their `range` actions count toward the 16.
  - The target URL is not templated. A URL that is itself a secret (incoming-webhook URLs of chat
    tools) is given as `"urlSecret": "<name>"` instead of `url`.
- **Methods.** `POST` (default), `PUT`, `PATCH`, `GET`, `DELETE`.
- **Validation on save.** A template that references an unknown secret is rejected. So is one that
  fails to render against the sample event of each subscribed type.

**Handler secrets.**

- **Names** match `^[A-Za-z_][A-Za-z0-9_]{0,63}$`. A handler holds at most 20 secrets, each up to
  8 KiB.
- **Encryption.** Values are encrypted at rest with the stored-secret key (IAM-045,
  [architecture.md](architecture.md)).
- **Write-only.** Reads return `{"name": "…", "set": true, "updatedAt": "…"}`, never the value.
- **On `PUT` of the subscription**, the secret list is complete:
  - an entry with `value` sets or rotates that secret;
  - an entry without `value` keeps the stored one;
  - a secret missing from the list is removed;
  - an empty string is rejected (`422`), so nothing is wiped by accident.
- **Single-secret operations.** `PUT /api/v1/webhooks/{key}/secrets/{name}` with `{"value":"…"}`
  sets or rotates one secret (`204`). `DELETE` removes it, or answers `409` while the template,
  headers or `urlSecret` still reference it.
- **Audit:** `webhook.secret_rotated`.

```sql
CREATE TABLE webhook_secret (
  subscription_key     text        NOT NULL REFERENCES webhook_subscription (key) ON DELETE CASCADE,
  name                 text        NOT NULL,     -- '_signing' holds the signing secret
  ciphertext           bytea       NOT NULL,
  previous_ciphertext  bytea,                    -- signing rotation overlap only
  previous_expires_at  timestamptz,
  updated_at           timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (subscription_key, name)
);
```

**Recipes (acceptance criteria).** The UI and documentation ship these as templates.

- **GitLab pipeline trigger**
  ([pipeline trigger tokens](https://docs.gitlab.com/ci/triggers/)). The handler above starts a
  pipeline on `main` with `PACKAGE` and `VERSION` set after `npm publish` of `@acme/ui`.
- **GitHub Actions** through
  [`repository_dispatch`](https://docs.github.com/en/rest/repos/repos#create-a-repository-dispatch-event).
  `POST https://api.github.com/repos/acme/deploy/dispatches` with headers
  `Accept: application/vnd.github+json` and `Authorization: Bearer {{ .secrets.gh_token }}`, and the
  body `{"event_type":"quader-package","client_payload":{"package":{{ json .data.package }}}}`,
  starts a workflow that declares `on: repository_dispatch`.
- **Chat incoming webhook.** With `urlSecret`, a Slack-compatible incoming-webhook URL receives
  `{"text": {{ printf "%s published %s" .actor.name .event.subject | json }}}`.

**Further acceptance criteria:**

- Storing a template with `{{ range 1000000000 }}{{ end }}`, with a `range` nested in another, or
  with `{{ define "x" }}` is refused with `422`, and the error names the construct.
- `{{ range .data.files }}{{ .path }} {{ .size }};{{ end }}` renders
  `@acme/ui/-/ui-2.4.0.tgz 48213;` for the `package.published` event shown in R-OPS-036.
- A template that references `.data.pakage` is refused on save, because the sample event has no
  such field.
- For a file of size `9` and a literal `10`, `{{ if lt (index .data.files 0).size 10 }}small{{ end }}`
  renders `small`, and `{{ if gt .data.package.name 1 }}{{ end }}` fails with a render error.
- A template with 17 `range` actions is refused with `422`.

### R-OPS-042 · Delivery, retries and outbound protection
Priority: **P1** · Covers: EVT-001, EVT-028, EVT-029

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

**Jobs.** Each `webhook_delivery` row is executed by a job of kind `webhook.deliver` on the queue
`delivery` of the job framework ([architecture.md](architecture.md) R-ARCH-016), so only `worker`
replicas send deliveries; the test delivery of R-OPS-043 is the one request a `web` replica sends
to a receiver. A retry reschedules the same job with a later `run_at`.

**One attempt:**

1. Load the subscription, its secrets and the event.
2. Render (R-OPS-041) and sign (R-OPS-040).
3. Resolve and check the target address (below).
4. Send with `webhooks.timeout` as the whole-request limit. Redirects are not followed: a `3xx` is
   a failure.
5. Read at most `webhooks.delivery_log.max_body_bytes` of the response.
6. Record the attempt (R-OPS-044).

**Outcomes:**

| Result | Next step |
|---|---|
| `2xx` | `succeeded` |
| Transport error, timeout, `408`, `425`, `429`, `5xx` | `retrying`. The backoff is `min(max_backoff, initial_backoff × 3^(attempt−1))` with ±20 % jitter. A `Retry-After` on `429`/`503` raises it, up to `max_backoff` ([RFC 9110 §10.2.3](https://www.rfc-editor.org/rfc/rfc9110#section-10.2.3)) |
| `410 Gone` | `failed`, and the subscription becomes `disabled_by_receiver` (`webhook.disabled_by_receiver`) |
| Other `4xx`, `3xx`, render error, blocked address | `failed`, no retry |
| `max_attempts` reached, or the event is older than `max_delivery_age` | `abandoned` |

With the defaults, attempts are spread over roughly 21 h.

**Concurrency.** Each `worker` replica runs at most `jobs.workers.delivery` deliveries
([architecture.md](architecture.md) R-ARCH-016); delivery throughput grows with the `worker`
replica count. Each subscription has at most `webhooks.max_in_flight_per_subscription` deliveries
in flight across all replicas (Q-OPS-19). A count inside the claim query alone would not hold it:
under `READ COMMITTED`, two workers claiming at the same moment do not see each other's
uncommitted claims, and both take the last slot. The claim of a `webhook.deliver` job therefore
runs, in one short transaction on the main pool:

1. `SELECT … FROM webhook_subscription WHERE key = $1 FOR UPDATE SKIP LOCKED`. A subscription whose
   row another worker holds is skipped in this round and offered again in the next.
2. Count the subscription's `webhook_delivery` rows in state `in_flight` whose job is still
   `running`. This statement starts after the row lock is granted, so it sees every claim
   committed before it.
3. Below the limit, claim the job (R-ARCH-016) and set its delivery to `in_flight`; at the limit,
   leave the job queued.

The row lock serialises the claims of one subscription across every replica, so the limit holds
whatever the replica count. It works through a transaction-mode pooler and needs no Valkey. A
delivery of a lost worker stops counting when the reaper returns its job to `queued`
(R-ARCH-016). A slow receiver therefore delays only its own subscription.

**Drains.** An attempt in flight when its `worker` receives `SIGTERM` finishes within
`webhooks.timeout`, far inside the `worker` grace period ([ha-and-helm.md](ha-and-helm.md)
R-HA-011), and is recorded normally. A delivery job not yet started is released to another
`worker` without counting an attempt (R-ARCH-016). If a `worker` dies between the receiver's answer
and the record, the job is retried and the receiver sees the same `webhook-id` again, which
at-least-once delivery allows (R-OPS-035).

**Outbound address protection** (server-side request forgery):

- **Blocked ranges.** The target's addresses are checked inside the dialer's `Control` hook, on
  every connection, so a DNS answer that changes between validation and connection (DNS
  rebinding) is caught. These ranges are refused unless they lie in
  `webhooks.allowed_private_cidrs`:
  - loopback;
  - unspecified;
  - private ([RFC 1918](https://www.rfc-editor.org/rfc/rfc1918));
  - shared address space (100.64.0.0/10);
  - link-local, including the 169.254.169.254 cloud metadata endpoints;
  - unique-local IPv6 (fc00::/7) and link-local IPv6 (fe80::/10);
  - multicast and broadcast;
  - IPv4-mapped IPv6 forms of all of these.

  The ranges follow the IANA
  [IPv4](https://www.iana.org/assignments/iana-ipv4-special-registry/) and
  [IPv6](https://www.iana.org/assignments/iana-ipv6-special-registry/) special-purpose registries.
- **Blanket override.** `webhooks.allow_private_targets: true` lifts the check entirely. It is
  discouraged, and it logs a warning at startup.
- **HTTPS.** `webhooks.require_https: true` refuses `http` targets.
- **TLS.** Certificates are always verified, against the system roots plus `webhooks.ca_file`.
  There is no per-subscription switch to skip verification.
- **Checks on save.** URL syntax, scheme, and the current resolution are checked when a
  subscription is stored. A blocked target is refused with `422`.
- **Outbound proxy.** A handler MAY name an outbound proxy defined in
  [repositories-and-proxy.md](repositories-and-proxy.md) (`"proxy": "<proxy key>"`). Through a
  proxy, Quader checks the target name's resolution itself before sending, but the proxy connects
  on its own (H-40).

**Read-only mode.** Deliveries continue in read-only mode (R-OPS-024).

```yaml
webhooks:
  enabled: true                         # default (proposed)
  # per-replica concurrency is jobs.workers.delivery (architecture.md R-ARCH-016); webhooks.workers no longer exists
  timeout: 10s                          # default (proposed)
  max_attempts: 10                      # default (proposed)
  initial_backoff: 30s                  # default (proposed)
  max_backoff: 6h                       # default (proposed)
  max_delivery_age: 72h                 # default (proposed)
  max_in_flight_per_subscription: 4     # default (proposed)
  require_https: true                   # default (proposed)
  allow_private_targets: false          # default (proposed)
  allowed_private_cidrs: []             # default (proposed); example ["10.20.30.0/24"]
  ca_file: ""                           # example /etc/quader/tls/internal-ca.pem
  signing_rotation_overlap: 24h         # default (proposed)
  outbox_retention_days: 7              # default (proposed)
```

**Acceptance criteria:**

- A subscription to `https://127.0.0.1/` or `https://169.254.169.254/` is refused with `422`.
- A name that resolves to a public address at save time and to `10.0.0.5` at delivery time fails
  the attempt with a blocked-address error.
- A receiver answering `503` with `Retry-After: 120` is retried no earlier than 120 s later.
- A receiver answering `410` disables the subscription after one attempt.
- A receiver that hangs for 60 s fails the attempt after 10 s, and other subscriptions' deliveries
  are not delayed.
- With two `worker` replicas and `max_in_flight_per_subscription: 4`, a receiver that holds every
  request open never sees more than four concurrent requests.
- A `worker` replica is deleted while it delivers to a receiver that answers after 3 s: the attempt
  is recorded as `succeeded`, and no job of kind `webhook.deliver` counts an attempt for the
  shutdown.

### R-OPS-043 · Test delivery
Priority: **P1** · Covers: EVT-031, API-154

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

| Method and path | Request | Permission |
|---|---|---|
| `POST /api/v1/webhooks/{key}/test` | optional `{"eventType":"package.published"}` | owner with `webhooks.manage`, or system administrator |
| `POST /api/v1/webhooks/test` | a full, unsaved subscription definition (secrets inline), plus optional `eventType` | `webhooks.manage` within R-OPS-039 limits |

**The test event.** Quader builds a synthetic event of the given type (default: the first
subscribed type) from the type's sample data, with `quadertest: true`. It renders, signs and sends
the event once, with the same address checks and timeout as a real delivery and without retries.

**The response** is `200`, whatever the receiver answered:

```json
{
  "success": false,
  "durationMs": 132,
  "request": {"method": "POST", "url": "https://gitlab.example.com/api/v4/projects/42/trigger/pipeline", "headers": {"Content-Type": "application/x-www-form-urlencoded"}, "body": "token=«redacted:trigger_token»&ref=main&…"},
  "response": {"status": 404, "headers": {"Content-Type": "application/json"}, "body": "{\"message\":\"404 Not Found\"}"},
  "error": "unexpected status 404"
}
```

**Other rules.**

- A render error yields `success: false` with the error and no request.
- Tests are recorded in the delivery log with `test: true` and written as `webhook.tested`.
- Each principal may run 10 tests per minute across the installation; beyond that the call returns
  `429` with `Retry-After`. The limit is the cluster-scoped limiter `webhook_test` of
  [architecture.md](architecture.md) R-ARCH-034, keyed by principal ID, so it does not grow with the
  number of `web` replicas; while Valkey is unavailable it falls back to per-replica shares.

**Acceptance criteria:**

- Testing the GitLab recipe against a project with a valid trigger token returns
  `"success": true`, and a pipeline appears.
- The recorded request shows `«redacted:trigger_token»` instead of the token.

### R-OPS-044 · Delivery log
Priority: **P1** · Covers: EVT-032, EVT-033, API-155

Not built: webhooks are a global feature [kept for
later](../projektplan/decisions.md#2026-12-06--new-formats-from-thursday-the-global-features-first).

Delivery records live in PostgreSQL (INV-3). Valkey carries only the wake-up of the follow stream
below, so its loss delays the stream by one poll and loses nothing.

**Recording.**

- Failed and abandoned deliveries are always kept.
- Successful deliveries are kept only when the subscription has `recordSuccessfulDeliveries`.
  Otherwise the record is reduced to a *tombstone* when it succeeds (Q-OPS-20): state
  `succeeded`, `recorded = false`, request, response and attempt list cleared, change position
  advanced, so the follow stream below sends its final state. `webhook-retention` deletes
  tombstones after `webhooks.delivery_log.tombstone_retention`. Tombstones exist for the follow
  stream only: the list, detail, redeliver and status endpoints treat them as absent (`404` for
  the detail).
- One record per delivery. Retries update the record in place and append to its attempt list (at
  most the last 10 attempts).
- **Change position.** Because records change in place, every insert and every update of a
  record takes a new value of the sequence `webhook_delivery_change_seq` into `change_seq`. A
  `BEFORE INSERT OR UPDATE` trigger sets it, so no write path can forget it. The sequence is part
  of a backup (sequence values are restored, [backup-and-restore.md](backup-and-restore.md)
  R-BAK-001), so positions never repeat after a restore.

**Masking.** Before storage, every value of the subscription's secrets in the URL, headers and
body is replaced with `«redacted:<name>»`. So are its base64 and URL-encoded forms. The values of
`Authorization`, `Cookie` and signature headers are replaced entirely (R-OPS-013, H-42).

**Retention.** `webhook-retention` deletes:

- failed and abandoned records after `failed_retention_days`;
- successful records after `success_retention_days`;
- tombstones of unrecorded successes after `tombstone_retention`;
- the oldest records beyond `max_records_per_subscription`.

```sql
CREATE TABLE webhook_delivery (
  id                uuid        PRIMARY KEY,
  subscription_key  text        NOT NULL REFERENCES webhook_subscription (key) ON DELETE CASCADE,
  event_id          uuid        NOT NULL,
  event_type        text        NOT NULL,
  test              boolean     NOT NULL DEFAULT false,
  state             text        NOT NULL CHECK (state IN ('pending','in_flight','retrying','succeeded','failed','abandoned')),
  attempts          smallint    NOT NULL DEFAULT 0,
  next_attempt_at   timestamptz,
  job_id            uuid,       -- the webhook.deliver job (R-ARCH-016); the in-flight count of R-OPS-042 joins it
  recorded          boolean     NOT NULL DEFAULT true,  -- false: tombstone of an unrecorded success (Q-OPS-20)
  change_seq        bigint      NOT NULL,  -- nextval('webhook_delivery_change_seq') on every insert and update (trigger); the follow stream's position
  created_at        timestamptz NOT NULL DEFAULT now(),
  updated_at        timestamptz NOT NULL DEFAULT now(),  -- set by every write; bounds the follow stream's re-read window
  completed_at      timestamptz,
  last_status       smallint,
  last_error        text,
  request           jsonb,      -- last attempt: method, url, headers, body (masked, truncated)
  response          jsonb,      -- last attempt: status, headers, body (truncated)
  attempt_log       jsonb       NOT NULL DEFAULT '[]',  -- [{startedAt, durationMs, status, error}]
  UNIQUE (subscription_key, event_id, test)
);
CREATE INDEX webhook_delivery_sub_idx   ON webhook_delivery (subscription_key, created_at DESC);
CREATE INDEX webhook_delivery_state_idx ON webhook_delivery (state, next_attempt_at);
CREATE INDEX webhook_delivery_inflight_idx ON webhook_delivery (subscription_key) WHERE state = 'in_flight';
CREATE INDEX webhook_delivery_change_idx  ON webhook_delivery (change_seq);
CREATE INDEX webhook_delivery_updated_idx ON webhook_delivery (updated_at);
CREATE INDEX webhook_delivery_tombstone_idx ON webhook_delivery (updated_at) WHERE NOT recorded;
```

API (requires `webhooks.read`, or ownership of the subscription):

| Method and path | Parameters / response |
|---|---|
| `GET /api/v1/webhooks/deliveries` | `subscription`, `state`, `eventType`, `target` (host), `from`, `to`, `limit`, `cursor` → `200` summaries, newest first |
| `GET /api/v1/webhooks/deliveries?follow=true` | Same filters. `200 text/event-stream` ([Server-Sent Events](https://html.spec.whatwg.org/multipage/server-sent-events.html)): one `delivery` event per new or updated record, with a comment line every 15 s to keep the connection open. Details below |
| `GET /api/v1/webhooks/deliveries/{id}` | `200` full record with request, response, attempts and the event envelope |
| `POST /api/v1/webhooks/deliveries/{id}/redeliver` | `202`; resets a `failed` or `abandoned` record to `pending` and queues a new attempt series for the same event, with the attempt list continuing; `409` while the record is pending or in flight; requires the right to manage the subscription; writes `webhook.redelivered` |
| `GET /api/v1/webhooks/{key}/status` | `200 {"lastDelivery":{…},"pending":3,"failedLast24h":1}` |

**The follow stream** is one long request on a `web` replica, written for random distribution and
drains (INV-18), under the event-stream rules of [api-and-ui.md](api-and-ui.md) R-API-051:

- **Position and source.** The stream's order is `change_seq`, and its cursor is the highest
  `change_seq` it has sent. Each query reads, from PostgreSQL, the matching records with
  `change_seq` above the cursor, plus the matching records at or below it whose `updated_at` lies
  within `webhooks.delivery_log.follow_reread_window` before the query. The second part exists
  because a sequence value is drawn before commit: two transactions can commit out of sequence
  order, so a record can become visible after a higher position was already sent
  ([architecture.md](architecture.md) Q-ARCH-15, option (d)). Delivery records are written in
  short transactions that never span a receiver call ([architecture.md](architecture.md)
  R-ARCH-019), so the window covers every late commit and no committed change is skipped. The
  stream drops a record whose record ID and `change_seq` (its version) it has already sent on this
  connection, and sends records in `change_seq` order.
- **Events.** One `delivery` event per new version of a matching record. Its data carries the
  record's summary with `id` and `changeSeq`, so record and version identify it; its `id:` line
  carries the stream's cursor after this event (never lower than the previous one, also for a
  record that committed late), together with a prefix of `system_state.incarnation`, so a cursor
  from before a restore is recognised and the stream starts afresh instead of skipping.
- **Resumable on any replica.** A client that reconnects sends the last `id` back as
  `Last-Event-ID`, as `EventSource` does on its own, and any replica continues after that cursor,
  re-reading the window behind it. Nothing about the stream lives in the replica that served it.
  Versions of that window that the client already received can arrive again after a reconnect;
  a client drops them by `id` and `changeSeq`.
- **Polling, no held connection.** The stream queries PostgreSQL at least every
  `webhooks.delivery_log.follow_poll_interval`, which may not exceed 5 s (a larger value stops
  startup with an error that names the key), takes a main-pool connection for each query only and
  holds none between queries (R-ARCH-019), so open streams never add database connections.
- **Early wake-up only.** A `worker` that creates or updates a delivery record sends a signal on
  this page's signal area `deliveries` after commit ([architecture.md](architecture.md)
  R-ARCH-018), carrying the record IDs; streams on every `web` replica query at once. Signals are
  delivered at most once and absent while Valkey is unavailable, so the poll alone meets the
  stream's contract and the stream works without Valkey. The area is an early wake-up and nothing
  else; it is listed in the area table of [architecture.md](architecture.md) R-ARCH-018.
- **Bounded load.** A stream runs at most one query per second, however many wake-ups arrive, so
  a busy delivery queue cannot multiply into one query per signal and stream. Each `web` replica
  serves at most `webhooks.delivery_log.max_follow_streams` streams; one more answers `503` with
  `Retry-After: 5`, and the retry may reach another replica.
- **How a stream ends.** Once `health.shutdown_drain_delay` has passed at shutdown (R-OPS-001
  shutdown step 3, between steps 2 and 3 of [architecture.md](architecture.md) R-ARCH-024), and
  after `api.event_stream_max_age` ([api-and-ui.md](api-and-ui.md) R-API-051), the replica sends
  `retry: 1000` and ends the stream, so the client reconnects at once, to another replica after a
  drain, and streams spread onto replicas added since they opened.

```yaml
webhooks:
  delivery_log:
    failed_retention_days: 14           # default (proposed)
    success_retention_days: 3           # default (proposed)
    max_records_per_subscription: 10000 # default (proposed)
    max_body_bytes: 65536               # default (proposed)
    follow_poll_interval: 2s            # default (proposed); at most 5s; bound of the follow stream without Valkey
    follow_reread_window: 5s            # default (proposed); re-read behind the cursor for late commits
    max_follow_streams: 100             # default (proposed); open follow streams per web replica
    tombstone_retention: 15m            # default (proposed); must exceed api.event_stream_max_age plus follow_reread_window (Q-OPS-20)
```

**Acceptance criteria:**

- A failing receiver produces one record with an attempt list that grows per retry, and every
  attempt raises its `change_seq`.
- `curl -N -H "Authorization: Bearer $TOKEN" 'https://quader.example.com/api/v1/webhooks/deliveries?follow=true&subscription=gitlab-trigger-npm'`
  shows a `delivery` event within 2 s of a publish, and within
  `webhooks.delivery_log.follow_poll_interval` plus 2 s with Valkey stopped.
- A test hook holds one delivery-record transaction open for 2 s after it drew its `change_seq`,
  while later records commit and are sent. When it commits, the stream sends it within one poll.
- A follow stream cut by deleting its `web` pod and resumed with the last `id` as `Last-Event-ID`
  on another replica receives every version of every matching record at least once across both
  connections; versions it receives twice all lie within `follow_reread_window` before the cut.
- A subscription without `recordSuccessfulDeliveries` delivers one event successfully. The follow
  stream shows the record `succeeded`; `GET /api/v1/webhooks/deliveries/{id}` answers `404`; after
  `tombstone_retention` the row is gone.
- During a slow follow, `pg_stat_activity` shows no connection of the serving pod between queries.
- `redeliver` of an abandoned record produces another attempt with the same `webhook-id`, on the same record.

## Backup and restore

Quader's own backup (INV-19) belongs to [backup-and-restore.md](backup-and-restore.md): the
`backup` role's commands, the format in S3, consistency with garbage collection, restore into an
empty installation and the run visibility of R-BAK-014. [ha-and-helm.md](ha-and-helm.md) renders
the CronJob and the restore Job (R-HA-060) and owns the platform layer under it: point-in-time
recovery, bucket versioning and cross-site recovery (R-HA-023 to R-HA-026). This page adds the
following.

- **Observability of backups.** The backup's gauges, counters and alerts are in this page's
  catalog (R-OPS-008) and signal map (R-OPS-046); its audit events are in R-OPS-016; its runs are
  in system information (R-OPS-004) and in support bundles (R-OPS-027). The backup pod logs in the
  format of R-OPS-009 with `"role":"backup"`, and a run is one trace (R-OPS-018). It is not a
  maintenance task (R-OPS-019).
- **What a backup holds of this page.** A backup is one consistent PostgreSQL snapshot plus every
  blob it references, restorable on its own ([backup-and-restore.md](backup-and-restore.md)
  R-BAK-001). Everything this page stores lives in PostgreSQL. With the export classes of
  [backup-and-restore.md](backup-and-restore.md) R-BAK-004, `replica`, `support_bundle` and
  `support_bundle_part` are `transient`: a restored installation starts with an empty registry and
  no support bundles. Everything else of this page is `data` and is restored as of the snapshot:
  audit events, `system_state` (maintenance mode, banner, log-level override), configuration
  documents and ownership, webhook subscriptions and secrets (sealed), outbox, delivery log and the
  storage summary, which the next `storage-summary` run recomputes.
- **Valkey is not backed up** (INV-19). Nothing this page keeps in Valkey (signals, the follow
  stream's wake-up, rate-limit counters of R-OPS-043) is needed after a restore.
- **The stored-secret key.** Sealed values (webhook secrets, upstream credentials) can only be read
  with that key (IAM-045). A backup holds sealed values only; the key ring comes from the
  operator's escrow ([backup-and-restore.md](backup-and-restore.md) R-BAK-028).
- **Revocations after the snapshot.** The audit writer journals every flagged event in the
  transaction of its change (R-OPS-014, R-OPS-015), outside the database, and every restore
  replays that journal ([backup-and-restore.md](backup-and-restore.md) R-BAK-024), so a token
  revoked or a policy narrowed after the snapshot stays revoked or narrowed, an npm version
  unpublished after it stays withheld, and a NuGet version number used after it stays reserved.
  This is why the journal flag is MVP.
- **After a restore.** The restore creates the audit partitions its rows need through the owner's
  `audit_create_partitions()` (R-OPS-015), applies the migrations, verifies that every referenced
  blob was copied and finishes before any replica starts; while it runs, `system_state` holds
  `restore_in_progress` and the `schema` check keeps every replica unready (R-OPS-001,
  [backup-and-restore.md](backup-and-restore.md) R-BAK-021). Webhook events that were undispatched or in flight at the snapshot are delivered
  again, which at-least-once delivery allows (R-OPS-035); receivers deduplicate by `webhook-id`.
  An expired log-level override is ignored by its `expiresAt`, and a read-only mode stored in the
  snapshot is still on (R-OPS-024).
- **Configuration as code.** Documents kept in Git (R-OPS-029) and exports (R-OPS-032) are a
  logical backup of the database-held configuration that survives the loss of the database. The
  configuration file and Kubernetes Secrets are part of the Helm release.

## Handed over to other pages

MVP and P1 features of the catalog pages above that this page does not specify:

| Catalog ID | Feature | Owner |
|---|---|---|
| OPS-032, OPS-034, OPS-035, OPS-039 | Scheduled backups, system export and import as the backup format and restore, instance migration by restore; MVP by INV-19 | [backup-and-restore.md](backup-and-restore.md); this page carries their metrics and audit events (R-OPS-008, R-OPS-016) |
| OPS-033 | Component backup and disaster recovery | Split: [backup-and-restore.md](backup-and-restore.md) owns Quader's own backup and restore (R-BAK-001 to R-BAK-029); [ha-and-helm.md](ha-and-helm.md) owns point-in-time recovery, bucket versioning and cross-site disaster recovery (R-HA-023 to R-HA-026) and the chart side, the backup CronJob and the restore Job (R-HA-060) |
| OPS-057 | General repository-manager settings: global offline mode (RMT-031) to [repositories-and-proxy.md](repositories-and-proxy.md); trash can to [storage.md](storage.md); UI upload size limit and items per page to [api-and-ui.md](api-and-ui.md) | split as listed |
| OPS-062 | Container registry addressing method | The Docker/OCI format page (P1), with [ha-and-helm.md](ha-and-helm.md) for ingress routing |
| OPS-063 | Reverse proxy deployment rules | [ha-and-helm.md](ha-and-helm.md); this page contributes R-OPS-005 |
| OPS-066 | Storage quota | [storage.md](storage.md) |
| OPS-067 | Prune unreferenced data | [storage.md](storage.md) |
| OPS-072, OPS-073, OPS-074 | Upgrade policy, rolling upgrade, schema migrations | [ha-and-helm.md](ha-and-helm.md) (INV-3); this page contributes the `schema` readiness check and the replica list |
| OPS-076 | Signed release artifacts (container image and chart signatures) | Open: no signature is delivered (owner decision of 2026-10-29); the release delivers provenance and SBOM attestations, each released chart names its image by digest ([R-HA-047](ha-and-helm.md#r-ha-047--images-private-registries-air-gapped-installation-and-attestations)); see the release process in [docs/developer/](../developer/) |
| EVT-034 | Webhook management UI | [api-and-ui.md](api-and-ui.md), on top of R-OPS-037 to R-OPS-044 |
| EVT-070 | Machine-readable API description | [api-and-ui.md](api-and-ui.md) (INV-6) |
| RET-001 to RET-038 (MVP/P1) | Retention and cleanup policies, runs, reports | [storage.md](storage.md); runs appear in the job list (R-OPS-019), and policies can be declared in configuration documents (R-OPS-029) |
| HA-046, HA-047, HA-055 | Chart probes, termination, log and metrics integration | [ha-and-helm.md](ha-and-helm.md); it consumes R-OPS-001, R-OPS-006, R-OPS-009 and the signal map of R-OPS-046 |

## Deferred

<details>
<summary>Deferred catalog entries (28)</summary>

| Catalog ID | Priority | One line |
|---|---|---|
| OPS-010 | P2 | Administrative outbound connection test; remote repositories have their own test ([repositories-and-proxy.md](repositories-and-proxy.md)) |
| OPS-014 | Later | Federation metric families, with federation itself |
| OPS-015 | P2 | Metrics written to log files; not planned, Prometheus scraping covers it |
| OPS-021 | P2 | Front router access log; Quader has no internal router, and the ingress controller logs its own access |
| OPS-024 | P2 | Log rotation and archiving; not applicable, logs go to standard output |
| OPS-027, OPS-028 | P2 | Log viewer screen and live log API; the platform log stack and the support-bundle ring buffer cover the need |
| OPS-029, OPS-030 | P2 | Syslog and log analytics integrations; done by the platform's log shipper on standard output |
| OPS-036 to OPS-038 | P2 | Repository export and import, identity-service export ([backup-and-restore.md](backup-and-restore.md) Deferred); scheduled backups, system export and import and instance migration are MVP there (INV-19) |
| OPS-041, OPS-042 | P2 | Advanced runtime properties and a whole-configuration descriptor; the configuration file and configuration documents replace both |
| OPS-047, OPS-048, OPS-049 | P2 | Authentication-provider bootstrap file, identity-service configuration documents, OAuth application integrations |
| OPS-053, OPS-054, OPS-056 | P2 | Server name, custom logo, login notice; the date format is built as R-UI-250 and R-UI-251 of [api-and-ui.md](api-and-ui.md) |
| OPS-058, OPS-059 | P2 | Folder download limits, global replication blocking |
| OPS-061 | P2 | Reverse proxy configuration generator |
| OPS-064 | P2 | Load protection with per-activity throttling (`429`); cluster-wide rate limits per caller exist from the MVP ([architecture.md](architecture.md) R-ARCH-034) |
| OPS-069 | P2 | SHA-256 backfill; not needed, SHA-256 is computed at upload (INV-4) |
| OPS-071 | P2 | Maven index calculation, with the Maven format |
| OPS-075 | P2 | Migration tool from another repository manager |
| OPS-098 | P2 | Global read access to build information |
| EVT-008 | P2 | User lockout event; Quader has no passwords, so a `user.disabled` event type would be the equivalent |
| EVT-009 to EVT-016, EVT-021 | Later | Release-set, distribution, curation, scan-status and application-lifecycle events and their filters |
| EVT-022 | P2 | Project-scoped subscriptions managed by a project's Owner; subscriptions are instance-wide |
| EVT-036 | P2 | Chat and incident-tool recipes beyond the one in R-OPS-041 |
| EVT-038 to EVT-069 | Later | Synchronous server-side hooks and in-process extension scripts |
| EVT-071, EVT-072 | P2 | Typed configuration media types, API deprecation lifecycle ([api-and-ui.md](api-and-ui.md)) |
| EVT-073 to EVT-076 | P2/Later | GraphQL query layer |
| EVT-077 to EVT-079 | P2 | Tool server for AI assistants |
| EVT-080 | P2 | Client SDKs, generated from the OpenAPI document |
| OPS-016, OPS-068, OPS-077 to OPS-097, EVT-037, EVT-081 | Out of scope | Runtime management beans, embedded database, license-based feature gating, billing, subscriptions, license management and portal functions of a hosted service, chat and issue-tracker applications |

</details>

## Security notes

- **Operations listener.** It is unauthenticated by default, so its protection is network-level:
  the chart's NetworkPolicy admits only the kubelet probes and the Prometheus scraper (INV-13,
  [ha-and-helm.md](ha-and-helm.md)). Metrics carry repository keys and traffic volumes, and verbose
  readiness reveals dependency latency and whether Valkey is reachable, but no host, address or user
  name (R-OPS-001). `metrics.auth: static` adds a bearer check that keeps working during a database
  outage (H-41).
- **Revocation depends on the change log, never on Valkey.** Prompt token revocation (INV-8)
  relies on cross-replica invalidation. Every replica polls the PostgreSQL change log; a replica
  whose poll is stale fails `invalidation` and leaves the Service (R-OPS-001), and authorization
  reads the freshness directly where it must fail closed ([authorization.md](authorization.md)
  R-AUTHZ-028). A Valkey message only evicts early: a Valkey outage, a lost message or a forged one
  can neither delay a revocation beyond the poll bound nor suppress it
  ([architecture.md](architecture.md) R-ARCH-018, H-49).
- **Valkey state is not trusted for anything this page reports as fact.** Audit deduplication,
  the delivery log and the replica registry live in PostgreSQL (R-OPS-003, R-OPS-015, R-OPS-044);
  Valkey carries only wake-ups and counters whose loss costs performance (INV-3). An attacker with
  write access to Valkey can raise or lift the test-delivery limit of R-OPS-043 and produce extra
  wake-ups (H-49), not change an audit record or a delivery.
- **Addresses only behind `system.read`.** The Valkey primary address, the keyspace and the backup
  target's bucket and prefix appear only in system information, the replica registry and support
  bundles (R-OPS-003, R-OPS-004, R-OPS-027), never as metric labels and never on the
  unauthenticated operations listener.
- **Backup credentials stay out of the replicas.** Backup observability on `web` and `worker`
  replicas reads `backup_run` only; the target's credentials exist in backup and restore pods only
  ([backup-and-restore.md](backup-and-restore.md) R-BAK-015), so a compromised replica can see that
  backups run but cannot read or delete them.
- **Forwarded headers.** They are believed only from `server.trusted_proxies`. That rule governs
  URL generation (R-OPS-005) and client addresses in logs and audit (R-OPS-010, R-OPS-015). It grants
  no trace trust: the continuation of trace context is governed by `tracing.trusted_peers` alone
  (R-OPS-018). A too-wide `trusted_proxies` lets clients forge their audit address.
- **Audit integrity.** Every state change and its audit record are atomic (R-OPS-015). Access
  events can be dropped under overload, which the dropped counter makes visible. In two-role mode
  the runtime role can only insert and read audit rows, and retention is owner data, so a
  compromised replica cannot erase its traces. The records are still not tamper-evident against
  the schema owner or a superuser (H-39).
- **Configuration documents can name secrets only inside an allow-list.** Files in the domain folders of
  `secrets_dir`, each sent only to its domain. Without that limit, an administrator's document could copy the database password, or
  one partner's token, into a remote repository's credentials and send it to any host.
- **Webhooks:**
  - they are bounded by the owner's current read permission (R-OPS-039);
  - they refuse private and metadata addresses at connection time (R-OPS-042);
  - they never follow redirects;
  - they sign with a timestamp against replays (R-OPS-040);
  - they mask secrets in the delivery log (R-OPS-044).

  Event data such as package names is publisher-controlled. Templates must use `json` or
  `urlquery` to keep it from breaking the receiver's syntax (R-OPS-041). Templates cannot recurse,
  nest loops or count to a number of their choosing, so a stored template cannot tie up a worker
  (Q-OPS-11).
- **Raw downloads** are served with `nosniff`, a sandboxing CSP,
  `Cross-Origin-Resource-Policy: same-site` and `Content-Disposition: attachment` on every
  response, set by the core so no handler or content-type override can drop them. Uploaded HTML
  or SVG therefore never runs in the UI's origin (R-OPS-034, R-ARCH-007).
- **Support bundles** are administrator-only and audited. Their manifest is meant to be reviewed
  before sharing. They exclude identity data, tokens, audit events and package content
  (R-OPS-027).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-OPS-1 · Couple liveness to prolonged unreadiness?

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Never couple; liveness checks only that the HTTP server answers and the check loop runs | The previous default, without any coupling knob | Simple; no dependency outage can restart a replica | A deadlocked worker, scheduler or `LISTEN` loop leaves a replica alive but useless until a human notices |
| (b) Couple after a grace period for every check | Liveness fails once readiness has failed for a set time; the catalog's default (OPS-004), and the previous draft's opt-in knob `health.liveness_unready_grace` | Self-heals a replica that stays unready | A shared outage of PostgreSQL restarts every replica together; contradicts R-HA-008's MUST; restarts discard caches and add connection load at the worst moment |
| (c) Couple only for internal checks (`startup`, `notify`) after a grace period | A per-check coupling policy | Restarts a replica whose `LISTEN` session never recovers | `notify` also fails for shared causes (connection exhaustion, a transaction-mode pooler), so it still restarts all replicas together; per-check policy for little gain |
| (d) Never couple to check results; liveness is a watchdog over Quader's own loops | Each long-running loop records progress per iteration, failed iterations included; `/healthz` fails only when a loop has not finished an iteration within its bound, and the chart's liveness probe restarts the pod | Detects deadlocks and hung calls, the faults a restart actually repairs; a dependency outage only produces failed iterations, never a restart; the restart goes through Kubernetes, so the pod drains and the probe thresholds of R-HA-034 apply | Every call in a watched loop needs a deadline, which a test per loop has to enforce |
| (e) Same watchdog, but the process exits itself | A stalled loop makes Quader write a goroutine dump and call `os.Exit`; Kubernetes restarts the container | No dependence on probe settings; the evidence is written at the moment of the stall | An exit drops every in-flight request and upload at once, where a failed liveness probe still sends `SIGTERM` and lets the replica drain; operators can neither tune nor disable it through the chart's probe settings |

**Choice:** (d) — liveness never reads readiness or any check result, and fails only when one of Quader's own loops stops making progress; (e)'s goroutine dump is adopted, its self-exit is not.

**Rationale:** The deciding question is what a restart repairs. It repairs process-local faults (a deadlock, a goroutine blocked on a call without a deadline), and it never repairs a shared dependency. (b) and (c) infer a local fault from dependency symptoms, so during a shared outage they restart every replica at once, which R-HA-008 forbids. The previous opt-in knob put that failure one setting away, so it is removed rather than kept as an option. (a) is safe but blind to the stuck-loop case. (d) measures progress directly: a loop that keeps retrying an unreachable PostgreSQL is progressing, and the deadline rule turns a blackholed network into failed iterations rather than a hang. (e) detects the same faults but restarts without draining. Its one real advantage, evidence of the deadlock, is taken over: the watchdog logs a goroutine dump when it first reports a loop stuck. One trap of a watchdog is excluded explicitly: the claim loop counts as progressing while all workers are busy, otherwise one long garbage-collection job on the single maintenance worker would restart the replica. The extra cost is one timestamp per loop and the deadline test. The development agent would revisit this if production shows replicas stuck unready while every loop progresses; that symptom would get a targeted rule, not a generic coupling.

**Applied in the spec:** R-OPS-001: liveness rewritten as a watchdog over named loops, with the progress rule (busy workers count as progress), the deadline rule, the draining exemption, a goroutine dump in the log when a loop is first reported stuck, and a `stuck` list in the `503` body. `health.liveness_unready_grace` removed and `health.watchdog_timeout: 2m` added. Acceptance criteria: a 5-minute PostgreSQL block causes no restart; a blocked claim loop fails liveness and logs the dump; a job running for three watchdog periods on a single worker leaves liveness at `200`. The example file in R-OPS-028 follows. After the owner's constraints of 2026-10-28 the choice is unchanged: a Valkey outage is a shared dependency outage like a PostgreSQL one, so it never fails liveness either. R-OPS-001 now lists the watched loops per role, with the change-log poll, the Valkey subscriber and the lease check in place of the retired coordination session; option (c)'s `notify` check no longer exists (`invalidation` replaces it).

### Q-OPS-2 · Should object-storage reachability gate readiness?

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep INV-12 as written | An object-store failure makes replicas unready, softened by a failure threshold | Literal invariant; a replica that loses its own path to S3 leaves the Service | One bucket is shared, so an outage removes every replica. Logins, CI token exchange, metadata, deletes, the UI and the API go down with the blob traffic, including the screens operators diagnose with |
| (b) Never gate on object storage | Readiness reflects the process and PostgreSQL only | Everything that needs no blob keeps working | A release with a wrong bucket, endpoint, credential or CA becomes ready and replaces working pods |
| (c) Configurable, gating by default | The previous draft | Operators can choose | The default is (a)'s full outage |
| (d) Gate the first readiness only, then report; continuous gating as opt-in | A replica becomes ready only after its object-store checks passed once (R-STOR-035 startup check). Afterwards a failing check is reported as `degraded`, and blob requests fail one by one through the circuit breaker. `health.require_object_store: true` restores continuous gating | A misconfigured release stalls its rollout instead of breaking the service. A shared outage degrades instead of taking everything down. Operators whose replicas reach S3 over separate network paths can opt into gating | One more boolean to test. A replica that loses only its own S3 path keeps receiving traffic and answers blob requests with a retryable `503` until the single-replica alert is handled. A pod replaced during a shared outage (eviction, crash) cannot become ready until the store returns, so a long outage can shrink capacity |
| (e) Relative gating | A replica turns unready only when its check fails while other replicas pass, compared through the replica registry | Precise in both cases | Cross-replica coordination for a rare case that the circuit breaker and the single-replica alert already cover; flaps while replicas briefly disagree |

**Choice:** (d) — object storage gates only the first readiness of a replica, is reported and degrades blob requests afterwards, and gates continuously only when the operator opts in.

**Rationale:** Readiness exists to route traffic from a broken replica to healthy ones. With one shared bucket there is no healthy replica to route to, so continuous gating turns a partial outage into a total one. The first-readiness gate keeps the one thing gating does well: it stops a misconfigured release before it replaces working pods. (b) gives that up, (c) keeps (a)'s total outage as the default, and (e) buys precision with coordination that the existing alerts make unnecessary. A request that hits a degraded replica gets a retryable `503`, and a retry is likely to land on another replica. The price is paid only during a long shared outage: pods replaced meanwhile stay unready (R-STOR-035's startup check keeps retrying and never exits on a transient outage), but the running replicas are not touched, and the PodDisruptionBudget keeps voluntary evictions of ready pods within its budget. Under (a) the same outage removes every replica at once, so for a shared outage (d) is never worse than (a). This matches the rule recorded in [ha-and-helm.md](ha-and-helm.md) R-HA-008 (Q-HA-1) and [storage.md](storage.md) R-STOR-036 (Q-STOR-1). It changes INV-12, which ties readiness to object-storage reachability. The development agent would revisit (e) if replicas losing only their own S3 path turn out to be frequent in production.

**Applied in the spec:** R-OPS-001: the `objectStore` row states first-readiness gating. A new "Gating and reported checks" paragraph adds the `degraded` response and the opt-in. `health.require_object_store` now defaults to `false`. An acceptance criterion with a 3-minute object-store block was added. R-OPS-008: new gauge `quader_health_check_passing{name}`. R-OPS-028: the example file follows. INV-12 in [README.md](README.md) needs the edit listed as a cross-page consequence.

### Q-OPS-3 · Anonymous access to the version endpoint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Anonymous by default | The catalog's behavior (OPS-005) | Tooling can read the version without credentials | Version, revision and Go version tell an attacker which known vulnerabilities apply. No npm or NuGet client calls the endpoint |
| (b) Authenticated by default, `system.public_version: true` as opt-in | Any valid credential reads it; operators may open it | Secure default; operators who want a public status page can open it; `ping` stays anonymous for reachability checks | Anonymous monitoring needs a token or the opt-in |
| (c) Anonymous with reduced content | Only the API level and the format list, without version, revision or Go version | Capability discovery without credentials | A second response shape to maintain for a consumer that does not exist; it can be added later without breaking anything |

**Choice:** (b) — the version endpoint needs a credential unless the operator sets `system.public_version: true`.

**Rationale:** No supported client needs anonymous version data, and `ping` already answers reachability anonymously. Exposing the exact build to unauthenticated callers only helps someone matching the installation against vulnerability lists. (c) solves a problem nobody has yet. The development agent would revisit this if a client or integration needs anonymous capability discovery; it would then add (c)'s reduced shape rather than open the full version.

**Applied in the spec:** No change; R-OPS-002 already follows this option.

### Q-OPS-4 · Tamper evidence for audit records

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) External shipping only | Quader's runtime role keeps full rights on audit rows. Integrity comes from shipping the `log: audit` stream to an append-only store | No extra mechanism | A SQL injection or a compromised replica can rewrite or delete history. Under two-role mode the runtime role cannot even drop partitions, so retention as drafted would not work there |
| (b) Hash-chain every row in PostgreSQL and verify on export | Each row stores the hash of its predecessor | Detects edits in the middle of the chain | Serialises every transactional write on one chain head. The role that writes the chain can recompute it, so without an external anchor it proves nothing against that role |
| (c) Append-only for the runtime role, plus external shipping | The runtime role may only `INSERT` and `SELECT`. Partitions are created and dropped by an owner function (`SECURITY DEFINER`) that applies a retention the owner stores. Shipping covers the owner and superusers | Stops a compromised replica from erasing its traces. Fixes partition maintenance under two-role mode. Costs a few lines of migration SQL and no write contention | No protection in single-role mode or against the owner. Deduplicated denials can no longer be counted up in place |
| (d) (c) plus sealed checkpoints | A job hashes each new batch of rows, chains it to the previous seal and writes the seal to the log stream as an external anchor; the export verifies | Makes edits by the owner detectable, given the shipped seals | A sealing job, a verification path and seal storage, for a threat that log shipping already covers when it is in place |

**Choice:** (c) — audit rows are append-only for Quader's runtime role, and partitions and retention are handled by an owner-held function.

**Rationale:** The realistic attacker is a compromised replica or a SQL injection, both acting as the runtime role. (c) is the cheapest option that stops that attacker from rewriting history. It also repairs a real defect: under the two-role setup of [ha-and-helm.md](ha-and-helm.md) R-HA-014, the runtime role has no DDL rights, so the drafted retention task could neither create nor drop partitions. After two months every transactional write would have failed for want of a partition. (b) costs write throughput and still trusts the writer. (d) adds a verification system whose value depends on the same external log shipping that (c) already relies on. Deduplication now writes a first event and one summary event, so no row is ever updated. Moving partition DDL into a function that every replica calls creates one hazard of its own, which the spec closes: `CREATE TABLE … PARTITION OF` and `DROP TABLE` take `ACCESS EXCLUSIVE` on the parent, so a call that waits for a long reader of `audit_event` to finish, such as a backup's snapshot transaction (exports read in short batches, R-OPS-017), would make every transactional write queue up behind it. The function therefore attaches new partitions (`SHARE UPDATE EXCLUSIVE`, which inserts do not wait for), runs under a 2-second `lock_timeout`, and leaves a drop it cannot lock to the next call. The development agent would revisit (d) when an installation needs verifiable completeness of the database copy itself, for example for an external audit.

**Applied in the spec:** R-OPS-015: new section "Append-only rows and partition maintenance" with privileges, `audit_maintain_partitions()` (serialised by a row lock on `audit_policy`, short locks through `ATTACH PARTITION` and `lock_timeout`), the owner-written `audit_policy`, calls from `quader migrate`, at startup and daily, and single-role behavior. Deduplication rewritten without updates (`repeat_of`). New acceptance criteria for `42501` on update and delete, for the partitions present after startup, for the denial summary, and for a maintenance call that does not block writes behind an open reader of `audit_event` (since 2026-10-28 a backup's snapshot transaction; exports hold no transaction between batches, R-OPS-017). R-OPS-016: `repeat_of` added to `authz.denied` and `auth.token_rejected`. R-OPS-017: retention runs through the function and changes take effect with `quader migrate`. R-OPS-001: the `startup` check requires partitions for the current and the next month. R-OPS-019: `audit-retention` row. Security notes and H-39 narrowed to the owner, superusers and single-role mode.

### Q-OPS-5 · CloudEvents `type` prefix

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `quader.` | `quader.package.published` | Short, readable, identical on every installation, already specified | Deviates from the CloudEvents recommendation that `type` SHOULD carry a reverse-DNS prefix ([spec, `type`](https://github.com/cloudevents/spec/blob/v1.0.2/cloudevents/spec.md#type)) |
| (b) Reverse DNS of a domain the project registers | For example `org.<project-domain>.quader.` | Follows the recommendation | No such domain exists today. A later change of domain breaks every receiver's filters |
| (c) Reverse DNS of the code-hosting namespace | For example `io.github.<org>.quader.` | Follows the recommendation with a name that exists today | Ties a permanent public contract to a hosting account and its name, which the project may rename or leave; long and noisy in filters |
| (d) Per-installation prefix from the base URL host | For example `com.example.quader.` | Unique per producer | Receivers become installation-specific, and one receiver cannot serve two installations with the same filter |

**Choice:** (a) — `type` is `quader.` followed by the registry name, frozen from the first release that ships webhooks.

**Rationale:** Receivers match `type` literally, so it must be short, stable and the same on every installation. (c) and (d) fail stability or uniformity, and (b) depends on a domain that does not exist. The reverse-DNS recommendation is a SHOULD that exists to name who defines the event's semantics. The registry names already do that within Quader, and `source` (the base URL) identifies the producing installation. The development agent would revisit this only if the project registers a domain before the first release that ships webhooks (P1); afterwards the prefix is frozen.

**Applied in the spec:** R-OPS-036: the `type` bullet states that the prefix is fixed from the first release that ships webhooks.

### Q-OPS-6 · The human-login OIDC client in configuration documents

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Configuration file only | Login providers are keys of `quader.yaml`, the client secret comes from a file | Login works before any administrator or document exists. A bad document apply cannot lock everyone out. The client secret never enters the database | Changing a provider needs a rollout |
| (b) Also a `spec.loginProviders` kind in configuration documents | Login providers held in PostgreSQL, declared like repositories | One GitOps path for all configuration | A broken apply can remove the only working login. The client secret must be stored encrypted. Two places would define the same thing |
| (c) Connection and secret in the file, claim-to-group rules in documents | Documents declare which claim values lead into which group (`claimValues` on a group); the file keeps issuer, client and secret | The part that changes when teams change is applied without a rollout, and documents in Git are reviewed too | One provider is defined in two places. An apply that drops the administrator group's rule locks every OIDC administrator out, and documents can also be applied through the API without a Git review. Contradicts Q-AUTH-1, which keeps group rules in the file |

**Choice:** (a) — login providers, including their claim mapping and claim-to-group rules, stay in the configuration file, and configuration documents declare neither.

**Rationale:** Login is bootstrap-critical. A provider that only a database apply can create cannot be used to recover from a bad apply. The file already serves GitOps through the Helm values and keeps the client secret out of the database. (c) is the strongest alternative, because a Git-reviewed document is not the unreviewed UI edit that [identity-and-authentication.md](identity-and-authentication.md) Q-AUTH-1 argues against. It still fails on the lock-out case, since one apply can strip the rule that makes someone an administrator, and on the API apply path that bypasses review. New teams need no rule change anyway: `match_regex` rules with `$1` expansion (R-AUTH-008) cover them. Choosing (a) also follows the decision of [identity-and-authentication.md](identity-and-authentication.md) Q-AUTH-1 (a) and R-AUTH-004, which exclude configuration documents from changing a provider. The page's own example contradicted this by giving a group `claimValues`; the example now declares the group record only, and the CI issuer kind is renamed from `oidcProviders` to `ciIssuers` so that no reader takes it for a login provider. The development agent would revisit this if Q-AUTH-1 moves group rules into PostgreSQL; a document kind for them would then follow.

**Applied in the spec:** R-OPS-029: new paragraph "Login providers are not a document kind", covering claim mapping and claim-to-group rules, with a `422` for a `loginProviders` key or a claim-mapping field on a group; the example document declares `groups` without `claimValues`; the CI kinds are renamed `ciIssuers` and `ciMappings` (with `issuer` instead of `provider`) in the example, the owner table and R-OPS-030's apply order; a new acceptance criterion for the `422`. R-OPS-016: the `group.*` row no longer claims to record claim-to-group mappings.

### Q-OPS-7 · One cron syntax for the whole system

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Revisited on 2026-10-28 after the owner added the Valkey, horizontal-scale, backup and storage-class constraints: the choice now states its scope. Every schedule that Quader's scheduler evaluates stays a five-field UTC expression (a). The backup job is a Kubernetes CronJob ([ha-and-helm.md](ha-and-helm.md) R-HA-060), whose schedule Kubernetes evaluates in the CronJob's `timeZone`; option (e) was added for it and chosen: the chart validates the backup schedule against the same rejected forms, and `backup.timeZone` defaults to `Etc/UTC`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Five-field Kubernetes CronJob syntax with its macros, in UTC, other dialects' forms rejected | `30 3 * * *`, `@daily`; `?`, `7` and six-field forms fail loudly | Operators know it from Kubernetes. No Quader task needs second precision. UTC has no daylight-saving gaps or repeats. A pasted expression from a dialect that counts Sunday as 1 fails instead of running on the wrong day | Maintenance windows in local time have to be converted to UTC by hand |
| (b) Six-field syntax with seconds | The catalog's syntax (OPS-044) | Matches the reference behavior | No task needs seconds. Six fields read differently from every Kubernetes schedule in the same chart, a certain source of off-by-one-field errors |
| (c) Five-field syntax plus an optional IANA time zone per schedule | Like the `timeZone` field of Kubernetes CronJobs | Local maintenance windows | Jobs at 02:30 local time are skipped or doubled on daylight-saving change days; more test surface for a need nobody has stated |
| (d) Accept five and six fields, dialect chosen by field count | Kubernetes syntax for five fields, the catalog's dialect for six | Expressions from either world paste unchanged | The dialects number weekdays differently (1 is Monday in one and Sunday in the other), so a pasted expression silently runs on the wrong day; two parsers to test |
| (e) (a) for Quader's scheduler; the backup CronJob validated against (a)'s rules, with the CronJob's own `timeZone` as a chart value defaulting to `Etc/UTC` | Kubernetes evaluates the backup schedule; `helm template` fails on `?`, `7`, six fields, `@every`, `TZ=` and `CRON_TZ=` in `backup.schedule` | One syntax for every schedule an operator writes. The default keeps UTC everywhere. A local-time backup is possible where the CronJob API offers it ([time zones](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/#time-zones)) | A backup scheduled in a local zone between 01:00 and 03:00 can be skipped or run twice on a daylight-saving change day |
| (f) (a) for Quader's scheduler; the backup CronJob fixed to UTC | No `backup.timeZone` value | Exactly one time base | The CronJob field exists for this and costs nothing to pass through; operators convert by hand |

**Choice:** (a) for every schedule Quader's scheduler evaluates — a five-field expression with the Kubernetes CronJob fields and macros, evaluated in UTC, through the one parser that [storage.md](storage.md) R-STOR-025 specifies — and (e) for the backup CronJob: the same rejected forms, checked by the chart, and a `timeZone` that defaults to `Etc/UTC`.

**Rationale:** One syntax across the product and its chart removes a class of configuration errors, and UTC removes daylight-saving edge cases from the scheduler's exactly-once guarantee (R-ARCH-016). Kubernetes itself rejects `TZ=` and `CRON_TZ=` inside a schedule ([CronJob docs](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/#unsupported-timezone-specification)), so Quader rejects them too. Kubernetes accepts `?` as `*`, but Quader rejects it, together with `7` and six-field forms, so that an expression from a dialect that counts Sunday as 1 fails loudly (the same decision as Q-STOR-4 in storage.md). That is also why (d)'s convenience is rejected: it turns exactly this case into a cleanup on the wrong day. The backup job cannot be a task of Quader's scheduler, because it needs credentials that the replicas never hold ([backup-and-restore.md](backup-and-restore.md) R-BAK-015); its schedule is therefore Kubernetes', and the only lever left is the chart's validation, which (e) uses. A duplicated backup run on a change day is serialized by the run row (R-BAK-010) and harmless; a skipped one is caught by `QuaderBackupStale` (R-OPS-046). (f) removes a field that costs nothing and helps operators who plan backups in local time. The development agent would revisit this if operators ask for local-time windows for Quader's own tasks; an optional time-zone field (c) can be added later without breaking existing schedules.

**Applied in the spec:** Conventions: the "Schedules" bullet lists the Kubernetes macro set, names the main rejected forms, points to the normative dialect in [storage.md](storage.md) R-STOR-025, which every schedule of Quader's scheduler uses, and names the backup CronJob as the schedule Kubernetes evaluates. R-OPS-019: "Backups are not a task". Cross-page: [ha-and-helm.md](ha-and-helm.md) R-HA-029 rejects those forms in `backup.schedule`.

### Q-OPS-8 · Locking objects managed by configuration documents

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Locked by default, one global switch | API and UI answer `409` naming the owning document (`lock_managed_objects: true`) | No silent drift that the next apply reverts. One rule to explain | Teams that mix UI edits and documents must turn the switch off globally |
| (b) Unlocked; drift shows up in the next diff | Anyone with rights edits managed objects | No friction for UI users | An emergency UI fix is silently reverted by the next pipeline run, possibly re-opening the incident |
| (c) Per-document setting | Each document declares whether its objects are locked | Fine-grained | A second place to look for why an edit fails; no team has asked for mixed styles |
| (d) Global default with per-document override | (a) plus an override in `metadata` | Covers mixed setups | Same cost as (c), for the same unstated need |
| (e) Locked, with an audited administrator override per edit | A `force` flag lets an administrator change a managed object anyway; the object is marked drifted until the next apply | A UI fix in an emergency without touching the document | The next apply reverts the fix exactly as in (b), unless apply also refuses drifted objects, which then blocks the pipeline until someone edits the document: more states for the same end result as editing the document first |

**Choice:** (a) — managed objects are locked against API and UI changes by default, controlled by one global switch.

**Rationale:** A clear `409` that names the document tells the operator where the source of truth is, and beats a fix that silently disappears at the next apply. The emergency path stays open and leads through that source: correct the document and apply it through the API, or through the CLI's database mode when nobody can log in. (e) looks like a softer lock but only moves (b)'s revert problem one step later. A per-document override, (c) or (d), can be added later without changing the default. The development agent would revisit this when an installation needs both styles side by side.

**Applied in the spec:** R-OPS-029: the "Locking" bullet states the default and the emergency path (corrected document through API or CLI, `adopt` to move ownership); a new acceptance criterion checks the `409` that names the document. R-OPS-030: the `412` acceptance criterion now changes an adopted, not yet managed repository, because a managed one is locked.

### Q-OPS-9 · Ownership of the job API

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) This page keeps the job read and cancel API; [architecture.md](architecture.md) keeps the model | The API sits next to the task list and the triggers that return job references | Job visibility is an operator concern; the API is a thin view over the model; [api-and-ui.md](api-and-ui.md) R-API-015 already links here | Model and API live on two pages |
| (b) Move model and API to architecture.md | One page for jobs | One place | Puts operator-facing endpoints on a page about internals; R-OPS-019's tasks would still live here |
| (c) Move the API to api-and-ui.md next to R-API-015 | API conventions and job API in one place | Close to the long-running-operation rules | Splits the task list from the job list, which share one model and one screen |

**Choice:** (a) — the job API stays in R-OPS-019, the model in R-ARCH-016, and R-OPS-019 is raised to MVP.

**Rationale:** The split already matches how the pages link to each other. Reviewing it exposed a priority conflict: R-OPS-019 was P1, but MVP requirements return job references whose `href` points at its API (R-OPS-020's garbage-collection trigger and every long-running operation of R-API-015). An MVP client would get links to an endpoint that does not exist. The queue and the scheduler are MVP anyway, so the API on top of them is a small addition. Keeping the API here also means applying [api-and-ui.md](api-and-ui.md) Q-API-9 and [storage.md](storage.md) Q-STOR-10 on this page: every singleton task starts only through the task trigger, and the owning page keeps the read path of its results. R-OPS-023 still had its own `…/storage/summary/refresh` path and a `/api/v1/system/storage/summary` read path, both of which R-API-020's acceptance criterion forbids. The development agent would revisit this if the job API grows domain-specific views; those would go to their owning pages, as R-API-015 already allows.

**Applied in the spec:** R-OPS-019: priority P1 → MVP, with a "Why MVP" paragraph and the rule that a task exists from the release that ships its owner. The job read and cancel permissions now include the job's creator, as R-API-015 requires. The trigger's `202` carries `Location` (R-API-015); the state filter lists R-ARCH-016's states including `cancelling`; mutual exclusion covers tasks that share an exclusion key (`gc` and `gc-full`). R-OPS-023: the read path is `GET /api/v1/storage/summary` (owned by R-STOR-028), the refresh path is removed in favour of `POST /api/v1/system/tasks/storage-summary/run`, and an acceptance criterion checks that neither old path is in the OpenAPI document.

### Q-OPS-10 · Default cap for the `repo` metric label

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Revisited on 2026-10-28 after the owner added the Valkey, horizontal-scale, backup and storage-class constraints: the cap stays 500, but which keys keep their label is now decided from the repository snapshot, the same on every replica (include patterns first, then creation order), instead of by first observation per replica. With requests spread at random over n replicas, per-replica selection gave every replica a different set beyond the cap and made `sum by (repo)` across replicas wrong. Option (d) was added and is part of the choice.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 500 repositories per family and replica | Keys beyond the cap fold into `repo="_other"`; the overflow counter shows it | Most installations stay below the cap, so dashboards work without configuration; within the 25,000-series budget of R-OPS-007 | Large installations need `repository_label_include` to choose which keys keep a label |
| (b) 100 | A tighter cap | Smaller scrapes | Medium installations fold real repositories into `_other` out of the box |
| (c) No `repo` label by default; only repositories that match `repository_label_include` | Opt-in per repository | Smallest series count | Every installation has to configure something before per-repository dashboards show anything |
| (d) (a), with the labelled keys chosen from the repository snapshot | Include patterns first, then ascending repository ID; recomputed when the snapshot changes | Every replica labels the same keys, so per-repository sums across replicas are exact; a deleted repository frees its place everywhere | A repository created after the cap was reached stays in `_other` until it is listed in `repository_label_include`, however busy it is |

**Choice:** (a) with (d) — a cap of 500 distinct repository keys per family and replica, the same keys on every replica, chosen from the repository snapshot, with `_other` and the overflow counter beyond it.

**Rationale:** The cap keeps scrape size bounded while working without configuration for the common case. The overflow counter makes outgrowing it visible, and the include list then makes the labelling deterministic. (b) folds real repositories of medium installations into `_other` before anyone has asked for a smaller scrape. (c) makes every installation configure something before per-repository dashboards show anything. An estimate from the families of R-OPS-008, not a measurement: a local repository costs up to about 24 `repo` series (operation and outcome combinations, bytes, inventory), and a remote one about 50, because the upstream duration histogram alone adds 17 (14 buckets, `+Inf`, `_sum`, `_count`). A mix of 400 local and 100 remote keys keeps the `repo`-labelled series near 15,000, which leaves room for the other families inside R-OPS-007's 25,000 budget. 500 remote keys alone would reach about 25,000 `repo`-labelled series; such an installation sets `repository_label_include` or lowers the cap. The budget is per replica, and a Prometheus server stores it once per replica, so an installation that scales `web` far out multiplies the stored series by that count; the same two settings are its levers. (d) costs a "busy but new" repository its own series once the cap is full; first observation would have labelled it on some replicas and folded it on others, which is worse than a consistent `_other` plus the overflow counter that says the include list needs an entry. The development agent would revisit this if the reference load test of R-OPS-007 exceeds the series budget with the default, or if installations regularly hit the cap with busy new repositories; ranking by traffic from the storage summary would then replace creation order.

**Applied in the spec:** R-OPS-007: the "Repository cap" bullet chooses the labelled keys from the repository snapshot, the same on every replica, for `repo` and `subscription`; the "Budget" bullet names the growth with the replica count; the acceptance criterion spreads the load test over three `web` replicas and expects the same 500 keys on each.

### Q-OPS-11 · Template language: conditionals, loops and functions

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Minimal subset | Field substitution and pipelines into a fixed function set (`json`, `yaml`, `urlquery`, `base64`, `default`, `printf`); no `if`, no `range` | Trivially bounded; can be extended later without breaking templates | No conditional text (for example on `overwritten` or `quadertest`) and no per-file lines in human-readable messages; the validator still has to walk the parse tree to reject the rest |
| (b) Restricted `text/template` | `if`, `else`, `with`, variables and non-nested `range` over event fields (at most 16 per template); the built-ins except `call`, with number-aware comparisons, plus `json`, `yaml`, `base64`, `default`. Rejected on save: `define`, `template`, `block`, nested `range`, `range` over literals, function results or variables. Data is passed as JSON with `json.Number` numbers | Covers conditional text and file lists. No new dependency (the YAML encoder is the configuration loader's). Work per render is bounded by schema-capped arrays and the loop count. Numbers print exactly | A parse-tree validator, the `json.Number` decoding and six replacement comparison functions to implement and test |
| (c) `text/template` with a large third-party function library | String, date, crypto and collection helpers | Rich templates | Larger contract and attack surface: such libraries include functions that read the process environment, which would expose Quader's own secrets; unbounded loops stay possible |
| (d) A different language (CEL expressions inside a JSON skeleton, or Jsonnet) | Cost-limited evaluation | Built-in evaluation limits | Unfamiliar to receiver authors; awkward for form-encoded and plain-text bodies; departs from the template model the subscription API exposes |

**Choice:** (b) — templates use `text/template` with conditionals, at most 16 non-nested `range` actions over event data and a fixed function set with number-aware comparisons, and everything that could recurse or count without bound is rejected when the template is stored.

**Rationale:** This settles the catalog's open point on templated handlers (EVT-026): which functions, conditionals and loops are supported, and what a missing path does. Go 1.27's `text/template` can range over integers, so an unrestricted template such as `{{ range 1000000000 }}{{ range 1000000000 }}{{ end }}{{ end }}` spins without writing anything. The body limit never triggers for a loop that writes nothing, and a goroutine cannot be stopped from outside. Passing the data as JSON with `json.Number` removes integers from the data: a `range` over a number fails. The save-time check removes literal, computed and nested loops, and the cap of 16 loops, with arrays capped at 1,000 items by R-OPS-014, bounds one render to 16,000 iterations; without that cap the 64 KiB source could hold about 2,000 sequential loops. `json.Number` has one side effect that the first draft missed: the built-in comparisons treat it as a string, so `gt` of two sizes compares them as text (`9` greater than `10`) and a comparison with a numeric literal fails. Replacing the six comparison functions through the template's function map fixes that without giving up exact printing. Verified with a Go 1.27.4 test program in this review: `range` over a literal integer iterates, `range` over a `json.Number` or a string fails, two `json.Number` values compare as text under the built-in `gt`, a number against an integer literal fails with "incompatible types", the function map overrides a built-in, a `null` field prints `<no value>`, and `fmt` refuses widths above about 10^7. (a) would need almost the same validator while giving up useful conditionals. (c) adds functions that can leak secrets. (d) changes the user-facing model for limits that (b) already provides. Fields that the schema declares are always present (as `null`), so `missingkey=error` catches only real typos, and save-time validation against the sample event catches those first. The development agent would revisit this if later event types (for example build events with long module lists) need nested loops; a per-render iteration budget would then replace the nesting rule.

**Applied in the spec:** R-OPS-041: "Template language" rewritten with template data (`json.Number`, schema fields always present), allowed actions, constructs rejected on save (including more than 16 `range` actions), the function list without `call` and with number-aware comparisons, bounded work, `null` printing as `<no value>`, and header templates under the same restrictions. Five acceptance criteria added. R-OPS-014: every array in a data schema declares `maxItems` ≤ 1,000, checked by the registry test. Security notes: the webhook bullet states that templates cannot tie up a worker.

### Q-OPS-12 · What readiness means on a `worker` replica

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

INV-2 splits `web` and `worker` from the start. No Service routes to a `worker` replica, so
readiness cannot mean "receives traffic" there. It still drives the Deployment's rollout and the
disruption budget, which counts only ready pods as healthy
([PDB healthiness](https://kubernetes.io/docs/tasks/run-application/configure-pdb/#healthiness-of-a-pod)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No readiness probe on `worker` | Liveness only; a running container counts as ready | Nothing to define | A new `worker` release with a wrong bucket or schema replaces working workers, because the rollout cannot see that it is broken; the PDB counts broken workers as healthy |
| (b) The same checks as `web`; readiness drives rollout and PDB only | The claim loop ignores readiness | Rollouts stall on a broken release | A `worker` whose change-log poll is stale keeps running jobs with stale caches: webhook dispatch checks the owner's current `read` permission from the cached grants (R-OPS-039), and cleanup jobs read the repository snapshot |
| (c) The same checks as `web`, and a `worker` claims only while ready | Readiness means "may take work" for both roles: Service endpoints for `web`, job claims for `worker` | One rule for both roles; `draining`, which already stops claims at `SIGTERM`, becomes a case of it; a stale or misconfigured worker leaves the work to the others; rollouts and the PDB see the same state | A `worker` that is unready only because of a check that does not matter for one job kind stops that kind too |
| (d) Worker-specific checks, for example "the claim query succeeds" | A separate readiness definition per role | Precise per role | Two definitions to keep in step; the claim query depends on exactly what `database` checks |

**Choice:** (c) — `worker` replicas run the same checks as `web`, and the claim loop claims only while the replica is ready.

**Rationale:** The question readiness answers is the same for both roles: may this process take
work that other replicas could take instead? (c) answers it once. The concrete risk of (b) is a
permission check against stale grants: a webhook delivered to a subscription owner whose `read` was
just revoked, which the `invalidation` check exists to prevent on `web`. (a) gives up the rollout
protection that Q-OPS-2 and Q-HA-13 rely on for every role. (d) duplicates the `database` check.
The cost of (c) is small: the claim loop already stops at `SIGTERM`, keeps its liveness progress
while it does not claim, and the reported checks (`objectStore`, `valkey`) never stop it. The
development agent would revisit this if a job kind turns out to need claiming while a gating check
fails, for example a repair job during a long object-store outage with continuous gating on.

**Applied in the spec:** R-OPS-001: readiness defined as "may take work" for both roles, the check
table with role-independent checks, the shutdown steps per role, and acceptance criteria for a
`worker` that claims nothing while PostgreSQL is cut off and for a replica that waits during a
restore. Cross-page: [architecture.md](architecture.md) R-ARCH-016 (the claim loop claims only
while the replica is ready, and records progress while it does not).

### Q-OPS-13 · How a series names its role and pool

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

With `web` and `worker` Deployments, and pools of either ([ha-and-helm.md](ha-and-helm.md)
R-HA-062), dashboards and alerts need the role behind a series, for example the PostgreSQL
connections each role holds.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Constant `role` label on every series, set by the process | The process knows its role and adds it everywhere | Works with any scraper | The pool is a chart concept the process does not know; Prometheus' guidance for exporters says not to apply the same label to every metric ([writing exporters](https://prometheus.io/docs/instrumenting/writing_exporters/#target-labels-not-static-scraped-labels)); a scrape configuration that also adds `role` collides |
| (b) Target labels from the scrape, plus the role in the info metric | The ServiceMonitor copies `role` and `pool` from the pod's labels by relabeling; the process reports its role only in `quader_build_info{role}` | Follows the guidance, which allows machine roles as target labels; the pool comes from where it is defined; every series of a pod carries both | A scraper outside the chart gets the labels only if it relabels the same way; otherwise it joins `quader_build_info` |
| (c) Info metric only | Queries join `* on (instance) group_left (role) quader_build_info` | No scrape configuration | Every dashboard and alert needs the join, and a forgotten join silently mixes roles |
| (d) Metric names per role | `quader_web_…`, `quader_worker_…` | No labels at all | Twice the catalog; a further split of a role (R-HA-062) renames series |

**Choice:** (b) — `role` and `pool` are target labels that the chart's ServiceMonitor attaches from the pod's labels, and the process reports its role in `quader_build_info{role}` for scrapers that do not relabel.

**Rationale:** The role and the pool describe where a process runs, which is what target labels
are for, and the pool exists only in the chart's values. (a) would need the process to learn a
chart concept and still collide with scrapers that label by pod. (c) moves the burden into every
query. (d) breaks with every split the owner allows. The info metric keeps (c) available as the
fallback, so nothing is lost for other scrapers. The prometheus-operator's ServiceMonitor copies pod
labels onto series ([OpenShift's ServiceMonitor API reference](https://docs.redhat.com/en/documentation/openshift_container_platform/4.17/html/monitoring_apis/servicemonitor-monitoring-coreos-com-v1),
which mirrors the upstream API, describes `podTargetLabels` that way); relabeling a pod label to
the name `role` is plain Prometheus relabeling. The development agent would revisit this if a
supported scrape path can neither relabel nor join, which would justify (a) behind a switch.

**Applied in the spec:** R-OPS-006: the "Role and pool of a series" bullet and an acceptance
criterion. R-OPS-007: `role` only on `quader_build_info`; target labels are outside the label list.
R-OPS-008: `quader_build_info{role}`. Cross-page: [ha-and-helm.md](ha-and-helm.md) R-HA-045 (the
ServiceMonitor's relabelings for `role` and `pool`).

### Q-OPS-14 · Audit deduplication across replicas

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-OPS-015 deduplicates `authz.denied` and `token.rejected` per replica. Requests now reach
replicas at random (INV-12), so one burst is spread over all of them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Per replica | Each replica writes a first event and one summary per key and window | No shared state in the audit path; the sum of counts stays exact; no event is hidden, because every replica writes its first occurrence at once | Up to n first events and n summaries per key and window with n replicas |
| (b) Cluster-wide through Valkey | `SET NX` decides the first occurrence, `INCR` counts, one replica writes the summary | One first event and one summary per window | The count of an audit record would depend on shared ephemeral state; a Valkey loss or failover loses counts or the summary, against INV-3 ("never correctness or data"); a forged key suppresses the first event |
| (c) Cluster-wide counter rows in PostgreSQL | Upsert a count per key and window | Exact, one row | Rows are updated, which Q-OPS-4's append-only grant forbids; one hot row per key under a denial flood |
| (d) No deduplication | Every denial is a row | Simplest | A denial flood writes one row per request |

**Choice:** (a) — deduplication stays per replica; the bound is n first events and n summaries per key and window, and the sum of `details.count` is exact.

**Rationale:** An audit record is evidence, so its content must not depend on a store whose loss
the design accepts (INV-3); (b) fails that test, and a forged first-occurrence key would even hide a
denial. (c) breaks append-only. The cost of (a) grows linearly with the replica count, not with the
request rate, and the monthly partitions absorb it. INV-18 is unaffected, because no response
depends on the deduplication state. The development agent would revisit this if denial floods with
many replicas dominate the audit volume; a longer window per replica would then come before any
shared state.

**Applied in the spec:** R-OPS-015: the bullet on random distribution and an acceptance criterion
over three replicas. R-OPS-001: shutdown step 4 writes open summaries and flushes the buffer, with a
drain criterion. Cross-page: [architecture.md](architecture.md) R-ARCH-032 lists the audit buffer
and the deduplication windows as per-replica state, and R-ARCH-024 shutdown step 6 flushes them.

### Q-OPS-15 · Alerting on Valkey failovers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

A Sentinel failover is the designed way Valkey stays available. Quader runs degraded for about
`down-after-milliseconds` and recovers by itself (R-HA-057). The question is which part of it
deserves an alert.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No failover alert | Failovers on dashboards only; outages are covered by `QuaderValkeyUnavailable` | No noise | A Valkey that fails over every few minutes, through a flapping network or a `down-after-milliseconds` that is too short, stays unnoticed while every failover costs collapse and rate-limit precision |
| (b) An alert on every failover | `increase(quader_valkey_primary_changes_total[5m]) > 0` | Every failover is seen | Fires on every planned failover and every drain of the primary's node (R-HA-059 variant B), which teaches people to ignore it |
| (c) Alerts on repetition and on disagreement | `QuaderValkeyFailoverFlapping`: more than two primary changes seen by any replica within an hour; `QuaderValkeyPrimaryDisagreement`: replicas name different primaries for 5 minutes | Silent during maintenance; catches the two failure modes a single failover hides: flapping, and a replica that stayed bound to a demoted primary ([architecture.md](architecture.md) R-ARCH-031) | Needs the registry's primary view and one gauge read from PostgreSQL |
| (d) Alert on Sentinel events | Quader subscribes to `+sdown`, `+odown` and `+switch-master` and alerts on them | Earliest signal | Sentinel's own state belongs to the exporter run with Valkey; Quader would alert on the infrastructure instead of on what it experiences |

**Choice:** (c) — no alert for a single failover; alerts for repeated failovers and for replicas that disagree about the primary.

**Rationale:** A single failover is normal operation and stays visible in the counter and in one
log record per replica (R-OPS-045). What harms Quader is a failover that keeps happening, or one that
some replicas did not follow: Sentinel does not guarantee that acknowledged writes survive a
failover ([Sentinel](https://valkey.io/topics/sentinel/)), and a replica that writes to the old
primary loses its flight locks and counters for as long as it stays there. Both are invisible in
(a) and drowned in (b). (d) duplicates the server-side exporter. The thresholds keep R-HA-059's
drain test and R-HA-057's planned failover silent. The development agent would revisit this if the
disagreement alert fires during normal failovers in the runs of Test and Release, which would mean the
reconciliation of R-ARCH-031 takes longer than its bound.

**Applied in the spec:** R-OPS-003: the replica's view of Valkey in the registry, including its primary.
R-OPS-008: `quader_valkey_primary_views`. R-OPS-045: the transition and failover log records.
R-OPS-046: the two alert rows. Cross-page: [ha-and-helm.md](ha-and-helm.md) R-HA-045 (the two
alerts).

### Q-OPS-16 · Flushing caches across the installation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Since Valkey holds the negative cache (INV-3, [architecture.md](architecture.md) Q-ARCH-16), a
"flush the caches" operation has to say what it does in Valkey. The change area `cache` of
R-ARCH-018 already carries flush requests, but no operation produced them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No operation; document that deleting Quader's keys is safe | Operators flush Valkey with an administrative credential; in-process caches end by `SafetyTTL` | No new endpoint | Needs a Valkey administrator during an incident; does not reach in-process caches before their TTL |
| (b) An endpoint that flushes in-process caches through the change area and invalidates negative entries in PostgreSQL | `POST /api/v1/system/caches/flush`; Valkey keys stay and are ignored by reader validation | Works while Valkey is unavailable; needs no extra Valkey command; a resurrected key from a stale primary is ignored too (R-HA-057 rule 2) | Flushed negative entries take memory until they expire |
| (c) (b) plus deleting the keyspace's keys | `SCAN` and `DEL` over `quader:<ks>:*` | Memory freed at once | Widens the ACL of [architecture.md](architecture.md) R-ARCH-031 by `SCAN` and `DEL`, which a stolen credential could then use; a key deleted on a primary that loses the write comes back anyway, so the reader validation is needed regardless |
| (d) Rotate the keyspace at runtime | A new `keyspace_id`, as a restore writes | Every key orphaned in one step | Contradicts R-ARCH-030, under which a replica reads the keyspace once at start-up; replicas would disagree on the keyspace during the switch, which splits flight locks and counters |

**Choice:** (b) as P1 (R-OPS-047), and (a)'s statement as an MVP fact of R-OPS-045: deleting Quader's keys is always safe.

**Rationale:** The flush must work in exactly the situations where Valkey is suspect, so it cannot
depend on deleting Valkey keys; reader validation against an invalidation time in PostgreSQL makes
that unnecessary, and it is already how R-OPS-021 works. (c) buys memory at the price of least
privilege. (d) breaks an invariant of the keyspace for a gain that (b) already provides. P1,
because nothing in the MVP depends on it: R-OPS-021 (MVP) cuts a wrong negative entry short per
repository, Valkey content loss is harmless by design, and in-process caches have their
`SafetyTTL`. The development agent would revisit the priority if incident reviews of the prototype
show a need for an installation-wide flush before P1.

**Applied in the spec:** New R-OPS-047. R-OPS-045: "Deleting Quader's keys is always safe".
R-OPS-016: `system.caches_flushed`. R-OPS-024: allowed in read-only mode. R-OPS-008: the `admin`
reason of `quader_cache_flushes_total`.

### Q-OPS-17 · Flight locks in the lock diagnostics

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The cross-replica fetch lock moved from a PostgreSQL advisory lock to Valkey
([architecture.md](architecture.md) Q-ARCH-6, Q-ARCH-7), and R-ARCH-017 retired the `fetch`
category. Architecture left open whether R-OPS-026 shows flight locks from Valkey or not at all.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not at all | The view shows PostgreSQL advisory locks only; collapsed fetches are observed through metrics and the upstream log | No new access path; the view keeps one source and one meaning: exclusions whose failure would corrupt data | No list of fetches in progress |
| (b) `SCAN` the keyspace | List `quader:<ks>:lock:fetch:v1:*` with their TTLs | A live list | Needs `SCAN` in the ACL; keys are hashes ([architecture.md](architecture.md) R-ARCH-030), so the list cannot name a package anyway; O(keyspace) per call |
| (c) Each replica publishes its held flights in its registry row | A bounded list per heartbeat | No Valkey access | Writes per heartbeat for a diagnostic that is stale by the time it is read; the flights are seconds long |
| (d) Flights in the support bundle | Each replica's part lists its current and recent flights | Available when someone investigates | Same staleness; already covered by the upstream log in the ring buffer |

**Choice:** (a) — the lock view shows PostgreSQL advisory locks only; collapsed fetches are diagnosed through `quader_remote_collapsed_requests_total`, the `quader_flight_lock_*` families, the leader's upstream record and the `collapsed` parameter of `Cache-Status`.

**Rationale:** The view's question was "what is everyone waiting for". For fetches, the upstream
log answers it better: the leader's record carries its trace and its `flight_role` (R-OPS-011),
and the waiters' responses carry the `collapsed` parameter of `Cache-Status` and count in
`quader_remote_collapsed_requests_total` (R-REPO-047). (b) would widen the ACL to
list hashes that name nothing. (c) and (d) record state that lives for seconds. Keeping the view to
PostgreSQL also keeps its meaning sharp: what it shows are the exclusions INV-3 keeps in
PostgreSQL. The development agent would revisit this if operators need to see a stuck flight that
neither the metrics nor the log explain; (d) is then the cheapest addition.

**Applied in the spec:** R-OPS-026: the introduction, the `fetch` category removed, the connection
class in each item, the example and the acceptance criteria.

### Q-OPS-18 · Gauges read from PostgreSQL on n replicas

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Inventory, queue, backup-run and registry gauges are read from PostgreSQL. With the load beyond one
replica and `web` autoscaled, the number of replicas that read them grows, and a highly available
Prometheus pair scrapes every replica twice.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every replica queries on every scrape | The earlier, unstated behaviour | Values are fresh at scrape time | Database load grows with replicas × scrape rate × Prometheus servers; a scrape waits for PostgreSQL and fails during exactly the outage it should report |
| (b) Every `web` and `worker` replica evaluates in the background once per interval | `metrics.db_gauge_interval` (30 s); a scrape returns the last values; an age gauge tells their age | Load depends on replicas and interval only; scrapes never touch PostgreSQL; the same 30 s rule as [backup-and-restore.md](backup-and-restore.md) R-BAK-014 | Values up to one interval old; still n queries per interval |
| (c) Only `worker` replicas export them | Fewer readers | Load independent of the `web` count | The series vanish when no `worker` runs, exactly when `QuaderJobsStuck` and `QuaderBackupStale` must fire |
| (d) One replica under a lease exports them | A `metrics` lease | One reader | A lease for metrics; series jump between pods on every hand-over; a new singleton to drain |

**Choice:** (b) — every `web` and `worker` replica evaluates the gauges read from PostgreSQL in the background once per `metrics.db_gauge_interval`, and scrapes return the last values.

**Rationale:** The alerts that matter most read these gauges, so they must survive the loss of a
whole role, which rules out (c) and makes (d) a single point of reporting. (a) ties database load to
how Prometheus is deployed, which Quader does not control. Under (b), 100 replicas at 30 s run each
gauge query about three times per second, a few dozen small indexed queries per second for the
whole set, independent of scrapers. The values are at most one interval old,
which no alert threshold notices. The development agent would revisit this if the gauge queries show
up in `pg_stat_statements` at the reference scale; the interval would then grow for the inventory
gauges first.

**Applied in the spec:** R-OPS-007: the "Values read from PostgreSQL" bullet, the "Absent, not zero"
bullet, `metrics.db_gauge_interval` and an acceptance criterion with two Prometheus servers.
R-OPS-008: `quader_metrics_db_gauges_last_success_timestamp_seconds`. R-OPS-006: scrapes touch
neither PostgreSQL nor Valkey. R-OPS-028: the example file.

### Q-OPS-19 · Per-subscription delivery limit across `worker` replicas

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-OPS-042 promises that a receiver never sees more than
`webhooks.max_in_flight_per_subscription` concurrent deliveries of one subscription. With
deliveries spread over n `worker` replicas, the limit needs a mechanism that holds across them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Count in the claim query | The claim skips a subscription whose running deliveries reach the limit | No extra step | Not a limit: under `READ COMMITTED` concurrent claimers do not see each other's uncommitted claims, so n workers can each take the last slot and the receiver sees up to limit + n − 1 |
| (b) Lock the subscription row in the claim transaction, then count | `FOR UPDATE SKIP LOCKED` on `webhook_subscription`, then count the subscription's `in_flight` deliveries whose job is `running`, then claim | Exact across replicas; transaction-scoped, so it works through a transaction-mode pooler; no Valkey; a lost worker's delivery stops counting when the reaper requeues its job | One more row lock per delivery claim; claims of one subscription serialise, which is the point of the limit |
| (c) Slot rows per subscription | N slot rows, each claimed with `SKIP LOCKED` and held through lease columns for the length of the attempt | Exact; no serialised count | A second lease mechanism next to the job lease of R-ARCH-016, with its own expiry and cleanup, for the same guarantee |
| (d) A Valkey semaphore | `INCR` with a TTL per subscription, decremented after the attempt | Fast; no PostgreSQL work | A failover or flush loses the count and the receiver is overrun; a crashed holder leaks a slot until the TTL; the fallback while Valkey is unavailable needs (b) anyway (INV-3) |
| (e) A per-replica share | Each worker allows limit ÷ n, with n from the replica registry | No coordination | Approximate only: n changes with every scale-out and drain, and the share rounds to 0 or overshoots the limit; [architecture.md](architecture.md) R-ARCH-034 accepts such shares only as a degraded mode |

**Choice:** (b) — the claim of a `webhook.deliver` job locks its subscription's row with `SKIP LOCKED`, counts the running deliveries, and claims only below the limit.

**Rationale:** The limit exists to protect a receiver, so it must hold exactly whatever the
`worker` replica count, and it must not depend on state whose loss the design accepts. (a) is what
the page said before and is not a limit under concurrency. (d) loses the count in exactly the
failover the owner requires Quader to survive. (c) is exact but duplicates the job lease. (e) is
the approximation R-ARCH-034 tolerates only while Valkey is down, made permanent. (b) reuses what
the job framework already has, a short transaction on the main pool, and the subscription row is
the natural point of serialisation; `SKIP LOCKED` keeps a busy subscription from making other
claims wait. The development agent would revisit this if the subscription row lock shows up as
contention in `pg_stat_statements` at the reference load, which would point to (c).

**Applied in the spec:** R-OPS-042: the "Concurrency" paragraph with the three claim steps.
R-OPS-044: `webhook_delivery.job_id`, the index on `in_flight` deliveries. Cross-page:
[architecture.md](architecture.md) R-ARCH-016 (the kind-specific claim step for
`webhook.deliver`).

### Q-OPS-20 · Final event for a successful delivery that is not recorded

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Without `recordSuccessfulDeliveries`, R-OPS-044 used to delete a delivery's row when it
succeeded. The follow stream of [api-and-ui.md](api-and-ui.md) R-API-051 reads delivery records
from PostgreSQL only, so a deleted row produces no event: a client that follows the stream sees the
delivery `in_flight` and never learns that it ended.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No final event | The row is deleted at success, as before | No extra write | Every unrecorded success stays `in_flight` in every follower's view; the webhook screen cannot show a delivery finishing; the stream misses a change, which R-API-051 counts as an event |
| (b) A short-lived tombstone | At success the row becomes a stripped `succeeded` version (`recorded = false`, no request, response or attempt list) with a new `change_seq`; `webhook-retention` deletes it after `tombstone_retention` | The final event comes from PostgreSQL through the same query and the same position as every other event, so it survives a reconnect to another replica and a Valkey outage; nothing of the delivery's content is kept, so "not recorded" still holds | An update instead of a delete, and a batched delete later; a row per success lives for up to 30 minutes; the list, detail and status endpoints have to filter tombstones |
| (c) A separate tombstone table | The deleting transaction inserts `(id, subscription, change_seq)` into a second table that the stream reads as well | The delivery table holds recorded rows only | A second source for one ordered stream, with the same sequence and the same re-read window to keep in step |
| (d) The final state in the signal | The `deliveries` signal carries the final state, and the stream forwards it | No database write | Signals are delivered at most once and are absent while Valkey is unavailable; R-API-051 forbids a stream that depends on them, and a reconnect loses the event |

**Choice:** (b) — an unrecorded success leaves a tombstone row with its final state for `webhooks.delivery_log.tombstone_retention` (15 minutes), which only the follow stream shows.

**Rationale:** The stream's contract is "every change of a matching record, from PostgreSQL", and a
delivery that ends is the change a follower waits for. (b) satisfies it with the mechanism the
stream already has, so the event survives a drain, a reconnect to another replica and a Valkey
outage alike; (d) fails all three. (c) gets the same result with a second source to merge. (a)
keeps a false `in_flight` on screen. The tombstone keeps no request, response or attempt data, so
the subscription's choice not to record successes still decides what is stored; the row exists
only so the outcome can be streamed. The retention must exceed `api.event_stream_max_age` plus the
re-read window, so a client that reconnects at the latest moment still finds it; 15 minutes covers
the defaults (10 minutes plus 5 s). The cost is one row per success for at most two retention
runs. The development agent would revisit this if tombstones dominate the table at the reference
delivery rate, which would point to (c).

**Applied in the spec:** R-OPS-044: "Recording" (tombstones, their visibility), the columns
`recorded` and `change_seq`, the partial index on tombstones, the retention list,
`tombstone_retention` with its validation rule, and an acceptance criterion. R-OPS-019: the
`webhook-retention` task covers tombstones through R-OPS-044.

### Q-OPS-21 · Position of the delivery-log follow stream

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Retries update a delivery record in place, and requests reach `web` replicas at random. The follow
stream therefore needs a position in PostgreSQL that orders every version of every record, never
skips a committed one, and lets any replica resume after it ([api-and-ui.md](api-and-ui.md)
R-API-051).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `updated_at` and record ID | The previous draft: order by the write time, re-read 5 s behind the cursor | No new column | Write times are taken at transaction start and are not ordered by commit; equal timestamps tie; a PostgreSQL failover to a host whose clock is behind can move `now()` backwards, so a cursor can pass over later writes |
| (b) `change_seq` from a sequence, plus a re-read window | Every insert and update takes `nextval` through a trigger; each query reads above the cursor and re-reads the records written within `follow_reread_window` behind it; a connection drops versions it has already sent | Monotonic across failovers, and across restores because sequence values are restored (R-BAK-001); two plain indexes; the window covers out-of-order commits of short transactions; works through a transaction-mode pooler | After a reconnect, versions written within the window before the cut can arrive twice; each event carries record ID and version, so the client drops them |
| (c) A commit-ordered counter row | Each delivery write ends with `UPDATE … SET seq = seq + 1` on one row, which orders positions by commit ([architecture.md](architecture.md) Q-ARCH-15) | Exact: no window and no duplicates | Every delivery write of every `worker` serialises on one row for its commit, which caps delivery throughput at the commit latency, exactly under the load the owner expects to exceed one replica |
| (d) Transaction IDs and snapshots | Each write stores `pg_current_xact_id()`; the event id carries the reader's snapshot, and the next reader emits only rows not visible in it | Exact without a window | The id grows with the number of transactions in progress; transaction IDs do not survive a logical restore or a logical-replication upgrade of the database, so an old id can silently skip events |

**Choice:** (b) — the stream's position is `change_seq`, taken from a sequence on every insert and update, with a re-read window behind the cursor and duplicates dropped by record and version.

**Rationale:** R-API-051's hard rule is "never skip a committed event"; (b) meets it as long as a
delivery-record transaction is shorter than the window, which R-ARCH-019 already requires of every
transaction on the main pool, and an acceptance criterion holds one open for 2 s. (a) cannot
promise it across a failover. (c) is exact, but turns the delivery path into a single serial
point, which the owner's load constraint rules out. (d) is exact in steady state and fragile in
exactly the platform operations (restores, logical upgrades) the owner requires Quader to survive.
The price of (b) is bounded duplicates after a reconnect, identifiable by record and version.
R-API-051's acceptance criterion expects no duplicate per record and version after a reconnect;
under (b) that holds once the client drops repeated versions, as the event data allows
(cross-page). The development agent would revisit this if a consumer appears that cannot drop
duplicates, which would make (d), guarded by the incarnation prefix of the event id, worth its
complexity.

**Applied in the spec:** R-OPS-044: "Change position", the column `change_seq` and its trigger,
the indexes, the stream's "Position and source", "Events" and "Resumable on any replica" rules,
`follow_reread_window`, the 5 s ceiling of `follow_poll_interval`, and acceptance criteria for a
late commit, a resumed stream and a stream that holds no connection between queries.

### Q-OPS-22 · Journal flag on event types that several producers share

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The journal flag of R-OPS-014 is declared per event type. `package.published` and
`package.deleted` are shared: NuGet journals both for local repositories, so that a restore keeps
version numbers reserved ([formats/nuget.md](formats/nuget.md) Q-NUGET-10, R-NUGET-033), while npm
journals neither and journals `npm.unpublish` instead ([formats/npm.md](formats/npm.md) Q-NPM-12).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The flag always journals | Every `package.published` and `package.deleted` is journaled, for every format | One rule | npm would journal every publish, which Q-NPM-12 rejects (a replay must never add content), and npm defines no entry for it |
| (b) The flag journals when the producer supplies an entry | For every flagged type, an event without an entry writes no journal row | Shared types work without a second mechanism | A producer bug that omits the entry of an access removal silently drops it from the journal, and a restore revives what it removed (H-37); nothing notices at run time |
| (c) Format-specific event types | NuGet emits `nuget.version_published` and `nuget.version_deleted` with an unconditional flag | One rule; no optional entries | Two events per push, and a second name for a change that webhooks and SIEM rules already parse as `package.*`; the registry's naming contract (R-OPS-014) makes such additions permanent |
| (d) (b), with a declared entry requirement | `journal_entry: required` by default, so an event of such a type without an entry fails its transaction; `optional` only for allow-listed shared types | Shared types work, and the guarantee for revocations stays as strict as before | One more registry attribute and its test |

**Choice:** (d) — the flag means "journaled when the producer supplies an entry"; every flagged type requires an entry unless it is one of the allow-listed shared types, today `package.published` and `package.deleted`.

**Rationale:** (b) is what the shared types need, but applied to every type it weakens the one
guarantee the journal exists for: that a committed revocation always has its journal row. (d) keeps
that guarantee for every type one page owns, because a missing entry rolls the change back just as
a failed audit insert does, and confines the optional form to an allow-list that a test checks.
(a) contradicts npm's decision, and (c) duplicates a public event name for a storage concern. The
development agent would revisit this if a third format needs an optional entry on another shared
type; the allow-list then grows by review, not by default.

**Applied in the spec:** R-OPS-014: the widened flag definition (content withdrawals, version
numbers), "The flag is per event type; the entry comes from the producer", `journal_entry`, and the
acceptance criteria. R-OPS-015: "No entry, no row" in the revocation journal bullet. R-OPS-016:
the journal note on `package.published` and `package.deleted`.

### Q-OPS-23 · Configuration file that is not there

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A missing file is always an error | Start-up stops unless `/etc/quader/quader.yaml` exists | One rule | A replica that runs on defaults and the environment (the normal development case) cannot start |
| (b) The default file may be absent; a file named by `--config` or `QUADER_CONFIG_FILE` must exist (chosen) | The default path is looked up and skipped when missing. An explicit path that is missing fails the command. | Defaults and environment are enough to run; a typo in an explicit path is never silent | Two rules for one file setting |
| (c) Environment only, no file | The file is not read at all | Smallest surface | The chart's ConfigMap cannot be used |

**Choice:** (b).

**Rationale:** The configuration must work from the environment alone, so the default path cannot be
mandatory. An explicit path names a file the operator meant to load, so its absence is an error. The
development agent would revisit this if the default path had to be mandatory for an audit reason.

**Applied in the spec:** this block records the rule of the configuration loader (`internal/config`,
`load.go`); R-OPS-028 is unchanged.

### Q-OPS-24 · Required keys per command, reserved variable names and source labels

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One required set for every command | `migrate` and `admin config validate` need what `serve` needs | One rule | A migration job needs a Valkey address and a bucket it never uses |
| (b) Required keys per command (chosen) | `config.Command` names the keys each command requires. `migrate` needs the database only. `admin config validate` applies the `serve` checks except that the role may be unset. | Each command fails for what it uses | A rule per command to keep in step |
| (c) No command-dependent checks | Each command loads what it is given | Simple | A bad configuration reaches the first use |

Reserved names (chosen with (b)): environment variables with the prefix `QUADER_TEST_`,
and `QUADER_CONFIG_FILE`, `QUADER_POD_NAME`, `QUADER_POD_NAMESPACE`, `QUADER_NODE_NAME` and `QUADER_POOL_NAME`,
are not configuration keys, so the strict environment validation ignores them. Source labels that
`admin config validate` prints for each value: `default`, `file`, `env`, `flag:--role` (or the flag
name), and `file:<secret path>` for a value read from a secret file.

**Choice:** (b), with the reserved names and labels above.

**Rationale:** A command should fail for the keys it uses and no others. The reserved names let the
test suite and the chart set their own variables without the validator rejecting them. The labels let an
operator see where each value came from. The development agent would revisit the per-command rules if a
command starts to use a key that another command validates differently.

**Applied in the spec:** this block records the rules of `internal/config` (`load.go`, `admin.go`); R-OPS-028
is unchanged.

### Q-OPS-25 · OTLP span export: own queue, transport and endpoint rule

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The SDK's batch span processor | Spans are batched and dropped without a count | Standard component | A dropped span is invisible; the drop counter of R-OPS-018 cannot be kept |
| (b) An own bounded queue in front of the SDK's OTLP exporter (chosen) | `queueProcessor` holds up to a fixed number of ended spans. A full queue drops the span and increments `quader_tracing_spans_dropped_total`. Request handling never waits. | The drop is counted, and the queue size is fixed | Own code that the SDK's processor would otherwise provide |
| (c) Synchronous export per span | Each request waits for its spans | No queue | Request latency depends on the collector |

Transport (chosen with (b)): the OTLP exporter of the OpenTelemetry SDK sends the spans. It does not go
through `internal/outbound`, so the egress address policy does not apply to it ([H-53](#h-53--span-export-bypasses-the-egress-address-policy)).
Endpoint (chosen with (b)): `tracing.endpoint` is not required when `OTEL_EXPORTER_OTLP_ENDPOINT` or
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` is set.

**Choice:** (b), with the transport and endpoint rules above.

**Rationale:** Counting drops is the only way an operator learns that traces are lost, and a request must never
wait for an exporter. The development agent would revisit the own queue if the SDK's processor gained a
drop counter, which would let the code go back to the standard component.

**Applied in the spec:** R-OPS-018: the export paragraph names the bounded queue of the process
(Q-OPS-25); the metrics table has `quader_tracing_spans_dropped_total` as before.

### Q-OPS-26 · Metric label names of the outbound and the object-store metrics

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `purpose` on the outbound families | `quader_outbound_*{purpose}` | Names what the value is | Differs from the object-store family's label; a rename of a family that is not released yet |
| (b) `kind` for the purpose on the outbound families (chosen) | `quader_outbound_requests_total{kind,code}`, `quader_outbound_request_duration_seconds{kind}`, `quader_outbound_egress_denied_total{kind}` | Matches the code; the families are in R-OPS-008 | The name `kind` is generic |
| (c) `operation` for the object-store families, `op` as in R-STOR-033 | `quader_storage_s3_requests_total{op,...}` | Matches the text of R-STOR-033 | `op` is not the label R-OPS-007 allows; the code uses `operation` |

**Choice:** (b) for the outbound families, and `operation` (not `op`) for the object-store families.

**Rationale:** R-OPS-007 lists `operation` among the allowed labels, and the code already uses it. The
outbound families name their purpose `kind` in code and in the catalog. The development agent would
revisit the outbound name if an operator dashboard needs one label name across both families.

**Applied in the spec:** R-OPS-008 lists the three `quader_outbound_*` families; R-STOR-033 names the label
`operation` (see [storage.md](storage.md)).

### Q-OPS-27 · Secret values in configuration dumps and logs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Redaction in the dump code only | The effective-configuration view and the logs mask values by rule | Nothing changes in the type | Any other serializer of the type leaks the value |
| (b) `config.Secret` implements `MarshalJSON` and `LogValue` (chosen) | The value never serialises and never logs; `String` and `LogValue` return the redaction marker | The type is safe wherever it is printed | One type to keep in step |
| (c) Secret values loaded only as files and never as strings | Every secret is a path | No value in memory as text | Environment-variable secrets lose their only form |

**Choice:** (b).

**Rationale:** A secret that a serializer can reach will eventually be serialized, so the protection belongs in
the type. Closing it in the type also closes the gap that would otherwise be recorded as an open item. The
development agent would revisit this when a second secret type appears that does not use `config.Secret`.

**Applied in the spec:** R-OPS-013 and the effective-configuration view are consistent; no requirement text changed.

### Q-OPS-28 · Instance name source

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The host name only | `os.Hostname()` | Simple | In Kubernetes every pod of a Deployment may share one name on a node, and two processes on one machine collide |
| (b) `QUADER_POD_NAME`, then `POD_NAME`, then `HOSTNAME` inside Kubernetes (`KUBERNETES_SERVICE_HOST` set), otherwise `<hostname>-<pid>` (chosen) | The name is the pod name where one exists, and unique otherwise | Names unique per process and readable in `/api/v1/system/replicas` | Two sources to document |
| (c) A random name | A UUID | Always unique | Unreadable in the replica registry |

**Choice:** (b).

**Rationale:** The replica registry shows the instance name to operators, so it must name the pod. Outside
Kubernetes, the process ID keeps two processes apart. Open item in the code, not in this page: `quader migrate`
has its own instance-name function (`cmd/quader/migrate.go`) that reads `QUADER_POD_NAME` and then falls back to
`<hostname>-<pid>`; the order of (b) is not applied there yet. The development agent would revisit this if the
instance name must be stable across restarts of one pod.

**Applied in the spec:** R-OPS-003 states the order (sentence on the pod name); the column comment in its table
still says "pod name (`QUADER_POD_NAME`), else host name".

### Q-OPS-29 · A replica started on a database that is not yet migrated

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse to start | The process exits when the schema is behind | Clear failure | A rolling upgrade whose migration job is late crash-loops every replica |
| (b) Wait, not ready, until the schema check passes; a schema below the compatibility floor fails start-up (chosen) | The replica runs its wait loop with readiness false. It retries the schema check with a backoff of up to 15 s. A schema below the floor (`FloorError`) returns an error and the process stops. | The pre-upgrade Job may finish late without a restart storm; a too-old schema is still refused | A replica sits not-ready until someone migrates |
| (c) Serve with the old schema | The replica answers requests against whatever schema exists | Available during the gap | Violates the expand/contract guarantee of [architecture.md](architecture.md) R-ARCH-026 |

**Choice:** (b).

**Rationale:** A migration is normally run first by the chart's pre-upgrade Job, so a replica that starts
early waits instead of failing. The compatibility floor is the one condition that never heals by waiting.
The development agent would revisit this if a rolling upgrade needs readiness to be true before the schema
check succeeds.

**Applied in the spec:** this block records the start-up behaviour of `internal/app` (`wire_postgres.go`);
R-OPS-001 is unchanged.

### Q-OPS-30 · Ping while the replica drains

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Ping follows readiness | `503` as soon as `draining` is set | One rule: ping equals `/readyz` | The drain delay exists so that requests an edge still routes to the pod succeed (R-ARCH-024 step 2); the one request that is a ping gets `503` in that window. Measured: 1 of 16938 and 3 of 16502 pings during a node drain |
| (b) Ping answers `200` while the replica serves, the drain phase included; `503` when it is unready for any other reason or never became ready (chosen) | Ping reads "no gating check other than `draining` fails, and a draining replica had been ready before" | The replica keeps its promise to serve everything during the delay; a pod whose database check fails still answers `503` | Ping and `/readyz` differ during a drain, by design: readiness leaves the Service, ping tells a client whether the replica it reached works |
| (c) Ping always `200` | Ping proves the HTTP server only | Simplest | Ping stops being a check of base URL, token and a working replica (R-OPS-002) |

**Choice:** (b).

**Rationale:** Readiness decides who receives new traffic; ping answers a request that already arrived. A request that
arrives during the drain delay is one the replica has promised to serve, so it must not be answered `503`. A replica that
drains before it was ever ready never served and keeps answering `503`. The development agent would revisit this if an
edge health-checks through the ping path instead of using the pod's readiness.

**Applied in the spec:** R-OPS-002 states the rule and gains an acceptance criterion; R-ARCH-024 step 2 names ping.

### Q-OPS-31 · Database readiness during a short outage

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As before: `check_interval` × `failure_threshold` | The check fails after about 10 s | One rule | A CloudNativePG switchover takes 10 to 15 s. Replicas leave the Service for it, although their queries retry for `database.retry.max_elapsed` and would have succeeded |
| (b) Raise `failure_threshold` | 4 failures at 5 s | No new key | Every check is slower, the object store and the invalidation check too; a 15 s switchover still sits at the edge |
| (c) A grace on the checks that read PostgreSQL: `health.database_outage_grace`, default 20 s (chosen) | Once the replica has been ready, a failure of `database` or `schema` that is a connectivity failure keeps the check `degraded` and the replica ready until it has lasted the grace; then it fails like today | A switchover of up to 15 s never flips readiness, a 30 s outage does (about 20 to 25 s after it began); a schema that is behind or a rejected credential still fails at once | One more key, validated to stay below `database.retry.max_elapsed` |

**Choice:** (c), default `20s`. `0` switches the grace off.

**Rationale:** The grace must exceed the longest switchover that is routine (15 s) and stay below the point where
queries give up (`database.retry.max_elapsed`, 30 s), so a replica turns unready before it answers `503` to every request.
A failure counts as an outage when it is a connectivity failure (a refused or timed-out connection, SQLSTATE `57P01`,
`57P02`, `57P03`, `53300`, class `08`, a standby, a check that timed out); anything else gates at once. The grace runs from
the first failed evaluation of an unbroken run and restarts only after the check has passed again
(`health.success_threshold`). The first readiness gets no grace, so a replica never becomes ready on an unreachable
database. The `invalidation` check keeps its own window (`cluster.epoch_max_staleness`, at least 15 s, plus its debounce),
which for one outage never ends before the `database` grace does ([Q-OPS-34](#q-ops-34--the-invalidation-check-and-the-outage-grace)). The development agent would revisit the default when a
platform's switchover is measured above 15 s.

**Applied in the spec:** R-OPS-001 (`database` and `schema` rows, the paragraph on the outage grace, the configuration
blocks and the first acceptance criterion); ha-and-helm.md R-HA-008 and its failure table.

### Q-OPS-32 · Trace trust for an incoming traceparent

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

A client that sends a `traceparent` chooses the trace ID that the request carries, the audit trail and `X-Request-Id`
record. An audit of the first design found that the edge's trusted proxies also decided whether that ID was continued,
and the edge forwards the client's header unchanged.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A separate list, `tracing.trusted_peers`, empty by default; `tracing.incoming_context` with `trusted_peers`, `all` or `none` | continuation only from a TCP peer on the list | an internal caller or a mesh sidecar can continue its trace; the edge cannot | an operator has to list the peers that should continue |
| (b) Never continue an incoming context | every request starts a trace, the incoming one becomes a link | simplest; nothing to configure | a mesh that propagates trace context loses its end-to-end trace |
| (c) Continue from `server.trusted_proxies` (the first design) | the edge's list also grants trace trust | one list | the client's own header is continued through the edge |

**Choice:** (a), with the default `trusted_peers` and an empty list, which is (b) until a peer is named. A catch-all
prefix in the list is refused, and `incoming_context: all` is an explicit choice.

**Rationale:** The trace ID is an input of the audit trail, so it needs the same care as the client address. The edge is
trusted to report the client's address and not to report the client's trace; the two lists keep the two decisions apart.
The development agent would revisit this when a deployment cannot list its internal callers.

**Applied in the spec:** [R-OPS-018](#r-ops-018--trace-context-and-opentelemetry-export) (the incoming-context rule and the
YAML of the section); the forwarded-headers note of this page's Security notes (no trace trust from `trusted_proxies`).

### Q-OPS-33 · Bounding the in-memory log ring by bytes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The ring keeps the last records of each replica for support bundles. Records are as large as the fields that go into them,
and a client can make a field large (the user agent, the path).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Record count only (`log.ring_buffer_records`) | 5000 records, of any size | simplest | 5000 records of 60 KiB each take about 300 MB per replica |
| (b) Record count and bytes (`log.ring_buffer_bytes`, default 8 MiB); a record above 16 KiB is kept as a stub with its head and original size | the oldest records go first when either bound is reached | memory is bounded regardless of the client; the line stays valid JSON | the bundle shows a stub for a large record, not its full text |
| (c) Truncate each record to a fixed size before it enters the ring | every record is cut | one rule | cuts the fields that matter for the support case; the stub of (b) keeps the head and the size |

**Choice:** (b). Standard output keeps the whole record in every case, so the platform's log stack is still the place for
full text ([H-70](../security/data-and-secret-flow.md#h-70--the-standard-output-log-carries-every-record-in-full)).

**Rationale:** A support bundle is read by a person, and a stub that says what was cut and how large it was serves that
reading, while the byte bound caps the memory that a client can take. The development agent would revisit this when the
ring is the only copy of the logs, which it is not by design.

**Applied in the spec:** [R-OPS-009](#r-ops-009--log-stream-and-record-format) (the ring bounds and the stub) and
[R-OPS-010](#r-ops-010--request-log) (the field limits).

### Q-OPS-34 · The invalidation check and the outage grace

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The `invalidation` check fails once the last successful change-log poll is older than `cluster.epoch_max_staleness`. With
the defaults (20 s, check interval 5 s, `failure_threshold` 2) it can gate within one check interval of the end of the
`database` grace (20 s), so Q-OPS-31's statement that it never ends before could not be proved from the values.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Validate the values at load | `epoch_max_staleness + (failure_threshold - 1) * check_interval - epoch_poll_interval >= database_outage_grace + check_interval` | No code path | The defaults would not pass; three keys coupled by a formula |
| (b) Same grace when the cause is the database (chosen) | A stale poll whose last error is an outage (`postgres.IsOutage`) is a transient failure and the check carries `health.WithGrace(database_outage_grace)`; any other cause gates as before | Cannot gate before the `database` check; no coupling of keys | The poll may be up to one grace older at the moment the `database` check gates |

**Choice:** (b). The grace of a check is one run from its first failing answer: a failure that is not transient ends the
grace for the rest of the run, and only a passing check (`success_threshold`) starts a new one, so an alternation
between causes cannot reopen it (CR2-1). A control connection that landed on a standby is destroyed by the `database`
check, so the next one finds the new primary.

**Rationale:** The poll fails for the same reason the database check does during an outage; the two should answer alike.
The development agent would revisit this if a poll can go stale for a transient reason that is not the database.

**Applied in the spec:** R-OPS-001 (the grace paragraph).

### Q-OPS-35 · TLS to the span collector

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The scheme decides, silently | `http://` is plaintext, a `ca_file` is ignored | Nothing to configure | Span metadata can leave in plaintext by a typo; a CA file that does nothing looks like protection |
| (b) https unless `tracing.allow_insecure` (chosen) | `http://` endpoint and `OTEL_EXPORTER_OTLP_INSECURE=true` need the switch; `ca_file` with `http://` is refused | Plaintext is a named decision (INV-20) | One more key |

**Choice:** (b), checked at load, also for the endpoint of the standard variables.

**Applied in the spec:** R-OPS-018, INV-20.

### Q-OPS-36 · Bootstrap anonymous read is the default endpoint's

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every endpoint that serves `api` | Same as before | Simple | An outside-audience endpoint with `api` in its surface opens `system.read` to anyone |
| (b) Default endpoint only, and only while it admits anonymous requests (chosen) | `Require` reads the endpoint of the request | The bridge cannot reach a further endpoint | None while the bridge exists (it goes with the identity milestone) |

**Choice:** (b). The load-time guard checks the `base_url` of every endpoint, not only `server.base_url`; a host below
`.localhost` counts as loopback (RFC 6761 reserves the name space), as `localhost`, `127.0.0.1` and `::1` do.

**Applied in the spec:** R-OPS-002 (the `system.bootstrap_anonymous_read` paragraph).

### Q-OPS-37 · Spelling of the authentication event names

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-AUTH-041 registers `auth.login.succeeded`, `auth.login.failed`, `token.rejected` and
`auth.session.ended`. The R-OPS-016 catalog listed the same events as `auth.login_succeeded`,
`auth.login_failed`, `auth.token_rejected` and `session.revoked`. R-OPS-014 makes a name permanent
once it ships, so the registry takes one spelling.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The R-AUTH-041 names | `<domain>.<object>.<event>` with the past-tense verb as the last segment; the page that owns the events names them | One rule across the registry (`authz.policy.created`, `endpoint.exposure.created`, `user.groups.synced`); the owning page is the one that carries the reason codes and the journal entries | R-OPS-016 and the dedup text of R-OPS-015 change |
| (b) The R-OPS-016 names | Underscored verbs (`auth.login_succeeded`) | No edit on this page | Two spellings of the same shape (`user.groups.synced` beside `auth.login_succeeded`); the journal table of R-AUTH-041 would change instead |

**Choice:** (a) — the names of R-AUTH-041. `session.revoked` becomes `auth.session.ended` with
`details.reason` `admin`.

**Rationale:** the owning page defines the event, its reasons and its journal entry, and the
registry rule of R-OPS-014 already allows three segments. The development agent would revisit this
if a SIEM integration ships against the other spelling before the registry freezes.

**Applied in the spec:** R-OPS-015 (`token.rejected` in the deduplication bullet) and the R-OPS-016
rows for the login, logout, token-rejection and session events.

### Q-OPS-38 · The first audit partitions and the retention row come from the migration

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-OPS-015 has `quader migrate` write `audit.retention_days` into `audit_policy` and call
`audit_maintain_partitions()`. The migration runner takes the database section of the configuration
only (`postgres.Migrate`), not the `audit` section, and an insert into `audit_event` fails without a
partition for its month.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Create the table, leave the row and the partitions to the runner | The migration is DDL only | The migration holds no data | Between the migration and the runner's follow-up step, and for as long as the follow-up step does not exist, every audit insert fails |
| (b) The migration seeds the row and creates the first partitions (chosen) | `00006_audit.sql` inserts `audit_policy` with the default of `audit.retention_days` (365) and calls `audit_maintain_partitions()` | The table is usable from the first migration on, with or without the runner step; the runner step becomes an update of one row | The default is stated in two places (the migration and the configuration default) |

**Choice:** (b). The runner's per-run write of the configured value and its call of the function stay
with the audit work (WP1.7); the audit-retention task and every replica's start-up call the function
as R-OPS-015 specifies. The function body needs a fixed `search_path` that names the configured
schema, which a `CREATE FUNCTION` cannot take from a variable, so the migration sets it with
`ALTER FUNCTION ... SET search_path` in a block. A third function, `audit_attach_partition(instant)`,
holds the attach procedure that `audit_maintain_partitions()` and `audit_create_partitions()` share;
nobody but the owner can execute it.

**Rationale:** the property that matters is that no insert meets a missing partition (R-OPS-015); (b)
gives it from the first migration. A runtime role that is not the owner (two-role mode) calls the
`SECURITY DEFINER` function and still cannot change a row or the retention.

**Applied in the spec:** R-OPS-015 (a paragraph under "When it runs").

### Q-OPS-39 · Where the retention write and the partition call belong

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-OPS-015 has `quader migrate` write `audit.retention_days` into `audit_policy` on every run, every
replica call `audit_maintain_partitions()` at start-up, and the `audit-retention` task call it daily.
Q-OPS-38 left the runner's write open because the runner had no `audit` configuration. In two-role
mode the runtime role holds only SELECT on `audit_policy`, so only the owner can write it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The migrate Job writes it (chosen) | `MigrateOptions.AuditRetentionDays` carries `audit.retention_days`; after the steps (or when none was pending) the runner updates the row when the value differs and calls the function, under the migration lock, as the schema owner | The only party that holds the privilege writes the row, so a compromised replica cannot shorten retention; the chart already runs the Job on every upgrade | A changed value waits for the next `quader migrate` |
| (b) Every replica writes it at start-up | The runtime login updates the row | A changed value applies at the next rollout without a Job | Impossible in two-role mode (`42501`), and in single-role mode it makes retention a runtime decision |
| (c) A worker task writes it | The `audit-retention` task reconciles the row | No dependency on the Job | Same privilege problem as (b): a task that runs as the runtime role cannot write |

**Choice:** (a) for the write, plus a reconciliation at start-up that never needs a privilege to
succeed: `Store.SyncRetention` reads the stored value, warns naming `quader migrate` when it differs
from the configuration, and writes it only when the login may (single-role mode, H-39). The
`audit-retention` task only calls the function. The migrate Job and a replica both warn for a value
below 90. `audit.retention_days: 0` (keep for ever) is a valid value, so the configuration's lower
bound is 0, not 1.

**Rationale:** R-OPS-015 already says the owner owns the row; the design question was only which
process is the owner at run time. The development agent would revisit this if a deployment ran the
Job with the runtime role in two-role mode, which the chart does not.

**Applied in the spec:** none; R-OPS-015 and R-OPS-017 already say it. The configuration default and
bound are in `internal/config/audit.go`.

### Q-OPS-40 · The event carries every column of the table

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The shared `audit.Event` of M1 had an actor, a subject, a source and details, and the table of
R-OPS-015 has more columns: `token_id`, `auth_method`, `endpoint`, `repository`, `path`, and the
outcome `denied`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Add the columns to the contract (chosen) | `Actor.TokenID`, `Actor.AuthMethod`, `Event.Repository`, `Event.Path`, `Event.Endpoint` and the outcome `audit.Denied`; a repository subject fills `repository` when the field is empty | The columns are first-class and filterable (R-OPS-017); additive, so no area breaks | The contract grows |
| (b) Put them in `details` | Producers write the values into the data | No contract change | The filters of R-OPS-017 (`repository`, actor) could not use the indexes; every area would invent keys |

**Choice:** (a). The contract's `break_glass` actor kind is stored as `breakglass` (the table's
spelling); every other kind is stored as given. An actor ID or token ID that is not a UUID is not
stored (the column is a `uuid`); the actor's name still is, which is how a system actor such as
`system:backup` is recorded.

**Rationale:** the columns exist for the query side; the cost of an additive field is lower than
that of unindexed filters. Revisit if a column is added to the table.

**Applied in the spec:** none.

### Q-OPS-41 · What the asynchronous writer does while PostgreSQL does not answer

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-OPS-015 bounds the buffer and says a full buffer writes the log copy and counts the drop. It does
not say what the batch writer does when a write fails.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep the batch and retry with a backoff (chosen) | The writer keeps its batch of at most 500 and retries after 0.5 s doubling to 10 s; the channel fills behind it; an event that finds it full is dropped to the log and counted | No event is lost to a short outage; memory stays bounded by `async_buffer` plus one batch; the request path never waits | Events behind a long outage are lost to the table (not to the log) |
| (b) Drop the failed batch | Write the log copy and move on | Simplest | A switchover of a few seconds loses events that were fine |
| (c) Spill to disk | Journal to a local file | No loss | State on the pod disk, which R-ARCH-032 forbids between requests |

**Choice:** (a). A batch the table refuses for its data (SQLSTATE class 22 or 23) is split: the rows
that insert are stored and each refused row is dropped to the log and counted, so one malformed
event cannot hold up the others. At shutdown (`Flush`) the writer drains the buffer and the open
deduplication summaries under the shutdown deadline; what it cannot write by then is written to the
log and counted as dropped. Events that never reached the table are always in the log stream; that
stream is the only copy of them (H-39 covers shipping it out).

**Rationale:** R-OPS-015 asks that "a drain or a rollout loses no event while PostgreSQL is
reachable"; (a) extends that to a short outage without unbounded memory. Revisit if the dropped
counter shows buffer overflow in a normal outage; the buffer size is `audit.async_buffer`.

**Applied in the spec:** none.

### Q-OPS-42 · Keys and bounds of the deduplication

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-OPS-015 names the dedup keys of `authz.denied` (principal, action, repository, path), of anonymous
denials (client address) and of `token.rejected` (token ID), but not what happens for a rejection
whose token ID is unknown, how many windows a replica holds, or what the summary counts.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Bounded in-process table; an unknown token ID keys by client address (chosen) | At most `audit.async_buffer` open windows; a key that finds the table full is written undeduplicated; `details.count` of the summary is the number of repeats | Memory is bounded under a scan; a well-formed token of unknown ID still collapses | A full table lets distinct keys through, which the bounded buffer then absorbs |
| (b) Unbounded table | One window per key | Exact | A scanner varying the path grows memory without limit |

**Choice:** (a). The first occurrence carries `details.count` 1, the summary carries the repeats and
`repeat_of`, so the sum over first events and summaries is exact; a summary's `occurred_at` is the
time the window closed. The type names `authz.denied`, `token.rejected` and `artifact.downloaded`
are known to the writer; the areas that own them register the types.

**Rationale:** the keys are those of the requirement; the bound follows R-OPS-015's "bounded".
Revisit if a measured scanner pattern needs a larger table than the buffer size.

**Applied in the spec:** none.

### Q-OPS-43 · Event time, event ID and the lookup by ID

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Amended** on 2026-12-28 by
[Q-BAS-52670](bastion.md#q-bas-52670--an-audit-event-is-written-in-the-last-step-before-its-commit-and-carries-the-time-of-that-step):
the time is the database's clock in the transaction's last step instead of its `now()`, and the ID is made in that step, so the two no longer
differ by the transaction's length.

A journal row takes the `occurred_at` of its event as `at`, and R-HA-054 says `at` is the
transaction's `now()` so that the replay margin covers transactions that started before the
snapshot. The event ID is a UUIDv7 that carries a time, and `GET /api/v1/audit/events/{id}` needs a
way to read one partition range instead of every partition.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `occurred_at` from the database, ID time from the producer (chosen) | A transactional event inserts `now()`; the ID is a UUIDv7 of the producer's clock; the lookup reads `occurred_at` within one hour of the ID's time | `at` is the transaction's time as R-HA-054 requires; the lookup prunes partitions | The two clocks differ by the transaction's length and the replicas' skew |
| (b) `occurred_at` from the producer | The Go clock | One clock | `at` is no longer the transaction's `now()` |
| (c) A second index on `id` | A global index | Exact lookup | Not possible on a partitioned table without the partition key; a scan of every partition otherwise |

**Choice:** (a). Asynchronous events take the producer's time at the moment of `Record`. Events of
one transaction share its time and sort by ID.

**Rationale:** the replay margin is defined on the transaction's time; the lookup window is generous
against transaction lengths bounded by the statement and idle timeouts. Revisit if a transaction
may run longer than an hour.

**Applied in the spec:** none.

### Q-OPS-44 · The audit query is one static statement per direction

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-ARCH-019 sends dynamic list queries to `listq`; the filters of R-OPS-017 are all optional.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Static statements with optional filters (chosen) | `ListAuditEventsNewest` and `ListAuditEventsOldest` in `queries/audit.sql`; an empty filter is `''` | sqlc checks them; the time range and the keyset row comparison always use the primary key | A generic plan cannot pick a filter index for a rare filter |
| (b) A `listq` builder | Assemble the `WHERE` per request | A plan per filter set | No `listq` exists yet; more code for a range-bounded query |

**Choice:** (a). Every query is bounded by `occurred_at` (default the last 24 hours), so the scan is
over the range's partitions through the primary key. Revisit if a filtered query over a long range
is measured slow; the move is to `listq` without a change to the Go signature.

**Rationale:** the bounded range keeps the cost proportional to the range, which is what R-OPS-017
asks of the export as well.

**Applied in the spec:** none.

### Q-OPS-46 · A finished job remembers the replica that ran it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A column `job.ran_by`, set by the claim | Migration 00009 adds it; `ClaimJobs` copies `locked_by`; the job and task lists join the replica registry for the name | `replica` of R-OPS-019 and the acceptance "its `replica` is always a worker pod" work after the job ended; one statement | A column on a hot table; a pruned replica row shows the instance UID |
| (b) Keep `locked_by` after the end | The completing statements stop clearing it | No column | `locked_by` is the lease owner; the reaper and the heartbeat treat it as such |
| (c) The handler records it in the result | Each kind writes the replica into its result | No schema change | Every kind must remember; failed jobs have no result |

**Choice:** (a). The claim sets it on every attempt, so a retried job shows the last replica.

**Rationale:** (b) would blur the lease. The development agent would revisit this if the job table grows an `event` history.

**Applied in the spec:** R-OPS-019 reads `replica` of a job and of `lastRun` from this column; [database.md](../developer/database.md) lists it under 00009.

### Q-OPS-47 · `secrets-reencrypt` is registered as a manual-only task whose body is empty until a sealed column exists

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Register it now | `jobs.TaskSpec.ManualOnly`; the trigger checks the key-ring precondition; the job reseals every registered column, which is none, and fails permanently naming the first column once one is registered | The API of R-API-049 and R-OPS-019 is complete and the precondition is testable; the gap is explicit | The reseal walk is not written |
| (b) Register it with the first sealed column | Nothing exists in M1 | No unfinished job body | `GET /system/tasks` lacks the manual-only task the acceptance names; the 409 path has no route |
| (c) Write the walk against a test table | A generic walk now | Complete | Dynamic SQL per column with no column to prove it on |

**Choice:** (a).

**Rationale:** The task, the precondition (`key_ring_incompatible`) and the list entry with `schedule: null` are what R-OPS-019 asks for in M1; the walk needs a real column to be written and tested against. The development agent would revisit this when the first feature registers a sealed column; that change writes the walk.

**Applied in the spec:** R-OPS-019: `ManualOnly` is the registration of a manual-only task, and a `maintenance.tasks.<name>` entry for it stops start-up and names the key. The task table gains `idempotency-cleanup`.

### Q-OPS-48 · The task list is paginated by name

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Cursor pagination over the sorted registry | The envelope and cursor of R-API-010, key `[name]` | One list convention; walkable with `limit=1` as R-API-051 asks of every list | A fixed, small list is paged |
| (b) One answer | `{items}` as the replica list | Simple | R-API-051's walk over "every list operation" |

**Choice:** (a). The registry is identical on every replica of a release; during a rolling upgrade, tasks of the newer release may be missing from or extra in a page, as any list that changes during a traversal.

**Rationale:** One rule for lists. The development agent would revisit this if the registry grows large.

**Applied in the spec:** R-OPS-019: `GET /api/v1/system/tasks` takes `limit` and `cursor` and answers the envelope.

### Q-OPS-49 · Events carry the source of the request they were made in

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

A domain package below the edge cannot read the request, so the events of authorization, identity and repositories had an actor and no source: no client address, no trace ID. R-OPS-015 keys the deduplication of an anonymous refusal on the client address, and R-OPS-017 filters on `traceId` (the `X-Request-Id` the client received).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every producer fills it | Each package gets the address and the trace ID passed down | Explicit | Every signature in every domain package grows, and one forgotten call leaves an event without a source |
| (b) The recorder completes it | The composition root wraps the recorder (`v1.WithRequestSource`): an event recorded with a request context gets the client address, the trace ID and the endpoint when the producer left them empty | One place; a field the producer set stays; nothing is added outside a request | The context must reach the recorder call, which `Record(ctx, ev)` and `RecordTx(ctx, tx, ev)` already take |
| (c) Leave it | Events carry no source | No change | Anonymous refusals are keyed without an address; `traceId` finds only the events whose producer was the API layer |

**Choice:** (b).

**Rationale:** the events exist to answer "who, from where"; the answer must not depend on each author remembering. The development agent would revisit this if a producer runs on a goroutine that outlives the request, whose context would be cancelled but still carries the values (it does).

**Applied in the spec:** none.

### Q-OPS-50 · The shape of the audit operations

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Question | Choice |
|---|---|
| Page size of the query | `limit` 1 to 1,000, default 100 (R-OPS-017), not the general `api.page_size_max`; the cursor holds `(occurredAt, id)` and the fingerprint of the filters |
| The permission | `audit:read` (R-AUTHZ-010; the auditor and security administrator roles and the administrator hold it) |
| A malformed `from` or `to`, an unknown `category` or `outcome`, a repeated single-valued parameter, an unknown parameter | `400`; a range that ends before it starts is `400 invalid_audit_range` |
| The export range | Both bounds are required but declared optional in the document, so that a missing bound answers `400 invalid_audit_range` (R-OPS-017) and not the generic 400 of the generated wrapper |
| Order of the export | `audit.exported` is committed in a transaction of its own before the first byte; if it cannot be written nothing is streamed. Then keyset batches of 1,000, oldest first, each one query on a connection that is back in the pool before the batch is written |
| A batch that fails while streaming | The handler aborts the response (`http.ErrAbortHandler`), so the chunked answer ends without its terminating chunk and the client sees a cut export; the client resumes with an inclusive `from` as R-OPS-017 describes |
| CSV | One header row, 21 columns, `details` as JSON text; a cell that starts with `=`, `+`, `-`, `@`, a tab, a carriage return or a line feed gets a leading apostrophe, because user agents and paths are client input and an export is opened in spreadsheets |
| The outcome of `authz.denied` | `denied` (it was `failure`); the filter `outcome=denied` finds refusals (Q-OPS-40) |
| Reading the trail | The export writes `audit.exported`; a query or a read of one event wrote nothing until [Q-OPS-474](#q-ops-474--a-read-of-the-trail-is-an-event-once-per-reader-query-and-window) made it `audit.read` |

**Choice:** the shapes the table lists: pages of 1 to 1,000 events, the capability `audit:read`, `400` for a malformed parameter, both bounds of an export required, `audit.exported` committed before the first byte and batches of 1,000, a cut answer when a batch fails, a CSV with guarded formula cells, the outcome `denied` for `authz.denied`, and no event for a read (since Q-OPS-474 a read writes `audit.read`).

**Rationale:** each follows R-OPS-017 where it is explicit and keeps a long export from holding a transaction. The development agent would revisit the cut export if a client library cannot tell an aborted chunked answer from a complete one.

**Applied in the spec:** R-OPS-017: the capability is written `audit:read`.

### Q-OPS-62 · The order of the audit events of one operation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

An update that narrows a repository records `repository.updated` and `repository.narrowed` in one transaction. Both take the
transaction's `now()` as `occurred_at`, and the listing and the export order by `(occurred_at, id)`. The ID was a UUIDv7 with 12
random bits after the millisecond, so two events built in the same millisecond sorted in either order: an operator's listing
showed the pair reversed about once in two, and an integration test that expects `updated` before `narrowed` failed on CI (F-103).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The test finds events by action | Order is not promised | No product change | The listing shows an operation's events in a random order; R-OPS-017 promises an order by `(occurred_at, id)` and an operator reads a trail as a sequence |
| (b) A sequence column | Order by a database sequence | Order across replicas | A schema change on the partitioned table and a hot sequence for every event |
| (c) Monotonic IDs per process (chosen) | The 12 bits after the millisecond are a counter (RFC 9562, method 1), started at random below 2,048 for each millisecond | No schema change; the ID stays a UUIDv7 that carries its time; one transaction runs on one replica, so its events are ordered | Order across replicas is not promised; a counter spent within one millisecond moves the stream to the next millisecond |

**Choice:** (c) (`internal/audit/uuid.go`).

**Rationale:** the events of one operation come from one replica and one transaction, which is exactly what a process-wide
counter orders. An ID whose time lies up to a few milliseconds past the request stays far inside the hour `Get` reads around it.
The development agent would revisit it (b) if a listing must order events of different replicas.

**Applied in the spec:** R-OPS-015 (order of the events of one operation).

### Q-OPS-91 · Login secrets in request URLs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The request log writes the request URI with the parameters of `log.request.redact_query_params` redacted. The OIDC callback
carries the authorization code and the flow's `state` in its query, and neither is on the list, so every login left them in
the log.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Add `code`, `state`, `session_state`, `id_token_hint` to the default list | Configurable as the others | One mechanism | `state` is also the filter of the token listing and the job lists, which the log would no longer show; an operator who sets the list replaces the default and loses them again |
| (b) Fixed patterns (chosen) | The whole query of `/auth/oidc/<provider>/callback` and the value of `id_token_hint` anywhere, like the `/auth/cli/` rule | Always on, whatever the configuration; nothing else hidden | Two more patterns in the scrubber |

**Choice:** (b) (`internal/observability/redact.go`).

**Rationale:** the callback's query has no value worth logging, and a login secret must not depend on an operator keeping a
default. The development agent would revisit (a) if another route takes a secret in a generic parameter name.

**Applied in the spec:** R-OPS-013 (rule 3).

### Q-OPS-152 · One actor and one source for every audit event of a request

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Q-OPS-49 chose that the recorder completes the source of an event from the request. The actor was built five ways and some lacked the
token ID and authentication method; the User-Agent was filled by hand in some places only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each producer builds both | As before | No shared code | Drift |
| (b) One path (chosen) | `caller.SourceFrom(ctx)` (the chain carries the User-Agent in `RequestInfo`) feeds `completeSource` and every hand-built source; `v1.ActorFrom(caller.Principal)` sits next to `SubjectFrom`; `principal.IDOrEmpty` is the one rule for a principal ID in an actor. The three Caller types (`repository.Caller`, `principal.Caller`, `files.Caller`) stay, because each carries other inputs, and all take their actor from `ActorFrom`, so each carries the token ID and the method | One definition | Three Caller types remain |

**Choice:** (b).

**Rationale:** not mechanical to merge the Callers (role holders, subject and endpoint). The development agent would revisit this when the
request-scoped handle of the architecture review is introduced.

**Applied in the spec:** none (R-OPS-015 already names the fields).

### Q-OPS-153 · The fold of the cache invalidations is the scheduled task `proxy-invalidation-fold`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-REPO-045 asks for a background job on the `worker` role that folds the invalidation rows into the metadata entries and deletes the rows that are no longer needed. R-OPS-019 lists every task by name, schedule and owning page.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A scheduled task, every five minutes, exclusive | The scheduler enqueues the job; at most one run is queued or running; it folds every unfolded row and deletes what is due | Fits the task framework, the manual trigger and the job list; one run at a time | Up to five minutes between the call and the rewrite of the expiries |
| (b) A job per invalidation, enqueued in the inserting transaction | The call enqueues its own fold | Folds at once | Repeated invalidations queue repeated jobs that all fold the same entries; the retention deletions still need a task |
| (c) A loop in every replica | Each `worker` replica folds on a timer | No scheduler | All workers fold the same rows, and the loop is outside the job list |

**Choice:** (a), with the schedule `*/5 * * * *` as the default of the package. `maintenance.tasks.proxy-invalidation-fold` overrides it, and `POST /api/v1/system/tasks/proxy-invalidation-fold/run` starts a run.

**Rationale:** the delay costs nothing that a reader notices, because every request applies the in-memory rows (R-REPO-045); the fold only shortens the stored expiries so that a restored or cold replica and the cache view agree, and it bounds the life of the rows. The development agent would revisit the period if the table of rows grows beyond what five minutes of invalidations produce.

**Applied in the spec:** the task table of R-OPS-019.

### Q-OPS-154 · The change payload of `cache_invalidation` carries the whole row

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-REPO-045 says the inserting transaction calls `cluster.Notify("cache_invalidation", …)` with the repository id. A replica that learns of a change from the poll must act on it, and a change message holds 1 KiB at most (R-ARCH-018).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The repository id only | The replica reads the rows of the repository after every change | Tiny payload | A query between the change and its effect, on every replica, for every invalidation |
| (b) The row as plain JSON | `{repo, id, prefix, scope, created}` | No query | `json.Marshal` writes `<`, `>` and `&` as six bytes, so a 256-byte prefix can exceed the limit |
| (c) The row with the prefix as base64url, and a kind | `{"k":"add","r":<repo>,"i":<row id>,"p":"<base64url>","s":"<scope>","t":<created, µs>}`; `{"k":"del","r":<repo>}` after a deletion by the fold task; `{"k":"virt","r":<virtual repo>,"p":"<base64url>","s":"<scope>"}` for a virtual repository | No query for a new row; a deletion makes a replica read once; the longest prefix fits (about 450 bytes) | The prefix is not readable in the change log |

**Choice:** (c), payload version 1. A consumer ignores a kind it does not know, and the Set reloads on one.

**Rationale:** with (c) the invalidation is in force the moment the poll applies the change, which the bound of R-OPS-021 needs. The development agent would revisit the encoding if the change log is to be read by people.

**Applied in the spec:** the in-memory bullet of R-REPO-045 (by reference).

### Q-OPS-155 · The entry list is open to a holder of `repositories:read-config` or of `manage`, decided in the handler

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-REPO-032 lets a holder of `repositories:read-config` or of `manage` on the repository list the cache entries. The declaration `x-quader-permission` of R-API-008 has one form per operation (a capability, a role or an action) and no "either".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Declare `manage` | The shared step decides it | Declarative | Refuses the holders of `repositories:read-config` that the page names |
| (b) Declare `repositories:read-config` | The shared step decides it | Declarative | Refuses a manager of the repository |
| (c) Declare `authenticated` and decide in the handler | The handler asks `repositories:read-config`, then `manage` on the repository, on the index of the request; the exposure ceiling of the endpoint binds both | Both holders are admitted with the tools that exist | One operation decides outside the shared step, as the repository read does |
| (d) A new "any of" form | The declaration lists several forms | Declarative | Changes the contract of R-API-008 for every operation |

**Choice:** (c). The list is for remote repositories (`400 not_applicable` otherwise), `kind` is `metadata` (default) or `artifact`, and the cursor holds the path and the variant of the last entry.

**Rationale:** (d) is the better form once a second operation needs a disjunction; one operation does not justify it. The development agent would revisit this at the second.

**Applied in the spec:** R-REPO-032; the row of the entry list in R-API-024 (no change of wording needed).

### Q-OPS-156 · The system status shows a maintenance mode only when there is one

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OPS-004 (MVP) lists `maintenanceMode` in `GET /api/v1/system/info`, and the System status screen showed a row
"Maintenance mode: Off". The mode itself, R-OPS-024, is P1 and not built, so the handler set the constant `normal`, and the row
presented a state of a feature that does not exist (found on 2026-11-01). The spec settles the field for the MVP; it does not
settle the screen.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep the member in the contract at `normal`, hide the row while it is `normal` (chosen) | The API is as R-OPS-004 has it; the screen shows the row, with a warning, only for another value | No feature is suggested that is missing; no client changes when R-OPS-024 arrives; one condition in the template | A constant in the handler until the mode exists |
| (b) Implement R-OPS-024 | A `system_state` key, the write refusal in the shared step of the API and the formats, the banner, the audit event, the metric | The mode is real | A cross-cutting P1 feature: every write path refuses, in the files, package and management operations; not a defect fix |
| (c) Read `system_state` `maintenance_mode` and show it | The handler reads the key, which nothing writes | The member is "real" in the sense that it is read | Nothing can set it, so it is a constant with extra steps |
| (d) Remove the member from the API | The contract changes | Honest | Breaks R-OPS-004 and gives clients a change when the mode arrives |

**Choice:** (a). `internal/api/v1/handlers.go` keeps `maintenanceMode: "normal"` with a comment that names R-OPS-024; the openapi
description says so; the screen renders the row only when the value is not `normal`. The manual lists the missing mode under
limitations.

**Rationale:** the field is a contract the spec has fixed, and the screen should not display a state for a feature that is not there.
The development agent would revisit this when R-OPS-024 is built: the handler then reads the mode, and the row appears with it. Revisited by [Q-OPS-209](#q-ops-209--the-settings-answer-422-with-the-member-that-is-wrong-take-no-if-match-and-report-maintenancemode-from-the-store): the handler reads the store.

**Applied in the spec:** R-OPS-004 (note on the member). Code: `internal/api/v1/handlers.go` (`SystemInfo`),
`web/src/app/features/system/system-status.html`.

### Q-OPS-157 · The start-up renders the manual on the first request and parses the API document once

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: step 9 of R-ARCH-024 (the client listener) rendered every page of the embedded manual through the README renderer and parsed the management API
document twice (the authentication area for its public operations, the listener for its route table). Measured with `-race`, the manual was about 1.2 s of
wall time of 1.7 s for the step, and the document 0.5 s each. On a CPU-limited CI runner with `-race` and other packages building at the same time the step
took longer than the 10 s the test harness (`start` in `internal/app/app_test.go`) allows, and `TestRoles` "role all …" failed with "not started". A replica
with a CPU limit pays the same on every start and every rollout before it can answer its probes.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Render the manual on the first request that needs it; parse the document once (chosen) | A `sync.OnceValues` shared by the endpoints (since R-API-054's site: the docs handler's `Load`); `App.apiDocument` | A replica is ready after the work it needs to serve; a site that cannot be rendered answers its pages with 503 and an error log (the test of `internal/manual` loads the same files, so a broken site never reaches a build) | The first page of the documentation pays the render once |
| (b) Render in the background after the start | A goroutine | Start-up is short, the first request is warm | CPU competes with the first requests on a limited pod; a failure is found late as well |
| (c) Raise the timeout of the test | 10 s to 30 s | None | Hides the cost, which a CPU-limited pod pays too |

**Choice:** (a). The manual's pages are static text, so nothing is lost by deferring them; the document is immutable and shared. The start-up check
(step 10) does not involve either.

**Rationale:** work a replica needs only for an optional feature should not delay its readiness, least of all under a CPU limit. The development agent would
revisit this if the first manual request showed up in latency reports, then with (b).

**Applied in the spec:** this decision (step 9 of R-ARCH-024 binds the listener without rendering the manual; the text of that step needs no change). Code: `startClient` and `apiDocument` in `internal/app/app.go` (once per process since
[Q-ARCH-583](architecture.md#q-arch-583--a-process-parses-the-management-api-document-once-whatever-number-of-apps-it-runs), not once per `App`),
`docsHandler` in [wire_docs.go](../../internal/app/wire_docs.go). Test: `TestR_API_054_TheSiteIsRenderedByTheFirstRequest` ([docserver_test.go](../../internal/docserver/docserver_test.go)).

### Q-OPS-158 · The mirror's metric families carry the repository and no package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Families per repository (`repo`) with closed enumerations for outcome, result and reason; gauges of the state read from PostgreSQL (chosen) | Ten families of R-REPO-057 | Bounded cardinality: one series per mirrored repository and label value; every worker reports the same state | No per-package view in metrics; that is the status and the audit trail |
| (b) Also a `package` label | Per package | Fine-grained | Unbounded cardinality (R-OPS-007) |
| (c) Only the status API | No metrics | Nothing to keep | Alerts would have to poll the API |

**Choice:** (a). The counters are exported by the process that runs the pass, the gauges marked "read from PostgreSQL" by every
process that claims the queue `mirror`, read at most once per 30 s.

**Rationale:** R-OPS-007's cardinality rule; the repository is the unit an operator acts on. The development agent would revisit
it if mirrors per installation grow into the hundreds.

**Applied in the spec:** R-OPS-008 (the families); [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-057.

### Q-OPS-159 · The mirror writes pass events, and its fills are populate events

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Five `mirror.*` types for requests, ends, failures, bounds and rate limits; the fills as the populate event of a cache fill (chosen) | R-OPS-016's rows | The trail says who asked for a pass, how each ended and why it stopped, and how every file entered the cache; the rate-limit event is bounded to one per pass and hour | Many populate events for a large pass (Q-REPO-145) |
| (b) One event per pass only | Few rows | Cheap | The trail does not say how a file entered the cache |

**Choice:** (a). `mirror.pass_requested` is transactional; the pass's events are asynchronous, written by the system in the
process that runs the pass; none is a webhook hook in the MVP.

**Rationale:** the owner asked for the mirror's fills to be audited like cache fills; the pass events make the trail readable.
The development agent would revisit the hook column when webhooks (R-OPS-037, P1) are built.

**Applied in the spec:** R-OPS-016 (the rows); [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-057. The types are
registered by the work packages that write them (Q-ARCH-288).

### Q-OPS-160 · Two alerts for mirrors: failing and stale

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `QuaderMirrorFailing` (three failed attempts in 6 h and no complete pass) and `QuaderMirrorStale` (no complete pass for three intervals plus an hour) (chosen) | From the counters and two gauges | Catches a broken upstream and a mirror that never finishes (no process claims its queue, endless rate limits) without firing on one bad night | A bound that holds a mirror does not alert; the status shows it |
| (b) Also an alert on every rate-limit wait | Loud | Visible | Throttling is the designed path; it would fire on every busy upstream |
| (c) No alerts | The status only | Quiet | A dead mirror goes unnoticed until a build needs it with the upstream down |

**Choice:** (a), both severity `warning`, rendered with the others by [ha-and-helm.md](ha-and-helm.md) R-HA-045.

**Rationale:** a mirror exists for the day the upstream is down, so a mirror that silently stopped is the failure worth an alert.
The development agent would revisit the thresholds after the first installations run mirrors.

**Applied in the spec:** R-OPS-046 (the rows).

### Q-OPS-161 · Which role values the registry, the metrics and the logs carry after the cut

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the registry's `roles` is a text array (`{web}`, `{worker}`, `{all}`), the ServiceMonitor copies `role` from the pod
label `app.kubernetes.io/component` (Q-OPS-13), and every log record carries `role`. The cut adds `api` and `packages` and
keeps `web` as the upgrade bridge ([architecture.md](architecture.md) Q-ARCH-295).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The role name as given to `--role`: `api`, `packages`, `worker`, `web`, `all`; the pool in `pool` (chosen) | One vocabulary in the registry, the series, the logs and the pod label | A series, a registry row and a log line of one pod say the same; a dashboard groups by one label | Dashboards and alerts that select `role="web"` need the new values after the cut |
| (b) `web` for both `api` and `packages`, the role in a second label | Old dashboards keep working | No query change | Two labels for one fact; `role="web"` would no longer tell the trust domains apart |
| (c) `roles: ["api","packages"]` for the bridge `web` | The array holds the families' roles | Counts per role need no special case | The bridge would appear in two groups of the status screen and twice in per-role counts, and replicas of a release before the cut still register `{web}` |

**Choice:** (a).

**Rationale:** the role is the process's identity, and keeping one vocabulary is what makes per-role counts, alerts and the
status screen agree. `web` stays a value for the bridge and for replicas of a release before the cut during an upgrade. The
development agent would revisit this if a dashboard the chart ships depends on `role="web"`; none does today (R-HA-045
renders no dashboard).

**Applied in the spec:** R-OPS-003 (the `roles` column, the example, the criteria, the counts of the fetch shares), R-OPS-004
(`replicas.roles`), R-OPS-006 (`quader_build_info{role}`); [ha-and-helm.md](ha-and-helm.md) R-HA-045;
[api-and-ui.md](api-and-ui.md) R-UI-038.

### Q-OPS-165 · The fetch share's count is a component of its own, over the registry

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the limiters of the client listener divide their per-replica share by the live replicas of the process's own role and pool
([internal/app/replica_count.go](../../internal/app/replica_count.go)); R-REPO-040 divides `limits.maxConcurrentFetches` by the live
replicas that fill client misses, whatever their pool (Q-ARCH-297). The open question of the work package was whether the proxy
takes a count of its own.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `cluster.FillCount`, a component over the control connection that counts `packages`, `web` and `all` rows of every pool, refreshed with the heartbeat (chosen) | The proxy's `Options.Replicas` is its `Get` | The budget is an installation-wide bound, so the count must not depend on the pool of the process; the limiters keep their rule | A second count loop (one query per heartbeat interval) |
| (b) Widen the limiters' count to the fill roles | One count | One query | The fallback share of an endpoint rate-limit class would count replicas of other pools that do not serve that endpoint, and a share would be too small |
| (c) Count per pool | Each pool its own budget | Isolation | The budget would multiply with the number of pools |

**Choice:** (a). A failed read keeps the last value and n is at least 1, as for the limiters. The component is
`NewFillCount(controlConnection, system.heartbeat_stale_after, system.heartbeat_interval)`; the composition root passes its `Get` as
`proxy.Options.Replicas` and starts it with the other components of the step that builds the proxy engine.

**Rationale:** the two counts answer different questions (a rate share per serving pool, a budget per installation). The
development agent would revisit this if `api` replicas begin to fetch.

**Applied in the spec:** R-REPO-040 (the count), R-OPS-003 (the counts the registry gives). Code:
[internal/cluster/replica_roles.go](../../internal/cluster/replica_roles.go), `CountFillingReplicas` in
`internal/meta/postgres/queries/cluster.sql`. Tests: `TestR_REPO_040_FillCountIsAtLeastOne`, the subtest of `TestSlots`, and the
integration test `TestReplicaRegistryRoles`.

### Q-OPS-166 · The registry refuses a role outside its vocabulary, and every role's key ring counts

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-OPS-161 fixes five role values. The registry took any non-empty string, and the key-ring rule of R-API-049 counted the
rings of `web`, `worker` and `all` only, which after the cut would have left `api` and `packages` replicas out of the
compatibility check although `packages` opens the secrets of the remote repositories it fetches with.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `NewRegistry` accepts the five values and the key-ring rule counts every registered role (chosen) | One vocabulary, checked where it is written | A typo in a role cannot reach the registry, the metrics and the logs | A new role needs one edit in `cluster.ValidRole` |
| (b) Accept any string | No check | None | A role that no screen or count knows |
| (c) Count only the roles that hold the login secrets | Narrower rule | Smaller | A `packages` replica with a ring that lacks a key could not open a remote repository's secret and nothing would warn |

**Choice:** (a).

**Rationale:** the role is the identity of the process (Q-OPS-161). The development agent would revisit this if a role that
never opens secrets is added.

**Applied in the spec:** R-OPS-003 (the roles), R-API-049's rule through `opensSecrets`. Code: `cluster.ValidRole`,
`internal/api/v1/encryption_api.go`. Tests: `TestR_OPS_003_RegistryRefusesAnUnknownRole`, `TestR_OPS_004_RingsOfEveryRole`.

### Q-OPS-167 · QuaderMirrorFailing reads "no complete pass" with `unless`, not with `== 0`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The rule of R-OPS-046 is `increase(failed) >= 3 and increase(complete|partial) == 0`. A mirror that has never completed a pass has no series with these outcomes, and `and` with an empty vector is empty: the alert would never fire for the mirror that most needs it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `(failed >= 3) unless on (repo) (complete|partial > 0)`; superseded by Q-OPS-171: the alert reads the failures in a row (chosen then) | Fires for a mirror that never completed; silent when a pass completed in the window | The same intent, a form that works with absent series | The expression differs from the first wording |
| (b) The wording of R-OPS-046 | Verbatim | No change | Silent for a mirror without a completed pass, unless the series exist at 0 |
| (c) Create the complete series at 0 and keep `== 0` | Verbatim | No change to the rule | Depends on every process having created the series before the failure |

**Choice:** (a), together with Q-OPS-168; Q-OPS-171 replaces the expression because a window of 6 h loses a mirror whose back-off spaces the failures 6 h apart.

**Rationale:** the alert is for a mirror that does not work. The development agent would revisit it if the families change.

**Applied in the spec:** R-OPS-046 (the row). Chart: [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl), promtool tests in [rules_test.yaml](../../deploy/helm/quader/tests/rules_test.yaml).

### Q-OPS-168 · The series of a repository exist at 0 from the first pass attempt

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`increase()` of a counter that first appears with the value 1 is 0 for that first sample, so the first failure of a new mirror would be invisible to `QuaderMirrorFailing`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The engine creates every series of the repository (kind × outcome, result, reason, bytes, waits, pre-emptions) at 0 when a pass attempt begins (chosen) | The first event of every kind is an increase | Bounded: the label sets are closed | A repository that never runs a pass has no series |
| (b) Create them when the mirror mode is turned on | Earlier | Series before the first attempt | The process that sees the change is not the process that runs the pass |
| (c) Create on first use | Nothing to do | Fewest series | The first failure is lost for `increase()` |

**Choice:** (a). `quader_mirror_last_complete_pass_timestamp_seconds` counts the end of the last pass that ended `complete`, `partial` or `bound_reached`, so that a mirror held by its bound is not stale (Q-OPS-160).

**Rationale:** cardinality stays one series per mirrored repository and label value (Q-OPS-158). The development agent would revisit it if the families grow.

**Applied in the spec:** R-REPO-057, R-OPS-008. Code: `metrics.go` (`touch`). Test: `TestR_REPO_057_TheSeriesExistAtZeroFromTheFirstAttempt`.

### Q-OPS-169 · The three gauges read from PostgreSQL are one database gauge source, and the interval gauge comes from the snapshot in the same evaluation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-REPO-057 asks for the gauges to be read from `mirror_state` at most once per 30 s in every process that claims the queue mirror; the configured interval is not in `mirror_state`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One `observability.GaugeSource` named `mirror`, registered by the area `mirror` (roles `worker` and `all`): the pending names and the last end from one statement, the interval from the repository snapshot, all evaluated with the others every `metrics.db_gauge_interval` (chosen) | No second timer; the cadence and the failure handling of the other gauges; every such process reports the same values | A `worker` that excludes the queue by configuration still exports them | The interval and the state are read at different instants |
| (b) A collector of its own | Own timing | Independent | A second cache and a second failure path |
| (c) Read at every scrape | Fresh | No cache | The load depends on the scrape rate, which Q-OPS-18 forbids |

**Choice:** (a).

**Rationale:** the framework already solves the problem. The development agent would revisit it if a process may claim the queue without wiring the area.

**Applied in the spec:** R-REPO-057, R-OPS-008. Code: `metrics.go` (`GaugeSource`), `internal/app/wire_mirror.go`. Test: integration `TestR_REPO_057_TheGaugesReadFromPostgreSQL`.

### Q-OPS-170 · The pass events carry the system as actor, a host and no URL, and mirror.pass_completed is written for every end of an attempt but a failure and a deferral

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Q-OPS-159 fixes the four asynchronous types; what their details and their actor hold, and which end writes which, is open.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Actor `system` named `mirror`; subject and repository column the repository; `mirror.pass_completed` for `complete`, `partial`, `bound_reached`, `offline`, `stopped`; `mirror.pass_failed` for a failure of the attempt (reason: its code); no event for a deferral, which `mirror.rate_limited` already says; details hold counts, codes and the host name of the upstream, never a URL, a package name or a message (chosen) | The trail says how every attempt ended; nothing in it can leak a path or a credential | The error text is in the state and the status (also reduced to hosts), not in the trail | A reader of the trail needs the status for the text |
| (b) The error message in `mirror.pass_failed` | Self-contained | More context | A message may carry a URL of the upstream with a token in its query |
| (c) An event per deferral | Complete | Every end an event | A throttled mirror writes one per long wait on top of `mirror.rate_limited` |

**Choice:** (a). `sanitize` reduces every URL in a recorded message to its host.

**Rationale:** R-REPO-056 says `errors.lastMessage` names hosts, never a URL; the trail follows the same rule. The development agent would revisit it if operators ask for the message in the trail.

**Applied in the spec:** R-REPO-057, R-OPS-016 (the rows). Code: [events_mirror.go](../../internal/audit/events_mirror.go), `end.go`. Tests: `TestR_REPO_056_AMessageKeepsTheHostOfAnURLAndNothingElse`, integration `TestR_REPO_053_AnUpstreamThatFailsEveryDiscoveryRequestBacksOffAndTheNextPassAfterItsRecoveryCompletes`.

### Q-OPS-171 · The alerts read two gauges that every process exports: the failures in a row and when the mirror next acts

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Two reviews showed that the alerts of Q-OPS-160 do not fire where they should: `QuaderMirrorFailing` cleared after about seven hours while a mirror kept failing, because the back-off spaces the attempts six hours apart and the window was six hours; `QuaderMirrorStale` read a series that does not exist for a mirror that never completed a pass, for a queue that nobody claims (only the processes that claim it exported the gauges), for a deferral that lasts hours, and after a stopped or offline end overwrote the summary.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `quader_mirror_consecutive_failures` and `quader_mirror_next_pass_timestamp_seconds` from `mirror_state` through the database gauge source, exported by every role; Failing is `max(consecutive failures) >= 3`, the status's rule; Stale is `time() - next pass > 3600` for 30 minutes; no series for a paused or disabled mirror (chosen) | The same figure in the status and the alert; present from the first dispatch; independent of who claims the queue; a pass worked on moves its time forward | Two more families; a deferral longer than an hour is not stale because its next pass lies ahead | The time of a pass in progress is "its last write", a definition to learn |
| (b) A longer window and a gauge for the last complete pass only | Smaller change | Few new families | Never fires for a mirror that never completed, nor for an unclaimed queue |
| (c) Alerts from the job table | Sees a dead queue | No gauge | The job table is not in the metric families of R-OPS-008 |

**Choice:** (a). `quader_mirror_last_complete_pass_timestamp_seconds` stays, from `last_complete_pass_at` (Q-OPS-172), and `quader_mirror_interval_seconds` stays; neither is read by an alert any more.

**Rationale:** an alert must read what the status reads. The development agent would revisit the hour if mirrors with a very short interval are in use.

**Applied in the spec:** R-REPO-057 (the table), R-OPS-008, R-OPS-046 (the two rows), Q-OPS-160, Q-OPS-167 (superseded). Chart: [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl), [rules_test.yaml](../../deploy/helm/quader/tests/rules_test.yaml). Code: `metrics.go` (`GaugeSource`), `queries/mirror.sql` (`MirrorGauges`). Test: `TestR_REPO_057_TheGaugesCarryFailuresAndTheNextPassOfAMirrorInService`, integration `TestR_REPO_057_TheGaugeRowsCarryWhatTheAlertsRead`.

### Q-OPS-172 · The last complete pass is a column of its own, set by the outcomes complete, partial and bound_reached

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The gauge of the last complete pass was derived from `last_pass`, which every end overwrites; a stopped or offline end replaced the time of the last complete pass with a summary that has none.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `mirror_state.last_complete_pass_at`, set by an end whose outcome is `complete`, `partial` or `bound_reached` and by nothing else; the gauge reads it (chosen) | A pause or an hour of offline mode does not erase the last complete pass; a mirror held by its bound is current | One column in migration 00040, changed in place before it is pushed | `bound_reached` counts as complete although artifacts were left |
| (b) Keep reading `last_pass` | No column | No change | The value is lost at the next stopped end |
| (c) Only `complete` and `partial` | Stricter | The name is literal | A mirror at its bound would look unmaintained |

**Choice:** (a).

**Rationale:** the pass ended within its bounds. The development agent would revisit `bound_reached` if the status wants the two apart.

**Applied in the spec:** R-REPO-053 (data model), R-REPO-057. Code: `queries/mirror.sql` (`MirrorEndPass`), `end.go`. Test: integration `TestR_REPO_056_ATakeoverKeepsTheRequestAndTheWaitAndANewPassConsumesTheRequest`.

### Q-OPS-173 · The engine owns the meaning of pending names and of failing; the status and the gauge read them from it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The status counted every row of `mirror_pending` as pending packages, the gauge counted them regardless of a pass, and the engine counted the names with fewer than three attempts; "failing" was a constant of the API.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Pending is the names a pass still takes (attempts below `mirror.MaxPackageAttempts`) in the status and the gauge, the gauge only while a pass is in progress; failing is `mirror.FailingFailures`, which the API imports (chosen) | One definition per meaning, in the package that acts on it | The status's count drops names that failed three times; they are in `packagesFailed` | The API imports the engine's constants |
| (b) Copy the numbers | No import | Independent | The three drift, as they did |
| (c) Count every row everywhere | Simple | One query | The engine and the alert disagree with the status |

**Choice:** (a).

**Rationale:** the engine is the one place that knows what a pass takes. The development agent would revisit it if the API moves behind a port of its own.

**Applied in the spec:** R-REPO-056 (the status), R-REPO-057. Code: `store.go` (`FailingFailures`, `MaxPackageAttempts`), `queries/mirror_api.sql`, `internal/api/v1/mirror_api.go`. Test: integration `TestR_REPO_056_StatusOfEachState` (a name left after three attempts is not pending).

### Q-OPS-174 · The metrics label result of the items has a sixth value, refused

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Q-REPO-185 counts the artifacts a host refuses; Q-OPS-158 fixes closed label sets, so a new value is a decision.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `result="refused"` joins `stored`, `present`, `bounded`, `failed`, `preempted`; the reasons stay out of the labels (chosen) | Bounded cardinality; the refusals are visible apart from failures | The reason is in the log only | A sixth series per repository |
| (b) Count refusals as `failed` | No new value | Nothing to add | A removed version looks like a broken upstream |
| (c) A `reason` label | Detailed | Operators see why | Four more series per repository for a value that rarely changes |

**Choice:** (a).

**Rationale:** Q-OPS-158's rule is one series per repository and label value. The development agent would revisit it if operators ask for the reasons.

**Applied in the spec:** R-REPO-057, R-OPS-008 (the table). Code: `metrics.go`. Test: `TestR_REPO_057_TheSeriesExistAtZeroFromTheFirstAttempt`.

### Q-OPS-175 · The admin dashboard's runtime figures come from a snapshot each replica writes with its heartbeat

Status: **Decided by the owner on 2026-11-06.**

The owner asked for an instance dashboard as the first screen of the admin area, modelled on the admin dashboard
of the reference he showed: the replicas of each component, latencies, the connection to PostgreSQL and Valkey,
the storage the object store holds, the load of the components. The registry of R-OPS-003 and the facts of
R-OPS-004 had the replicas and the configuration, but no latency, no load, no check duration and no counts.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each replica measures itself over its heartbeat period and writes a small snapshot into the registry with its heartbeat; the API publishes it with the replica, the UI sums per role (chosen) | Current state everywhere | Works in every installation with what it already has; no replica asks another (R-OPS-003); one value per heartbeat interval; one added column | The current state only, no history |
| (b) Quader queries a configured Prometheus | Time series | Graphs and trends | Only where a Prometheus runs and is reachable; new configuration (address, credential, TLS) and a dependency |
| (c) Both | Snapshot, plus graphs where Prometheus is configured | Most complete | Twice the work |

**Choice:** (a). The snapshot (`replica.runtime`, an added jsonb column) holds the requests finished on the client
listener and their `5xx` share, the p50, p95 and p99 of their duration, the requests in flight, CPU time per second of
the window against `GOMAXPROCS`, memory held against the container limit, and the goroutines; each readiness check
carries the duration of its last run (`durationMs`, inside the existing `checks`). The counts come from
`GET /api/v1/system/overview` (R-OPS-004): static queries, the stored content from the maintained totals of
R-STOR-003 rather than a sum over the blobs, cached by the answering replica for 30 seconds. Trends and alerts stay
with the metrics of R-OPS-008.

**Applied in the spec:** R-OPS-003 (runtime snapshot, check duration), R-OPS-004 (overview), R-UI-038 (dashboard).
Code: `replica.runtime` (migration 00044), the heartbeat in `internal/cluster`, the snapshot in `internal/app`, the
overview handler in `internal/api/v1`; `web/src/app/features/system/dashboard.*`. Manual: [Admin dashboard](../manual/administer/dashboard.md).

### Q-OPS-176 · A mirror pass that outlives its repository's name records through a handle that the deletion of the series invalidates

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

The series of a repository that leaves the snapshot are deleted with its name (R-OPS-007). A mirror pass holds its repository
by ID (R-REPO-060), so a move renames the repository without ending the pass, and the pass kept recording under the name it
began with: it brought the deleted series back until it ended.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The pass records through a handle that `Metrics.Forget` invalidates under the lock the pass records under (chosen) | `Metrics.of` registers a handle by name; `Forget` marks the handles of the name and deletes the series in one critical section; each record takes the read lock and drops itself when the handle is marked; the pass releases the handle when it ends | Race-free: a record either precedes the deletion and is deleted with it, or is dropped; a repository that is created or moved back under the name later starts with a fresh handle; no growth beyond the passes in progress | A read lock per record |
| (b) The pass checks the snapshot for its ID under the name before each record | Reads the repository per record | No state in the metrics | A snapshot read per record, and a check followed by a write still races the deletion |
| (c) A generation counter per name in `Metrics` | `Forget` bumps it, passes compare | Small | One map entry per name ever forgotten, never freed; the same race unless locked as in (a) |

**Choice:** (a). **Rationale:** the deletion and the guard must be one critical section, and the set of names it holds must be
bounded by the passes that run. Revisit when another package keeps a long-running writer of a `repo` series.
**Applied:** R-OPS-007 (repository cap, the families delete their series with the name); `internal/mirror/metrics.go`
(`Metrics.of`, `Forget`, `repoMetrics.record`), `internal/mirror/pass.go` (the handle is released at the end of `run`).

### Q-OPS-180 · The last-success and last-failure gauges of the backup have no series until the event happened

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Always export, 0 for never | The gauges start at 0 | A value always exists | `time() - 0` fires `QuaderBackupStale` the moment a new installation starts, before its first backup is due; `0` is a timestamp in 1970 |
| (b) No series until the first success or failure (chosen) | `quader_backup_last_success_timestamp_seconds` and `quader_backup_last_failure_timestamp_seconds` are gauge vectors without a label; a replica sets them when a run of that outcome exists | The `absent` clause of `QuaderBackupStale` (R-BAK-014) means what it says; the rule for a first backup is the expected interval, not zero | A rule must handle the absent series: `QuaderBackupFailed` reads `max(last_failure) > (max(last_success) or vector(0))` |

**Choice:** (b). The other backup gauges are plain gauges; `quader_revocation_journal_pending` is registered by `journal.NewMetrics`, the others by `backup.NewMetrics`.

**Rationale:** R-BAK-014 already contains the absent clause, which only makes sense for a gauge that can be absent. The development agent would revisit this if a dashboard needs a zero.

**Applied:** R-BAK-014, R-OPS-008; `internal/backup/metrics.go`, `internal/journal/metrics.go`.

### Q-OPS-181 · The families of the backup lane are registered once per replica and set by a database gauge source without descriptors

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Const metrics returned by the gauge source | Like `quader_jobs_queued`: the source builds `MustNewConstMetric` values per evaluation | Same shape as the other database gauges; no series survives its row | The families are already contracts in `backup.Metrics` (Q-OPS-180: gauge vectors without a series until the event happened) and the backup pod sets the same fields |
| (b) Registered families, set by the source (chosen) | `registerBackupGauges` builds the families once (`laneMetrics`), and the source `backup` calls `gauges.Collector.Refresh`, which resets and sets the gauges; it returns no metric of its own | One definition of the names for the pod and the replicas; the reuse floor of 30 s lives in the collector | A failed evaluation leaves the previous values, like every database gauge source |

**Choice:** (b). The wiring is `internal/app/wire_backup_gauges.go`, called from `registerGauges`, so it covers every role that registers database gauges. The expected-interval gauge is set at registration, before the first evaluation.

**Rationale:** R-OPS-007 requires that a gauge is read from PostgreSQL in the background, never on a scrape; the source is that background step. `App.laneMetrics` is the one place that registers the families on the replica's registry: a second registration panics, so the worker that ships the journal must take `journal.Metrics` from it. The development agent would revisit this if a family of the lane needs a label set that outlives its row.

**Applied:** R-OPS-007, R-OPS-008, R-BAK-014; `internal/app/wire_backup_gauges.go`.

### Q-OPS-185 · The gauge of the platform check is read from the stored report by every replica

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The worker that ran the task sets the gauge | The family lives in that process | No stored state | Only one replica exports it; a restart of that worker drops the series until the next daily run, and `min()` over the replicas that report would read a gap as health |
| (b) The task stores its report in `system_state` (`backup_check`) and every replica sets `quader_backup_check_ok` from it in the database gauges (chosen) | The same path as the other gauges of the lane (R-BAK-014) | Every replica reports the same value; `max`/`min` are safe; the series survives a restart | One cheap read per gauge evaluation |

**Choice:** (b).

**Rationale:** The lane's rule is that gauges about shared state are read from PostgreSQL by every replica (R-OPS-007). The development agent would revisit this if the report grows beyond a few rows.

**Applied:** R-OPS-008, R-HA-023; `internal/backup/platform`, `internal/app/wire_backup_check.go`, `internal/app/wire_backup_gauges.go`.

### Q-OPS-182 · The clause of `QuaderBackupStale` for a backup that never succeeded reads its window from the chart

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `absent(last_success)` with a `for:` clause | The alert waits a fixed time | One line | A `for:` cannot follow `backup.expected_interval`; with the default of 24 hours it keeps a rule evaluation pending for a day, and Prometheus restarts reset it |
| (b) `absent(last_success) and on() max(expected_interval offset <window>)` with the window rendered from `config.backup.expected_interval` (chosen) | The expected-interval gauge exists on every replica from its start, so a value one window back means the replicas have reported for a whole interval, and no success series exists still | Fires exactly one interval after the first report, survives a Prometheus restart, and a young installation stays silent | The window is a literal in the rule, so the chart reads the same value as the replicas (a replica configured elsewhere with another interval keeps its own gauge for the other clause) |
| (c) A gauge for the age of the installation | The replicas export when the installation was created | No literal | A new family for one clause |

**Choice:** (b).

**Rationale:** The clause is the one of R-BAK-014 ("absent for longer than `expected_interval`"). The development agent would revisit this if the replicas gain an installation-age metric for another reason.

**Applied:** R-BAK-014, R-HA-045; `deploy/helm/quader/templates/_rules.tpl`, `deploy/helm/quader/tests/rules_test.yaml`.

### Q-OPS-186 · The `error` of a job is a declared object of `code`, `detail` and `attempt`

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: the job table's `error` column holds `{"code","detail","attempt"}` when a worker ends an attempt failed
(`internal/jobs/worker.go`), `{"code":"attempts_exhausted","detail":…}` from the reaper and `{"code":"cancelled"}` or
`{"code":"superseded"}` from the statements of `internal/meta/postgres/queries/jobs.sql`. The OpenAPI document declared `error` as
an open object, "a stable `code` and a sanitised message", and the UI read `error['code']` from a map. The jobs screen is to show
the detail and the attempt ([api-and-ui.md](api-and-ui.md) Q-UI-172). Nothing sanitises the detail centrally; it is the handler's
error text cut to 2,000 bytes.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep the open object and read `detail` and `attempt` as untyped members | No contract change | Nothing to generate | A member the screen depends on is in no contract, so a writer that renames it breaks the screen without a failing check; the description claims a sanitising that does not happen |
| (b) A schema `JobError` with `code` (required), `detail` and `attempt`, no other members, and a description that says what `detail` is (chosen) | `toJob` decodes the column into the generated type | The response check of R-API-002 holds every writer to the three members; the UI reads typed members; the description is true | One more schema; a member a future writer adds needs the schema first |
| (c) A separate endpoint for a job's error | The list stays small | — | A request per failed row for text of at most 2,000 bytes |

**Choice:** (b).
**Rationale:** the screen now depends on `detail` and `attempt`, and a dependency belongs in the contract the response check
enforces. The development agent would revisit this if a job kind needs structured error members of its own.
**Applied:** R-OPS-019 (the paragraph on a job's `error`). Code: `JobError` and `Job.error` in `api/openapi.yaml` with the generated
`internal/api/v1/gen` and `web/src/app/api/generated/schema.d.ts`; `toJob` in `internal/api/v1/jobs_api.go`.

### Q-OPS-187 · The result of a job is always a JSON object; `vuln-sync-osv` wraps its list of ecosystems in one

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: `RunOSV` stored a JSON array (one entry per ecosystem) as the job's result, while `Job.result` is declared `object | null`
and `toJob` decodes objects only, so the result of the one job that reports what it imported never reached the jobs API (it
answered `null`). Every other job kind sets an object.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `result` accepts any JSON value | The OpenAPI type of `result` widens to any value, `toJob` passes the raw value on | The producer stays as it is | Every client of the result must branch on the type; the generated types lose their shape (`unknown`); the summary of the jobs table has to handle arrays |
| (b) The producer sets an object `{"ecosystems":[…]}` (chosen) | One function changes, `RunOSV` in `internal/vuln/sync/run.go` | The contract stays an object for all kinds; a key can be added next to `ecosystems` without another shape change; the skipped result (`{"skipped":…}`) is already an object | The stored result of older runs is an array and is answered as `null` (no migration, pre-alpha) |

**Choice:** (b).
**Rationale:** one result shape for every kind is a smaller contract than a union, and the repository's other kinds already
follow it. The development agent would revisit this if a kind needs a result that is not a mapping.
**Applied:** R-OPS-019 (the paragraph after the table of the jobs API). Code: `RunOSV` in `internal/vuln/sync/run.go`. Tests:
`TestR_OPS_019_TheResultOfTheOSVSyncIsAnObject`, `TestR_OPS_019_TheResultOfAJobRowIsAnObject`.

### Q-OPS-188 · The statement metrics label by the sqlc query name and are recorded by the pool's query tracer

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `quader_db_slow_queries_total{query}` and `quader_db_query_duration_seconds{query}` are in the catalog of R-OPS-008, and
`metrics.slow_query_threshold` and `metrics.db_query_histograms` exist in the configuration, but no code exported the families. The catalog says
"name of the query in code" and leaves open what a statement without a name is, how a pipeline's batch is timed, the buckets, whether the
histogram family exists while the flag is off, and what a threshold of `0` means.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The pool's statement tracer records both families; the label is the sqlc name of the statement's `-- name:` header, `begin`/`commit`/`rollback` for pgx's transaction statements, `unnamed` for other inline SQL, `pipeline` for a batch (chosen) | `stmtTracer` ([internal/meta/postgres/stmttag.go](../../internal/meta/postgres/stmttag.go)) is installed on every pool and sees every statement with its text and its error | One place; every statement of the three pools is covered, a timeout included; the label values are the finite set of generated queries plus five (`begin`, `commit`, `rollback`, `unnamed`, `pipeline`) | A batch has no per-statement time, so it is one `pipeline` sample; inline statements (migrations, backup, advisory locks) share `unnamed` |
| (b) Wrap `q.DBTX` and time each generated call | The wrapper knows the generated function | Could carry the Go function name | Misses the inline statements and the batch; two layers to keep in step |
| (c) Label by a prefix of the SQL text | What the timeout tag does for a log line | No convention needed | Unbounded values: a statement with a different literal is a new series, which R-OPS-007 forbids |

**Choice:** (a).

- The label is the first word after `-- name:` in the statement, never the text. pgx's own `begin`, `commit` and `rollback` carry no name and
  are labelled by their verb: the `commit` of a cache fill is where a stalled replication shows (F-63). Any other statement without the header
  is `unnamed`. The backup's referenced-blob cursor, which stays open for the whole stream, is named `BackupReferencedBlobs`.
- A statement is timed from the tracer's start to its end, which for a query is the close of its result: a streamed cursor counts for as long
  as it is read. `CopyFrom` and `COPY` bypass the tracer and are not recorded.
- A statement counts in `quader_db_slow_queries_total` when it ran longer than `metrics.slow_query_threshold` from the tracer's start to its end,
  whether it succeeded or failed (a statement cut by `statement_timeout` is the slowest one). A threshold of `0` counts none; the validation
  `min=0s` leaves it open and a counter of every statement is what the histogram is for.
- `quader_db_query_duration_seconds` is registered only with `metrics.db_query_histograms: true`, so a replica without the flag exposes no
  series and no family. Its buckets run from a key lookup to the statement timeout: 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5,
  5, 10 and 30 s.
- A pipeline ([internal/meta/postgres/q/pipeline.go](../../internal/meta/postgres/q/pipeline.go)) is one round trip: the tracer times the
  batch from its start to its end and records it once as `pipeline`. Its statements are not recorded one by one.
- The families carry no pool label: the catalog gives `query` alone, and the pools of one replica share the names.

**Rationale:** the statement tracer is the one place that sees every statement of every pool with its error, and the names of generated
queries are a bounded set. The development agent would revisit the single `unnamed` label if a hot inline statement shows in the slow counter
(it would then get a name header), and the `pipeline` label if a pipeline's duration needs its steps.

**Applied:** R-OPS-008 (the two rows); [internal/meta/postgres/metrics.go](../../internal/meta/postgres/metrics.go),
[stmttag.go](../../internal/meta/postgres/stmttag.go), [internal/observability/metrics.go](../../internal/observability/metrics.go).
Tests: `TestR_OPS_008_TheStatementMetricsCountByTheNameOfTheQuery` (unit), `TestR_OPS_008_AStatementSlowerThanTheThresholdCountsUnderItsQueryName`
(integration).


### Q-OPS-196 · The failed-backup scenario kills the run's process with kill -9; the run is left abandoned, which the gauge counts as a failure

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OPS-046's acceptance criterion names "a backup run that exits `1`". Verified in this repository: [R-BAK-014](backup-and-restore.md) defines `quader_backup_last_failure_timestamp_seconds` as the newest `finished_at` of a `failed` or `abandoned` create run and the `lease_expires_at` of an active run with an expired lease; the exit code `1` (`ExitFailed`) is reached through `hold_lost`, `superseded`, `pool_damaged` or a store error after retries, none of which the suite can cause without damaging the installation or a defect.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Damage the pool so that the run exits 1 | A removed object of the pool | The exact exit code | The installation is damaged and the repair is the test's business; other alerts (`QuaderBlobMissing`) fire too |
| (b) Kill the process with kill -9 from the node during the copy, with a lease of 20 s and no retry (chosen) | The run stays active with an expired lease and the Job ends Failed | The failure the gauge counts. A force-deleted pod is not enough: its process gets a termination signal first and records the run `interrupted`, which is no failure (measured: the run of the first attempt was `interrupted`) | The run does not exit 1; the alert's path is the lease clause |
| (c) A run with a wrong target | A usage or foreign-target error | Exits non-zero | Exits 2 or 4, and may write no run row |

**Choice:** (b). `QuaderBackupFailed` fires, a later successful run resolves it, and the same test then lowers `config.backup.expected_interval` to its minimum of a minute with the CronJob suspended and sees `QuaderBackupStale` fire; the profile with its own interval resolves it.

**Rationale:** the alert reads the gauge, and the gauge counts abandoned runs as failures, so the scenario shows the alert for the failure a crashed pod produces, which is the failure operators meet. The development agent would revisit it if a harmless way to make a run end `failed` with exit 1 appears (a test hook of the backup command).

**Applied in the spec:** R-OPS-046 (acceptance criteria are met by the lease clause for the first of the two backup scenarios). Code: [alerts_test.go](../../test/e2e/alerts_test.go).

### Q-OPS-197 · The slow-Valkey criterion of R-OPS-045 is injected with CLIENT PAUSE and asserts the timeout counter and the circuit, not the 50 ms bound

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OPS-045 asks for a fault proxy that delays every Valkey command by 2 s, `quader_valkey_errors_total{kind="timeout"}` growing, the circuit opening, and no observation of `quader_valkey_command_duration_seconds` above `valkey.command_timeout` plus 50 ms. The dev stack has no fault proxy; E1.8 holds the commands with `CLIENT PAUSE`. The histogram's last bucket is 0.5 s, so an observation of 0.52 s lies in `+Inf`, as one of 5 s does: the bound cannot be read from the buckets.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Add a fault proxy to the dev stack | A TCP proxy with a delay between the replicas and Valkey | The criterion as written | A component of its own on the TLS links of Valkey |
| (b) `CLIENT PAUSE 4000 ALL` and the counter and the circuit (chosen) | The injection E1.8 uses | No new component; the counter and the circuit are what the criterion's first two clauses ask | The bound of 50 ms is not asserted |

**Choice:** (b), `TestAlerts_R_OPS_045_SlowValkey`. The bound of 50 ms stays with the integration test of the breaker ([breaker_test.go](../../test/integration/valkey/breaker_test.go)), which reads the duration in process.

**Rationale:** the criterion's e2e content is that a slow Valkey shows as timeouts and an open circuit. The development agent would revisit it if the histogram gets a bucket above the timeout.

**Applied in the spec:** R-OPS-045 (acceptance criteria). Code: [alerts_test.go](../../test/e2e/alerts_test.go).

### Q-OPS-198 · QuaderValkeyFailoverFlapping counts the changes within the hour instead of extrapolating them

Status: Decided by the development agent — selected from the options below; it stands until the owner objects.

Context: the alert means "more than two primary changes within an hour" (Q-OPS-15). `increase()` extrapolates over the window, so two changes could read above 2 and fire it: the scenario "Maintenance stays quiet" saw the alert after a planned failover and drain variant B.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep `increase()` and let the test tolerate two changes | The test's condition widens | No rule change | The alert fires on what its own definition excludes, in production as well |
| (b) Count: `max_over_time - min_over_time` of the counter over the hour (chosen) | The exact number of changes a replica saw | The alert says what it is defined to say | A replica that restarts inside the hour starts its count again; the other replicas still count |

**Choice:** (b). **Rationale:** a false page during planned maintenance is the failure this alert must not have. The development agent would revisit it if replicas restart so often that no replica sees a whole hour. **Applied:** [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl), R-OPS-046's table, the alert table of [ha-and-helm.md](ha-and-helm.md), `TestAlerts_R_OPS_046_MaintenanceStaysQuiet`.

### Q-OPS-207 · The banner and the maintenance mode propagate through the change area `cache`, and no migration adds an area

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OPS-024 and R-OPS-025 say the two settings "are propagated through the change area `system_state`", and the area table of R-ARCH-018 lists `system_state` as an area. No such area is registered: the first migrations seed the epoch rows of `cache`, `auth`, `authz` and the later areas, and a change area needs its `cluster_epoch` row from a migration. The same table gives `cache` the purpose "System settings, and flush requests". R-UI-033 (MVP) needs the two settings now.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Register the area `system_state` | A migration seeds its epoch row; `internal/sysstate` registers the area | The names agree with the text | A migration for one row; a second area for two keys that change a few times a year |
| (b) Use the area `cache` with the payload `{"kind":"system_state"}` (chosen) | The store notes the change in `cache`; its cache flushes on that kind and on a payload it cannot read | No migration; the table already gives `cache` this purpose; the poll of the change log carries it without Valkey | The text of two requirements names another area |
| (c) A poll of the table | Every replica reads `system_state` every second | No area | A query per replica and second for a value that almost never changes; not the mechanism of R-ARCH-018 |

**Choice:** (b). [internal/sysstate](../../internal/sysstate/store.go) keeps one cached copy of both keys (`MaxEntries` 1, `SafetyTTL` 30 s, as R-OPS-024 says), registered as the cache `system_state`; `Notify` in the writing transaction raises the epoch of `cache`, and the copy is flushed by a change of that area whose kind is `system_state`, whose kind is empty, or whose payload is unreadable, so the coarse reaction is the safe one. While the replica's poll of the change log is older than `auth.revocation_bound` the copy is not used and every question goes to PostgreSQL (the freshness gate of R-AUTH-023). The management API's reads (`GET /api/v1/system/banner` and `/maintenance`) always read PostgreSQL (R-API-052).

**Rationale:** the area exists for system settings, and a seed migration would only move the name. The development agent would revisit this when a third setting of the same kind arrives that needs a payload the flush cannot read coarsely, or when the table of R-ARCH-018 is regenerated from the registry.

**Applied in the spec:** R-OPS-024, R-OPS-025 (area name), the area table of [architecture.md](architecture.md) (row `system_state` replaced). Code: [internal/sysstate](../../internal/sysstate/store.go), [system_state.sql](../../internal/meta/postgres/queries/system_state.sql). Tests: `TestR_OPS_024_ReadOnlyMaintenanceMode`, `TestR_OPS_025_SystemBanner` ([test/integration/api](../../test/integration/api/system_state_test.go)).

### Q-OPS-208 · The read-only mode is refused at four places, by a default of refusal, and the banner write is refused with the rest

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OPS-024 lists what is refused and what still works. The writes enter through four doors: the management API's shared step (R-API-008), the format dispatcher (R-ARCH-011) for every package protocol and the registry root, the files service (`/files/`, the content routes), and the scheduler. The list "every mutating operation except those listed" can be a list of the refused or a list of the allowed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A list of the refused operations | Each write declares that it is refused | Nothing new is refused by accident | A new write is allowed until someone remembers; the mode fails open |
| (b) A list of the allowed operations (chosen) | `x-quader-maintenance: allowed` on the operations the spec lists; every other write is refused | A new write is refused until it is added on purpose; the default is the safe one | A new credential operation must be declared |
| (c) One middleware on the method | Every non-safe method is refused except a path list | One place | The evaluating POSTs of the API (policy validation, permission checks) and the Bastion probes would need a path list that duplicates the document |

**Choice:** (b).

- **Management API.** `x-quader-maintenance: allowed` is parsed with the other declarations ([document.go](../../internal/api/v1/document.go)) and is accepted on a method that is refused only. `maintenanceGate` in the shared step runs after the permission was decided and the owner-rights gate, so a caller who may not write is told 401 or 403 and learns nothing from the mode. The allowed operations are those the spec names (minting, rotating and revoking tokens of users, service accounts and Bastions, ending sessions, the CI token exchange, `PUT /system/maintenance`, the invalidation of a remote cache) and those that only evaluate (policy validation, permission check, exposure and mapping evaluation, upstream tests, the Bastion probes); `TestR_OPS_024_OperationsAllowedInMaintenanceMode` pins the list. `PUT /system/banner` is not listed by R-OPS-024 and is refused like every configuration write; an administrator who wants to change the banner switches the mode off first.
- **Format dispatcher.** After the coarse check, a route of kind Upload, Delete or Admin is refused in the format's own error shape ([dispatcher.go](../../internal/api/dispatch/dispatcher.go)).
- **Files service.** `Deploy` and `Delete` refuse after the decision and before the body is read ([files.go](../../internal/files/files.go)).
- **Scheduler.** A task with `Mutating` (`gc`, `gc-full`, the OCI sweep, the fold of cache invalidations) and every schedule a cleanup policy supplies is not enqueued; the slot is missed, not caught up. Runs in progress finish. The tasks of the sign-in, the audit retention and the advisory sync write their own data and continue.
- **Refusal.** `503 unavailable`, `Retry-After` from `retryAfterSeconds` (default 300), the operator's message as the detail (a default text when it is empty). A failure to read the mode refuses the write (fail closed); the scheduler treats it as "not read-only".
- **`cacheFill: false`.** The proxy engines take a `GlobalOffline` function that is true when the configured global offline mode is on or the mode is read-only without cache filling.
- **Not the deletion pause.** `quader admin maintenance pause-deletions` (R-HA-025, `internal/maintenance`) stops garbage collection only and is set by a restore; it is a different flag with a different key, read and ended through `/system/maintenance/deletions` and shown on Settings › Storage ([backup-and-restore.md](backup-and-restore.md) Q-BAK-130); its resume is a write refused while the mode is on.

**Rationale:** the safe default is the reason for the list of the allowed. The development agent would revisit the banner exception if operators ask to post a notice while the mode is on, and the list when a write path appears that none of the four doors sees: a route does not start (R-OPS-024), a background writer is
[H-809](../security/api-edge.md#h-809--a-background-writer-that-does-not-mark-itself-is-not-refused-in-the-read-only-mode).

**Applied in the spec:** R-OPS-024 (the four doors, the fail-closed read), R-API-008 (the declaration), the OpenAPI document (`x-quader-maintenance`, the `info` text). Code: [system_state_api.go](../../internal/api/v1/system_state_api.go), [authorize.go](../../internal/api/v1/authorize.go), [scheduler.go](../../internal/jobs/scheduler.go), [wire_keys.go](../../internal/app/wire_keys.go). Tests: `TestR_OPS_024_ReadOnlyMaintenanceMode` (integration, three web replicas and a worker, Valkey stopped).

### Q-OPS-209 · The settings answer 422 with the member that is wrong, take no `If-Match` and report `maintenanceMode` from the store

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OPS-024 and R-OPS-025 give `PUT` with a body and a `200`. R-API-012 asks every `PUT` and `PATCH` for `If-Match` unless exempt. R-OPS-004 lists `maintenanceMode` in the system information and Q-OPS-156 held it at `normal` until the mode exists.

**Choice:** both documents are single rows an administrator replaces, so the two `PUT` operations are exempt from `If-Match` (the last write wins, a repeat of the stored values changes nothing, writes no event and keeps the time and the name of the switch); a body that parses and fails validation answers `422 validation_failed` with the JSON pointer of the member (`/severity`, `/title`, `/message`, `/enabled`, `/mode`, `/retryAfterSeconds`); `enabled` and `mode` are required. The input schemas carry their defaults in the description, not as `default:`, because the generated types make a member with a default required. `GET /api/v1/system/info` reads `maintenanceMode` from the store, so the row of the system status (Q-OPS-156) now appears while the mode is `read_only`.

**Rationale:** a precondition on a document with no other writer protects nothing, and the audit event records what changed. The development agent would revisit the exemption if two administrators edit the banner concurrently often enough to need the conflict dialog of R-UI-042.

**Applied in the spec:** Q-OPS-156 (the revisit condition has come: the handler reads the mode), R-OPS-004. Code: [system_state_api.go](../../internal/api/v1/system_state_api.go), [handlers.go](../../internal/api/v1/handlers.go).

### Q-OPS-210 · A row that went stale while draining has signed off: the list leaves it out and the prune deletes it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the owner saw the system status red on a stack whose one process was healthy and asked that processes that are rotated
sign off and that an update does not turn the status red (W-13, 2026-11-18). A clean stop deletes its row (R-OPS-003). The two
rows that made his stack red were in the state `draining` with a stopped heartbeat: their processes had received `SIGTERM` and
were killed inside the drain delay, before the deletion. The same row is left when the deletion of the close phase is cut by its
deadline, for example against a stalled database (R-HA-011, Q-HA-202). Such a row was listed as `lost` for 24 h, until the prune,
though the stop was intended. The readers of the registry: the replica list and the system information (R-OPS-003, R-OPS-004),
the key-ring view and the precondition of `secrets-reencrypt` (R-API-049), the fetch share (`CountFillingReplicas`, R-REPO-040),
the per-replica rate-limit count, the contract-migration guard and the minimum version (R-HA-003), and the gauge
`quader_valkey_primary_views`. Every one of them except the list already counts only rows whose heartbeat is fresh.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The UI hides a stale `draining` row | The server lists it as lost; the screen leaves it out | No server change | The API keeps calling a stopped replica lost, and every other client (a script, the key-ring view) has to know the rule |
| (b) The list leaves a stale `draining` row out | `ListReplicas` lists a stale row only when its last state is not `draining`; `lost` means a replica that ended without a drain | One place decides it, for the API, the screen and the key-ring view; the row is gone from view the moment it goes stale | The row stays in the table until something deletes it |
| (c) The prune deletes a stale `draining` row on a short term | `replica-registry-prune` takes rows stale while draining after `system.heartbeat_stale_after` | The table holds no dead row for long | Alone, the row is listed as lost for up to ten minutes (the prune runs every ten), so the screen still turns |
| (d) (b) and (c) (chosen) | The list leaves the row out at once; the prune deletes it at its first run after it went stale | Nothing ever shows a signed-off row as lost; the table is clean within ten minutes; the jobs' `ran by` name of such a replica goes as it would on a clean stop | Two statements carry the rule |
| (e) The replica deletes its row when the drain starts | No row to go stale | Nothing left behind | A draining replica still serves for the drain delay and still runs old code for the contract guard (R-HA-003): it must stay live in the registry until it ends |

**Choice:** (d). A row whose heartbeat is older than `system.heartbeat_stale_after` and whose state is `draining` has signed off:
`ListReplicas` does not return it, and `PruneReplicas` deletes it once it is stale for `system.heartbeat_stale_after`, besides the
rows of lost replicas stale for 24 h. A draining replica whose heartbeat is fresh is listed as `draining` and counts as live, as
before. **Rationale:** the state the process wrote last says whether it was stopped on purpose; the server knows it and decides
it once for every reader. The other readers already count fresh rows only, so a signed-off row is neither live nor lost anywhere.
A replica cut off from PostgreSQL while it drains looks the same as one killed in its drain; it ends within its grace period either
way, so treating it as signed off misses nothing that lasts. The development agent revisits this if a replica ever stays alive in
the state `draining` past its grace period, which the shutdown plan of R-ARCH-024 rules out today.

**Applied in the spec:** R-OPS-003 (signed off and lost, the prune, an acceptance criterion), R-OPS-004 (the counts), R-UI-038 and
[Q-UI-602](api-and-ui.md#q-ui-602--a-replica-lost-without-draining-is-a-warning-red-is-a-role-without-a-ready-replica) in
[api-and-ui.md](api-and-ui.md), R-HA-003 and R-HA-012 in [ha-and-helm.md](ha-and-helm.md). Code: `ListReplicas` and `PruneReplicas`
in [cluster.sql](../../internal/meta/postgres/queries/cluster.sql), [replica_list.go](../../internal/cluster/replica_list.go),
[builtin.go](../../internal/jobs/builtin.go); tests `TestReplicaSignOff` in
[registry_test.go](../../test/integration/coordination/registry_test.go).

### Q-OPS-211 · Configuration as code declares no part of the project `upstream`, and "managed by the product" is a mechanism of its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-OPS-029 (P1, not built: no `config_managed_object` table exists) makes a document the owner of the objects it declares and
locks them against the API with 409. The well-known repositories of the project `upstream` are owned by the product
([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-066 to R-REPO-069), with some members an administrator sets.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A mechanism of its own: the product's ownership is the project, refused with `managed_by_product`; a document that declares the project `upstream` or a repository in it answers 422 `managed_by_product`; a virtual repository's `members` in a document may name `upstream/<key>` (chosen) | Two kinds of ownership, each with its own code | An administrator keeps switching registries on in the UI; a document cannot take a product repository over with `adopt: true` | Configuration as code cannot declare which registries are on (a later document kind could) |
| (b) A built-in document `quader:upstream` owns the repositories in `config_managed_object` | One ownership mechanism | Familiar to a document author | The lock forbids the admin page's own writes; the reconcile would have to be a document apply; R-OPS-029 is not built |

**Choice:** (a).

**Rationale:** configuration as code locks whole objects to a text a person writes; the product holds only some members and leaves
the rest to administrators, which a whole-object lock cannot express. The development agent would revisit this when R-OPS-029 is
built and administrators want the state and the levels of the registries in a document; then a document kind `upstreamRegistries`.

**Applied in the spec:** R-OPS-029 (the refusal); [repositories-and-proxy.md](repositories-and-proxy.md) Q-REPO-374, Q-REPO-386.

### Q-OPS-215 · The scanner has no row in the replica registry, and shows through its metrics and the worker's codes

Status: **Superseded** by the owner's order of 2026-11-21 that the screens name every scanner pod and its tool
([Q-OPS-223](#q-ops-223--a-scanner-reports-itself-on-the-scan-listener-and-packages-records-it-under-the-kind-its-certificate-names)).
The scanner still has no row of R-OPS-003; it has one of R-OPS-048. Decided before by the development agent — selected from the options
below.

Context: the registry of R-OPS-003 is a table in PostgreSQL, and the role `scanner` holds no database credential by the owner's decision
(2026-11-20, [ADR-212](../decisions.md#adr-212--the-image-analysis-runs-in-a-role-scanner-that-holds-no-secret)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No row; the scanner is seen through its Deployment, its metrics (`quader_scanner_*`, scraped through `<fullname>-ops`) and the worker's codes and alert (chosen) | The status screen lists no scanner | The role keeps holding nothing; a missing fleet still shows: `scanner_unavailable` and `QuaderVulnerabilityImageScannerUnavailable` | An administrator who reads only the status screen does not see the scanners |
| (b) The worker writes what it learns of the scanners into the registry | Rows by proxy | One screen | A row of a pod the worker only reached, keyed by an address, and stale as soon as the worker stops calling |
| (c) The scanner writes its own row through an API of `api` | A second seam | Real rows | A credential in the scanner after all, and a call the owner's frame does not have |

**Choice:** (a). **Rationale:** the registry coordinates replicas that share state, and the scanner shares none; what an operator needs to
know, whether scans are put off for want of scanners, the worker already records. The development agent would revisit this if the status
screen is to show every pod of the release, which would then read the Kubernetes API from outside the scanner.

**Applied in the spec:** R-OPS-003; [architecture.md](architecture.md) R-ARCH-001, R-ARCH-036; [ha-and-helm.md](ha-and-helm.md) R-HA-065;
[vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-024; H-1042.

### Q-OPS-221 · A scanner unit's readiness check is its name in camel case, the same in the process that calls it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The frame is the
owner's decision of 2026-11-21 ([ha-and-helm.md](ha-and-helm.md#q-ha-373--every-name-an-operator-or-an-auditor-reads-of-a-scanner-unit-carries-its-tool) Q-HA-373): each check of a scanner unit names its tool.

Context: the image scanner and the malware scanner both registered their check as `scanner`; the role `all` reported its own image scanner
as `scanner`, and a worker without a malware scanner reported `malware_scanner`. The other checks of R-OPS-001 are one word or camel case
(`objectStore`, `configBootstrap`); `malware_scanner` was the one with an underscore. An operator reads the names in `/readyz?verbose=1`,
in `quader_health_check_passing{name}` and, for a reported check that fails, on the System page, which shows a sentence in its place.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The unit's name in camel case, one per unit on both sides: `vulnScannerTrivy`, `malwareScannerClamav` (chosen) | The check names the unit whose state it reports, in the unit's own process and in the process that would call it | The form of the other checks; the token of the unit's block of chart values; one name to look for whichever side reports | The unit's own check and a worker's report about it share a name although they test different things |
| (b) The unit's name as it stands, `vuln-scanner-trivy` | One spelling everywhere | No second form | The one check name with hyphens |
| (c) A name per side: the unit's `vulnScannerTrivy`, the caller's `vulnScannerTrivyLink` | Each check says what it tests | Precise | Two names per unit, and a query for one unit needs both |

**Choice:** (a). The reason of a failing check tells the sides apart: the unit's own are `certificate`, `analyser`, `spool`, `database`,
`clamd` and `draining`, the caller's `no_scanner`. The System page has a sentence for each, which names the tool: the image scanner's says
that the Trivy scanner of the replica cannot analyse images and names the analyser, the certificate and the working directory as what can
fail, which the check did not have before; the malware scanner's says that the worker has no ClamAV scanner to call. **Applied in the
spec:** R-OPS-001, R-OPS-008; [ha-and-helm.md](ha-and-helm.md) R-HA-065, R-HA-068. Code: [wire_scanner.go](../../internal/app/wire_scanner.go),
[wire_malware_scanner.go](../../internal/app/wire_malware_scanner.go), [wire_malware_job.go](../../internal/app/wire_malware_job.go);
[system-status.ts](../../web/src/app/features/system/system-status.ts).

### Q-OPS-222 · The loader of the signature database logs as its unit

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The frame is the
owner's decision of 2026-11-21 ([ha-and-helm.md](ha-and-helm.md#q-ha-373--every-name-an-operator-or-an-auditor-reads-of-a-scanner-unit-carries-its-tool) Q-HA-373): the log field `component` of a scanner's process names its unit.

Context: beside its calls, the malware scanner's process runs the loader that fetches the signature database from the scan listener into
`clamd`'s directory and makes `clamd` load it ([malware-scanning.md](malware-scanning.md) Q-MAL-27). Its lines carried the component
`malware-database-loader`; the worker's task that stores the database logs as `malware-database`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The unit's name, `malware-scanner-clamav` (chosen) | The loader is a part of the unit and logs as the unit | One filter shows everything the unit says, and the tool is in it; the loader's messages name the signature database themselves | A filter for the loader alone goes by its messages |
| (b) `malware-database-loader` kept | A part named by what it does | A filter for the loader | The one component of the unit's pod that names neither the unit nor the tool, beside the worker's `malware-database` about the same database |
| (c) `malware-scanner-clamav-database-loader` | Unit and part in one | Both | A form no other component has, for one part |

**Choice:** (a). **Rationale:** the loader runs only in the process of `malware-scanner-clamav`, starts and stops with it, and its state is
that unit's readiness reason `database`: it is a part of the unit, not a unit of its own. Among the process's components, which only a failed
start or stop names, it is `malware-scanner-clamav-database-loader`. **Applied in the spec:** [ha-and-helm.md](ha-and-helm.md) Q-HA-373 (R-OPS-012
lists no component of the scanners). Code: [wire_malware_scanner.go](../../internal/app/wire_malware_scanner.go).

### Q-OPS-223 · A scanner reports itself on the scan listener, and `packages` records it under the kind its certificate names

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The frame is the
owner's: "Also immer so benennen, dass man sieht um welches Tool es sich handelt und das man später evtl mal mehrere Tools nebeneinander
laufen lassen kann." (2026-11-21, [ha-and-helm.md](ha-and-helm.md) Q-HA-372), and to the report that the System page showed no scanner and
**Settings › Malware scanning** only two counts: "Vom Builder gemeldet, nicht geändert: direkt nacharbeiten. Das ist alles wichtig und muss
umgesetzt werden." It supersedes Q-OPS-215. The bounds were his too: a scanner holds no secret of the installation and gets no means to
write the registry (ADR-212), and the kind is taken from what is verified, not from what a pod says about itself.

Context: a scanner already calls the scan listener of `packages` with the certificate of its kind (`server.scan_clients`, R-HA-066), and the
worker calls each kind's Service over mutual TLS. Either end could carry what the screens need.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The scanner reports itself on the scan listener; `packages` writes the row under the kind the client certificate names (chosen) | One small `PUT` per pod per `system.heartbeat_interval` on the link the scanner has; a table of its own | Every pod reports, whichever the Service would pick and whether it is ready or not: a scanner that waits for its database is shown; the row goes stale and is pruned exactly as a replica's (R-OPS-003); no new chart object, no new permission; the kind is the verified certificate's | A taken-over scanner holds its kind's certificate, which every pod of the kind shares, and can write made-up rows of that kind, up to the bound (H-1161); a scanner whose certificate is broken cannot report |
| (b) The worker records what it learns from its calls (the malware call's `Quader-Scanner-Instance`, Q-MAL-43) | Rows by proxy, written by the worker's job | No new route; the kind is the server certificate the worker checked | The Service routes only to ready pods, so a scanner that is not ready is never seen; only the pods a call happened to reach; nothing is learned while nothing is scanned, and a row's end is a guess from the calls that stopped |
| (c) The worker probes every pod through a headless Service with `publishNotReadyAddresses` | A loop on one worker that resolves the pods and asks each for its state | One row per pod address by construction, so a taken-over scanner writes only its own | Two new Services, a status route on the scanner, a lease for the loop, DNS in the worker; the row's end follows DNS, not the registry's rule; the role `all` has no DNS to resolve |
| (d) The scanner writes the registry itself, or reaches `api` with a credential | Real rows of R-OPS-003 | One mechanism for every replica | A credential in the scanner, against ADR-212; and every reader of the registry would have to learn to leave a scanner out |

**Choice:** (a). **Rationale:** it is the one option that shows a scanner that is not ready, which is the state an administrator most needs
to see, and its row comes and goes by the rule every other replica follows. What a taken-over scanner gains is a lie about its own kind's
pods on a screen, which nothing decides on: it can already answer false verdicts, which is worse, and the bound and the shape keep the lie
small and plain text. The kind comes from the certificate the handshake verified, the clock from PostgreSQL. Cost: per scanner pod one
request of a few hundred bytes and one `INSERT … ON CONFLICT` every ten seconds, six a minute; the API's read is one statement over a table
of a handful of rows. **Applied in the spec:** R-OPS-003, R-OPS-048; [ha-and-helm.md](ha-and-helm.md) R-HA-002, R-HA-065, R-HA-066,
R-HA-068; [architecture.md](architecture.md) R-ARCH-036, R-ARCH-037; [api-and-ui.md](api-and-ui.md) R-UI-038, Q-API-381, Q-UI-897;
[malware-scanning.md](malware-scanning.md) R-MAL-023; [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-022; H-1161 in
[security/scanner-replicas.md](../security/scanner-replicas.md). Code: [scanreport](../../internal/scanreport/report.go),
[replicas.go](../../internal/api/scanlisten/replicas.go), [wire_scanner_report.go](../../internal/app/wire_scanner_report.go),
[scanner_replicas.go](../../internal/cluster/scanner_replicas.go).


### Q-OPS-224 · The updater reports as the kind `freshclam`, with the newest daily it holds

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The updater's `quader` container reports through R-OPS-048 as a third kind, `freshclam`, with `freshclam`'s version and the set its directory holds; its readiness check is `malwareUpdaterFreshclam`, reported in the worker too with the reason `no_updater` where `malware.updater.url` is empty (chosen) | One table for every tool unit | The System page, the malware settings and the registry's page list the updater with its tool, its version, its state and how old its newest daily is, by the owner's rule that a unit is seen with its tool; no new route | The report learns of `freshclam` only what its directory and a file its container writes say: a failing download shows as an aging daily, its reason in `freshclam`'s log |
| (b) The worker records what the updater's listing said | No report | The worker sees it anyway | A down updater would show its last state; two workers would race |
| (c) `freshclam`'s own outcome through `OnErrorExecute` and `OnUpdateExecute` | Hooks of `freshclam.conf` | `freshclam`'s own verdict | Runs a shell line at each update, whose exact behaviour was not checked |

**Choice:** (a). **Applied in the spec:** R-OPS-048; [malware-scanning.md](malware-scanning.md) R-MAL-010, R-MAL-032.

### Q-OPS-225 · An image scanner reports the database it detects with

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The owner asked
that the screens name every scanner pod and its tool (2026-11-21); with the detection in the scanner each pod holds a database of its own.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The trivy scanner's report carries the newest database of its pod, its digest's hex and its build time, as ClamAV's does (chosen) | One member already in the table and the screens | An administrator sees a pod that has not loaded the database in use, with no new route, column or screen | A self-report: a taken-over pod can name any database (H-1161) |
| (b) The loader reports itself as a row of its own | A fourth kind in the table | The loader's state apart | Two rows per pod; the loader is no unit of its own |
| (c) Nothing; the worker's `database_loading` and the alert show it | No change | — | Which pod lags is not visible |

**Choice:** (a). The report's charset for a database's version admits the 64 hexadecimal digits as they are. **Rationale:** the natural
place is the row that already carries the tool's version and, for ClamAV, its database. The development agent would revisit this if an
administrator needs the loader's failure reason on the screen, which its log carries today.

**Applied in the spec:** R-OPS-048; [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-049; [api-and-ui.md](api-and-ui.md) R-UI-038.

### Q-OPS-226 · The updater's report carries its daily's build time in a column of its own, and no slots

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Taken while
building the updater's report of Q-OPS-224.

Context: the list joins a row's database to `malware_database` for its build time, which names only the version in use; the updater
usually holds a newer set than the one in use (it fetched it, the worker has not imported it yet), and the table refused a row without a
slot and a database from any kind but `clamav` (migration 00090).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The report's member `databaseBuiltAt`, from the kind `freshclam` only, kept in a column `db_built_at`; the list shows it before the join; the updater reports the slots `{0, 0}`, which the table admits for its kind only (migration 00095) (chosen) | One column and one member | The System page shows how old the updater's newest daily is whichever version it is, as Q-OPS-224 asks; the API's shape stays (`slots` and `database.builtAt` as they are) | A self-report of a pod that talks to the internet: a taken-over updater can name any build time (H-1161) |
| (b) The join alone | No schema change | Nothing new | `null` for the newest daily the updater holds, exactly the figure that tells an aging updater |
| (c) `slots` optional in the API | The honest shape | No made-up zero | A change of every screen that reads the replicas, for one kind |

**Choice:** (a). **Rationale:** the build time is the one figure that tells whether the updater still reaches ClamAV's network, and the
pod is the only one that knows it. The development agent would revisit this if a screen needs to tell "no slots" from "0 of 0".
**Applied in the spec:** R-OPS-048; [malware-scanning.md](malware-scanning.md) R-MAL-032.

### Q-OPS-237 · The image scanner's spool exports the two spool gauges, and `QuaderSpoolNearlyFull` fires per unit

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Found by the
reading of the findings on 2026-11-23: the scanner opened its spool with a logger only, so a pod of `vuln-scanner-trivy`, whose spool holds
every image it scans (R-VULN-036, 6Gi by default), exported neither `quader_spool_used_bytes` nor `quader_spool_free_bytes`, and
`QuaderSpoolNearlyFull` never saw it. The alert's promise is that an operator is told before a spool is full, for every unit that has one;
its description named uploads only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The scanner's spool exports the same two gauges on the scanner's registry; the unit is the scrape's label `role`, which the chart's ServiceMonitor sets from the pod's component (`vuln-scanner-trivy`); the alert groups by it (chosen) | One alert, one pair of names for every spool; the alert's labels say which unit | The names the runbook and the dashboards already read; no label in the process, so R-OPS-007's rule that a series does not carry its role stays | A scrape without the chart's relabeling has no `role`: the alert then fires once for all units together, as it did before |
| (b) A label `unit` set by the process on both gauges | The unit in the series itself | Independent of the scrape | A second label with the values of `role` on every role's series, which R-OPS-007 keeps off the series |
| (c) A family of the scanner's own, `quader_scanner_spool_*`, and a second alert | A pair per kind | Nothing changes for the roles | Two names for one thing; every further unit with a spool would add a third |

**Choice:** (a). The gauges hold the volume's free space from the spool's start, so a replica that has held nothing yet is not read as a
full volume (before, `quader_spool_free_bytes` was 0 until the first reservation, on every role). **The other units, checked the same
day:**

- **`worker`**: its spool is the blob store's and exports the gauges (`role="worker"`); the alert covers it. Unchanged.
- **`malware-scanner-clamav`**: the `quader` container mounts a spool volume and writes nothing to it (it reads each blob as a stream and
  hands it to `clamd`, R-MAL-007), so there is nothing to fill. `clamd`'s temporary files lie in `clamd-tmp`, which the chart refuses to
  render smaller than `slots × (max_file_size + max_scan_size)`, the most the scans in flight can write; the signature files in `clamd-db`
  are at most the version loaded and the next one. No gauge is exported for either: `clamd` writes them, not Quader.
- **`malware-updater-freshclam`**: `freshclam` writes its containers into `freshclam-db` (about 110 MiB a set beside its temporary copies,
  1Gi by default); the `quader` container writes there only the seed of the set in use. No spool, no gauge.
- **The Bastion** (its own chart): the fills in progress hold at most `bastion.cache.spool_max_bytes` (2GiB by default). Where they are
  spooled into the pod's `tmp` volume (the bucket backend, or the volume backend with a cache key) the chart sizes that volume from the
  budget plus a headroom; with the volume backend they lie on the cache volume, whose default `cacheVolume.size` (25Gi) lies above the
  cache's `max_bytes` (20GiB) plus that budget (Q-BAS-131). With those sizes the volume cannot fill from the fills; a file without room for its
  size is passed through, not kept, and counted in `quader_bastion_cache_errors_total{op="spool"}`. Unchanged.
- **The loader of the image scanner's database** (`vuln-scanner-grype` or `vuln-scanner-trivy`, container `database`) keeps its own
  budget, `dir_budget`, in the volume `grype-db` or `trivy-db` (R-VULN-049, R-VULN-057; Grype's loader holds 20 times the archive before
  its import); a database that does not fit beside the newest replaces it, and a pod's older database shows on the System
  page (Q-UI-915). Unchanged.

**Applied in the spec:** R-STOR-004 (by the table of series above), [ha-and-helm.md](ha-and-helm.md) R-HA-045 (`QuaderSpoolNearlyFull`).
Code: [wire_scanner.go](../../internal/app/wire_scanner.go), [metrics.go](../../internal/blob/metrics.go) (`SpoolMetrics`),
[spool.go](../../internal/blob/spool.go) (`WithSpoolRoom`), [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl). Tests: the
scanner's start in `TestR_ARCH_036_AScannerStartsWithoutTheInfrastructureAndServesItsOneRoute` reads both gauges from its `/metrics`
(unit, `internal/app`); `TestSpoolGauges` (unit, `internal/blob`); the promtool case of `QuaderSpoolNearlyFull` fires for a pod of
`vuln-scanner-trivy` as an alert of its own ([rules_test.yaml](../../deploy/helm/quader/tests/rules_test.yaml)).

### Q-OPS-418 · A maintenance task the version does not have stops the start, and the task table is held to the registry

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Found by the
reading of the findings on 2026-11-23: the default of `maintenance.tasks` named `remote-cache-cleanup`, which no code registers; a replica
read every key, checked its schedule and ignored a name it did not know, so a misspelt key (`gc_full`) left the task it meant on its
default without a word. The table of R-OPS-019 named four tasks no code registers as if they ran, and missed seven that run
(`deb-index-refresh`, `mirror-dispatch`, `signature-verify`, `signature-trust-root`, `signing`, `vuln-image-scan`, `vuln-sync-trivy-db`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A key that names no registered task stops the start, naming the key and listing the tasks; the default names only registered tasks; a unit test holds the table to the registry both ways (chosen) | The configuration says what runs, or the replica does not start | A typo is found at the deploy, not weeks later in a full bucket; the table cannot drift again | A configuration written for a newer version stops an older one; before the first stable release nothing has to keep working across versions |
| (b) The replica starts and logs a warning per unknown key | Lenient | A configuration of a newer version starts | Nobody reads a warning at the start of 20 replicas; the misspelt task runs on its default |
| (c) As now: ignored | Nothing to build | — | The finding stands |

**Choice:** (a). The check runs where a role builds its job registry (`checkTaskNames` in
[wire_jobs.go](../../internal/app/wire_jobs.go)), after every task is registered and before the registry freezes; every role but the
scanner builds it and registers the same tasks, so every replica of those roles refuses the same configuration. The scanner runs no job,
reads no task and does not check the key. **One exception, and why:** R-CUR-020 ([remote-curation.md](remote-curation.md))
puts the schedules of `remote-downloads-dispatch` and `remote-examination-cleanup` into the configuration's default, in the curation's
first package, before their registration is built; refusing them would then stop every start with the default. They are accepted and have no effect until registered
(`tasksNotBuilt`), and a name leaves that list in the change that registers its task. The other four tasks the table marks "specified,
not built" have no default, so a key of theirs is refused like any other.

**How the test treats a row.** `TestR_OPS_019_TheTaskTableIsTheRegistry` reads the table's first column (each backquoted name; one row
may name two tasks), the words "specified, not built" anywhere in the row, and the third column's backquoted schedules (by position, one
per name) or "manual only". A registered task needs a row; a row of a task no replica registers needs the words, and a row with the
words whose task is registered fails until the words go, so the curation's builder strikes them in the change that registers the two
tasks; a row's schedule must be the one the registry resolves with the default configuration, and for a row with the words it must be
the configuration's default where that has one.

**Applied in the spec:** R-OPS-019 (the table, the paragraph "The table is the registry", the configuration block, an acceptance
criterion). Code: [wire_jobs.go](../../internal/app/wire_jobs.go), [maintenance.go](../../internal/config/maintenance.go). Tests:
`TestR_OPS_019_TheTaskTableIsTheRegistry` and `TestR_OPS_019_AKeyOfNoTaskStopsTheStart` (unit, `internal/app`).

### Q-OPS-419 · A download is the unit a person asked for, whatever caused it, and its files are the artifact bodies it read

Status: **Decided by the owner on 2026-11-26** (W31: a download is the logical unit, for OCI the image with everything that belongs to
it), which revises the choice of the development agent of 2026-11-24 (a download was one artifact's body); what counts as a file of a
download stays that choice.

Context: the owner asked on 2026-11-24 for "nur Downloads von Upstream Repos". Fills happen at one point of the engine
(`fetcher.artifact`) for a client's miss, a queue row, a mirror's pass and the scanner's database. Metadata documents go through the
same fetch, and a Bastion, the ClamAV updater and the advisory sync fetch from elsewhere. On 2026-11-26 he found one image's layers as
rows of their own: "Alle Downloads sind überall in Quader zu logischen Einheiten zusammen zu fassen. Bei OCI-images ist es das Image
selbst mit allem was dazu gehört. Einen Download in vielen kleinen Dateien anzuzeigen, macht den gesamten prozess unübersichtlich."

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A download is the unit a person asked for (an image, a version's package, a queue row's run); its files are artifact bodies after a 2xx, whatever caused them; no documents, no catalogue or probe, no Bastion, no ClamAV updater, no advisory sync (chosen) | One hook in `fetcher.artifact`, the files joined into units by their key (Q-OPS-427) | What the owner asked: one row per image, the last 100 are 100 things asked for; the same for every format | A unit of a client's files is formed by timing (R-OPS-049) |
| (b) One artifact's body is a download (the choice of 2026-11-24) | One row per file | Exact per transfer | One image's 30 layers fill the list and push every other download out of the last 100; the owner's rule forbids it |
| (c) As (a), and metadata documents as files | Packuments, indexes and tags too | Large Debian indexes show | An `npm install` doubles the files with documents of milliseconds |
| (d) As (a), and the ClamAV updater's fetches | The updater reports its transfers | One place for all inbound traffic | The updater is no remote repository and has no tracker; a report path only for this |

**Choice:** (a), the owner's. The scanner's database counts: it is a remote repository's fill. **Rationale:** the panel answers "what
is Quader loading from upstream into its repositories now" in the words of what was asked for; a document belongs to serving metadata,
and a fetch by another party belongs to that party. The development agent would revisit (c) if the owner asks for index downloads.

**Applied in the spec:** R-OPS-049, R-OPS-053; [ADR-295](../decisions.md#adr-295--a-download-is-the-unit-a-person-asked-for-not-one-of-its-files).
Code: [artifact.go](../../internal/proxy/artifact.go), [downloads.go](../../internal/proxy/downloads.go),
[tracker.go](../../internal/fills/tracker.go).

### Q-OPS-420 · A replica publishes its running downloads as one row of PostgreSQL every two seconds

Status: **Decided by the development agent on 2026-11-24** — selected from the options below; it stands until the owner objects.

Context: a download runs on one replica (`packages` for a client, `worker` for the rest); any `api` replica answers the panel.
Hundreds can run at once (a bulk's rows, an `npm install` of a thousand packages).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The tracker in memory; per replica one row of `upstream_download_live` with its running downloads as JSON, every 2 s while something runs (chosen) | Writes grow with the replicas, not with the downloads | Bounded cost (one upsert per active replica and interval); no work on the fetch path; one clock for freshness; the replica registry's pattern | Up to 2 s behind; a JSON document per write |
| (b) Valkey keys with a TTL per download | A heartbeat key each | Expires by itself | No enumerating command in Quader's ACL (R-ARCH-031); names may not be in keys and values are at most 1 KiB (R-ARCH-030); its rule 2 forbids showing metadata read from Valkey; nothing to show while Valkey is down |
| (c) A row per download, updated every 2 s | One row each | Simple queries | Writes grow with the downloads: 300 running mean 150 updates a second |
| (d) Pub/Sub messages that `api` collects | Push | No storage | A starting `api` replica knows nothing; lost messages; Valkey again |
| (e) `api` asks every replica | Fan-out | Live | No listener between replicas that may carry names; every request costs as many calls as replicas |

**Choice:** (a). At most 200 entries per replica (the longest running first) and the count of the rest. Readers take rows at most three
intervals old. **Rationale:** the only option whose cost does not grow with the number of downloads and that holds the platform's rules
on Valkey. The development agent would revisit it if a measurement under the reference load shows the writes in PostgreSQL's top
statements. Measured on 2026-11-25 on the integration stack (4,000 misses at about 350 a second, 300 downloads held open): at most three
statements per replica every 2 s, no statement and no measurable latency on a fetch's path, at most about 39 KB of WAL a second per replica,
about 3 % of the fills' own WAL at that rate; the condition is not met ([upstream-downloads.md](../developer/upstream-downloads.md#the-write-load-measured)).

**Applied in the spec:** R-OPS-050, [architecture.md](architecture.md) R-ARCH-030 (the row of the map). Code:
[internal/fills](../../internal/fills/).

### Q-OPS-421 · The speed is the last ten seconds; the average is bytes over duration

Status: **Decided by the development agent on 2026-11-24** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A running download's speed over a sliding window of 10 s, sampled at each publication on the replica that reads; the finished one's average is bytes over duration (chosen) | Two numbers, each where it means something | Follows a stall or a rate limit within seconds; the average is what the owner named | Five samples per download in memory |
| (b) Bytes since the start for both | One formula | Simplest | A download that stalled shows its old speed for minutes |
| (c) The speed computed by the browser from two polls | No sampling on the server | Nothing stored | Two seconds of resolution at best, wrong across a reload, differs between viewers |

**Choice:** (a). Before 10 s have passed: bytes over the time since the begin; none in the first second; no total means no share.

**Applied in the spec:** R-OPS-050, R-OPS-051. Code: [window.go](../../internal/fills/window.go).

### Q-OPS-422 · The last 100 are a table trimmed to 100, not backed up; a stopped replica's downloads end interrupted

Status: **Decided by the development agent on 2026-11-24** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A table trimmed to 100 at each publication's insert; export class `transient`; the repository a reference that cascades, the principal one that nulls; a stale live row swept into `interrupted` (chosen) | Bounded and consistent across replicas | One read for any `api` replica; a crashed replica's downloads get an end; a removed repository leaves no row to a page that does not exist | A sweep may call a stalled replica's download interrupted before it ends (its end replaces it) |
| (b) A Valkey list trimmed to 100 | `LPUSH`/`LTRIM` | Cheap | Not in the ACL; names in Valkey; lost at a flush |
| (c) A table with a retention in days | Kept a week | Also covers quiet hours | Not what the owner asked; unbounded on a busy day |
| (d) As (a) without the sweep | Crashed downloads vanish | Less code | A running download without an end is a silent hole in "what happened" |

**Choice:** (a). Outcomes `completed`, `failed` (with the failure's class and code of R-CUR-011), `cancelled` and `interrupted`. No
operation removes a row for everybody.

**Applied in the spec:** R-OPS-051, [backup-and-restore.md](backup-and-restore.md) R-BAK-004.

### Q-OPS-423 · The holders of content:metadata-read see the downloads of every repository, and nobody else

Status: **Decided by the development agent on 2026-11-24** — selected from the options below; it stands until the owner objects.

Context: the owner said "als Admin". The list names packages of every remote repository and who caused each fill.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `content:metadata-read`: the administrator and the auditor (chosen) | One capability | It is exactly "the metadata of every repository"; the auditor reads every name anyway and holds `identities:read` and `usage:read` | The auditor sees it too, which the owner did not name |
| (b) The system role `admin` only | A role check | The owner's word | A role check where every other operation names a capability (R-AUTHZ-010) |
| (c) `settings:read` | As the jobs list | System status | Gives a `security-admin`, who holds no content right, the names of every repository |
| (d) As (a), and a project's Owners and Maintainers for their repositories | A filtered list | Teams watch their remotes | A second view with a filter per caller; a team has its repository's tab Downloads for queued work |

**Choice:** (a). (d) is deferred: the panel stays the installation's. Who caused a download is told to who manages its repository and to
that person (R-OPS-052).

**Applied in the spec:** R-OPS-052; [api-and-ui.md](api-and-ui.md) R-UI-210 (the top bar's button shows itself to the same holders).

### Q-OPS-424 · One key, the publication interval; the list holds 100

Status: **Decided by the development agent on 2026-11-24** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `proxy.upstream_downloads.publish_interval` (2 s, 1 s to 30 s); 100 fixed (chosen) | One key | An operator of a large installation can halve the writes; the owner's number stays his | Nothing to switch the panel off |
| (b) No key | Constants | Simplest | No answer to a write load that a measurement may show |
| (c) Keys for the interval, the list's length and the cap per replica | Everything tunable | Flexible | Three keys nobody needs; the owner named 100 |

**Choice:** (a).

**Applied in the spec:** R-OPS-052, R-OPS-028.

### Q-OPS-425 · QuaderControlConnectionWaits fires on waits that go on for five minutes: `for: 10m` on the five-minute window

Status: **Decided by the development agent on 2026-11-24** — selected from the options below; it stands until the owner objects.

Context: R-OPS-046 defines the alert as "p95 above 1 s for 5 minutes" and requires that the designed maintenance fires no alert. The rule
was `histogram_quantile(0.95, rate(...{db_pool="control"}[5m])) > 1` with `for: 5m`. A window of five minutes keeps a burst of waits in the
quantile for five minutes after the last of them, so with `for: 5m` the rule fired on waits that lasted well under five minutes. That is
what the set `alerts` met in the nightly 45393443385 (`TestAlerts_R_OPS_046_MaintenanceStaysQuiet`): drain variants A, E and C moved the
PostgreSQL primary four times within two minutes (the replicas' control connections were ended with `57P01` at 12:38:15, 12:39:19,
12:39:29 and 12:40:05, and the polls and checks of each gap waited on the dial to the new primary or failed on it, `dial error: timeout`
in the pods' logs), and the alert fired. The leg's Prometheus is not kept in its artifacts, so the quantile itself was not read: by the
rule, such bursts keep it above 1 s from the first switchover until about five minutes after the last, which is more than the `for` of
five minutes. In the green nightly 45158700734 the same steps left the alert pending. The control pool's code had not changed between the two runs; the leg ran alone on its runner (pressure of the
CPU 5 to 18 % in the window), so the waits were those of the switchovers, not of a starved cluster. A switchover is reported by its own
signals (`QuaderDatabaseUnreachable` when it lasts); this alert is for a control connection that stays busy.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `for: 10m` on the five-minute window (chosen) | The quantile of the last five minutes stays above 1 s for ten minutes of evaluations: the waits went on for five minutes | The alert says what R-OPS-046 defines; the same shape as `QuaderDatabasePoolSaturated` (`[5m]`, `for: 10m`) on the same histogram; the node rotation of the set `alerts` stays quiet | A control connection that is busy from one moment on is reported after about ten minutes instead of five |
| (b) A window of one or two minutes with `for: 5m` | A burst leaves the quantile after one or two minutes | Reported after five minutes | A window of one minute holds two samples at the chart's scrape interval of 30 s and none at an operator's 60 s; a window of two minutes keeps a rotation's switchovers of two minutes for four, one minute short of firing |
| (c) Keep the rule and let the test tolerate the alert | No rule change | None | The alert would page on every node rotation in production as well (rejected, as Q-OPS-198 rejected it for the failover alert) |
| (d) Leave the failed acquisitions out of the histogram | A dial that fails during a switchover is not a wait | The outage's waits drop out | The waits that end in a connection to the new primary stay in; the histogram deliberately counts a failed acquisition as the longest wait (`TraceAcquireEnd`) |

**Choice:** (a). **Rationale:** a false alert during planned maintenance is the failure R-OPS-046 rules out, and ten minutes on the
five-minute window is the definition's "five minutes" counted on the waits instead of on the evaluations. The development agent would revisit
it if a busy control connection must be reported sooner than its readiness checks fail. **Applied:** [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl),
the rule test "a node rotation's switchovers" in [rules_test.yaml](../../deploy/helm/quader/tests/rules_test.yaml), R-OPS-046's table, the alert
table of [ha-and-helm.md](ha-and-helm.md) R-HA-045 and its control-pool saturation scenario (R-HA-052), the operator manual.

### Q-OPS-426 · An address of another system keeps its path and the names of its query; a value only where Quader wrote it

Status: **Decided by the development agent on 2026-11-25** — selected from the options below; it stands until the owner objects.

Context: on 2026-11-25 the backend log of a development profile held, in the upstream log's `url`, the address a Galaxy redirected a
collection's download to, `…/api/pulp/content/published/<file>.tar.gz?expires=<n>&validate_token=<hex>:<hex>`: the content guard's
token in clear, a bearer credential for its life. The upstream log rendered its `url` with the redaction list of
`log.request.redact_query_params`, which named S3's `X-Amz-Signature` and `X-Amz-Credential` but no other signature. The same final
address, with its whole query, was stored as the `upstream_url` of the item and of the cache entry, and from there written into the
event `artifact.cached`, the item's and the cache's API answers, the signature origin and Quader's signed provenance statement. A list of
names to hide fails open: a signature under a name nobody listed stays readable.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep the address's names; keep a value only for the parameters Quader writes itself, and none of an address an upstream handed back (chosen) | One function in `internal/observability`; the list of Quader's own parameters fails closed | A new signature scheme is hidden without anyone listing it; a log still says what was searched or paged (`keywords`, `n`, `last`, `q`); the names tell a reader that the address was a signed one | A parameter a format starts to write shows `[REDACTED]` until it joins the list |
| (b) Extend the redaction list only | No change of form | Small | Fails open again at the next scheme; the stored records keep the address whole |
| (c) Drop every query | Simplest | Nothing to maintain | The log no longer says which page or search was asked, and nothing shows that an address was signed |

**Choice:** (a), and the redaction list gains the parameter that carries the secret of each well-known scheme as well, for a relative
address or a fragment of one in free text, where no form can be applied: `X-Goog-Signature`, `X-Goog-Credential`, `validate_token`,
`verify` (Docker Hub's blob redirect), `jwt` (GitHub's release and package redirects), `hmac`, `cf_sign` (Quay's CDN), beside the
`sig`, `signature` and `X-Amz-*` it held. The expiry, version and permission parameters of those schemes (`se`, `sv`, `sp`, `Expires`,
`Policy`, `Key-Pair-Id`, `cf_expiry`) are not on it: without the signature they open nothing, and a short name such as `se` would hide
a parameter of Quader's own API in the request log.

- **Which address is handed.** An outbound request that follows a redirect carries the redirect's answer (`http.Request.Response`), so
  `ScrubRequestURL` treats it as handed; the upstream log, the client span and the stored final address of a fill all take the address
  from it. An address an upstream named in a document or a header and that Quader then asks as a first hop (a token service's realm, a
  `next` link, a tarball address) is not marked: the list of Quader's parameters decides its values, and none of its names carries a
  credential. `service` and `scope` of a registry token's request are Quader's (the realm is the registry's).
- **Free text.** `Scrubber.String`, which every log field, span attribute and error text passes, rewrites the query of every absolute
  `http` or `https` address it finds by the same rule, the values of the list kept: text does not say whether the address was handed.
- **The stricter form stays where a screen says so.** The failure of a download names its address without the query (Q-CUR-20, the
  screen's "(shown without its query, which can carry a credential)"), and so do the connection test's probe address and realm
  (Q-REPO-489) and the importer's messages; they keep that form, built by `ScrubURLPath`, and no hand-made copy of it remains.
- **What else holds an upstream's text.** The excerpt of an upstream's error answer in a download's failure, the detail of a failure
  inside Quader, the catalogue's error detail and the failure of the signature trust root's refresh (stored and shown) are scrubbed as
  free text. The mirror's failure text keeps its own stricter rule, a host for every address (H-530).

**Rationale:** the list of what Quader writes is short and known; the list of what upstreams write is neither. The development agent would
revisit it if an upstream used one of Quader's parameter names for a credential.

**Applied:** R-OPS-013 rule 7, R-OPS-011's `url`, the default of `log.request.redact_query_params` (R-OPS-010's block), the sections
"Redaction" and "What this does not cover" of [data-and-secret-flow.md](../security/data-and-secret-flow.md), the log fields of
[observability.md](../developer/observability.md), the operator manual's logging section. Code: [redact.go](../../internal/observability/redact.go),
[roundtripper.go](../../internal/outbound/roundtripper.go), [tracing.go](../../internal/observability/tracing.go),
[metadata.go](../../internal/proxy/metadata.go) (`finalAddress`), [commit.go](../../internal/items/commit.go) (`upstreamAddress`),
[failure.go](../../internal/proxy/failure.go), [probe.go](../../internal/proxy/upstream/probe.go), [client.go](../../internal/proxy/upstream/client.go),
[catalogue.go](../../internal/remotecuration/catalogue/catalogue.go), [trust.go](../../internal/signatures/job/trust.go),
[importer/client.go](../../internal/importer/client.go), the check [urlfield.go](../../internal/archtest/urlfield.go). Tests:
`TestR_OPS_013_ASignedAddressKeepsNoSignature`, `TestR_OPS_013_AnAddressKeepsTheValuesQuaderWrote`,
`TestR_OPS_013_TheDefaultListIsTheConfigurationsDefault`, `TestR_OPS_013_ARedirectToASignedAddressReachesNoRecordWithItsSignature`,
`TestR_OPS_013_AFailureAndAnItemKeepNoSignature`, `TestR_OPS_013_ALoggedURLIsBuiltByTheOneFunction`.

### Q-OPS-427 · The unit of a download is the work's for background work, and the format's for a client's

Status: **Decided by the development agent on 2026-11-26** on the owner's rule of that day (W31) — selected from the options below; it
stands until the owner objects.

Context: the owner's rule makes a download "the logical unit" in every format, for OCI the image with everything that belongs to it. The
engine sees files one at a time: a blob names its image but no tag, a client's pull of one image is 10 to 40 requests, a queue row's run
names its version and fetches every file of it, a mirror pass plans a tag and fills its files, the database task fetches its one layer.
In his development database one download ahead of one tag wrote more than 30 rows.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The cause names the unit of background work (a queue row's run, a mirror pass's tag or version, the database task's run); a client's unit is the format's declaration: the image by its name and caller, a version's files by name, version and caller, else the file (chosen) | A key per file at its begin, from what is known there | Every background download is exactly what was asked for; a client's pull of an image is one row; no format code on the fetch's path | A client's unit is a guess from timing: two tags of one image pulled at once are one row |
| (b) Every download is a version: name and version of the format's classification | One rule | Simple | A blob has no version: an image's layers stay apart or join every pull of the name |
| (c) The format names the unit of each file on the fetch's path (a lookup of the manifest that names a blob) | Exact for a pull | The right tag at once | A statement on the path of every fetch, which R-OPS-050 keeps free of PostgreSQL; the manifest may not be stored when the blob is asked for in parallel |

**Choice:** (a). The keys are R-OPS-049's table; a format declares its client's unit (R-OPS-053). **Rationale:** what caused a background
download knows what was asked for; for a client's fetches the format knows which of its files belong together, and the caller and the
time are what tell two pulls apart. The development agent would revisit (c) if a measurement shows a lookup costs nothing on a fetch's
path, or the tag of a pull must be the one the client asked for.

**Applied in the spec:** R-OPS-049, R-OPS-053; [architecture.md](architecture.md) R-ARCH-008. Code:
[downloads.go](../../internal/proxy/downloads.go) (`unitOf`), [mirror_host.go](../../internal/formathost/mirror_host.go) (`cause`),
[background_download.go](../../internal/formathost/background_download.go) (`queueUnit`).

### Q-OPS-428 · A run's unit runs while the run holds it; a pull lingers five seconds after its last file

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: a unit must not fall out of Running between two of its files and come back. A queue row's run fetches its files one after the
other and between them revalidates documents and asks the gate; a client asks for the next layer when one ended; a replica learns of
no end of a client's pull.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The queue's run holds its unit (`DownloadTracker.Hold`) from before its plan to its end and names the files it will fetch; a unit whose files nobody names (a client's image, a mirror pass's image) runs `proxy.UnitLinger`, 5 s, after its last file (chosen) | The run's own state where there is one, a short linger where there is none | No row leaves and returns; a run's total is known (Q-OPS-431); a version's single file ends at once | A finished pull reaches Finished 5 s late; a client that waits longer than 5 s between two layers starts a second record, which the read merges (Q-OPS-429) |
| (b) A linger for every unit | One rule | No hold | A run that stalls longer than the linger leaves Running; every tarball ends 5 s late |
| (c) The queue row's state in PostgreSQL decides | The row's own state | Exact | A read of the queue in every publication of every replica |

**Choice:** (a). **Rationale:** the run knows when it ends and what it will fetch; a client's pull does not, and 5 s covers the gap
between two layers a client asks for at once, while the read's merge (10 s) covers the rest. The development agent would revisit the 5 s
if the owner sees a pull leave Running between its layers.

**Applied in the spec:** R-OPS-049, R-OPS-050. Code: [tracker.go](../../internal/fills/tracker.go),
[background_download.go](../../internal/formathost/background_download.go) (`holdUnit`).

### Q-OPS-429 · The tracker groups a replica's files into units; the read merges a unit's records across replicas

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: the layers of one pull reach several `packages` replicas behind one Service; a queue row's run, a mirror pass and the database
task run on one replica each. The list must hold 100 units, not 100 files (R-OPS-051), and nothing may lie on a fetch's path.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each replica's tracker joins the files of one key into a unit, publishes units and writes one finished row per unit; the read merges the records of one key across replicas, and the trim keeps the rows of the newest 100 keys (chosen) | Grouping where the files are, merging where the replicas meet | A pull of 30 layers is one live entry and one row per replica that served it; the bound holds per unit; the hot path is unchanged | A key that repeats (a client's) needs a time rule to tell two pulls apart (`MergeGap`, 10 s) |
| (b) Every file a row, grouped at the read | No unit in memory | Simple writes | 30 rows for one image: the trim to 100 units scans thousands of rows, and the live row's 200 entries fill with one pull's layers |
| (c) One stored row per unit that every replica's parts update | One row | No merge at the read | An additive update from several replicas cannot replace an interrupted end and cannot tell two pulls of one key apart |

**Choice:** (a). The trim removes the rows of every unit older than the 100th newest by the newest end of its rows; the read takes the
rows of the newest 100 units (at most 1,000) and merges them. **Rationale:** the units are formed where the files are known and written
as few as before; only the case the replicas share is merged, at the one place that sees every replica. The development agent would
revisit the time rule if two pulls of one image by one caller less than 10 s apart must be two rows.

**Applied in the spec:** R-OPS-049, R-OPS-050, R-OPS-051, R-OPS-052; migration 00140. Code: [tracker.go](../../internal/fills/tracker.go),
[merge.go](../../internal/fills/merge.go), [upstream_downloads.sql](../../internal/meta/postgres/queries/upstream_downloads.sql).

### Q-OPS-430 · A pull's version is the newest tag whose manifest names its first file, resolved by the publication

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: a client's pull asks for the tag first (a metadata document, no file of a download), then the platform manifests by digest and
the blobs, which name no tag; the tag's request may reach another replica than the blobs. The owner's rows were "… 1.20.14": the tag is
what names the image to a person.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The publication asks the OCI data port, once per interval for the units it has not resolved: the tag of the remote whose manifest is the unit's first file, names it, or names a manifest that names it (two levels: index, platform manifest, blob), the most recently validated first; else the digest of the topmost stored manifest (chosen) | One statement per interval, off the fetch's path | Deterministic on every replica; works when the tag was asked on another replica or answered from the cache; a pull by digest is named by its digest | Two tags of one manifest name it by the one validated last, not necessarily the one asked |
| (b) The replica remembers the tag a caller asked for and gives it to the blobs that follow | Memory per replica | The tag the client asked | Lost when the tag's request reached another replica |
| (c) A lookup on the fetch's path | Exact at the begin | — | A statement on every miss (Q-OPS-427 (c)) |

**Choice:** (a). The statement is `OCIDownloadVersions` of the OCI data port; a tag of the referrers tag schema and an attachment's
tag (`sha256-…`) are none. **Rationale:** the stored manifests and tags already say which tag an image's file belongs to, and the
publication runs every two seconds anyway. The development agent would revisit (b) if the owner needs the exact tag of a pull of a
manifest two tags share.

**Applied in the spec:** R-OPS-049. Code: [publisher.go](../../internal/fills/publisher.go) (`resolve`),
[store_downloads.go](../../internal/formatdata/oci/store_downloads.go), [oci_manifests.sql](../../internal/meta/postgres/queries/oci_manifests.sql).

### Q-OPS-431 · A download's total is what its run named, or its one file's length; a pull of an image has none

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: one bar per download, not one per layer. A queue row's run names its files with their sizes before it fetches them (the
content of a version, an OCI image's manifests name every layer's size); a client asks for the layers it lacks locally, one request at
a time, and Quader cannot know which.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A run that names its files: the named sizes, a file that began with its announced length, one found stored or refused leaving the total; a unit whose files nobody names (a client's pull of an image, a mirror pass's image): none; otherwise the sum of its files' lengths (chosen) | A total only where it is known | The bar of a download ahead reaches its end; no bar that runs back | A client's pull and a mirror's image show their bytes and speed without a bar |
| (b) The sum of the lengths of the files that began | Always a number | A bar for every download | The bar jumps back with every layer that begins |
| (c) The size of the platform manifest's layers | The image's size | A bar for a pull | Layers the client has or the cache holds are not fetched: the bar stops short |

**Choice:** (a). **Rationale:** a bar that moves backwards or stops short says something false; the bytes and the speed are true without
one. The development agent would revisit (c) if a pull's manifest and the cache's items could tell which layers will be fetched.

**Applied in the spec:** R-OPS-049. Code: [tracker.go](../../internal/fills/tracker.go) (`total`).

### Q-OPS-432 · The outcome of a download is its files'; the run's failure decides before them, and cached files are no files

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: a unit has many files: some stored, one retried after a failure, some answered from the cache; a queue row's run can fail where
no file broke (a manifest the upstream does not have, a plan that failed after the index was fetched).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) From the newest attempt of each file: failed when one failed (its class, code and path on the row), else cancelled when one was cancelled, else completed; the run's own failure decides before its files; a file answered from the cache is no file of it, and its bytes are the fetched ones; a unit that fetched nothing is no download (chosen) | One outcome per unit | A retried layer that then arrived does not fail the image; "which layer failed" is on the row; a run that failed says so | A run that failed after it fetched nothing shows only on the repository's tab Downloads |
| (b) The worst outcome of every attempt | Strict | Simple | A layer that failed once and arrived on its retry marks the image failed |
| (c) A download that read part of its files from the cache counts their bytes | The image's size | — | Bytes Quader did not fetch; the average speed is false |

**Choice:** (a). **Rationale:** the row says what happened to what was asked for; the file that failed stays readable (the badge's title,
R-UI-212). The development agent would revisit it if the owner wants a run that fetched nothing in the list.

**Applied in the spec:** R-OPS-049. Code: [tracker.go](../../internal/fills/tracker.go) (`outcome`), [merge.go](../../internal/fills/merge.go).

### Q-OPS-437 · The audit keeps one event per item served, and shows a download as one row

Status: **Decided by the owner on 2026-11-26**, about 10:33 (W33): "Option A, klarer Fall", on the options and the recommendation the
development agent put to him.

Context: the owner's rule of the morning (W31, R-OPS-049) makes every download in Quader the unit a person asked for. W31 left the audit
log to him: with `audit.record_downloads: true`, `artifact.downloaded` is written once per item served, so a pull of an image of ten layers
is twelve events and twelve rows of the screen.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Store per item as before; the screen shows a download as one row, its items with their digests folded under it (chosen) | The events unchanged, a read for the screen | An audit record is evidence and stays as fine as the act was: every item received is provable by its path and digest; the export and SIEM rules keep their lines | The screen needs a grouping that holds under paging, filters, the live refresh and several replicas |
| (b) One event per download | Fewer rows stored | The trail is smaller | What one row says about which items left is weaker; a pull spans requests on several replicas and has no end the server sees, so the event would be written late or guessed |
| (c) Leave it | Nothing to build | — | The screen keeps showing parts where a person expects the unit, against the rule |

**Choice:** (a). **Rationale:** the rule is about what a person reads; an auditor proves what left item by item, and nothing an auditor can
prove today may get weaker.

**Applied in the spec:** R-OPS-054, R-OPS-055; [api-and-ui.md](api-and-ui.md) R-UI-037;
[ADR-297](../decisions.md#adr-297--the-audit-log-shows-a-download-as-one-row-and-keeps-one-event-per-item).

### Q-OPS-438 · The rows are a read of the server over the stored events

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: the screen pages the events newest first, filters them, reads the pages shown again every half minute (R-UI-213), and the items
of one pull are written by several replicas, each in its own batches.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A read of the server, `GET /api/v1/audit/rows`, groups the stored events by a key they carry; the events list stays as it was (chosen) | Two statements a page | A page is a page of rows; no row is cut; every client sees the same rows | A statement over the events beside the list's |
| (b) The browser groups the pages of events it reads | No server work | Nothing new on the server | A page boundary cuts a download; "Load more" counts events, not rows; a filter's page of 100 events may be one row |
| (c) A download ID written into each event | A key that is a column | Exact grouping | The items of a pull reach several replicas with no shared state of the audit (INV-3); the ID would need coordination on the path of every download |
| (d) A table of rows that a task derives from the events | A cheap read | The read is a plain list | A second store of the audit that lags, needs its own retention and backup, and is wrong until the task ran |

**Choice:** (a). **Rationale:** the stored events already say who fetched what and when; a deterministic rule over them needs no second
store and no coordination, and the server is the one place where a page of rows can be cut correctly.

**Applied in the spec:** R-OPS-055. Code: [rows.go](../../internal/audit/rows.go), [audit.sql](../../internal/meta/postgres/queries/audit.sql)
(`ListAuditRowsNewest`, `ListAuditGroupMembers`, named `ListAuditDownloadMembers` until R-OPS-056), [audit_rows_api.go](../../internal/api/v1/audit_rows_api.go).

### Q-OPS-439 · A download is one unit, one caller and items at most a minute apart

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: an event carries the repository, the actor (kind, principal, token), the client's address, the path and, from R-OPS-054 on, the
unit; it carries no ID of the pull, and a blob names no tag. An event is written when its item's body was sent, so two items of one pull
are as far apart as one transfer took while nothing else ended. W31's drawer joins a pull's files with a linger of 5 s and merges replicas'
records 10 s apart: that is a live view, read within seconds. The audit log is read hours or months later and must show the same rows
every time.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The key is action, repository, unit and caller (kind, principal, token, address); a row's items each follow the one before by at most 60 s (chosen) | A chain whose every link is checked against the event before it | Stable: a function of the stored events; a link is one index probe; two callers, two tokens or two addresses are two rows | Two pulls of one image by one caller within a minute are one row; a pull that pauses longer is two |
| (b) The same key with W31's 10 s | Fewer pulls joined | — | A layer of a few hundred megabytes that alone takes longer than 10 s splits its pull; the events are written at the end of each transfer |
| (c) The same key with 5 minutes | Fewer splits | Slow pulls stay whole | Repeated pulls of a CI runner or a node join |
| (d) Fixed buckets of time (one row per key and quarter of an hour) | No chain | Trivially stable and bounded | A pull across a bucket's border is two rows, whatever its pauses |
| (e) The token of the pull as its ID | Docker and containerd ask a registry token per pull | Exact for a pull with a registry token | Quader's registry token binds the caller's long-lived token (its `token_id`), not the pull; a basic credential is the same for every pull |

**Choice:** (a). **Rationale:** a chain over the stored events is stable and local: whether an event begins a row depends only on the
events of its key in the minute before it, so newer events never change an older row, and a page needs no history. A minute holds the
transfer of a large layer at ordinary speeds and still separates repeated pulls of a pipeline. The constant is `audit.DownloadGap`; it is
no setting, so the same events form the same rows in every installation.

**Applied in the spec:** R-OPS-055. Code: [rows.go](../../internal/audit/rows.go) (`DownloadGap`),
[00142_audit_download_rows.sql](../../internal/meta/postgres/migrations/00142_audit_download_rows.sql) (`audit_download_key`; since
R-OPS-056 `audit_row_key` of [00144_audit_change_rows.sql](../../internal/meta/postgres/migrations/00144_audit_change_rows.sql)).

### Q-OPS-440 · An event of a transfer names its unit and its size from now on

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: the key needs the unit of an item; the row's name needs the tag of a pull; the row's figures need the bytes. The events before
named the path and the digest only, and a remote's tag fetch is counted on the manifest's digest item (R-API-079), so no event named a
remote image's tag.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The host writes `size`, `package`, `version` and `unit` into the event from the format's classification and declaration, and the version the request was allowed to read where the path names none (chosen) | Four members more, set for every format in one place | Format-neutral; costs nothing on the path (the format's code, the request's state); the tag of a remote's pull is named | Events written before stay single rows |
| (b) The read derives the unit from the path | Nothing new stored | Old events would group | The read would need every format's path rules; the tag of a pull is in no path |
| (c) The read resolves a pull's tag through the OCI data port, as W31's drawer does | Names a pull of a client that resolved the tag with HEAD | A tag for containerd's pulls | A tag moves; a row a year later would name a tag that then pointed elsewhere |

**Choice:** (a). **Rationale:** what a row names must be what was true when the item left; the host knows the format and the request.
What is stored gains facts and loses none. An image pulled by a client that resolves the tag with `HEAD` (containerd, Docker with the
containerd image store) names no tag in any recorded request; its row names its first item's digest (Q-OPS-444).

**Applied in the spec:** R-OPS-054, R-OPS-016. Code: [download_unit.go](../../internal/formathost/download_unit.go) (`UnitOf`),
[state.go](../../internal/formathost/state.go) (`noteRead`), [stats.go](../../internal/items/stats.go) (`Served`),
[handover.go](../../internal/downloadlinks/handover.go) (`trace`), [downloads.go](../../internal/bastionmain/downloads.go) (`details`).

### Q-OPS-441 · A row stands at its first event, and no page cuts it

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A row's place is its first event; a page is the newest rows whose first event lies before the cursor; a row's items are read from its first event, whatever page it is on (chosen) | The cursor is an event's, as before | A download that goes on grows where it stands and stays open (R-UI-213); a page never cuts a row | A late event of another replica that is older than the row's first one (written within the batch's second) moves the row's start to it once, and an opened row closes |
| (b) A row's place is its last event | A download that goes on moves to the top | The newest activity first | The row jumps while it grows; the cursor of a page moves with every new item |

**Choice:** (a). **Rationale:** a reader who opened a download sees it grow in place. A row reads at most 1,000 items for its figures
(`more` beyond them, `audit.DownloadReadLimit`) and carries its first ten (`audit.DownloadPreview`), so a page costs its events and its
downloads' items, bounded however long a caller goes on.

**Applied in the spec:** R-OPS-055.

### Q-OPS-442 · A refusal, and every event of another kind, stays a row of its own

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: the sweep of every event that is written per part of an act a person sees as one (W33). It found these, per format:

| Event | A person's act | Events per act (OCI, npm, NuGet, Debian, Ansible Galaxy, generic) | On the screen now |
|---|---|---|---|
| `artifact.downloaded` | a pull, an install, a download | one per item served: OCI one per manifest and blob (a pull of 10 layers: 12); npm one per version; NuGet one per `.nupkg`, one more per `.snupkg`; Debian one per package file, a source package's `.dsc` and tarballs; Ansible Galaxy one per archive; generic one per file; also with a signed link (`delivery: link`), a handover (`handover`) and as a Bastion reports it | one row per download (R-OPS-055) |
| `bastion.data_key.handed` | a pull through a Bastion with a handover per blob of an encrypted copy | one per item handed, whatever `audit.record_downloads` says | one row per pull, beside its download's row (Q-OPS-445) |
| `artifact.deployed`, `authz.write.allowed`, `package.published` | a push, a publish, an upload | per stored file one `artifact.deployed` and the write's decision; one `package.published` per version or tag: a `docker push` of 10 layers about 12 of each and one `package.published`; NuGet two (`.nupkg`, `.nuspec`); npm, Debian, Ansible Galaxy one; generic one per file | one row per event (until R-OPS-056: one row per push and one of its writes, Q-OPS-446) |
| `artifact.deleted`, `oci.manifest.deleted`, `deb.package.deleted`, `npm.unpublish`, `package.deleted`, `ollama.manifest.deleted` | a delete of a version, an image, a folder | one per file removed and one per version or manifest; a folder's delete one per file | one row per event (until R-OPS-056: one row per delete, Q-OPS-446) |
| `malware.download_blocked`, `signature.download_refused` | a refused pull or download | one per path and client address a minute on each replica: a pull refused at an infected layer is one, at most one per layer it asked for | one row per event (unchanged) |
| `vulnerability.download_blocked`, `remote.delivery.refused` | a refused version | one per repository, version and client address a minute | one row per event (unchanged) |
| `authz.denied`, `authz.read.allowed` | a refused request; with `authz.audit.reads: all` every allowed read | folded per principal, action, repository and path a window; an allowed read one per request (a pull of 10 layers: 12) | one row per event (unchanged) |
| `mirror.pass_*`, the queue's runs | a mirror's pass, a download ahead | one per pass; a fill writes no event (Q-STOR-146) | nothing to join |

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Join only the successful transfers of the items of one unit: downloads and the data keys handed for them; every refusal and every other event stays a row (chosen) | What is the same kind as the download | A refusal is about one request, with its own reason and path (W31's builder judged it so, and it holds: a pull stops at the first refused layer); a deploy, a delete and a decision are evidence of a change, one per change | A `docker push` and a folder's delete still show their parts (H-2269) |
| (b) Join every per-item event of an act | One rule | Fewer rows | Joins changes of state, whose single events the owner has not been asked about, and refusals whose reasons differ |

**Choice:** (a). **Rationale:** the owner decided the downloads; joining uploads and deletes changes what a person reads about changes of
state, which is his to decide. What it would take is recorded in H-2269.

**Applied in the spec:** R-OPS-055.

### Q-OPS-443 · A download's events are read from its first event, oldest first

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `GET /api/v1/audit/downloads/{id}/events`, `id` the first event's: the walk of the row, paged, oldest first, whole events (chosen) | A sub-resource | Exactly the row's items, every one; a page costs its items | Its order is the opposite of the events list's |
| (b) A filter `download=` on `GET /api/v1/audit/events`, newest first | One operation | One order | Newest first needs the download's end before its first page: the whole walk for every page |
| (c) The log filtered by the row's range, repository and actor | No new operation | — | Another download of the same caller in the same minutes, of another unit, would stand among the items; an anonymous caller has no actor to filter by |

**Choice:** (a). **Rationale:** a download reads in the order its items were served. The export walks the same row with `row`
(R-OPS-017), so the list of a download's events offers its export.

**Applied in the spec:** R-OPS-055; [api-and-ui.md](api-and-ui.md) R-UI-037.

### Q-OPS-444 · An image without a tag is named by its first item's digest

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The row names the first version or tag any item names; without one, the digest of its first item (chosen) | The manifest a client fetches first | A pull by digest names the digest it asked for; containerd's pulls, which resolve the tag with `HEAD`, name the index they fetched | A row that begins with a blob (its start cut by the range or the minute, the manifest's event lost in a full buffer) names that blob's digest |
| (b) The image's name alone | Nothing guessed | — | Two pulls of two digests of one image read the same |

**Choice:** (a). **Rationale:** every client fetches the manifest before its blobs, so the first item of a pull is the manifest the
client asked for; the row names it and its digest is copyable in the opened row.

**Applied in the spec:** R-OPS-055; [api-and-ui.md](api-and-ui.md) R-UI-037.

### Q-OPS-445 · The data keys handed for a pull are a row of their own

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: a pull through a Bastion with a handover per blob of an encrypted copy writes one `bastion.data_key.handed` per blob whatever
`audit.record_downloads` says, and with it one `artifact.downloaded` per blob: two events per item of one act.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Join the keys of one unit and caller as the downloads are, one row per action (chosen) | The key holds the action | The keys of a pull read as one fact ("data keys of acme/app 1.4.0, 7 items") beside its download | Two rows for one pull |
| (b) One row for both actions | One row per pull | Fewest rows | A key handed is a security trace of its own (R-STOR-096), which a reader must find by its action |
| (c) Leave the keys single | — | — | A pull of ten layers is ten rows of keys |

**Choice:** (a). **Rationale:** the trace of a key stays findable by its action and joins as a download does.

**Applied in the spec:** R-OPS-055; [storage.md](storage.md) R-STOR-096.

### Q-OPS-446 · A push, a publish and a delete are one row, and their events stay one per file

Status: **Decided by the development agent on 2026-11-26** (W33b, at the lead's direction, by the owner's rule of the morning and his
choice for the downloads) — selected from the options below; it stands until the owner objects.

Context: W33 joined the downloads and left the changes to a decision (Q-OPS-442, H-2269): a `docker push` of an image of ten layers
showed 13 `artifact.deployed`, 13 `authz.write.allowed` and one `package.published` as 27 rows, a NuGet push three, the delete of an npm
package of three versions six. The owner's rule (R-OPS-049) is that a person reads the unit, not its files; his choice for the downloads
(Q-OPS-437) is that the evidence stays as fine as the act was.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Store per file and per version as before; the screen shows one act on one unit as one row, by W33's mechanism (chosen) | The events gain their unit, the read groups them | The owner's rule and his choice for the downloads, applied alike; every event stays provable on its own; nothing new to keep consistent | A change's row is a reading of the server, as a download's is |
| (b) One event per push or delete | Fewer events | A smaller trail | A push spans many requests with no end the server sees; what each file was is no longer an event; the journal and the webhooks are per file and per version |
| (c) Leave the changes one row per event | — | Nothing to build | A push stays 27 rows, against the rule |

**Choice:** (a). **Rationale:** the rule is about what a person reads, and the owner's choice for the downloads says how: the reading
groups, the store does not. A push and a delete are acts of a person on a unit as a pull is.

**Applied in the spec:** R-OPS-056; [api-and-ui.md](api-and-ui.md) R-UI-037; [ADR-297](../decisions.md#adr-297--the-audit-log-shows-a-download-as-one-row-and-keeps-one-event-per-item).

### Q-OPS-447 · The key of a row holds the act, so a push's files and its version are one row

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: a push writes a file's `artifact.deployed` per file and one `package.published` (npm: `npm.publish`) for the version, in the
transaction of its last file; a delete writes `artifact.deleted` per file and the format's event of the version or manifest
(`oci.manifest.deleted`, `package.deleted`, `npm.unpublish`, `deb.package.deleted`, `ansible.version.deleted`). R-OPS-055's key held the
action, so each action was a row of its own.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The key holds the act: the actions of a push are one act, those of a delete another (chosen) | `audit_row_key` maps an action to its act | One row per push or delete, which names the version it published or removed; the filters keep a row of one action where they choose one | A row holds events of several actions; its size is its files' |
| (b) The key holds the action, as for the downloads | A push is a row of its files and a row of its version | No mapping | Two rows for one act, the version's row of one item |
| (c) One key for every action of a caller on a unit | Pushes, deletes, writes and downloads of one unit in one row | Fewest rows | A pull right after a push would join it; a refusal's or a decision's category would mix with the content's |

**Choice:** (a). **Rationale:** what a person did is the act; its version is part of it. The acts are `audit.ActOf`, and the key's CASE
names the same actions (a unit test holds them together).

**Applied in the spec:** R-OPS-056. Code: [rows.go](../../internal/audit/rows.go) (`actActions`, `GroupedEvents`, `ActOf`, `groupOf`),
[00144_audit_change_rows.sql](../../internal/meta/postgres/migrations/00144_audit_change_rows.sql) (`audit_row_key`).

### Q-OPS-448 · The allowed writes of an act are a row of their own beside it

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: every write's decision is `authz.write.allowed`, written in the transaction of the change (R-AUTHZ-029): one per blob and
manifest of a push, one or two per publish, one per delete request and per file a client's fill stores. Its category is `authz`, the
files' and the versions' `content`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The writes of one caller on one package are a row of their own beside the act's, joined as a download is (chosen) | The act `writes` | The push's row lists its files and its version alone, and counts and sums them; the decisions stay findable by their action and their category (`category=authz` shows the row); as with the data keys of a pull (Q-OPS-445) | Two rows for one push |
| (b) Join the writes into the act's row | One row per push | Fewest rows | Its items mix files and decisions (13 files and 13 decisions for a push of ten layers); a filter by category would split the act's row by its events' categories |
| (c) Leave the writes single | — | — | A push of ten layers stays 13 rows of writes beside its one row |

**Choice:** (a). **Rationale:** a decision is a security trace of its own, read by another question (who was allowed what) and filtered
by its own category; it joins as the keys handed for a pull do. Its unit is the package (else the folder of its path), so the writes of
two pushes of one image by one caller within a minute are one row.

**Applied in the spec:** R-OPS-056. Code: [audit.go](../../internal/authz/audit.go) (`writeUnit`).

### Q-OPS-449 · The unit of a delete is the package, so a delete of a package is one row

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: the delete of a whole package from its screen, of an image's every tag, or an `npm unpublish --force` removes several versions in
one request; a download's and a push's unit is the version for npm, NuGet, Debian and Ansible Galaxy (R-OPS-053).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A delete names the package as its unit; the row names its versions ("3 versions") (chosen) | `details.unit` of a delete is the package | A delete of a package is the act the person did, one row; a delete of one version names that version | Two deletes of two versions by one caller within a minute are one row |
| (b) The version, as a push names it | A row per version | One unit per format | The delete of a package of 40 versions is 40 rows |
| (c) The path the request named | The act's own scope | Exact for a delete by path | A format's protocol names no path (`DELETE /v3/package/{id}/{version}`); the version events of the cascade name none |

**Choice:** (a). **Rationale:** the person deleted a package, and the row says how many versions went with it; the versions stand in the
opened row.

**Applied in the spec:** R-OPS-056. Code: [commit.go](../../internal/items/commit.go) (`nameChangeUnit`), the format producers.

### Q-OPS-450 · A change of a format whose unit is a file names its folder

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: generic files have no package; a download of one is a row of its own (R-OPS-053). The screen's upload dialog uploads the files a
person drops into one target folder one request after another, and a delete of a folder removes every file below it in one request.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The unit of a generic file's change is a folder: the folder an upload wrote it into, the folder a delete named (`<folder>/`, `/` for the root) (chosen) | Files of one folder join | The screen's upload of several files is one row, a folder's delete one row | Files a client uploads into several folders are a row per folder |
| (b) No unit: one row per file | As for downloads | — | A folder's delete of 500 files stays 500 rows |
| (c) The client names the batch (a header the screen sends) | Exact for the screen | One row per dialog | A value of the client's in the audit's key; nothing for curl or a pipeline |

**Choice:** (a). **Rationale:** a folder is what a person uploads into and deletes; it costs nothing on the request.

**Applied in the spec:** R-OPS-056. Code: [commit.go](../../internal/items/commit.go) (`nameChangeUnit`, `FolderUnit`).

### Q-OPS-451 · The filters apply to a row's every event, and the caller's name is part of its key

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: R-OPS-055's test of a predecessor and its walk applied the range and the trace only; that held because a download's events have
one action, one category and one resource. A push's events do not: `package.published` is about a `package`, its files about the
`repository`. A filter by action that took the version alone would find a predecessor among the files it left out, and the row would
vanish. The key held the principal, not the name: two system actors without one (the retention run, the purge of the trash) were one
caller.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The predecessor test and the walk apply every filter that can differ inside a key (action, prefix, category, outcome, resource, trace); the key holds the name (chosen) | A row is a chain over the chosen events | Every filter shows what it chose, as a row; two system actors are two callers | The probe reads the predecessor's row to test the filters, as it did for the trace |
| (b) Apply no filter to the chain | As R-OPS-055 | — | A filter by `package.published` showed no push at all |
| (c) Turn the filters off for the rows | — | — | The screen's filters stop working |

**Choice:** (a). **Rationale:** the rows join what the filters chose, which was R-OPS-055's rule; with several actions in an act the rule
must reach the chain. The events of one row (`GET /api/v1/audit/rows/{id}/events`) stay unfiltered.

**Applied in the spec:** R-OPS-056. Code: [audit.sql](../../internal/meta/postgres/queries/audit.sql) (`ListAuditRowsNewest`,
`ListAuditGroupMembers`, `AuditGroupStartKey`).

### Q-OPS-452 · The filter by an actor's name is an index condition

Status: **Decided by the development agent on 2026-11-26** — selected from the options below; it stands until the owner objects.

Context: the filter `actor` was `actor_id = <the value as a UUID> OR actor_name = <the value>`, no index condition of the events list, the
rows or the export: each read scanned the range until its page was full. W33 measured the rows with `actor=` at 1.2 s against the events
list's 95 ms; with the acts of R-OPS-056 grouped a page of rows scans more. Measured at 3 million events (the screen's filter sends the
actor's name): the rows of a name 2,134 ms and of a name with no event 3,946 ms without an index, 20 ms and 6 ms with one; the events list
177 ms against 2.6 ms ([developer/audit.md](../developer/audit.md#the-rows-of-the-screen)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The value is an ID when it is a UUID, a name otherwise, never both; a partial index on `(actor_name, occurred_at DESC)` (chosen) | Each read's actor filter is one index condition: the ID on `audit_event_actor_idx`, the name on `audit_event_actor_name_idx` | A hundredfold faster for a name, in all three reads; the events of a name a user had before a rename stay found by that name | 143 MB at 3 million events beside the table's other indexes (`audit_event_actor_idx` 165 MB), and an index entry more per event (H-2344) |
| (b) Resolve a name to its principal's ID at the read, filter the ID alone | No new index | The ID's index exists | An event written under a former name, a system actor's name and a deleted principal's events are not found by the name the log shows |
| (c) Leave it | — | — | Seconds per page of a filter the screen offers first |

**Choice:** (a). **Rationale:** the screen filters by the name it shows, and an audit trail must find the events by what it recorded; a
name that is a UUID is no name any principal can have.

**Applied in the spec:** R-OPS-017, R-OPS-056. Code: [store.go](../../internal/audit/store.go) (`args`),
[audit.sql](../../internal/meta/postgres/queries/audit.sql), [00144_audit_change_rows.sql](../../internal/meta/postgres/migrations/00144_audit_change_rows.sql).

### Q-OPS-474 · A read of the trail is an event, once per reader, query and window

Status: **Decided by the development agent under the owner's rule of 2026-12-02** (a question whose answer follows from the product's
purpose or a rule he already gave is decided, not presented): an enterprise audit asks who looked at the trail.

Context: only the export wrote an event (`audit.exported`); the list, one event and the screen's rows left none, so a holder of
`audit:read` could read the trail without a trace (H-144, closed by this decision). The screen reads its rows again every 30 seconds
(R-UI-213, `LIVE_SLOW_MS`), so an event per request would be 120 per open hour.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An event per request | Every read writes `audit.read` | Exact | The live refresh fills the trail: 120 events an hour per open screen |
| (b) Once per principal and query in a window, across the replicas (chosen) | A read writes `audit.read` when its principal has no open window for the query; the window is a row of `audit_read_mark` that the replica claims in the transaction of the event | Who read what, and when, is in the trail; the refresh and the next page add nothing; the same query through another replica is one event | A window per query is a row in the database, and a read costs one short transaction |
| (c) Once per replica, in memory, as the denials (R-OPS-015) | The writer's deduplication | No table | n replicas write up to n events per window; behind a load balancer the screen's refreshes land on every replica |

**Choice:** (b), with a window of 15 minutes and no setting. The query is the read's kind, the event or row it names, its filters and
its range with each bound at the window's grain (`Truncate(15m)`); the page (`cursor`, `limit`) is not part of it. A screen kept open
for an hour makes 120 reads and writes four or five events, since a range that moves with the clock passes into the next quarter of an
hour four times an hour; a new filter, another range or another reader writes a new one at once. A shorter window adds events without
adding a reader, a longer one would let a reader's return to the same query within the hour go unseen. The event is committed before
the answer is sent and a read that cannot be recorded is not answered, as the export; a read that answers 404 or 400 writes nothing. A
claim deletes up to 100 ended windows (`FOR UPDATE SKIP LOCKED`), so the table holds about the open ones; it is transient for a
restore. What the screen shows from the list it holds (an event or a row opened from it) is recorded by the read of that list.

**Follow-up of 2026-12-05 (the development agent):** the owner asked "Wieso wird das einmalige Anschauen des Autdit-Logs mit zwei
Eintraegen quittiert?". The screen reads its rows (`GET /api/v1/audit/rows`) and its strip (`GET /api/v1/audit/timeline`) with the same
filters and range when it opens, and the key held the read's kind, so one look wrote one `audit.read` with `read: rows` and one with
`read: timeline`. One look is one entry: the key now counts the rows and the timeline of the same filters and range as one look
(`Read.look`), so the first of the two claims the window and writes the event, and the other adds nothing. The event's `read` stays the
kind of the read that opened the window; it does not also name the second read, because the trail is append-only and naming it would
take an amended event or a second one, the very entry this removes; a reader who sees `rows` or `timeline` with a range and filters
knows that both are one question of the same events. Every other distinction stays: another filter, range or reader writes a new event,
the list of events (`GET /api/v1/audit/events`, the API's own list) is its own look, and one event and one row's events stay their own.
`audit_read_mark` keeps its schema; a window opened under the old key ends within 15 minutes, as the table is transient.

**Applied in the spec:** R-OPS-016's table (`audit.read`), R-OPS-017 (**Reads are audited**), Q-OPS-50's row on reading the trail.
Code: [reads.go](../../internal/audit/reads.go), [events_audit.go](../../internal/audit/events_audit.go),
[00179_audit_read_marks.sql](../../internal/meta/postgres/migrations/00179_audit_read_marks.sql), `recordRead` in
[audit_api.go](../../internal/api/v1/audit_api.go).

### Q-OPS-473 · The recheck of a blob is an event of the registry

Status: **Decided by the development agent** while building W-37's package P1 ([storage.md](storage.md) R-STOR-027); the owner reviews
it.

Context: the recheck was the one act of the storage operations without an event; the storage page offers it as **Check again**.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `storage.blob.rechecked` in R-OPS-014's registry, category `system`, transactional, no hook, not journaled; its data the digest, the content state after the reads and each copy's connection and state (chosen) | Who rechecked what, and what it found | The audit log answers who looked at a damaged blob and when; the data hold no path, no item and no secret | One event per click |
| (b) Reuse `system.task_triggered` | No new type | — | A recheck is no task (R-API-020) and has no job |

**Choice:** (a). Not journaled: a recheck writes no object and grants nothing, so a restore has nothing to withdraw. **Applied in the
spec:** R-OPS-014's table; code: [events_storage.go](../../internal/audit/events_storage.go) (`registerBlobRechecked`).

### Q-OPS-472 · The acknowledgement of a finding is an event of the registry

Status: **Decided by the development agent** while building W-37's package P4 ([storage.md](storage.md) R-STOR-111); the owner reviews it.

`storage.finding.acknowledged` in R-OPS-014's registry, category `system`, transactional with the acknowledgement (an acknowledgement the
audit log does not hold is not made), no hook, not journaled: it resolves, writes and grants nothing, so a restore has nothing to withdraw.
Its data are the finding's id, its connection, the blob's digest and the note (at most 500 characters, empty without one); the caller is the
actor, the finding (`storage_finding`, its id) the subject. **Applied in the spec:** R-OPS-014's table; code:
[events_storage.go](../../internal/audit/events_storage.go) (`registerFindingAcknowledged`).

### Q-OPS-470 · The task `storage-history` in R-OPS-019's list

Status: **Decided by the development agent** (W-37, 2026-11-26).

The history of the stored content ([storage.md](storage.md) R-STOR-108 to R-STOR-110) is kept bounded by a task of its own, `storage-history`
(queue `maintenance`, exclusive, `37 * * * *`, [Q-STOR-521](storage.md#q-stor-521--the-task-is-hourly-and-exclusive-and-deletes-in-batches-of-10000)),
not by the task `storage-summary`: the summary replaces a snapshot, the history deletes by age, and either can be run or switched off
alone under `maintenance.tasks`. It writes no content and runs in read-only maintenance mode (R-OPS-024). **Applied in the spec:** R-OPS-019.

### Q-OPS-471 · The labels of the history's three metrics stay within R-OPS-007's set

Status: **Decided by the development agent** (W-37, 2026-11-26).

`quader_storage_writes_fallen_over_total` carries `connection` (at most eight values, R-STOR-050) and `reason`, a code of
`blob.FailureCode` (fourteen words, fixed in code; [Q-STOR-517](storage.md#q-stor-517--events-store-a-code-never-the-sdks-text));
`quader_storage_reads_unavailable_total` carries `connection` alone; `quader_storage_uploads_unavailable_total` none, since an upload is
refused once and the connection it is counted on in the history is a choice of that record ([Q-STOR-513](storage.md#q-stor-513--counts-are-flushed-per-minute-per-replica)).
No label holds a digest, a key or a text of the store. **Applied in the spec:** R-OPS-007.

### Q-OPS-460 · A malware scanner's report names the calls its slots hold

Status: **Decided by the development agent** on 2026-11-26 (W-36's plan, B.12 and C.3) and built on 2026-11-27 — selected from the options
below; it stands until the owner objects.

Context: the settings page lists, per replica of `malware-scanner-clamav`, what it works on (**Working on**, W-36's package P6). The
replicas' slots in use already come from their reports (Q-MAL-110); the scan controller knows its calls per address
([malware-scanning.md](malware-scanning.md) R-MAL-038), but an address is no row of the report.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The report of the kind `clamav` names each call its slots hold, its digest and since when; `packages` keeps them in `scanner_replica.calls` (migration 00153), at most `slots_total` (chosen) | The replica's own list | The list and the slots in use are one source, so one fact never has two numbers (Q-MAL-110); no join of an address to a pod | A report names digests (H-1161 bounds what a taken-over scanner can make up: at most its slots, digests of the call's form) |
| (b) The controller's row per address, joined to the report by the pod's name | No change of the report | — | Two sources for one column; an address and a pod's name meet only in the controller's last answer |
| (c) No list | Nothing | — | The screen cannot say what a replica works on |

**Choice:** (a). The digest is the blob's, as the worker's call names it; the API answers it as 64 hexadecimal digits. A row of another
kind has none (`null`). **Applied in the spec:** R-OPS-048; [malware-scanning.md](malware-scanning.md) R-MAL-041;
[security/scanner-replicas.md](../security/scanner-replicas.md).

### Q-OPS-461 · A report may be 16 KiB

Status: **Decided by the development agent** on 2026-11-26 (W-36's plan, C.3) and built on 2026-11-27.

A report was a few hundred bytes under a bound of 4 KiB. A call adds 126 bytes (`{"digest":"sha256:<64>","since":"<RFC 3339 with
nanoseconds>"},`), at most one per slot, and a replica has at most 64 slots: a report of 64 slots that each hold a call is 8,335 bytes
(measured as the JSON of the report of `TestR_OPS_048_AMalwareScannerReportsItsCallsWithinItsSlots`, which holds it under the bound). The
bound rises to 16 KiB, which holds that with room and still bounds what one request of a scanner makes `packages` read. **Applied in the spec:** R-OPS-048.

### Q-OPS-480 · A grant's signature is redacted by a fixed rule

Status: **Decided by the development agent** on 2026-12-10, building package TF-2; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A fixed pattern of the scrubber, beside the token pattern (chosen) | `qdr_sig=` loses its value in every string the scrubber reads | An operator's list cannot drop it; the grant is a credential like a token | One more pattern per scrubbed string that holds `qdr_sig` |
| (b) `qdr_sig` in the default of `log.request.redact_query_params` | The configurable list | No new pattern | A list given in the values replaces the default whole and would log the signature |

**Choice:** (a). `qdr_tid` and `qdr_exp` stay readable: a token ID is no secret and names the token a line is about. **Applied in the
spec:** rule 3 of R-OPS-013; [endpoints.md](endpoints.md) R-EP-021. Code: the pattern `grant` of
[redact.go](../../internal/observability/redact.go); `TestR_EP_021_TheScrubberRedactsAGrantsSignature`.

### Q-OPS-481 · The registry of log components is every name the code logs under

Status: **Decided by the development agent** on 2026-12-14, building package RS-13; it stands until the owner objects.

R-OPS-012 refuses an unknown component and listed sixteen names "at least". Six of them (`api`, `config`, `db`, `gc`, `npm`, `nuget`)
no code logged under, while the code used about a hundred others that no list held. A replica knew only the components it had built a
logger for, which differ between `web` and `worker`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The sixteen names alone | A fixed list | The same on every replica | An override of `db` changes nothing; `blob` or `outbound-proxies` cannot be raised |
| (b) The fixed list plus what the answering replica built | The behaviour before | No list to keep | The same request answers `422` on a `web` replica and `200` on a `worker` |
| (c) Every name the code logs under, in one list an archtest holds (chosen) | [components.go](../../internal/observability/components.go); `CheckLogComponents` fails on a constant name after `"component"` that the list lacks; a computed name (the image scanner's unit, the upstream records' purposes) is added by hand | Every replica answers the same; every name that logs can be raised; a new name is one line | A name computed at run time escapes the check |

**Choice:** (c). **Rationale:** the requirement asks for "a registered component"; (c) makes the registry real and the refusal the same
whichever replica answers. **Applied in the spec:** R-OPS-012. Code: [components.go](../../internal/observability/components.go),
[logcomponents.go](../../internal/archtest/logcomponents.go).

### Q-OPS-482 · The override travels in the area `cache`, and its expiry is the database's time

Status: **Decided by the development agent** on 2026-12-14, building package RS-13; it stands until the owner objects.

R-OPS-012 named a change area `system_state` that is not registered (Q-OPS-207 put the banner and the maintenance mode in `cache`), and
left open whose clock sets `expiresAt` and how a replica catches a change it missed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The area `cache` with the kind `log_levels`, the database's clock, a follower per replica (chosen) | The write notes `{"kind":"log_levels"}`; every replica's follower ([log_levels.go](../../internal/sysstate/log_levels.go)) reads the key on that note, on a flush of the area and once a minute, and puts it in force; `expiresAt` is `now()` of the writing transaction plus the duration | No migration, as Q-OPS-207; the banner's cached copy is not flushed by it; one clock for every replica | The requirement's text named another area |
| (b) A new change area `log_levels` | A migration seeds its epoch row | An epoch of its own | A migration for one key, against Q-OPS-207 |
| (c) The writing replica's clock for `expiresAt` | `time.Now()` of the replica that wrote | No query | A replica with a skewed clock moves the instance every other replica reverts at |

**Choice:** (a). A first read that fails does not stop a replica: the configured levels stay, and the follower reads again within a
minute. **Applied in the spec:** R-OPS-012 (propagation), the area table of [architecture.md](architecture.md) R-ARCH-018. Code:
[log_levels.go](../../internal/sysstate/log_levels.go), `ApplyOverride` of [logger.go](../../internal/observability/logger.go),
[wire_log_levels.go](../../internal/app/wire_log_levels.go). ADR:
[ADR-502](../decisions.md#adr-502--a-log-level-override-is-stored-once-and-every-replica-applies-and-reverts-it-itself).

### Q-OPS-483 · A flush entry carries an ID, and a resynchronised area `cache` flushes every cache

Status: **Decided by the development agent** on 2026-12-14, building package RS-14; it stands until the owner objects.

R-OPS-047 writes a flush entry to the area `cache`. A replica applies every change of an area up to three times (its own commit, the
Valkey message, the poll), and a poll that resynchronises an area skips what lies in the gap.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An ID per flush, a listener beside the registry (chosen) | `{"kind":"flush","id":"<random>"}`; the `FlushListener` remembers the last 16 IDs and calls `Registry.FlushAll("admin")` once per ID; a resynchronised area `cache` (a gap, an unknown payload version, an epoch that went backwards) flushes every cache with that reason | One flush, one count per cache on every replica; a skipped entry is not lost | 16 IDs held per replica |
| (b) No ID | Every arrival flushes | Simpler | `quader_cache_flushes_total{reason="admin"}` counts two or three per flush, and a cache filled between arrivals is emptied again |
| (c) A change area of its own | A migration seeds its epoch | The area says what it carries | A migration for what the area `cache` was registered for (R-ARCH-018) |

**Choice:** (a). The cache package stays a leaf: the listener lives in [cache_flush.go](../../internal/sysstate/cache_flush.go), which
owns the other kinds of the area. **Applied in the spec:** R-OPS-047 (Built). Code: [wire_coordination.go](../../internal/app/wire_coordination.go).

### Q-OPS-484 · The negative part is one statement and one reload, not a change per repository

Status: **Decided by the development agent** on 2026-12-14, building package RS-14; it stands until the owner objects.

R-OPS-047 inserts one invalidation of scope `negative` for every remote repository in one transaction. The payload of
`cache_invalidation` carries one row ([Q-OPS-154](#q-ops-154--the-change-payload-of-cache_invalidation-carries-the-whole-row)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One `INSERT … SELECT` and one change `{"k":"reload"}` (chosen) | Every replica's set reads every row again, as after a gap | One statement and one change whatever the number of remotes | The rows are in force once the reload ran, milliseconds after the change |
| (b) One insert and one change `add` per repository | The rows travel in the payloads | No query on the replicas | With 500 remotes 500 statements, 500 changes and 500 Valkey messages in one transaction |

**Choice:** (a). The rows are counted in the answer; no `repository.cache_invalidated` is written, the flush's
`system.caches_flushed` is. A remote that is being deleted gets no row. **Applied in the spec:** R-OPS-047 (Built). Code:
`InvalidateNegativeEverywhereTx` of [service.go](../../internal/proxy/invalidation/service.go), `InvalidationInsertNegativeAll` of
[invalidation.sql](../../internal/meta/postgres/queries/invalidation.sql).

### Q-OPS-486 · The table of content types holds no type a browser renders or runs, and no host's list

Context: R-OPS-034 built the table from Go's `mime` package first. That package holds `text/html`, `image/svg+xml` and
`text/javascript`, and on Linux it reads `/etc/mime.types` and friends, so the image's base layer would decide a served type.
Decision: the table is Quader's own list plus the operator's overrides. Its own list names only text a browser shows passively and
archive and package types; an operator who wants another type adds it as an override.
Consequence: the served type is the same on every host. The download headers of R-ARCH-007 (`nosniff`, the sandbox CSP,
`attachment`) stay whatever the table says.

### Q-OPS-487 · A stored type that says nothing gives way to the table

Context: a client that sends no type, or `application/octet-stream`, stores a file whose type tells a reader nothing.
Decision: at read, a stored type wins unless it is empty or `application/octet-stream`; then the table decides by the file's name;
else `application/octet-stream`. A deploy that sends `application/octet-stream` counts as one that sent no type.
Consequence: a file stored before the table knew its suffix gets the table's type at its next read, and an operator's override
reaches files already stored.

### Q-OPS-485 · One alert warns of a client certificate 14 days before its end and after it

Status: **Decided by the development agent** on 2026-12-14, building package RS-26; it stands until the owner objects.

`quader_client_certificate_expiry_timestamp_seconds{name}` is exported by every replica with the snapshot of the client certificates
(R-REPO-034); the manual gave a PromQL line and the chart shipped no rule. A TLS certificate has two alerts, a warning and a critical
(R-HA-045's table).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One warning `QuaderClientCertificateExpiring`: `min by (name) (…) - time() < 14 * 86400` for 1 h, one alert per name, always rendered (chosen) | Fires 14 days ahead and stays while the certificate has ended | One rule; a remote whose upstream refuses an ended certificate fails with `502 upstream_tls_failed` on its own, which the repository shows, so a second, critical page adds nothing a reader can act on sooner | An ended certificate is a warning, not a critical |
| (b) A warning and a critical `…Expired`, as for TLS | Two severities | An ended TLS certificate of a listener breaks every client; an ended client certificate breaks the remotes that name it, and the repositories say so |
| (c) Rendered only while a certificate exists | — | The chart cannot know; a rule without series stays silent anyway |

**Choice:** (a). `min by (name)` folds the replicas' series; a deleted certificate's series goes, so its alert ends. The annotation says the
rotation: store the renewed certificate under a new name, choose it in the remotes its page lists, delete the old one (Q-API-556).
**Applied in the spec:** [ha-and-helm.md](ha-and-helm.md) R-HA-045 (the table's row). Code: [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl),
the rule tests of [rules_test.yaml](../../deploy/helm/quader/tests/rules_test.yaml).

### Q-OPS-489 · A bundle redacts a value by what it is, besides the name of its field

Status: **Decided by the development agent** on 2026-12-14, building package RS-16; it stands until the owner objects.

A bundle leaves the installation by hand. R-OPS-013 scrubs records by the names of their keys and the shapes Quader knows (its tokens,
`Authorization` values, user information, signed queries, the CI providers' tokens); a bundle also holds free text no logger wrote
(goroutine dumps, a metrics exposition, a source's error) and JSON of other components.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every file passes `support.Text` or `support.JSON` at the writer: the scrubber of R-OPS-013, plus the shapes of a credential of another system wherever it stands (a PEM private key, a JSON Web Token, an AWS or Google Cloud access key, a Hugging Face Hub token, a `password=`/`"secret": …` assignment in free text); in JSON a member under a secret's name loses its value whatever it is (chosen) | By value and by name, at the one door every part goes through | A record already scrubbed passes once more; the profiles are binary and pass as they are |
| (b) A list of field names | Simple | A token in a log message, an error or a label passes |
| (c) Rely on each source | No second pass | Every new source would have to remember it; the logger's rules do not cover dumps or metrics |

**Choice:** (a). The binary heap and CPU profiles name functions and files and lose every profiling label at the writer
([Q-OPS-494](#q-ops-494--a-bundle-drops-every-profiling-label-at-the-writer)); a secret of a shape the redaction does not know is [H-3630](../security/data-and-secret-flow.md#h-3630--a-credential-of-an-unknown-shape-in-free-text-reaches-a-support-bundle-or-an-audit-event). **Applied in the spec:** R-OPS-027. Code: [redact.go](../../internal/support/redact.go), [archive.go](../../internal/support/archive.go).

### Q-OPS-490 · The configuration export is listed as absent until configuration as code exists

Status: **Decided by the development agent** on 2026-12-14, building package RS-16; it stands until the owner objects.

R-OPS-027's cluster part holds "a configuration export without secrets (R-OPS-032)"; R-OPS-029 to R-OPS-032 are not built.

| Option | For | Against |
|---|---|---|
| (a) `config-export.json` stays in the part list, `absent` with the reason "configuration as code (R-OPS-032) is not built", and `configExport` stays a parameter (chosen) | The manifest says what is missing and why; the request shape is the one of the spec | A parameter that changes nothing today |
| (b) Leave the file and the parameter out | Shorter | The manifest would hide a file the spec names |
| (c) Export the effective configuration under that name | A file | It is not the export R-OPS-032 defines, and `effective-config.json` holds it already |

**Choice:** (a). **Applied in the spec:** R-OPS-027. Code: `ClusterPlan` of [params.go](../../internal/support/params.go).

### Q-OPS-491 · One stored deadline, and the last part turns the bundle ready

Status: **Decided by the development agent** on 2026-12-14, building package RS-16; it stands until the owner objects.

R-OPS-027 turns a bundle `ready` when every part exists and `partial` after `support.collect_timeout`; the replicas and a job that a
drain hands to another worker must agree on that time.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `collect_until` written at the creation from `support.collect_timeout`; a part is linked only while the bundle collects, and the link of the last part turns it `ready` in the same transaction; the job turns it `partial` at `collect_until`, or `failed` when it could not write the part `cluster` by then (chosen) | One deadline in PostgreSQL, whichever replica reads it (INV-18); `ready` the moment the last part lands; a part that comes late is not linked and its blob is collected | Two columns more than the spec's schema (`collect_until`, and `items` for the part list) |
| (b) Each replica computes the deadline from its own configuration | No column | Replicas with another setting disagree |
| (c) Only the job decides `ready` by polling | One writer of the state | A bundle stays `collecting` up to a poll interval after its last part |

**Choice:** (a). The job polls every second while it waits, and turns the bundle ready itself when two last parts were linked at
once (neither transaction saw the other's part); it releases itself at a drain; a resumed attempt replaces the part `cluster`
(the upsert of R-OPS-027 step 3). **Applied in the spec:** R-OPS-027 (the schema). Code: [store.go](../../internal/support/store.go),
[job.go](../../internal/support/job.go), [support.sql](../../internal/meta/postgres/queries/support.sql).

### Q-OPS-492 · A readiness check's own request that passes is logged at debug

Status: **Decided by the development agent** on 2026-12-14, building package SW-12; it stands until the owner objects.

The object store's readiness check sends a `HEAD` on every connection's sentinel key about 27 times a minute per replica, a `404` by
design. Logged at `info` like every upstream request, it was 70 % of a worker's log on the owner's installation (708 of 1,012 lines in
26 minutes), about 39,000 lines a day per replica, around the requests made for a client.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The check's own request logs at `debug` while it passes, at `info` when it fails (chosen) | The check marks its requests (`outbound.Call.Quiet`); the upstream log's level is `debug` for a marked request the store answered `200` or `404` | The log at its default level holds the requests made for a client and every failing probe; `debug` on the component `storage` shows the probes again | One record per request still, at another level than R-OPS-011's other records |
| (b) No record for the check's own request | The check bypasses the upstream log | No line at all | A failing probe leaves no upstream record; R-OPS-011's "every request" would be broken outright |
| (c) Keep `info` | Nothing changes | One level for every record | The noise stays |

**Choice:** (a). **Rationale:** the upstream log is for the requests made for a client and for what fails; a probe that passes says
nothing the readiness endpoint does not. **Applied in the spec:** R-OPS-011. Code: `probePassed` of
[wire_blob.go](../../internal/app/wire_blob.go), `Call.Quiet` of [factory.go](../../internal/outbound/factory.go);
`TestR_OPS_011_TheReadinessCheckLogsItsOwnRequestAtDebugWhileItPasses`.

### Q-OPS-493 · A Bastion's client listener logs a broken TLS handshake at DEBUG, without the address

Status: **Decided by the development agent** on 2026-12-14, building package SW-5; it stands until the owner objects.

Go's server writes `http: TLS handshake error from <address>: <reason>` for every handshake a client breaks off. An internet-facing
Bastion met 18 in 26 minutes on two replicas (scanners, a load balancer's probes), each a `WARN` with an address no request line names.
No metric counts them but the refused client certificates (`quader_tls_client_certificates_refused_total`).

| Option | For | Against |
|---|---|---|
| (a) The Bastion's client listener writes it at `DEBUG` and every net/http line of the listener without the peer's address; the ops listener and the main installation keep `WARN` (chosen) | The internet's noise leaves the Bastion's log; the documentation server's rule (R-ARCH-039) for the address | Nothing at the default level shows a client whose handshakes fail |
| (b) The same for every listener of every role, in `httpserver` | One rule | The main installation's mTLS listener of the ClamAV definitions logs a refused client certificate only there ([clamav.md](formats/clamav.md)) |
| (c) A counter instead of the line | Visible at any level | A metric nobody asked for; the line stays at `DEBUG` for a diagnosis |

**Choice:** (a). A client certificate that was presented and refused is no noise, and which one it was stands in the line alone: it stays `WARN`
(SRF-BASTIONCERTLOG-1). A handshake without a certificate is `DEBUG`. **Applied in the spec:** [bastion.md](bastion.md) R-BAS-042. Code: `connLines` of
[connlog.go](../../internal/bastion/server/connlog.go), `httpserver.RefusedClientCertificate`, `httpserver.ServerConfig.ErrorLog`.

### Q-OPS-494 · A bundle drops every profiling label at the writer

Status: **Decided by the development agent** on 2026-12-15, building package LO-1; it stands until the owner objects.

A profiling label is a key and a value that code attaches to a goroutine (`runtime/pprof.Do` and its kin); the runtime copies it into
every CPU sample of the goroutine and, since Go 1.27, into the goroutine's header in a dump (`goroutine 7 [select] {repository: acme}:`).
Its value is whatever the code that set it was handed. The module's own code sets none (the archtest); a dependency may: gRPC's server
labels its goroutines with the method under `GRPC_GO_SERVER_GOROUTINE_LABELS`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The writer drops every label with a string value from `heap.pb.gz` and `cpu.pb.gz`, empties the strings of the table only such labels named, and cuts the labels out of each header of `goroutines-<n>.txt` (chosen) | One rewrite of the protocol buffer with `protowire`, no new dependency; the runtime's numeric labels (the heap profile's `bytes`) stay | Whatever sets a label, a dependency included, its value never reaches a bundle; functions, files, lines and values stay | A label someone set to diagnose a case is not in the bundle |
| (b) The same, numeric labels too | Simpler | The same | `pprof -tags` loses the heap profile's allocation sizes |
| (c) Keep only the archtest | Nothing to write | No code of the module sets a label | A dependency's label passes; the dumps print labels since Go 1.27 |
| (d) `GODEBUG=tracebacklabels=0` for the dumps | One line | The runtime prints none | An operator's `GODEBUG` turns it back; the CPU profile still carries labels |

**Choice:** (a). The archtest stays as the second door and because a crash's traceback on standard error prints the labels too,
where nothing drops them ([H-3730](../security/data-and-secret-flow.md#h-3730--a-dependencys-profiling-label-stands-in-a-crashs-traceback-on-standard-error)). A profile that does not parse marks its file `failed` rather than pass as it is. **Applied in the spec:**
R-OPS-027. Code: [profile_labels.go](../../internal/support/profile_labels.go), `partWriter.profile` and `goroutines` of
[replica.go](../../internal/support/replica.go), [pproflabels.go](../../internal/archtest/pproflabels.go);
`TestR_OPS_027_AProfileLosesItsStringLabels`, `TestR_OPS_027_AGoroutineDumpCarriesNoProfilingLabel`.

### Q-OPS-495 · Read-only maintenance without cache filling cuts the fetches already running

Status: **Decided by the development agent** on 2026-12-15 (package LO-81); it stands until the owner objects. Built: `Switch.Hold`
of [offline.go](../../internal/proxy/offline/offline.go), `MaintenanceFollower` of
[maintenance_follower.go](../../internal/sysstate/maintenance_follower.go), started in `wireInfra` of
[wire_keys.go](../../internal/app/wire_keys.go). Tests: `TestR_OPS_024_AHoldEndsTheEpochAsTheSwitchDoes`,
`TestR_OPS_024_ReadOnlyWithoutCacheFillingHoldsTheFetchEpoch` (unit).

R-OPS-024 has a remote serve "only what they already cache, as in global offline mode" while the installation is read-only with
`cacheFill: false`. The global offline switch cuts the fetches already running at its epoch on each replica
([repositories-and-proxy.md](repositories-and-proxy.md#q-repo-606--the-switch-cuts-the-fetches-running-on-a-replica-at-its-epoch-there)
Q-REPO-606); the mode was read only when a request decided to fetch, so a fetch sent before it went on and stored what it received.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Cut like the switch (chosen) | The mode holds the switch's epoch on each replica: a follower reads `maintenance_mode` at start, on the poll's note of kind `system_state` and every 30 s, and holds the epoch while the mode is `read_only` without cache filling; the hold is released when the mode ends or cache filling is switched on | "As in global offline mode" holds for what already runs too; one epoch and one cut path for both modes | A storage migration that switches the mode on ends the downloads that were filling the cache at that second; their clients get `404 not_cached_offline` |
| (b) Let the running fetches finish | Nothing changes | A transfer that began before the window completes and its client gets the artifact | A fill commits after the operator froze the content, during the window the mode exists for |

**Choice:** (a). The mode exists to stop writes while an operator works on the storage; a fill that commits afterwards is such a write.
The follower reads PostgreSQL, not the store's cached copy, because the note flushes that copy in the same poll in an order the
follower does not know. A failed read keeps what is in force; the requests ask the mode themselves, so a new fetch is refused from the
first request on. **Applied in the spec:** R-OPS-024, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-031 and Q-REPO-606.

### Q-OPS-500 · A job's run is a span of its own, and every log line of it carries its trace ID

Status: **Decided by the development agent on 2026-12-20** (plan DL-WHY) — selected from the options below; it stands until the owner
objects.

Context: R-OPS-018 promises a trace ID for every request and every job, and the job's row stores its enqueue's `traceparent`
([job.go](../../internal/jobs/job.go)). The worker offers a hook for it (`Wrap` of `jobs.WorkerOptions`, [worker.go](../../internal/jobs/worker.go))
that the composition root does not set, so a job's log lines carry `job` and the upstream log's records `job_id`, and no trace. A failed
download should name one ID an administrator searches the logs by (R-UI-299); the row's `job_id` is cleared when its attempt ends.

| Option | For | Against |
|---|---|---|
| **(a) Set `Wrap`: a span per run, continuing the enqueue's trace, its trace ID in the run's context, so every log line and upstream record of the run carries `trace_id`; the queue's failure stores it (chosen)** | What R-OPS-018 already says; one ID for an attempt in the screen, the logs and an exported trace; every job gains it at once | A span per job run where export is on |
| (b) The failure stores the job's ID; an administrator searches by `job_id` | No change to the worker | The ID only some records carry, and not the one a request's error shows; a second ID beside the trace |
| (c) A trace only for the download queue's jobs | Narrow | R-OPS-018's promise stays broken for every other job |

**Choice:** (a). The run's log lines keep `job`; the failure stores both (R-CUR-035). **Applied in the spec:** R-OPS-018,
[remote-curation.md](remote-curation.md) R-CUR-035.

### Q-OPS-501 · A job's run is a child of its enqueue's span, not a link

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-2) — selected from the options below; it stands until the
owner objects.

Context: R-OPS-018 said a job's span links to the trace that enqueued it; Q-OPS-500 chose a run that continues the enqueue's trace. No
enqueue stored a `traceparent` (`EnqueueSpec.Traceparent` was set nowhere).

| Option | For | Against |
|---|---|---|
| **(a) Every enqueue stores the `traceparent` of its context; the run is a child span in that trace (chosen)** | The `X-Request-Id` a person got for starting a download finds the attempt's log lines; one trace from the request to the run | The runs one dispatch starts, and a run started by another run, share that trace; the job's ID tells them apart |
| (b) A new trace per run with a span link to the enqueue | Each run has its own trace ID | The ID a person got finds no line of the run; a second ID to hand over |
| (c) Only the download queue's enqueues store it | Narrow | R-OPS-018's promise stays broken for every other job |

**Choice:** (a). `jobs.Queue`'s enqueue takes the span of its context where the caller gives none, so every caller gains it; a failure of
the download queue names `trace` and `job` (R-CUR-035). **Applied in the spec:** R-OPS-018.

### Q-OPS-502 · A run's lines without its context carry its trace through the run's logger

Status: **Decided by the development agent on 2026-12-21** (package DL-WHY-2) — selected from the options below; it stands until the
owner objects.

Context: the log handler adds `trace_id` from a line's context (`InfoContext`); many lines of a job's run are written without one
(`Info`, `Warn`), and the worker's lines that settle a run are written after its context ended.

| Option | For | Against |
|---|---|---|
| **(a) The run's logger in its context writes a line without a trace with the run's (`TracedLogger`); the worker's settle lines carry the run's `trace_id` (chosen)** | Every line of the run through its logger names its trace; no field twice | A line through a logger the code holds of its own (not the context's) and without the context still has none |
| (b) Only lines written with the run's context | No change | Most lines of a run name no trace |
| (c) `With("trace_id", …)` on the run's logger | Simple | A line written with the context then carries `trace_id` twice |

**Choice:** (a). **Applied in the spec:** R-OPS-018.

### Q-OPS-503 · A replica's speed is counted once for all its downloads and published with them

Status: **Decided by the development agent on 2026-12-21** (package WORKER-SLOTS) — selected from the options below; it stands until the
owner objects.

Context: the owner wants the aggregated download speed per worker in the admin area. A running download's speed is measured already, over
the last 10 s of its samples (Q-OPS-421); the row of a replica lists at most 200 downloads, and a file fetched in less than a publication
interval is in no list.

| Option | For | Against |
|---|---|---|
| **(a) The tracker counts every byte once more for the replica, and the same window of 10 s gives its speed, published in the replica's row (chosen)** | Every download counts, the short ones too; one measurement, one row, one write | The row lives up to 10 s longer than the last download |
| (b) Add the published speeds of the replica's downloads up at the read | No new figure | A bulk of small files reads 0 B/s |
| (c) Read the rate from Prometheus | None in Quader | Not every installation has one, and Quader has no access to it |

**Choice:** (a), [tracker.go](../../internal/fills/tracker.go). It counts the bodies of artifacts, as the lists of downloads do, not the documents and
indexes a run reads; the figure's tooltip says so. **Applied in the spec:** R-OPS-003, R-OPS-050.

### Q-OPS-504 · What waits is the jobs whose time has come, and the load is one read of PostgreSQL

Status: **Decided by the development agent on 2026-12-21** (package WORKER-SLOTS) — selected from the options below; it stands until the
owner objects.

| Option | For | Against |
|---|---|---|
| **(a) `waiting` is the queued jobs of the queue with `run_at` in the past (chosen)** | It is what a free slot would start at once, so it says whether more slots would help | A download row that waits for its repository's place (R-CUR-011) has no job yet and is not counted; the tab **Downloads** of the repository lists it |
| (b) Add the waiting rows of the download queues | One number for everything still to come | It grows with rows that no slot could start, and suggests a higher number that changes nothing |

**Choice:** (a). The operation is `GET /api/v1/system/workers` beside `/system/replicas`, not members of it: the screen reads it every 3 s while a
worker works, and the replicas every 15 s. **Applied in the spec:** R-OPS-003.

### Q-OPS-507 · The slots in force and the busy ones are gauges per queue, and a replica's bytes are the counter there is

Status: **Decided by the development agent on 2026-12-21** (package WORKER-SLOTS) — selected from the options below; it stands until the
owner objects.

| Option | For | Against |
|---|---|---|
| **(a) `quader_jobs_slots{queue}` and `quader_jobs_slots_busy{queue}` from every worker, for every queue it claims; the bytes stay `quader_remote_upstream_download_bytes_total{repo}` (chosen)** | `sum by (queue) (quader_jobs_slots_busy) / sum by (queue) (quader_jobs_slots)` is the load; `sum by (pod) (rate(quader_remote_upstream_download_bytes_total[5m]))` is a worker's speed; at most 13 series each | Two metrics more per worker |
| (b) A counter of its own for a replica's bytes | One series instead of one per repository | The same bytes counted in two metrics |

**Choice:** (a). The replica is the scrape's label (`pod`), as for every metric. **Applied in the spec:** R-OPS-008.

### Q-OPS-550 · The request log and the log copy of the audit trail follow no level

Status: **Decided by the development agent** on 2026-12-24 (finding SR-157) — selected from the options below; it stands until the owner
objects.

Both are written at `INFO`, so `log.level: warn`, a component's level or an override of `http` silenced them, while R-OPS-010 and R-OPS-015
promise a record for every request and every event.

| Option | For | Against |
|---|---|---|
| **(a) The records of the streams `request` and `audit` are written whatever the level says; `log.request.enabled` alone switches the request log off (chosen)** | What the two requirements promise already; one condition in one function; an override cannot silence them either; error level and access log are separate, as in web servers | Who used `warn` to have no request log sets a second key |
| (b) The audit copy alone | The smallest change of what is logged | The request log has two switches, one of them hidden, and an override still silences it |
| (c) Refuse `log.level` above `info` | Nothing is silenced by accident | Takes a level away that operators use for messages, and leaves the override |

**Choice:** (a). `compHandler.Enabled` of [logger.go](../../internal/observability/logger.go). The upstream log keeps its levels: a quiet
probe is `DEBUG` and a refused address `WARN` on purpose. **Applied in the spec:** R-OPS-010, R-OPS-012, R-OPS-015.

### Q-OPS-551 · The scrubber reads the decoded strings of a stored record, and nothing decides before it

Status: **Decided by the development agent** on 2026-12-24 (finding SR-290) — selected from the options below; it stands until the owner
objects.

`ScrubJSON` ran the scrubber only on a document whose bytes held one of a list of substrings. The list lacked `&` and `;`, behind which the
scrubber redacts a query parameter, and a JSON escape (`&` is `\u0026` as Go writes it) hides any substring from it.

| Option | For | Against |
|---|---|---|
| **(a) Every document is decoded and every string passes the scrubber; a document in which nothing changed is stored as it came (chosen)** | One list of rules; a new rule of the scrubber holds for stored records at once; no question of escaping | A cost for every event, measured on 2026-12-24 (Apple M1 Ultra, one run): 34 µs instead of 2 µs for details of 313 bytes, 5.7 ms instead of 0.3 ms for a report of 64 KiB |
| (b) Complete the list | No added cost | Two lists that must agree, and one of them reads escaped text |

**Choice:** (a). Details with an `@` or a `?`, every scoped npm name among them, paid that cost already.
[redact_json.go](../../internal/observability/redact_json.go). **Applied in the spec:** R-OPS-013.

### Q-OPS-600 · The host of an origin is a DNS name or an IP address

Status: **Decided by the development agent on 2026-12-24** (package SRI-SHELLTEXT-1, SR-319) — selected from the options below; it stands
until the owner objects. Built: `checkOrigin` of [server.go](../../internal/config/server.go).

Context: Go's URL parser accepts a quote, `$`, `(`, `)` and `;` in a host, and only an endpoint that checks its hosts asked for a DNS name.
About thirty places of the client setup and the CI snippets write the base URL without quoting it.

| Option | For | Against |
|---|---|---|
| **(a) One check at the start: a DNS name or an IP address without a zone (chosen)** | Every unquoted place is sound, present and later; a mistyped address is found at once | A development host with an underscore, a dot at the end or a name outside its `xn--` form is refused |
| (b) Quote the address in every template | Nothing to refuse | Thirty places in many formats for a value only the operator sets; some files (`.npmrc`, `pip.conf`) know no quoting |
| (c) Document that the base URL is trusted text | No work | Costs as much as the check and helps nobody who mistypes |

**Choice:** (a). **Rationale:** R-OPS-005 already stops the start for every other malformed origin, and an underscore works with no Docker
client anyway. An endpoint that checks its hosts refuses an IP address too ([endpoints.md](endpoints.md) R-EP-003), and each bad host is
reported once.

**Applied in the spec:** R-OPS-005.

### Q-OPS-1230 · A failed stage shows a handed-back address without the values of its query

Status: **Decided by the development agent on 2026-12-25** (package SRL-CONNTEST-1, SR-129) — selected from the options below; it stands
until the owner objects. Built: `exchangeOf`, `headerValue` and `sentence` of [conntest.go](../../internal/outbound/conntest.go).

Context: the last exchange of a failed connection test (R-UI-288) showed a redirect's `Location` as it was sent, and the redirect's body and
the client's error repeat it. A signed address is a credential, issued to an account whose secret the caller may not read. Rule 7 of
R-OPS-013 was only not applied here.

| Option | For | Against |
|---|---|---|
| **(a) The rule holds in the head, the body and the error's sentence (chosen)** | Every place that repeats the address; the installation's redaction list holds here too | Other token-like text of an error page reads `[REDACTED]` as well, which is wanted |
| (b) The header alone | The smallest change | The body and the sentence still show the address |

**Choice:** (a). `Location` and `Content-Location` keep host, path and the names of their query, relative ones too; text that is no address
reads `[redacted]`. A redirect's body is not shown: it repeats the target, and a relative one is no address the scrubber finds in text.
Everything else passes the scrubber, after the test's own secrets are replaced, which stand whole only in the text as it was received.
`WWW-Authenticate` and `Proxy-Authenticate` stay as sent. **Rationale:** the failed stage still says where the server redirected to. The
scrubber would take a challenge's scheme and first parameter for a bearer token, and a challenge holds no credential.

**Applied in the spec:** R-OPS-013 (rule 7), R-UI-288; [security/egress.md](../security/egress.md#the-connection-tests).

### Q-OPS-2260 · Quader reads the newest released version from its public chart repository once a day

Status: **Decided by the owner on 2026-12-25** (package FEAT-VERSION-1): (a), on by default, with a switch. Built:
[releasecheck](../../internal/releasecheck), [releasecheck.go](../../internal/sysstate/releasecheck.go) of `sysstate`,
[wire_release_check.go](../../internal/app/wire_release_check.go).

Context: an administrator saw which version runs, and not whether a newer one is out.

| Option | For | Against |
|---|---|---|
| **(a) The server reads the public chart repository's index once a day (chosen)** | One small request a day for the installation, through the egress rules; the answer is there when the page opens; the index is the list the operator's `helm upgrade` reads | An installation sends a request to a public host unless it is turned off: the host sees its address and the time |
| (b) The administrator's browser asks | The server sends nothing | The page's content policy would have to admit a foreign host; the host sees a person's address; no answer behind a proxy the browser does not have |
| (c) The code host's API of releases | Names the notes too | A limit per address that an organisation shares; a second host beside the one the charts come from |
| (d) No look-up, a link to the releases | Nothing is sent | The administrator compares by hand, which is what happens today |

**Choice:** (a). **Rationale:** who installs from the chart repository already reaches this host. The request names the product alone, so
the host learns that some Quader is there and neither which version nor which installation. The switch has a value in the configuration for
an installation that must not send anything, `never`, and it is a word and no boolean because an unset key has to leave the switch to the
administrator. The result is the installation's, not a replica's, so the replicas do not disagree and a restart does not ask again.

**Applied in the spec:** R-OPS-1080, R-UI-038, R-API-037; [security/egress.md](../security/egress.md#the-check-for-newer-versions).

### Q-OPS-5530 · A journal entry is stored as its producer wrote it

Status: **Decided by the development agent on 2026-12-25** (package SRF-JOURNALSCRUBNAME-1) — selected from the options below; it stands
until the owner objects. Built: `journalEntry` of [recorder.go](../../internal/audit/recorder.go), `scrubbed` of
[row.go](../../internal/audit/row.go), `emit` of [replayer.go](../../internal/journal/replay/replayer.go). Tests:
`TestR_HA_054_AJournalEntryIsStoredAsItsProducerWroteIt`, `TestR_OPS_013_WhatAReplayReportsIsScrubbed`, and on the stack
`TestR_HA_054_AReplayBringsAPatternBackAsItWasWritten`.

Context: a restore replays the entries of the revocation journal (R-HA-054). Q-ARCH-1596 refuses an entry the database cannot store rather
than change it, while rule 8 of R-OPS-013 let the scrubber change one. Only one of the two can hold.

```mermaid
flowchart LR
  P[producer] -- details --> S[scrubber] --> A["audit_event, log copy, export"]
  P -- "journal entry, as written" --> O[revocation_outbox] --> B["bucket, _journal/"] --> R[replay]
  R -- "as written" --> D[restored database]
  R -- "lines and report" --> S2[scrubber] --> J["output of the restore"]
```

| Option | For | Against |
|---|---|---|
| **(a) An entry is stored as its producer wrote it, or its change is refused; the scrubber reads the details and what a replay reports (chosen)** | A restore brings every change back as it was made, for the handlers of today and every later one, with nothing to declare; one rule with Q-ARCH-1596 | A credential that a producer puts into an entry by mistake is not softened there ([H-5096](../security/audit.md#h-5096--a-journal-entry-holds-what-its-producer-wrote)) |
| (b) The scrubber leaves the members a replay reads, by a list per event type | Display names and free texts stay scrubbed | A replay reads nearly every string of an entry; a member nobody declared would be changed without a word |
| (c) Refuse a name that looks like a credential where it is created | No such string is stored anywhere | Can refuse real content, and needs a check at every publish, path, claim, group and policy |
| (d) Seal an entry with a key of the key ring | The bucket holds no such string in the clear | A second form of the object a restore depends on, which nobody can read without Quader ([Q-HA-588](ha-and-helm.md#q-ha-588--an-object-of-the-revocation-journal-is-the-signed-text-of-its-entry)); the database and its backups hold the string all the same |
| (e) Keep the scrubber, and let the replay report an entry it changed | Small | The change still does not come back as it was made, and the report cannot name what it was about |

**Choice:** (a). **Rationale:** the journal is state for a machine, like a row: the shipper and the replay are its only readers. The scrubber
is for text that people and other systems read, and there it stays: the details, their log copy and export, the lines and the report of a
replay. A credential somebody typed as a name stands in the journal as it stands in the table of the thing itself; the answer to it is to
revoke it. The scrubber is applied to a replay's result in one place, so no handler has to. On 2026-12-25 it changed none of 1.17 million
real package and file names of five public indexes (RubyGems, conda-forge, Fedora, Debian, PyPI), so an output reads as before. What the
owner can still choose is (d): the entries in the bucket are readable text, as they were since they are signed.

**Applied in the spec:** R-OPS-013 (rule 8), R-OPS-015; [ha-and-helm.md](ha-and-helm.md) R-HA-054;
[security/audit.md](../security/audit.md#the-revocation-journal-row).

### Q-OPS-9800 · The upstream log has no switch of its own, the level of the component governs it

Status: **Decided by the development agent on 2026-12-26** (package SRF-LOGUPSTREAM-1) — selected from the options below; it stands until
the owner objects. Built: the key is gone from [log.go](../../internal/config/log.go); the component of a record is `componentOf` of
[roundtripper.go](../../internal/outbound/roundtripper.go). Tests: `TestStrictValidation` (the key is unknown),
`TestR_OPS_011_TheLevelOfTheComponentGovernsTheUpstreamLog` (unit, milliseconds).

Context: the configuration had `log.upstream.enabled`, and no code read it: `false` changed nothing.

| Option | For | Against |
|---|---|---|
| (a) Remove the key and say what governs the log (chosen) | The levels already decide it for each component, also at run time, and at `warn` keep the refused connections | A file that sets the key stops the start, with the key named |
| (b) Make the key work | The reference stays as it was | A second, coarser switch; `false` would also drop the connections the egress policy refused, which R-REPO-038 wants seen |
| (c) Keep it, documented as without effect | No change of code | A switch that does nothing is the fault itself |

**Choice:** (a). **Rationale:** a switch does what its name says, or it does not exist. **Applied in the spec:** R-OPS-011.

### Q-OPS-20110 · The reason of a 401 or 403 comes from the error, and one function reports it

Status: **Decided by the development agent on 2026-12-31** (package SRF-DENYREASON-1) — selected from the options below; it stands until
the owner objects. Built: `errs.WithReason` ([errs.go](../../internal/errs/errs.go)), `errs.WithRefusalObserver` and `ProblemFor`
([problem.go](../../internal/errs/problem.go)), `Decision.Err` ([errors.go](../../internal/authz/errors.go)), `recordRefusal`
([chain.go](../../internal/httpserver/chain.go)), `denyReasonOf` ([requestinfo.go](../../internal/observability/requestinfo.go)). Tests:
`TestR_OPS_010_ARefusalSaysWhyInTheRequestLog`, `TestR_OPS_010_ADecisionsRefusalCarriesItsReasonForTheRecordAlone`,
`TestR_BAS_042_TheRequestLogSaysWhyA401Or403WasRefused`, kit check 19 for every format (unit, milliseconds).

Context: R-OPS-010. The permission decision knows why it refuses, the client is told less (R-AUTHZ-016), and the operator reads the record.

| Option | For | Against |
|---|---|---|
| (a) The error carries the reason, and the one function every error answer renders through reports it to the record (chosen) | No handler does anything; a new format or endpoint is in it from the start, and the kit holds a format to it | A field on the error that no answer may hold, which the tests of the decision and of the kit check |
| (b) Every handler sets the reason | No field on the error | One forgotten call is a record without a reason |
| (c) The record derives it from the status and the problem's code | Nothing to carry | `forbidden` says nothing the status does not |

**Choice:** (a).

- The record takes, in this order: the reason a Bastion's engine set; the reported one, when the answer has the status it was rendered
  for, so an entry of a batch leaves none on the batch's `200`; for any other `401` or `403` the word of the status, which is also the
  record of a refusal a Bastion passes on.
- A resource that answers `404` because the caller may not read it has no reason: its error and its record are those of a missing one
  (R-AUTHZ-016). The same holds for the ClamAV definitions, whose `403` is a `404` (R-CLAMAV-005).
- Every value is a constant of the code. No text, name or part of a credential reaches the field.

**Applied in the spec:** R-OPS-010, [bastion.md](bastion.md) R-BAS-042 and R-BAS-058.

### Q-OPS-21280 · The spool's used bytes say what holds them, and the log names who

Status: **Decided by the development agent on 2026-12-31** (package SRF-SPOOLWHO-1) — selected from the options below; it stands
until the owner objects. **Built:** [spool_held.go](../../internal/blob/spool_held.go),
[metrics.go](../../internal/blob/metrics.go) (`SpoolMetrics`), [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl). **Tests:**
`TestSpoolGauges`, `TestR_STOR_004_TheWarningOfAFullSpoolSaysWhatFillsIt` (unit, `internal/blob`),
`TestR_VULN_004_TheArchiveIsBoundedByItsOwnSizeLimit` (unit, `internal/vuln/sync`), the case of `QuaderSpoolNearlyFull` in
[rules_test.yaml](../../deploy/helm/quader/tests/rules_test.yaml).

Context: a full spool asks an operator two questions: is it uploads, fetched files, the windows of staged ones or a scan, and is it one
caller.

| Option | For | Against |
|---|---|---|
| (a) The gauge by `kind`, four values that always exist; the caller that holds half or more in the warning's log line, by its ID (chosen) | Both questions have an answer where an operator looks; four series a replica | The sum over `kind` stands in every expression that wants the whole |
| (b) As (a), with the caller as a label | The caller over time | A series per caller, and an identity in every metrics store |
| (c) A second family by kind beside the total | The total stays one series | Two names for one figure |

**Choice:** (a). `upload` is every body a client sends and every file Quader writes itself, `fetch` every body Quader fetches, the advisory
archive included. The advisory archive is bounded as every body Quader fetches: by `vulnerabilities.sources.osv.max_archive_size` and the
spool, not by `storage.upload.max_size` (R-STOR-114). The expressions use `sum without (kind)`, which keeps every label of the scrape, so the two gauges of a replica match
whatever the scrape is configured to add. The log has the ID of a principal or a token and never a name or an address: an anonymous caller
is `anonymous`, a caller known by its certificate `certificate`. Nothing is said of a caller below half: it is not why the spool is full.

**Applied in the spec:** R-OPS-008 (the table of series), R-STOR-004, [ha-and-helm.md](ha-and-helm.md) R-HA-045.

### Q-OPS-34420 · A name in an audit event passes the token rules alone

Status: **Decided by the development agent on 2027-01-01** (package SRF-AUDITCOLUMNS-1) — selected from the options below; it stands
until the owner objects. **Built:** `clipText`, `clipName`, `repositoryName` and `projectKey` of
[row.go](../../internal/audit/row.go), `ScrubTokens` of [redact.go](../../internal/observability/redact.go). **Test:**
`TestR_OPS_013_TheColumnsAreScrubbed`, `TestR_OPS_013_ARepositoryKeepsItsNameInTheTrail` (unit, `internal/audit`).

Context: the columns of an event hold text a caller chooses, the user agent and the path, and the names of what people create.

| Option | For | Against |
|---|---|---|
| **(a) The free text passes every rule of the scrubber, a name only those that know a token by its own form (chosen)** | No column holds a token; a name an auditor looks for reads as it is | A password typed as a name stays, as it does in the table of the thing itself |
| (b) Every column passes every rule | One rule | A group called "Basic Developers" reads `Basic [REDACTED]` |
| (c) The details alone | Names and paths as they came | The table and an export hold what the log hides |

**Choice:** (a). The scrubber runs before a column is cut to its length, as a cut could leave the start of a token, and after a NUL is
removed. The IDs stay as they are, so a hidden name joins no two subjects that have one. Two subjects an event names by name
alone, whose names the token rules hide alike, read the same, and the trail's filter by such a name finds neither. A repository's
qualified name and a project's key are identifiers like the IDs and stay too: the Bastion's feed, the formats and the filters find
events by them. **Applied in the spec:** R-OPS-013 rule 8.

### Q-OPS-34430 · The tests hold every event to its schema where it becomes a row

Status: **Decided by the development agent on 2027-01-01** (package SRF-AUDITSCHEMATEST-1) — selected from the options below; it stands
until the owner objects. **Built:** `SetDetailsCheck` of [schema.go](../../internal/audit/schema.go), the `Checker` of
[audittest](../../internal/audit/audittest/schema.go), set by [testenv](../../test/integration/testenv/auditdetails.go). **Tests:**
`TestR_OPS_014_DetailsAreHeldToTheirSchema`, `TestR_OPS_014_ADetailsCheckRefusesWhatTheSchemaDoesNotName`,
`TestR_OPS_014_OnlyTestsSetTheCheckOfAnEventsDetails` (unit).

Context: a type publishes the schema of its data, and about forty packages write that data as maps and structs of their own.

| Option | For | Against |
|---|---|---|
| **(a) One check where every event becomes a row, set by the integration tests alone (chosen)** | Every event those tests write is judged, whichever package writes it; no test per event and none per format | An event no integration test writes, and one a process started from the binary writes, is not judged |
| (b) The same check in the product | Every event | A short schema would fail the change it records on an installation |
| (c) A unit test per type | Cheap | A list of documents somebody has to keep beside their producers |

**Choice:** (a). An object of a schema that names its members and says nothing of others counts as closed, so a member the schema forgot is
found; a schema that means to be open says `"additionalProperties": true`. **Applied in the spec:** R-OPS-014.

### Q-OPS-34470 · A long audit event is several whole lines of the log

Status: **Decided by the development agent on 2027-01-01** (package SRF-LOGEVENTLINE-1) — selected from the options below; it stands until
the owner objects. **Built:** [logcopy.go](../../internal/audit/logcopy.go), [logsplit.go](../../internal/audit/logsplit.go),
`audit.log_line_max_bytes` of [audit.go](../../internal/config/audit.go). **Tests:**
`TestR_OPS_015_ALongEventIsSeveralWholeLinesOfTheLog`, `TestR_OPS_015_AValueLongerThanALineIsNamedBySizeAndDigest`,
`TestR_OPS_015_AnOrdinaryEventIsOneLineOfTheLog`, `TestR_OPS_015_TheLogCopyHoldsEveryMemberOfTheDetails`,
`TestR_OPS_015_TheEventsOwnFieldsLeaveRoomForTheDetails` (unit).

Context: the details of an event hold up to 1 MiB, a log pipeline takes lines of a bounded length, and the log copy is the record outside
the database's reach and the only one of an event the table never took.

| Option | For | Against |
|---|---|---|
| **(a) Several whole lines with one `id`, each with every field of the event and a part of the details; the bound is that of the written line, and a setting (chosen)** | Nothing of the details is missing; any line that arrives proves the event and is a JSON document | A reader keys by `id` and `details_part`, not by `id` alone |
| (b) One line with the size and a digest in place of long details | One line per event | The log no longer says what changed; the table keeps `jsonb`, so a digest over the written bytes cannot be worked out from it |
| (c) Cut the details' text | The least code | A piece no parser reads |
| (d) One line of any length | No change | Whether the event arrives depends on the pipeline |

**Choice:** (a). The bound counts the written line, because that is what a pipeline counts, and is a key because the longest line differs
per operator. At least 32 KiB: the event's own fields need up to 28 KiB. Where control characters would make them longer, they are cut by
the bytes they take in the line, in the log copy only. **Applied in the spec:** R-OPS-015.

### Q-OPS-12670 · Run now moves the task's waiting job to now

Status: **Decided by the development agent on 2027-01-02** (package SRF-RUNNOWWAITING-1) — selected from the options below; it stands until
the owner objects. **Built:** `enqueueTask` and `runsAs` of [tasks_api.go](../../internal/api/v1/tasks_api.go), `EnqueueSpec.MoveWaiting`
of [queue.go](../../internal/jobs/queue.go). **Test:** `TestR_OPS_019_RunNowTakesTheWaitingJob` (integration area `api`).

Context: a job of a task may wait for a later time, and a key has one waiting job. Whoever presses **Run now** wants the work now.

| Option | For | Against |
|---|---|---|
| **(a) Move the waiting job, of a kind in either mode, where it does what was asked for (chosen)** | One answer for every task; the next attempt is used, none is added | The Exclusive mode gets an option of the enqueue |
| (b) Move it for kinds in the Coalesce mode only | The queue as it is | Most tasks are exclusive: **Run now** after a failed attempt would refuse for the length of the backoff |
| (c) Cancel it and queue a new one | A run with all its attempts | The job somebody watches ends `cancelled`; its checkpoint is lost |

**Choice:** (a). Parameters are compared as the task's type reads them, so `{}` and `{"dryRun": false}` are the same and a waiting dry run
is never the answer to a run; what a job carries besides them (a cursor) decides nothing. Only the trigger asks for the move: every other
enqueue of an exclusive kind leaves the waiting job as it is. **Applied in the spec:** R-OPS-019, R-OPS-020, R-ARCH-016.

### Q-API-627 · A picture has events of its own for each kind of owner

Status: **Decided by the development agent on 2026-12-23** (package ICON-1) — it stands until the owner objects. Built:
[internal/audit](../../internal/audit), `recordSet` and `Remove` of [store.go](../../internal/avatar/store.go).

| Option | For | Against |
|---|---|---|
| (a) `authz.project.avatar_set` and `avatar_removed`, `repository.avatar_set` and `avatar_removed`, beside `user.avatar.set` and `user.avatar.removed` (chosen) | "Who put this logo there" is one filter | Four names more |
| (b) `repository.updated` with `changes: ["avatar"]` | No new name | It means a new configuration version, which this is not (Q-API-623) |

**Choice:** (a). They are written in the transaction of the change and hold no image bytes. `change` of a `set` event says whether the
`picture` or only the `cut` changed. The same picture with the same cut records nothing. None is copied to the journal.

**Applied in the spec:** R-OPS-016.

## What this does not cover

### H-53 · Span export bypasses the egress address policy

Stage: the OTLP exporter of `tracing.endpoint` (R-OPS-018, Q-OPS-25), which sends spans through the
OpenTelemetry SDK's own transport.

Live only when `tracing.enabled` is `true`. Subject: the destinations that a replica can send span data to;
span attributes are scrubbed of secrets before export (R-OPS-013), so the exposure is metadata about requests
and not credentials.

What makes it real: a collector endpoint that resolves to an address the egress policy would refuse, set in
the configuration by someone who can write it. The policy that refuses the same address for upstreams does
not apply to the exporter.

### H-40 · Outbound address checks are weaker through an outbound proxy

When an outbound client sends through an HTTP proxy, the proxy resolves and connects to the target.
With a named proxy that is the default of the scope `repositories` or `system`
([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-037), or with `proxy.outbound.proxy_from_environment` on, that is
every client of the outbound factory that does not go direct and whose scope has one: the remote repositories, the advisory sources of the vulnerability scanning, the CI issuers'
discovery and keys and the login's identity providers (a Bastion's link to its main installation goes
direct); a remote repository that names a proxy adds that one. A webhook handler that names an outbound proxy (R-OPS-042) would add its own; webhooks are not
built. Quader can only check its own resolution of the name before sending (`checkedProxy` in
[factory.go](../../internal/outbound/factory.go)), so a name that resolves differently for the proxy, or
changes in between, reaches whatever address the proxy chooses. Proxy-side egress rules are the only full
control. The gap is live only for installations that route outbound traffic through a proxy. The object
store's proxy is outside it, because no address check applies to the object store at all (H-56 in
[architecture.md](architecture.md)). The security perspective is
[security/egress.md](../security/egress.md#how-the-check-works).

### H-41 · Ingress enforcement is verified on one CNI only

With the default `metrics.auth: none`, any pod that can reach port 8081 of a Quader replica (`api`, `packages` and `worker`)
reads metrics: repository keys, request and byte volumes, queue depth, backup run state. It
also reads verbose readiness: dependency latency, schema version, whether Valkey is reachable. The chart ships an
ingress NetworkPolicy, enabled by default, that admits port 8081 only from the monitoring namespace and the probe
CIDRs (R-HA-042). Its enforcement is verified on the kind profile's CNI (kindnet) in the end-to-end suite and on no other
CNI. Clusters whose CNI does not enforce NetworkPolicy, or installations that switch it off, expose this data cluster-wide
unless `metrics.auth: static` is set. Until 2026-11-04 this gap also held the unrestricted egress of the replicas, then
planned as an optional egress policy; by the owner's rule
([ADR-154](../decisions.md#adr-154--network-policies-are-ingress-rules-between-the-charts-pods-each-with-its-port)) the chart
renders ingress rules only, and the egress gap is
[H-516](../security/egress.md#h-516--the-chart-restricts-no-egress-of-its-pods). The security
perspective is in [security/privilege-footprint.md](../security/privilege-footprint.md) and
[security/egress.md](../security/egress.md).

### H-42 · Secret masking in the delivery log matches known encodings only

The delivery log masks secret values in plain, base64 and URL-encoded form and replaces authorization-type headers entirely
(R-OPS-044). A template that derives a value from a secret (a hash, a JWT) stores it unmasked, readable by holders of
`webhooks.read`. Dormant: webhooks (R-OPS-035 to R-OPS-044) are not built. What makes it real once they are: a templated handler
that transforms a secret.

### H-2344 · The filter by an actor's name costs an index on every event

Component: `audit_event_actor_name_idx` (Q-OPS-452). Subject: the operator of an installation that records many events. Live always: every
event with an actor's name (every event but an anonymous one) adds an entry of the name and the time, measured at 3 million events in
[developer/audit.md](../developer/audit.md#the-rows-of-the-screen). What would close it: resolving a name to its principal's ID at the
read and filtering the ID alone, which would miss the events written under a name a user had before a rename.

