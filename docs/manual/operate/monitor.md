# Monitor

Watch Quader's probes, metrics, logs and System status screen.

```mermaid
flowchart TD
  accTitle: A request through the listeners, the logs and the metrics
  accDescr: A client's request reaches the main listener of a replica, whose answer carries X-Request-Id; the same value is the trace_id of the request log and the Trace ID of its audit events. The kubelet probes and Prometheus scrapes the ops listener of the same replica on port 8081.
  C[Client] <-->|"request; answer with X-Request-Id"| M
  subgraph R["a replica of api or packages"]
    M["main listener"]
    O["ops listener :8081"]
  end
  M --> L["log request: trace_id"]
  M --> A["audit event: Trace ID"]
  K[kubelet] -->|"/healthz, /readyz"| O
  P[Prometheus] -->|"/metrics"| O
```

## The ops listener

Every `api`, `packages` and `worker` process serves probes and metrics on port 8081 (`server.ops_listen`), over TLS with the chart's
defaults and without a sign-in. The chart's NetworkPolicy admits only the namespace `monitoring` and `networkPolicy.probeCIDRs`.

| Path | Answer |
|---|---|
| `GET /healthz` | `200 {"status":"alive"}` while the replica's loops make progress; `503` names the stuck ones; `memory.heap_gate`: no memory for requests for 5 minutes. The startup and liveness probe |
| `GET /readyz` | `200 {"status":"ready"}`, with `"degraded":[…]` when a reported check fails; `503 {"status":"unready","failing":[…]}`. The readiness probe; two failures in a row take the replica out |
| `GET /readyz?verbose=1` | Also the replica, its role and each check with its status, fixed reason code and latency; never addresses or error texts |
| `GET /metrics` | Prometheus text; off with `metrics.enabled: false`; with `metrics.auth: static` it needs the `Bearer` token of `secrets.metricsToken`, read on every scrape |

### Readiness checks

| Check | Holds the replica unready while |
|---|---|
| `startup` | start-up runs, including the wait for Valkey's first answer (at most `valkey.startup_answer_timeout`) |
| `database`, `schema`, `invalidation` | PostgreSQL is unreachable, the schema is behind this version, or the change log cannot be read; after the first readiness an outage within `health.database_outage_grace` only shows as degraded |
| `tls`, `outbound` | a listener certificate, or a CA file of `proxy.outbound.tls.ca_files`, has not loaded once |
| `objectStore` | the start check has not passed on a connection without `drain: true`; later only with `health.require_object_store: true`, otherwise a failing connection is degraded (`unavailable: <id>`) |
| `objectStoreMarker` | a restore replaced this installation: a connection's marker names another incarnation, so it writes and deletes nothing (uploads answer `503`) and cannot start again. Stop it for good; until 10 minutes after, **Resume deletions** is refused (exit `6`) |
| `valkey` | never, but for a configuration error at start (`auth_failed`, `config_error`); otherwise degraded with a reason such as `connecting`, `no_sentinel` or `circuit_open` |
| `draining` | a shutdown has begun |
| `vulnScannerGrype` or `vulnScannerTrivy`, `malwareScannerClamav`, `malwareUpdaterFreshclam` | on a scanner pod: its certificate or its tool has not loaded (ClamAV: also its first signature database), or it drains. A worker reports a missing scanner as degraded |

## Metrics

The families are named `quader_*`. With the Prometheus operator the chart renders a ServiceMonitor for every pod, with
`role` and `pool` on every series.

```yaml
metrics:
  serviceMonitor:
    enabled: true                    # default: false
    labels:                          # example: what Prometheus selects by
      release: kube-prometheus-stack
```

| Area | Families to watch first |
|---|---|
| Readiness | `quader_ready`, `quader_build_info{role}` |
| Requests | `quader_http_requests_total`, `quader_http_request_duration_seconds`, `quader_http_requests_shed_total{reason}` |
| Jobs | `quader_jobs_queued`, `quader_jobs_oldest_queued_age_seconds`, `quader_jobs_slots_busy{queue}` |
| PostgreSQL | `quader_db_pool_acquire_duration_seconds`, `quader_db_retries_total{kind}`, `quader_db_retries_exhausted_total` |
| Change log | `quader_cluster_poll_last_success_timestamp_seconds` |
| Valkey | `quader_valkey_available`, `quader_valkey_circuit_open` |
| Object store | `quader_storage_s3_circuit_open{connection}`, `quader_storage_blobs_damaged_total` |
| TLS | `quader_tls_certificate_expiry_timestamp_seconds`, `quader_tls_reload_errors_total`, `quader_tls_client_certificates_refused_total{listener,reason}` |
| Spool | `quader_spool_used_bytes{kind}`, `quader_spool_free_bytes` |
| Audit | `quader_audit_events_dropped_total{reason}` |
| Remote curation | `quader_remote_downloads{repo,state}`, `quader_remote_download_failures_total{repo,class}`, `quader_remote_delivery_requests_open{repo}` (open requests for an allow) |

Gauges read from PostgreSQL, such as `quader_jobs_queued`, come from every replica: aggregate with `max`, not `sum`.

## Logs

Quader writes one JSON object per line to standard output (readable: `log.format: text`). Every record has `time`, `level`,
`msg`, `replica`, `role` and `log`, the stream:

| `log` | Content |
|---|---|
| `app` | start-up, warnings, errors; `component` names the part |
| `request` | each request (`log.request.enabled`): endpoint, host, method, path, status (`499`: the client ended the request before Quader answered), duration, bytes, principal, token, repository, client address, `trace_id`, and for a refusal why (`deny_reason`, `limiter`) |
| `upstream` | each request Quader sends |
| `audit` | a [copy of every audit event](audit-log.md#ship-the-events-to-another-store) |

Only `app` and `upstream` follow `log.level` and `log.levels`:

```yaml
log:
  levels:                # by the component that sent the request; at warn only refused connections (address_policy) stay recorded
    storage: warn        # example: no record of the object store's requests, failed ones included
    # proxy              remote repositories, advisory sources and everything not named here
    # auth               identity providers
    # webhooks           webhook receivers
    # agent              the assistant's model and the manual's search
    # release-check      the look for a newer version of Quader
```

Tokens, passwords, cookies, URL credentials and the query parameters of `log.request.redact_query_params` are redacted. Probes and
scrapes are logged only with `log.request.ops_listener: true`. The keys: [`log`](../reference/configuration.md#log).
[Raise a log level for a while](troubleshooting.md#raise-a-log-level-for-a-while).

## Follow one request

Every answer carries `X-Request-Id`; a problem answer repeats it as `requestId`, the UI shows it as **Request ID**. It is the `trace_id`
of the log records and spans of the request and of a job it started, and the **Trace ID** of its audit events
(`GET /api/v1/audit/events?traceId=<id>`).

A request through a Bastion is in both logs, without a setting: `main_request_id` of the Bastion's record is the `trace_id` at the main
installation. For one trace ID in both, list in `tracing.trusted_peers` there the addresses only the Bastion's pods send from; it
works only without a proxy between the two. The Bastion then chooses the trace ID of the log and audit records of its requests; it takes
none from its clients. Never list an ingress controller, an egress gateway or NAT address other workloads share, or a network one of
them shares with the Bastion: a client could then choose that ID.

## System status

**Who:** holders of `settings:read` (roles `admin`, `security-admin`, `auditor`); **Run now** needs `settings:write`
**Where:** **Admin area › System › System status**

![System status: the scanner pods of each kind with their node, state, tool and the advisory database they hold](../shots/system-status.light.webp)

The tabs **Status**, **Jobs** and [Backups](backup-and-restore.md#the-backups-tab) refresh every 15 seconds, until **Pause automatic
refresh**.

| Part | Shows |
|---|---|
| Summary line | The worst first: **No ready replica of the role …**, **Replicas unready**, **Lost without draining**, **Degraded**, **No ready replica of** a scanner; else **All roles ready**. **Not drain-safe** when a role has fewer than two ready replicas or all on one node |
| **Installation**, **Database** | Version, **Base URL** and its source, the replica that answered; the server and schema version |
| **Replicas by role** | Each replica's node, version, state (ready, starting, draining, unready, lost) with failing checks, heartbeat and Valkey state |
| **scanner** | Each pod of `vuln-scanner-grype` (or `vuln-scanner-trivy`) and `malware-scanner-clamav` with its tool and version; an image scanner pod also with its advisory database (**Database in use**, **Older database**) |
| **Workers** | [Background work](../administer/background-work.md) |
| **Valkey**, **Stored-secret keys** | Mode, primary, Sentinels, disagreement between replicas; [the key ring](key-ring.md): active key ID, compatibility, **Re-encrypt now** |
| Scheduled tasks, **Recent jobs** | Each task's schedule (UTC), next and last run, **Run now**; the last ten jobs |

A stopping replica shows **draining**, then disappears; one lost without a drain stays **lost** until
`replica-registry-prune` removes it a day later ([Runbook](runbook.md#without-an-alert)). Without Kubernetes permissions,
the screen sees no disruption budgets or free nodes.

### Jobs

The tab **Jobs** lists background jobs newest first. A holder of `settings:write`, or whoever
started a job, can **Cancel** it; a running one stops at its next checkpoint. A failed job's **Result** says why, with **Attempt *n* of *m*** and
**Technical details**. One **Waiting for the object store** continues by itself. Others see only their own, from a repository screen.

## Downloads from upstreams

**Who:** holders of `content:metadata-read` (roles `admin`, `auditor`)
**Where:** the button **Downloads** in the top bar, and `GET /api/v1/system/upstream-downloads`

The panel lists what remote repositories fetch now, counted on the button, and the last 100 ended within seven days.

| Counts as one download | Does not count |
|---|---|
| What a person asked for: an image with its parts, a version's package, a queue row, a mirror pass's version, the scanning's database | Listings and indexes, files answered from the cache, `HEAD`, an upstream's error, an upstream search, what a Bastion or the ClamAV updater fetches, the advisory sync |

| List | Shows |
|---|---|
| **Waiting for an upstream** | Repositories whose queue an upstream's rate limit holds, how many wait, until when; **Show in queue** |
| **Running** | Package and version (a model's branch, tag or date), progress, repository and cause (**Client**, a queue row, **Mirror pass**, **Vulnerability database**; who, for managers and yourself) |
| **Finished** | Size, duration, average speed, **Failed** with its class, **Cancelled** or **Interrupted** |

**Continues at** marks a resumed download. **Hide all** hides finished rows on this device.
Running downloads are written every `proxy.upstream_downloads.publish_interval`, without addresses or headers.

## Alerts

With `metrics.prometheusRule.enabled: true` the chart renders one PrometheusRule with every alert of the [Runbook](runbook.md#alerts),
for the release's namespace. Leave one out in `metrics.prometheusRule.disabledAlerts` (an unknown name fails the install);
append your own in `extraRules` ([Helm values](../reference/helm-values.md#chart-quader)).
