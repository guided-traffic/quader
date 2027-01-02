# Observability: logs, metrics, tracing, request IDs

Package [internal/observability](../../internal/observability) holds the primitives; the requirements are
R-OPS-006 (metrics endpoint), R-OPS-007 (naming and labels), R-OPS-009 (log record), R-OPS-010 (request log),
R-OPS-012 (component levels), R-OPS-013 (redaction) and R-OPS-018 (trace context) in
[operations-and-observability.md](../spec/operations-and-observability.md). It is a leaf package: every layer
imports it, it imports only `internal/config` and `internal/buildinfo`.

## Files

| File | Responsibility |
|---|---|
| [logger.go](../../internal/observability/logger.go) | `NewLogger`, `Logging` (streams, components, level override, ring), the slog handler |
| [redact.go](../../internal/observability/redact.go) | `Secret` type, key-based redaction, `Scrubber` (token, Bearer, URL user info, query parameters, poll secret) |
| [ring.go](../../internal/observability/ring.go) | in-memory ring buffer of the last records |
| [metrics.go](../../internal/observability/metrics.go) | `Metrics`: registry, `/metrics` handler, build info, HTTP families, guarded family constructors |
| [labels.go](../../internal/observability/labels.go) | the allowed label list, `CheckFamilies` |
| [capped.go](../../internal/observability/capped.go) | the `repo` / `subscription` label cap with `_other` |
| [dbgauges.go](../../internal/observability/dbgauges.go) | background evaluation of gauges read from PostgreSQL |
| [requestlog.go](../../internal/observability/requestlog.go), [requestinfo.go](../../internal/observability/requestinfo.go), [recorder.go](../../internal/observability/recorder.go) | request log middleware, the per-request facts handlers fill in |
| [tracing.go](../../internal/observability/tracing.go), [otlp.go](../../internal/observability/otlp.go) | `Tracer`, trace middleware, OTLP export, bounded span queue, span scrubbing |
| [jobtrace.go](../../internal/observability/jobtrace.go) | a job's run as a span (`Tracer.RunJob`, the worker's `Wrap`), `Traceparent` of an enqueue, `TracedLogger` |
| [runtime.go](../../internal/observability/runtime.go), [processcpu_unix.go](../../internal/observability/processcpu_unix.go), [processcpu_other.go](../../internal/observability/processcpu_other.go) | `RequestWindow` and `RuntimeSampler`: the runtime snapshot the replica registry's heartbeat writes ([below](#runtime-snapshot-of-the-replica-registry-q-ops-175)) |

## Logs

One JSON object per line on standard output (`log.format: text` switches to slog's text handler with the
same field names). Build the logger once in the composition root:

```go
logging := observability.NewLogging(cfg.Log, os.Stdout, observability.WithIdentity(instance, role))
log := logging.Logger()                 // log=app
proxyLog := logging.Component("proxy")  // log=app, component=proxy, level from log.levels
```

- **Streams.** `log` is `app`, `request`, `upstream` or `audit`. `logger.With("log", "audit")` replaces the
  stream; the field is never written twice.
- **Standard error is not Quader's.** A dependency can write a line of its own there, past the logger. One is known, of sigstore-go while
  it judges a certificate's signature (`Failed to verify signature with default verifier, trying compatibility verifier`):
  no verdict, no data, no option to silence it. A release of the library without it closes this (Q-SIG-14380).
- **Fixed fields.** `time` (RFC 3339 UTC, milliseconds), `level`, `msg`, `log`, `replica`, `role` always;
  `component` when the logger came from `Component`; `trace_id` and `span_id` when the call passes a context
  that carries a trace (`log.InfoContext(ctx, ...)`). Always pass the request context.
- **Never the default logger.** Code that is not handed a logger takes the one of its context:
  `observability.LoggerFrom(ctx)` ([context.go](../../internal/observability/context.go)) returns what the request chain
  (`httpserver`'s first stage) and the job worker put there with `ContextWithLogger`, and a discarding logger outside both. A
  format logs through `formats.Request.Log` or, in its error writer, `observability.LoggerFrom(r.Context())`, so the line of a
  request that failed carries `request_id`, `replica`, `role`, `log` and `component`. `TestR_OPS_009_NoFormatLogsThroughTheDefaultLogger`
  ([defaultlogger.go](../../internal/archtest/defaultlogger.go)) refuses `slog.Default`, the package-level functions of `log/slog`
  and the package `log` (but `log.New`, which builds a logger of its own) in `internal/...` and `cmd/...`, the repository's tools
  `internal/archtest` and `internal/tools` aside. A component whose options take a logger and get none discards
  (`slog.New(slog.DiscardHandler)`); the composition root passes the replica's logger to every one. Until 2026-11-23 the check held the
  formats' tree only, and two components outside it wrote through the default logger in a running replica: the signature detection's
  warning of the format hooks (`formathost.Deps` without `Log`) and a Debian mirror pass's "Release does not verify" (`RemoteJobs`
  built without `Log` in the index step); both carry the replica's fields now.
- **Keys** are `snake_case` and stable; renaming one is a breaking change that the release notes name.
- **Messages are constants.** Variable data goes into attributes.
- **Component levels** (R-OPS-012) are one `slog.LevelVar` per component. `Logging.ApplyOverride` /
  `ClearOverride` change them without a restart; the API stores and propagates the override
  ([log_levels.go](../../internal/sysstate/log_levels.go)). The streams `request` and `audit` follow no level
  (`compHandler.Enabled`, Q-OPS-550): a record written there at `INFO` always leaves, one at `DEBUG` never.
- **Ring buffer.** `logging.Ring().Records()` returns the last records, already redacted, for support
  bundles. It is bounded twice: by `log.ring_buffer_records` (5000) and by `log.ring_buffer_bytes` (8 MiB);
  the oldest records go first when either bound is reached, and either bound at 0 keeps nothing. A record
  above 16 KiB (`observability.MaxRingRecord`) is stored as the valid JSON line
  `{"ring_truncated":true,"original_bytes":N,"head":"<first 2 KiB>"}`; standard output still gets the whole
  record. `Ring().Bytes()` reports what the ring holds.

### Redaction (R-OPS-013)

Applied by the handler to every record, in every format, including the ring buffer:

| Rule | Where |
|---|---|
| attribute keys containing `password`, `secret`, `token`, `authorization`, `cookie`, `api_key`, `apikey`, `private_key`, `credential` (case-insensitive) get the value `[REDACTED]`; `token_id` and `token_type` are exempt | `SensitiveKey` |
| `qdr_<type>_<body>` of a type Quader issues (`quaderTokenTypes`, and `rgt`), and of any other three letters where the body has a token's length, becomes `qdr_<type>_[REDACTED]`; `Bearer x`, `Basic x`, URL user information, query parameters of `log.request.redact_query_params`, the segment after `/auth/cli/`, the whole query of `/auth/oidc/<provider>/callback` and of `/auth/connect/<provider>/callback` and `/start`, and the value of `id_token_hint` (Q-OPS-91); the query of every absolute `http`/`https` address keeps its names and only the values of `ProductQueryParams` (rule 7, Q-OPS-426) | `Scrubber.String`, applied to `msg` and every string attribute and error text; `ScrubTokens` applies the rules that know a token by its own form alone, for a name |
| an address of another system (rule 7, Q-OPS-426): scheme, host, port, path, no user information, no fragment, the query's names; a value only for a parameter of `ProductQueryParams` (the ones Quader writes: search terms, pages, filters, a registry token's `service` and `scope`, the object store's listing, the OIDC requests' `client_id` and `redirect_uri`) that is not on the redaction list; a name that does not look like one, and a bare word longer than 24 characters, is redacted whole | `Scrubber.URL` (an address Quader built), `Scrubber.HandedURL` (an address an upstream handed back: every value redacted), `Scrubber.RequestURL` (an outbound request: handed when `http.Request.Response` is set, a redirect's hop), `Scrubber.URLPath` (no query at all, for the records whose screens say so); the package's `ScrubURL`, `ScrubHandedURL`, `ScrubRequestURL`, `ScrubURLPath`, `ScrubAddress` use the default list |
| URL user information runs from `scheme://` to the **last** `@` before the authority ends (`/`, `?`, `#`, `<`, `>`, whitespace), so a password with an unencoded `@`, a `'` or a `"` is redacted whole; `user:secret@` keeps the user name, a bare `token@` keeps nothing. The rule errs towards hiding: text that follows a path-less URL up to a later `@` is redacted too | `Scrubber.String` |
| values of kind `Any`: an `error`, a `fmt.Stringer` and a `*url.URL`/`url.URL` are logged as their scrubbed text (URLs through `Scrubber.URL`, without user information); an `http.Header` keeps its names, values of sensitive headers (`SensitiveKey` of the name with `-` read as `_`: `Authorization`, `Proxy-Authorization`, `Cookie`, `Set-Cookie`, `X-Api-Key`, …) become `[REDACTED]`, the others are scrubbed; anything else (maps, slices, structs, pointers, a `json.RawMessage`) is encoded as JSON, decoded again (numbers kept exact), and every string is scrubbed and every value under a sensitive key redacted; a `ScrubbedJSON` (a document its producer passed through `ScrubJSON`, the audit writer's details) has its strings and names scrubbed and no member judged by its name; a typed nil is `null` | `Logging.scrubAny` |
| `observability.Secret` and `config.Secret` print `[REDACTED]` through slog, `fmt` and JSON | `Secret`, `replaceAttr` |

Rules for code:

- Hold every secret in memory as `observability.Secret` (or the loader's `config.Secret`) so even a log call
  with an innocent key cannot print it.
- Errors that leave the process (client responses, support bundles) go through `observability.ScrubError` or
  `Scrubber.Error`; so does an upstream's or a transport's text that is stored or answered (a failure's excerpt or detail, a
  task's last error).
- An address of another system that is logged, stored, answered or shown is built by `ScrubURL`, `ScrubRequestURL`, `ScrubHandedURL`
  or `ScrubURLPath`, never by hand (`url.URL{Scheme, Host, Path}` or `.String()`). A log field named `url` takes its value from one of
  them; `CheckURLLogFields` of [internal/archtest](../../internal/archtest/urlfield.go) fails the unit run otherwise. A parameter a
  format starts to write into its requests joins `ProductQueryParams` if its value is to stay readable; until then it reads
  `[REDACTED]`.
- `Quader-Bastion-Authorization` is a secret header (R-BAS-008): `SensitiveKey` matches the word `authorization` in a header name, so a logged
  `http.Header` shows it as `[REDACTED]`, and `qdr_bst_…` is a token for the scrubber like one of every other type. The Recognize stage also
  removes the header from the request the later stages receive.
- `Quader-Bastion-Handover` is a secret header too (R-BAS-073): on an answer it holds a signed link and, for an encrypted copy, a data key.
  `SensitiveKey` names it as a whole key (`sensitiveWholeKeys`: `quader_bastion_handover`, with `-` read as `_`), so `bastion_handover`, a
  field that holds an outcome, stays readable; the scrubber redacts its value after the header's name (not the offer `accept; …`) and a bare
  value by its start `eyJsaW5rIjoi`. The other `Quader-Bastion-*` headers carry no secret.
- Never log bodies or headers other than `User-Agent`, `Content-Type`, `Content-Length`, `Accept`.
- A stored JSON record passes `ScrubJSON` ([redact_json.go](../../internal/observability/redact_json.go)): it decodes the document and runs
  `Scrub` over every string and every member's name, so a new rule of the scrubber needs nothing there (Q-OPS-551). It takes one valid
  document, or nothing.
- A new token type joins `quaderTokenTypes` of [redact.go](../../internal/observability/redact.go); a test of `internal/auth/token` fails
  until it does.
- Span attributes are scrubbed again right before export (`scrubExporter`), so a missed call site cannot leak.

### Support bundles (R-OPS-027)

[internal/support](../../internal/support) collects the diagnostics into one tar ([R-OPS-027](../spec/operations-and-observability.md)).

```mermaid
flowchart LR
  API[POST support-bundles] -->|row, job, change of area support| PG[(PostgreSQL)]
  PG -->|change| C[Collector on every replica]
  C -->|replica part as blob, linked while collecting| PG
  PG -->|job support-bundle-collect| J[Collection on a worker]
  J -->|cluster part, then ready or partial at collect_until| PG
  D[GET .../download] -->|MANIFEST.json + parts from the blob store| Admin
```

| File | Responsibility |
|---|---|
| [store.go](../../internal/support/store.go) | the one door to `support_bundle` and `support_bundle_part` (00269): create in one transaction, list, read, delete, expire, the link of a part |
| [redact.go](../../internal/support/redact.go) | `Text` and `JSON`: the scrubber of R-OPS-013 plus the shapes of other systems' credentials, and whole values under a secret's name (Q-OPS-489) |
| [params.go](../../internal/support/params.go), [archive.go](../../internal/support/archive.go) | the parameters and their bounds, the plans of the parts (every file `included`, `excluded`, `absent`, `failed`), the gzip-compressed tar of a part; every file passes `Text` or `JSON` but the two binary profiles |
| [profile_labels.go](../../internal/support/profile_labels.go) | drops every profiling label from the profiles (a rewrite of the protocol buffer with `protowire`) and from the goroutine dumps' headers (Q-OPS-494); `TestR_OPS_027_NoCodeSetsAPprofLabel` ([pproflabels.go](../../internal/archtest/pproflabels.go)) is the second door |
| [replica.go](../../internal/support/replica.go), [cluster.go](../../internal/support/cluster.go), [database.go](../../internal/support/database.go) | the writers of a replica's part (ring buffer, goroutine dumps, heap and CPU profiles, metrics, readiness, pools, Valkey) and of the cluster part (sources of [wire_support.go](../../internal/app/wire_support.go), the failed jobs, table sizes, sessions, `pg_stat_statements`) |
| [collector.go](../../internal/support/collector.go) | the replica's component: hears the area `support` through a hook of the cache registry, captures and uploads its part before `collect_until`, abandons it at the drain |
| [job.go](../../internal/support/job.go), [download.go](../../internal/support/download.go) | the job `support-bundle-collect` (cluster part, wait, `partial`), the task `support-bundle-expiry`, the tar download |

A new source of a part is a file name in the plan of [params.go](../../internal/support/params.go) and a `Source` in
[wire_support.go](../../internal/app/wire_support.go); its value goes through `partWriter.source`, so it is redacted and a failure marks
the file `failed` instead of ending the part.

## Metrics

`observability.NewMetrics(role, WithMetricsConfig(cfg.Metrics), WithEndpointNames(names...))` owns the registry; `role` is the `--role` name (`api`, `packages`, `worker`, `web`, `all`, Q-OPS-161) and is the value of `quader_build_info{role}` and of the `role` of every log record. It exposes the Go runtime
and process collectors (`go_*`, `process_*`, the only families without the `quader_` prefix),
`quader_build_info{version,revision,goversion,role}`, the HTTP families, `quader_ready`,
`quader_metrics_label_overflow_total`, `quader_tracing_spans_dropped_total` and
`quader_metrics_db_gauges_last_success_timestamp_seconds`. The three HTTP request families carry the label `endpoint`
(R-EP-009): the configured endpoint names, bounded by `WithEndpointNames` (a name outside the set folds into `_other`
and counts in the overflow counter); the ops listener's series carry the empty value. The families
`quader_endpoint_listener_up`, `quader_endpoint_misdirected_total` and `quader_endpoint_forwarded_host_ignored_total` are
exported at 0 per endpoint (`Metrics.ExportEndpoints`); see [endpoints.md](endpoints.md#observability). So is
`quader_http_requests_shed_total{endpoint,reason}` for each reason (`in_flight`, `memory_slots`, `work_share`, `heap`, `kernel`; `Metrics.RequestShed`
counts no other), beside the gauges `quader_http_memory_slots` (`Metrics.MemorySlots`) and `quader_http_memory_slots_in_use` (`Metrics.MemorySlotsInUse`, read at each scrape) of the memory guard
([architecture.md](architecture.md#stage-4-and-the-memory-guard)).

The main installation's side of the Bastion adds `quader_bastion_interface_requests_total{bastion,operation,outcome}`, counted by the Recognize
stage for every request on `/api/v1/bastion/…` (the outcome from the status of the answer: `ok`, `refused`, `error`, `not_implemented`; `invalid_token` and
`interface_mismatch` from the stage's own refusals), `quader_bastion_forwarded_requests_total{bastion,class,egress}`, counted by the marking
(`egress` `listed` from one of its registration's networks, `unlisted` from outside them, `none` where it lists none, which `QuaderBastionCallersPooled` alerts on), and
`quader_bastion_forwarded_bytes_total{bastion,class}`, the body bytes the marking stage's writer passes for a recognized forward, its `class` the
caller's (`anonymous`, `authenticated`, R-BAS-090) and not the marking's: whom the main installation accepted, where the rule `over_limits` of R-BAS-9350 counts a request without a credential by what it carries; `quader_bastion_sign_open{bastion,reason,kind}`, 1 while a sign is open (R-BAS-9350, a gauge source of `bastionmain.Signs` that every replica
reads from PostgreSQL), `quader_bastion_refused_requests_total{bastion,reason}`, what a
recognized Bastion's request was refused for before a handler did its work, a forward and an interface call alike, and on a worker
`quader_bastion_catalogue_failed_units_total{bastion,reason}` and `quader_bastion_catalogue_lists_left_out_total{bastion}`, what the builder of the
public catalogue lost (R-BAS-105; `Options.Losses` of the builder, called after every registration's run, also with zero, which starts the
series; `QuaderBastionCatalogueFailing` alerts on the first); all but the gauge are
defined once in [bastionmain/metrics.go](../../internal/bastionmain/metrics.go) and registered once by `App.bastionMetrics`. The `bastion` label is the registration's
name, bounded by `bastions.max_registrations`; a token that names no registration counts as `unknown`.

`m.Handler()` serves `GET /metrics` for the operations listener: Prometheus text 0.0.4, OpenMetrics when the
`Accept` header asks (histograms carry the trace ID of a sampled request as an exemplar), `404` with
`metrics.enabled: false`, `401` without the bearer value with `metrics.auth: static`. The token file is read on
every scrape, so a rotated Secret takes effect without a restart. A scrape reads the registry only.

`role` and `pool` of every other series are target labels the ServiceMonitor attaches (Q-OPS-13); the process
never emits them outside `quader_build_info`.

### How to add a metric

1. Find the family in R-OPS-008, or add it to the spec page of your subsystem under the rules of R-OPS-007.
2. Create it through the guarded constructors, once, where the owning component is built:

   ```go
   queued := m.NewCounterVec("quader_cache_flushes_total", "Cache flushes by cause.", "cache", "reason")
   ```

   `NewCounterVec`, `NewGaugeVec` and `NewHistogramVec` panic at start-up when the name lacks the `quader_`
   prefix, when a counter lacks `_total` (or a non-counter has it), or when a label is not in the allowed list
   of R-OPS-007 ([labels.go](../../internal/observability/labels.go)). If you need a new label, the spec table
   changes first.
3. Label values must be bounded: enumerations in code, handler names from the route table, `repo` and
   `subscription` through `m.Repos().Value(family, key)` / `m.Subscriptions().Value(...)` (cap, `_other`,
   overflow counter). A `repo` value is the repository's qualified name `qname.Repo.String()` (`<projectKey>/<repoKey>`); the `repo`
   cap follows the repository snapshot: `SnapshotReader` calls `ReaderOptions.OnLoad` with the repositories in creation order on
   every rebuild, and `App.updateRepoLabels` ([wire_repository.go](../../internal/app/wire_repository.go)) hands them to
   `CappedLabels.UpdateRepositories`, which matches `repository_label_include` against them and announces every name that left the snapshot (a deleted repository, or a moved one under its old name) to the functions registered with `CappedLabels.OnForget`. The owners of families with a `repo` label register there and delete the series of that name (R-OPS-007): the remote engine (`proxy.Engine.Forget`: every `repo` family and the entry that republishes `quader_remote_upstream_up`), the mirror (`mirror.Metrics.Forget`), the virtual engine (`virtual.Resolver.Forget`), the background check of the upstream credentials (`upstream.SecretCheck.Forget`, `quader_remote_secret_unresolved`) and the end of the upstream keys (`upstream.KeyExpiry.Forget`, `quader_upstream_keys_expiry_timestamp_seconds`); the wiring is in `wire_proxy_engine.go`, `wire_mirror_host.go`, `wire_mirror.go`, `wire_virtual_engine.go` and `wire_proxy.go`. The npm and NuGet formats hold the `CappedLabels` themselves and register their families with `CappedLabels.DeleteOnForget` where they create them (`npm/bind.go`, `nuget/metrics*.go`, `nuget/remote_fill.go`). Every family with a `repo` label must register in one of these ways, whatever its type; a family that does not keeps the series of a gone repository until the process restarts. The outbound client (`quader_outbound_*`, label `kind` = purpose) and the item store carry no series keyed by a repository name. A request that is in flight when its repository leaves the snapshot can still record once under the old name; the mirror, whose passes last minutes, closes this with a handle per pass ([mirror.md](mirror.md)). The entries are selectors of an instance
   context (`web/npm-*`, classes such as `@any-remote`), refused at start when one is a bare key; `*` stays within the project or the
   key. Never a user name, token ID, IP, path, package name, version, trace ID or error text.
4. Take `*observability.Metrics` (or only a `prometheus.Registerer` from `m.Registry()`) in your constructor.
   A family a role does not run must not be registered on that role ("absent, not zero").
5. In your package test call `observability.CheckFamilies` over the gathered registry (or `m.Check()`), so a
   forbidden label fails the build.

### Gauges read from PostgreSQL (Q-OPS-18)

Inventory, queue, backup-run, registry and CI gauges are read by every `web` and `worker` replica in the
background. Register a source; the evaluator calls it once per `metrics.db_gauge_interval` with a deadline, and
a scrape returns the last values without touching PostgreSQL:

```go
desc := prometheus.NewDesc("quader_jobs_queued", "Queued jobs (max across replicas).", []string{"kind"}, nil)
m.DBGauges().Add(observability.GaugeSource{
    Name: "jobs", Descs: []*prometheus.Desc{desc},
    Collect: func(ctx context.Context) ([]prometheus.Metric, error) { /* query on the request pool */ },
})
go m.DBGauges().Run(ctx) // the composition root starts it once
```

The job queue registers two: `jobs` (`quader_jobs_queued` and `quader_jobs_oldest_queued_age_seconds`, the sqlc query `JobQueueGauges`) and
`valkey-primary-views` (`quader_valkey_primary_views`, `ValkeyPrimaryViews`), both in [wire_gauges.go](../../internal/app/wire_gauges.go). Their
SQL is tested against PostgreSQL in [gauges_test.go](../../test/integration/coordination/gauges_test.go), the rendering of a row into a series
in `wire_gauges_test.go`, which is how a gauge from the database is kept testable without a database in the unit tier: the query returns
rows, a pure function turns the rows into metrics.

The vulnerability scanning registers one such source, `vuln` ([store/gauges.go](../../internal/vuln/store/gauges.go),
registered in the `WP-G` block of [wire_vuln.go](../../internal/app/wire_vuln.go)): the five gauges of
[R-VULN-024](../spec/vulnerability-scanning.md) (`quader_vuln_source_*`, `quader_vuln_findings`, `quader_vuln_claimed_name_matches`) over three
statements of [vuln_ops.sql](../../internal/meta/postgres/queries/vuln_ops.sql). The descriptors are `vmetrics.GaugeDescs()`, so the
families stay defined in one place. The source fills the series a dashboard and the alerts need but the tables do not have rows for:
a series with 0 for every configured source without a row of `vuln_source_state` (after a restore or before the first run, so that
`QuaderVulnerabilityDataStale` fires on it), every severity, status and kind of the findings gauge, and both kinds for every
ecosystem of the claimed-match gauge (Q-VULN-56). A source whose mode is `off`, and a disabled scanning, have no source series.

A failing source keeps its previous values; `quader_metrics_db_gauges_last_success_timestamp_seconds` advances
only when every source succeeded and is absent until the first success. The help text of such a gauge says to
aggregate with `max`, not `sum`.

## Request log and request facts

`RequestLog(logger, m, opts...)` counts every request in `quader_http_*` and writes the R-OPS-010 record. Options:
`WithListener("client"|"ops")`, `WithEndpoint(name)` (the listener's endpoint: label and the `endpoint` field; a client listener without it is `default`; `host` is the effective host set by the chain), `WithRequestRecords(false)` (metrics only, for the ops listener without
`log.request.ops_listener`), `WithRemoteAddr(func)`, `WithRequestScrubber`, `WithRequestWindow(w)` (also counts the
request in the runtime snapshot's window, [below](#runtime-snapshot-of-the-replica-registry-q-ops-175)). Absent values are JSON `null`,
an unknown request length is `-1`.
A handler that panics (`http.ErrAbortHandler` included) is recorded and counted before the panic travels on to the
chain's recover stage: `msg` "request aborted", the status sent, or `500` when nothing was and the client still waited.

A request whose client left before the answer began is recorded with `499` under the same `msg`: the recorder asks the request's context
once, when a status of 500 or more is written or the handler aborts without one (`recorder.recorded`). The record, the metric's `code`, the
window and the span all read that one status. An answer that began before keeps the status sent. The recorder does not know what failed: a
status of 500 or more is `499` once the client has left, whatever the cause, and the line of `errs.FailureLevel` is where a failure of
Quader's own still shows. `WithDraining(func() bool)` names the replica's drain, during which every status stays. The error line follows `errs.FailureLevel(r, status, e)`: `error`, or `debug` where the
client has left and the cause is its cancelled context. `errs.LogAnswer` and every format's `WriteError` ask it.

The fields that come from the client are bounded (R-OPS-010): `user_agent` at 512 bytes
(`observability.MaxUserAgent`), `path` at 2 KiB (`MaxPath`), `method` at 32 bytes. A cut field ends in
`…[truncated]` (`TruncatedMarker`). Invalid UTF-8 is replaced first (a run of bad bytes by one U+FFFD), and
the text is scrubbed before the cut, so a secret is never cut into a fragment the patterns no longer match;
to bound the work for a huge header only the first 8 × limit bytes are scrubbed. The server span's
`url.path` and `user_agent.original` get the same treatment.

Handlers tell the middleware what only they know through the request context:

```go
ri := observability.RequestInfoFrom(r.Context()) // nil-safe: every setter ignores a nil receiver
ri.SetHandler("npm.packument")                    // metrics label, handler field, http.route of the span
ri.SetRepo("npm-all", "npm")
ri.SetPrincipal(name, "user", principalID)
ri.SetToken(tokenID, "bearer")                    // the ID, never the token
ri.SetField("npm-command", value)                 // a field of the protocol: at most 8 per request, 128 bytes each, scrubbed like the path
```

The reason of a `401` or `403` comes from the error itself: `Decision.Err` puts it on the error, `errs.ProblemFor` reports it
(`errs.WithRefusalObserver`). A handler sets nothing.

`SetField` is how a package format adds the access-log fields of its protocol (npm: `npm-command`, `npm-session`, R-NPM-005); a name set twice keeps its first value, and a field
that was never set is `null`.

The authentication stage fills the principal the same way: the request log stage is outside it (R-ARCH-005), so it reads the
facts after the request. `app.authenticate` calls `recordPrincipal` ([wire_observability.go](../../internal/app/wire_observability.go))
after a successful authentication, with the log vocabulary of R-OPS-010 (`principal_type` `breakglass`, `auth_method`
`nuget_apikey`, `token_id` for a token only); an anonymous or refused request keeps `anonymous` and `none` (Q-API-41,
`TestR_OPS_010_RequestLogRecordsThePrincipal`).

A handler never name-builds the handler label from request data; the label set is capped at 1000 values and
folds into `unmatched`.

## Runtime snapshot of the replica registry (Q-OPS-175)

Every heartbeat of the replica registry also writes the replica's own measurement of the period since its previous
heartbeat into the row (the `runtime` column, [coordination.md](coordination.md#replica-registry)), which
`GET /api/v1/system/replicas` returns as `runtime`. Replicas never ask each other and nothing reads Prometheus: the
figures come from two instances the composition root owns per replica, on `telemetry` in
[wire_observability.go](../../internal/app/wire_observability.go). No package-level state holds them (R-ARCH-032).

| Figure | Where it is measured |
|---|---|
| `requests`, `errors`, `latencyMs.p50/p95/p99` | `RequestWindow`, fed by `RequestLog` with `WithRequestWindow` at the point where it observes `quader_http_request_duration_seconds`: the same status and duration. `clientStages` passes the one window to the chain of every client endpoint; `opsStages` passes none, so probes and scrapes do not count. `errors` is a status of 500 or more. The latencies go into 70 buckets, upper bounds 0.5 ms × 2^(i/4) up to 65.536 s and one above; a percentile is interpolated linearly inside its bucket, as `histogram_quantile` does, so it is off by at most the bucket's width (19 % of its upper bound), and a rank in the bucket above reads as 65.536 s. No request in the window: the percentiles are `null` |
| `inFlight` | `RequestWindow`'s counter, raised and lowered around the handler like `quader_http_requests_in_flight`; read, not reset, by the sample |
| `cpuCores` | the process's CPU time, user and system, from `getrusage(RUSAGE_SELF)` (`processCPUTime`, unix builds), divided by the window's wall time. Not `runtime/metrics`' `/cpu/classes/*`: the runtime refreshes those only at the end of a garbage collection (`cpuStatsAggregate.compute` reads the stop-the-world snapshot), so a period without a collection read as idle and the next as a burst. A build without getrusage falls back to that estimate (`processcpu_other.go`); the images are Linux |
| `cpuLimitCores` | `runtime.GOMAXPROCS(0)`: the Go runtime derives it from the container's CPU limit; the chart sets `GOMAXPROCS` from the CPU request when a role has no CPU limit ([_deployment.tpl](../../deploy/helm/quader/templates/_deployment.tpl)) |
| `memoryBytes` | `runtime/metrics`: `/memory/classes/total:bytes` minus `/memory/classes/heap/released:bytes`, read without stopping the world |
| `memoryLimitBytes` | `runtime.memory_limit_bytes`, the value `GET /api/v1/system/info` reports as `runtime.memoryLimitBytes`; 0 when none is known |
| `goroutines`, `sampledAt`, `windowSeconds` | `runtime.NumGoroutine()`, the time of the sample, and the time since the previous sample; the first sample covers the time since `newTelemetry` built the sampler, at the start of the replica |

`RuntimeSampler.Sample` drains the window, so the heartbeat is its only caller (`App.replicaSnapshot` in
[wire_coordination.go](../../internal/app/wire_coordination.go)). A heartbeat whose write fails has drained its
period: the stored snapshot stays the previous one, and the next covers only its own period. Tests:
`TestR_OPS_003_RequestWindowPercentiles`, `TestR_OPS_003_RequestLogFeedsTheWindow`, `TestR_OPS_003_RuntimeSampler`,
`TestR_OPS_003_ProcessMeasurements` ([runtime_test.go](../../internal/observability/runtime_test.go)) and
`TestR_OPS_003_OnlyTheClientListenerCountsIntoTheWindow` ([runtime_snapshot_test.go](../../internal/app/runtime_snapshot_test.go)).

## Tracing and request IDs

`observability.Tracing(cfg.Tracing, opts...)` always creates W3C trace IDs, whether or not export is enabled; the
trace ID is the request ID. Middleware order on a listener: `tracer.Middleware()` outermost, then `RequestLog`,
then the application. `tracer.MiddlewareFor(endpoint)` is the same middleware for one endpoint's listener and adds the span
attribute `quader.endpoint`.

| Question | Answer |
|---|---|
| Where does `X-Request-Id` come from? | the trace ID of the server span, set before the handler runs |
| Incoming `traceparent`? | continued per `tracing.incoming_context`: `trusted_peers` (default; the TCP peer is in `tracing.trusted_peers`, default empty), `all`, `none`. Otherwise a new trace starts and the incoming context becomes a span link. A malformed header is ignored. `server.trusted_proxies` grants no trace trust: the edge passes the client's own `traceparent` through, so trusting it would let every client choose its `X-Request-Id` and the trace ID of its audit events. There is no option that passes `server.trusted_proxies` to the tracer. |
| Get the ID in code | `observability.RequestID(ctx)`, `SpanID(ctx)`, `Sampled(ctx)` |
| Start a span for a call | `tracer.Start(ctx, name, kind, attrs...)`; outbound calls get theirs from the outbound client |
| A job's trace | `jobs.Queue`'s enqueue stores `observability.Traceparent(ctx)` where the caller gives none; the worker's `Wrap` is `Tracer.RunJob` ([wire_coordination.go](../../internal/app/wire_coordination.go)): a span `job <kind>` that is a child of that traceparent, a new trace without one (Q-OPS-501). The run's context carries a `TracedLogger`, so its lines carry `trace_id` with or without the context; the worker's settle lines carry it too (Q-OPS-502). The runs one dispatch starts share its trace; the field `job` tells them apart |
| Export | `tracing.enabled: true`: OTLP over `http/protobuf` or `grpc`, `https://` unless `tracing.allow_insecure` (an `http://` endpoint and `OTEL_EXPORTER_OTLP_INSECURE=true` are refused at load without it; `ca_file` with `http://` is refused); unset Quader keys fall back to `OTEL_EXPORTER_OTLP_*`; resource attributes from `WithTraceResource` plus `OTEL_RESOURCE_ATTRIBUTES` |
| Queue | bounded by `tracing.queue_size`: spans wait in the queue until they are exported, and the exporter takes at most one batch (up to `min(512, queue_size)` spans) out at a time, so the processor never holds more than twice the queue size; a full queue drops the span and counts `quader_tracing_spans_dropped_total`; handling never waits. A tick and a `ForceFlush` export the spans queued when they arrived (never "until empty", which does not end under a steady rate); `Shutdown` drains fully |
| Sampling | parent-based with `tracing.sample_ratio`; disabled tracing never samples |

Spans carry attributes under the `quader.` namespace and never user names, e-mail addresses or tokens. Database
spans carry statements with placeholders only.

## Outbound requests

All outbound HTTP goes through [internal/outbound](../../internal/outbound). Its factory adds, per request:
`User-Agent: quader/<version>` (with `outbound.WithContact` the contact address behind it, R-REPO-11280), a client span, a `traceparent` only with `tracing.propagate_to_upstreams`, one
`log: upstream` record (R-OPS-011: `purpose`, `repo`, `subscription`, `url` by `Scrubber.RequestURL` (each hop of a redirect is a record of its own, and a redirect's target keeps no value of its query; the client span's `url.full` is the same text), `status`, `error`,
`request_bytes`, `response_bytes`, `duration_ms` including the body, `attempt`, `on_behalf_of`, `collapsed_waiters`;
pass `on_behalf_of`, `attempt`, `repo`, `collapsed_waiters` and, for `purpose=remote`, `flight_role`, `cache_status` and
`SlotWait` (a `*outbound.SlotWait` made with `outbound.NewSlotWait(d)`, logged as `slot_wait_ms` with the precision of `duration_ms`; nil logs `null`: the request took no slot), `PaceWait` the same way as `pace_wait_ms` (nil: the remote has no pace, R-REPO-3270)
(and `job_id`, the id of a mirror's pass, for a background request, R-REPO-057)
with `outbound.WithCall` (`CollapsedWaiters` and `CacheStatus` are functions read when the request completes, because
waiters join while the body streams), extra fields with `outbound.WithLogAttrs`) and the families
`quader_outbound_requests_total{kind,code}`, `quader_outbound_request_duration_seconds{kind}` and
`quader_outbound_egress_denied_total{kind}`, where `kind` is the purpose. The record completes when the body ends or is closed: a `304`
or `404` (no body the fetch reads) at the close in `fetcher.notModified` / `notFound`, so the record's `duration_ms` leaves out the renewal
transaction or the negative entry. Only the `304` sets the `Cache-Status` box before the close; a `404` sets none, so its `cache_status`
stays `null`. `slot_wait_ms` is reported once per request (`outbound.SlotWait`): the first hop
of a redirect chain carries it, later hops log 0.

The factory (`outbound.New(cfg.Proxy.Outbound, opts...)`; call `Err()` at start-up) applies:

| Setting | Behaviour |
|---|---|
| trust store | system roots (if enabled) plus `proxy.outbound.tls.ca_files`; no switch turns verification off; read again on a request at most every `outbound.DefaultTrustCheckEvery` (10 s), so a changed bundle applies within the 60 s of R-REPO-035 and R-ARCH-022; each client builds a new `http.Transport` per trust generation (the old one keeps its open connections and loses its idle ones); a bundle that breaks after a good load keeps the last good one; a bundle that never loaded fails the clients closed and is reported by `Err()` until it loads. `TrustStore(purpose, files...)` with `WithRootCAs` gives one client a trust store of its own (the `ca_file` of an element of `storage.connections`) |
| minimum TLS | `proxy.outbound.tls.min_version` |
| egress policy | `deny_cidrs` / `allow_cidrs` checked in the dialer's `Control` hook after resolution, and behind a proxy on the resolved target; applies to every purpose except `objectstore`; a refusal is `errors.Is(err, outbound.ErrEgressDenied)`. Before the lists: a zoned IPv6 address (`fe80::1%eth0`, `::1%1`) is refused whatever `allow_cidrs` says (a zone scopes an address to an interface of this host, and `netip.Prefix.Contains` is false for every zoned address, so it would pass every rule unchecked); IPv4-mapped IPv6 is unmapped; an address of a prefix of `nat64_prefixes` (default `64:ff9b::/96`; any length of RFC 6052) is also checked as the IPv4 address it embeds (`64:ff9b::a9fe:a9fe` is refused like `169.254.169.254`; an explicit allow of the IPv6 address wins); an address of the local-use range `64:ff9b:1::/48` in no listed prefix is refused. Default deny list: `127.0.0.0/8`, `::1/128`, `0.0.0.0/8`, `::/128`, `::/96`, `2002::/16`, `2001::/32`, `::ffff:0:0:0/96`, `169.254.0.0/16`, `fe80::/10`, `fd00:ec2::254/128`, `100.100.100.200/32`, `168.63.129.16/32`, `224.0.0.0/4`, `ff00::/8`, `255.255.255.255/32` |
| private ranges | `WithoutPrivateAddresses()` refuses `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10` and `fc00::/7` (mapped and NAT64 forms too) beside the policy, where it checks; `allow_cidrs` does not lift it. The client of a remote of a format without package names whose `privateAddresses` is off (R-GENERIC-033) |
| proxy | picked per request ([proxies.go](../../internal/outbound/proxies.go), `selector`, R-REPO-037): `WithProxyURL(url, bypass...)` (the object store's proxy), else `WithDirect()` for none, else `WithNamedProxy(name)` (a remote's named proxy; an unknown name fails the request with `outbound.ErrUnknownProxy`), else the default of the purpose's scope from the source `UseProxies` set (`remote` → `repositories`, `objectstore` → none, every other purpose → `system`), else `proxy.outbound.proxy_from_environment`; a bypass pattern sends a host directly; the proxy's user and password go as `Proxy-Authorization` to the proxy only; `WithProxyNote(ctx, n)` records which named proxy a request went through; behind a proxy Quader resolves and checks the target itself first (the proxy's own connection is unchecked, H-40). Each round trip records the proxy it takes in its context ([route.go](../../internal/outbound/route.go)): the dial reads there whether an address is the proxy's, and makes the TLS connection to an `https` proxy itself, without a client certificate (Q-REPO-2270); `checkedProxy` refuses a request without that record |
| timeouts | connect 10 s, TLS handshake 10 s, response headers 30 s (120 s for `agent_model`, whose first token may come late); overall 30 s for `oidc_discovery`, `jwks`, `webhook`, `docs_search`, none for `remote`, `objectstore` and `agent_model` (a turn's own 120 s bounds it); `WithSocketTimeout` maps a remote's socket timeout |
| redirects | at most 5 hops (`WithMaxRedirects`), `https` to `http` refused, `WithRedirectCheck` for format rules |
| source address | `WithLocalPrefix(prefix, list)` binds every connection to the first address of `list` (default `outbound.LocalAddrs`, the interface addresses) inside `prefix`; enumerated when the client is built and on the first dial after the last enumeration is `outbound.LocalRefresh` (60 s) old; no address inside the prefix fails the request with `errors.Is(err, outbound.ErrSourceNetworkUnavailable)` (502 `source_network_unavailable`, not a circuit failure); a failing lister keeps the last good address (Q-ARCH-198). The egress check still runs |
| credentials per hop | `WithHopPolicy(p)`: `p.Decorate(req, hop)` runs on a copy of every request, hop 0 and each redirect, and sets or removes the credentials and custom headers for the host of `req.URL`. `CredentialPolicy{Origin, SendCredentials, ForwardOnRedirect, Headers}` is the policy of a remote: origin and `sendCredentials` patterns always, other hosts only on a redirect hop with `ForwardOnRedirect`; it removes `Authorization` and every key of `Headers()` elsewhere, so the caller never sets them itself. As a `ClientCertPolicy` it scopes `WithClientCertificate` the same way (Q-ARCH-199) |
| dial override (tests only) | `outbound.WithDialOverride(map[host:port]host:port)` (a factory option, `app.Options.DialOverride`): the connection goes to the mapped address, while the TLS name, the Host header and every rule that reads the URL stay the URL's; the egress policy applies to the address connected to. The integration suite of the mirror reaches a stub as `https://registry.npmjs.org/` with it ([mirror.md](mirror.md#the-integration-suite)); production passes none |
| compression | not transparent: callers choose `Accept-Encoding` |

The trust stores report `quader_tls_certificate_expiry_timestamp_seconds`, `quader_tls_reloads_total` and
`quader_tls_reload_errors_total` with `kind="outbound"` (the factory's) or the purpose (`objectstore`) when the factory
gets `outbound.WithTLSMetrics`; reload errors are logged through `outbound.WithLogger`. The families and their labels
are on [tls.md](tls.md#metrics).

The named client certificates for upstreams report `quader_client_certificate_expiry_timestamp_seconds{name}`, the leaf's notAfter,
set by every replica's snapshot ([internal/clientcerts/snapshot.go](../../internal/clientcerts/snapshot.go)) on each reload; a
deleted certificate's series is removed (R-REPO-034). The chart's alert `QuaderClientCertificateExpiring` fires 14 days before
the earliest notAfter of a name (Q-OPS-485).

The OpenPGP keys of the Debian and RPM remotes report `quader_upstream_keys_expiry_timestamp_seconds{format,repo}`, the end of the last
valid one, from `upstream.KeyExpiry` ([key_expiry.go](../../internal/proxy/upstream/key_expiry.go)): every replica reads its repository
snapshot once a minute and the keys of a remote only after a change of its configuration. The chart's alert `QuaderUpstreamKeysExpiring`
fires 30 days ahead (Q-DEB-76180).

A client with a client certificate (`outbound.WithNamedClientCertificate`, or `ClientCertPolicy` with a fixed one) holds two
transports: the round tripper sends a hop on which the certificate may be presented (the policy allows it and the host matches the
certificate's hosts) through the one whose handshake presents it, every other hop through the one without it, so a pooled connection
never serves the other decision (Q-REPO-594, `certChoice` of [certificates.go](../../internal/outbound/certificates.go)).

### Connection tests (R-UI-288)

A test an administrator starts shows the stages of its connection, measured on the client of its purpose by
[conntest.go](../../internal/outbound/conntest.go) and [probe.go](../../internal/outbound/probe.go): the transport, the proxy selector,
the address check and the round tripper report the httptrace events, the verdicts, the proxy, the client certificate and the last
exchange to a `probe` in the request's context. A test of a new place does:

```go
t := outbound.NewConnectionTest(client, []string{"discovery", "keys"}, outbound.WithProgress(progress), outbound.WithSecrets(secret))
defer t.Close()
t.Run(ctx, "discovery", 15*time.Second, func(ctx context.Context, s *outbound.Step) error {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, issuer+"/.well-known/openid-configuration", nil)
	resp, err := t.Client().Do(req) // the first request decides Address, DNS, TCP and TLS
	…
	s.Fact("issuerStated", doc.Issuer)
	return nil // outbound.Failed(reason, detail) names a failure of the protocol
})
return t.Result()
```

`outbound.FailedBy(reason, err)` gives an error the protocol's reason where the test reads none from it, a refused connection or a timeout,
and the detail stays the error's scrubbed sentence (the assistant's `answer_broken`).

The CI issuer's test ([issuers_test_connection.go](../../internal/ci/issuers_test_connection.go)) is this example built: its Keys stage
sends through a second client of the factory (`jwks`), whose request the same probe records. `NewConnectionTest` takes a fresh pool of
the client, so the first request opens a connection the stages can see; `Run` of the first
stage after the four of the connection writes them, and every stage after a failed one is `not_reached`. `RefuseAddress` fails the
stage Address before anything is sent (the assistant's https rule), `RunEach` gives each request of a stage that asks several files its own
time (the upstream test), `Skip` skips a stage with its reason. The API answers the result as
an event stream with `streamConnectionTest` of [conntest_stream.go](../../internal/api/v1/conntest_stream.go) (`x-quader-duration: stream`,
a keep-alive every 15 s, Q-UI-2244); the UI shows it with `<quader-connection-test>` ([web-ui.md](web-ui.md)). A reason the UI does not
word yet reads "The stage failed.": add it to `REASONS` of
[connection-test-words.ts](../../web/src/app/shared/ui/connection-test-words.ts), a fact's name to `FACTS`. Tests: once in
[conntest_test.go](../../internal/outbound/conntest_test.go) (a refused port, a name that does not resolve, an unknown CA, an expired
certificate, a proxy that refuses `CONNECT`, a server that never answers, the redaction); a test of a place tests its own stages only.

Build one client per purpose or per remote repository and keep it: a client owns a connection pool.
`outbound.NewDialer` and the alias `outbound.Dialer` serve drivers (PostgreSQL, Valkey) that need a socket
dialer, so no other package names the dial calls.

## Testing

Subtest names carry the requirement ID (`t.Run("R-OPS-013 …")`); the coverage generator reads them. Use
`tracetest.NewInMemoryExporter` with `WithSpanExporter` to assert spans, `httptest` for the middleware, and
`Metrics.Check()` for the label rules.
