# Diagnose an installation

Trace one request, raise a log level, find who holds a lock, collect a support bundle, and use the recovery commands.

## Follow one request

Every answer carries `X-Request-Id`; a problem answer repeats it as `requestId`, the UI shows it as **Request ID**. It is the `trace_id`
of the log records and spans of the request and of a job it started, and the **Trace ID** of its audit events
(`GET /api/v1/audit/events?traceId=<id>`).

A request through a Bastion is in both logs, without a setting: `main_request_id` of the Bastion's record is the `trace_id` at the main
installation. For one trace ID in both, list in `tracing.trusted_peers` there the addresses only the Bastion's pods send from; it
works only without a proxy between the two. The Bastion then chooses the trace ID of the log and audit records of its requests; it takes
none from its clients. Never list an ingress controller, an egress gateway or NAT address other workloads share, or a network one of
them shares with the Bastion: a client could then choose that ID.

## Raise a log level for a while

An administrator with `settings:write` raises the level of named components on every replica, without a restart. At `expiresAt`, and
after a restart or the deletion, `log.level` and `log.levels` hold again.

| Request | Effect |
|---|---|
| `GET /api/v1/system/log-levels` | every registered component with its configured level, and the override in force |
| `PUT /api/v1/system/log-levels/override` with `{"levels": {"blob": "debug"}, "duration": "30m"}` (example) | the override; the duration lies between `1m` and `log.override_max_duration` (24h by default) |
| `DELETE /api/v1/system/log-levels/override` | the configured levels again |

Every replica applies a change within seconds, and logs `log-level override in force` or `… ended` under the component `log-levels`. A
setting and an early end are audit events `system.log_levels_changed`. An override changes which records are written, never what they
keep: the redaction holds at `debug` too. The request log and the audit trail's log copy follow no level. A CI provisioning token
cannot set one.

## An image scanner that does not answer

The worker calls a `vuln-scanner-<tool>` pod per image, which pulls the image and the advisory database from the scan listener of the
`packages` pods over mutual TLS. A postponed scan retries after a minute, spending no attempt.
`quader_vuln_image_scans_total` counts the codes:

| Code | Cause | Do |
|---|---|---|
| `scanner_unavailable` | No ready scanner pod, or the worker's certificate lacks `client auth` or its Service name | `kubectl describe pod`: Trivy's `Init:ImagePullBackOff` cannot pull `trivy.image`; the check `vulnScanner…` names the reason |
| `registry_unavailable` | The scanner cannot reach port 8082 of `packages`, or its certificate is refused there | NetworkPolicies, the `packages` pods, the scanner's certificate names |
| `pull_refused` | The scan token was refused | The key rings of worker and `packages`, the nodes' clocks |
| `database_loading` | No pod holds the database in use yet | Minutes after a new database; for long, `kubectl logs <pod> -c database` |
| `scanner_busy` | Every slot is taken | Raise `vulnScanner<Tool>.replicaCount` |
| `scanner_disk_failed` | A pod could not write its spool | The pod's `spool` volume and node |
| `scanner_versions_differ` | Two analyser versions answer during a rollout | Nothing; the scans repeat |

A certificate refused on a link must list `TLS Web Client Authentication` beside server authentication
([TLS](tls-and-certificates.md#the-links-of-the-image-scanning)).

## Who holds a lock

`GET /api/v1/system/locks` (`settings:read`) lists the locks replicas hold or wait for. Each has its `category`
(`lease`, `migration`, `config`, `repository`, `deb_coordinates`, `deb_remote_directory`, `go_module_fold`,
`repository_settings`), `replica`, `class` and `granted`, `heldSince` for a lease and `waitStart` for a waiter. Its `key` is a lease's
name, a repository's id, or `<repository id>:<name>` for a Debian remote's release directory and a Go module path's fold.
`?category=lease` narrows it. If a job does not start, this shows which replica holds its lease.

## Flush every cache

After a direct repair of the database or while you suspect a cache, an instance administrator drops every cache through the API:

```sh
curl -X POST -H "Authorization: Bearer $TOKEN" https://quader.example.com/api/v1/system/caches/flush   # example
# {"inProcess":true,"negativeRepositories":12}
```

| Body member | Default | Does |
|---|---|---|
| `inProcess` | `true` | Every replica empties its in-process caches within `cluster.epoch_poll_interval` plus 1 s; counted as `quader_cache_flushes_total{reason="admin"}` |
| `negative` | `true` | The cached misses of every remote repository count as expired |

Quader deletes no Valkey key and no cached file; the replicas refill from PostgreSQL, so expect a short rise in database load. The flush
works in read-only mode and is audited as `system.caches_flushed`.

## Collect a support bundle

An instance administrator collects every live replica's diagnostics into one archive for whoever investigates, through the API alone:

```sh
curl -X POST -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"name":"slow-npm-installs","include":{"cpuProfileSeconds":30}}' \
  https://quader.example.com/api/v1/system/support-bundles                    # example
# {"id":"0190d6f0-…","job":{…}}
curl -H "Authorization: Bearer $TOKEN" https://quader.example.com/api/v1/system/support-bundles/0190d6f0-…   # state, parts
curl -OJ -H "Authorization: Bearer $TOKEN" https://quader.example.com/api/v1/system/support-bundles/0190d6f0-…/download
```

| `include` member | Default | Adds |
|---|---|---|
| `systemInfo`, `effectiveConfig`, `database`, `jobs` | `true` | the system information, the configuration with secrets redacted, schema version and table sizes and sessions, tasks and the last 100 failed jobs |
| `configExport` | `true` | listed as absent: configuration as code is not available yet |
| `logs` | `true` | each replica's ring buffer (`log.ring_buffer_records`, `log.ring_buffer_bytes`) |
| `goroutineDumps`, `goroutineDumpInterval` | `1`, `"0s"` | up to 10 goroutine dumps per replica, at most `10s` apart |
| `heapProfile`, `metrics` | `true` | a heap profile and a metrics snapshot per replica |
| `cpuProfileSeconds` | `0` | a CPU profile per replica, at most `support.max_cpu_profile_seconds` |
| `slowQueries` | `false` | the top 20 statements of `pg_stat_statements`, where that extension is installed |

The bundle is `ready` once every replica wrote its part, `partial` after `support.collect_timeout` (a replica that was drained or
stopped meanwhile), `failed` without the cluster part; a download while it collects answers `409`. The download is a tar of
`MANIFEST.json`, which lists every file and its state, `cluster.tar.gz` and one `replica/<name>.tar.gz` per replica. Secrets, tokens
and passwords are redacted, profiles and goroutine dumps carry no profiling labels; audit events, users, groups, tokens, package
content and request bodies are never included. Read the manifest before handing it on. Bundles are deleted after
`support.bundle_retention_days` (7) by the task `support-bundle-expiry`, or with `DELETE /api/v1/system/support-bundles/{id}`.
Creating, downloading and deleting are audit events `system.support_bundle_*`.

## Recovery commands

`quader admin` works on the database with the pod's configuration, without Valkey, also while nobody can sign in:

```shell
kubectl -n quader exec deploy/quader-api -- /usr/local/bin/quader admin break-glass status
```

| Command | Does |
|---|---|
| `admin config validate [--format table\|json]` | Prints every key with its value and source, secrets redacted |
| `admin break-glass status`, `unlock`, `end-sessions` | The local administrator's state, its lockout, its sessions |
| `admin sessions end --user <name>` or `--all` | Ends browser sessions |
| `admin service-account create <name> [--admin]` | A service account, with the administrator role when asked |
| `admin token create --service-account <name>`, also `--ttl 15m`, `--scope-file <file>` | Prints a new token once, for a script |
| `admin token revoke --id <uuid>` or `--value-stdin` | Revokes a token |
| `admin user disable <name> [--keep-tokens]` | Disables a user and ends the sessions |

Each change is audited with the actor `admin-cli` and holds on every replica within `auth.revocation_bound`.
