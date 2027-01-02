# Configuration framework

The schema is one Go struct tree in [internal/config](../../internal/config) (R-ARCH-020). Each key's
tags give its YAML name, default, validation and secret flag. The loader, the environment variable
names, the JSON Schema and the redacted effective view are all derived from the tree by reflection, so
no key can exist outside it. The user-facing rules (file location, precedence, strict validation) are
specified in [operations-and-observability.md](../spec/operations-and-observability.md) R-OPS-028.

## Layout

| File | Content |
|---|---|
| [config.go](../../internal/config/config.go) | the root struct `Config`, one field per section; the `go:generate` line |
| [process.go](../../internal/config/process.go), [server.go](../../internal/config/server.go) with [tls.go](../../internal/config/tls.go) (`server.tls`, `server.ops_tls`), [database.go](../../internal/config/database.go), [migrate.go](../../internal/config/migrate.go), [runtime.go](../../internal/config/runtime.go), [valkey.go](../../internal/config/valkey.go), [storage.go](../../internal/config/storage.go), [jobs.go](../../internal/config/jobs.go), [cluster.go](../../internal/config/cluster.go), [cache.go](../../internal/config/cache.go), [secrets.go](../../internal/config/secrets.go), [system.go](../../internal/config/system.go), [health.go](../../internal/config/health.go), [log.go](../../internal/config/log.go), [metrics.go](../../internal/config/metrics.go), [trace.go](../../internal/config/trace.go), [audit.go](../../internal/config/audit.go), [maintenance.go](../../internal/config/maintenance.go), [outbound.go](../../internal/config/outbound.go) | one section each (`Process`, `Server`, `Database`, `Migrate`, `Runtime`, `Valkey`, `Storage`, `Jobs`, `Cluster`, `Cache`, `Secrets`, `System`, `Health`, `Log`, `Metrics`, `Tracing`, `Audit`, `Maintenance`, `Proxy` with `Outbound`); the owner of a subsystem edits only its file |
| [outbound.go](../../internal/config/outbound.go), [npm.go](../../internal/config/npm.go), [nuget.go](../../internal/config/nuget.go) (M3: `nuget.archive`, `nuget.registration`, `nuget.search`), [ui.go](../../internal/config/ui.go), [config_as_code.go](../../internal/config/config_as_code.go) | the sections of M2: `proxy.*` (inside the `>>> M2 proxy` markers of `Proxy`), `npm`, `ui` (README rendering and client setup) and `config_as_code.secrets_dir`, see [M2 keys](#m2-keys) |
| [schema.go](../../internal/config/schema.go) | `Describe`: flattens the tree into `Key`s, checks tags, derives environment names |
| [load.go](../../internal/config/load.go) | `Load`: defaults, file, environment, flags; strict matching; secret resolution; validation |
| [m1.go](../../internal/config/m1.go), [login.go](../../internal/config/login.go), [auth_identity.go](../../internal/config/auth_identity.go), [authz.go](../../internal/config/authz.go) | the sections of the M1 areas (`auth`, `authz`, `api`, `repositories`); in `auth` the login keys `auth.oidc`, `auth.login_page`, `auth.sessions`, `auth.break_glass` ([login.md](login.md#configuration)). `auth.oidc.providers` is a map of nested structs whose keys left out are filled by `AuthOIDCProvider.Defaulted`, not by `default` tags |
| [endpoints.go](../../internal/config/endpoints.go) | `server.endpoints` and `server.endpoint_rate_limits`: the endpoint entries, their defaults (`ResolveEndpoints`) and validation, see [endpoints.md](endpoints.md) |
| [rules.go](../../internal/config/rules.go), [value.go](../../internal/config/value.go), [units.go](../../internal/config/units.go) | `validate` tag rules, text and YAML value parsing, `ByteSize` |
| [secret.go](../../internal/config/secret.go), [report.go](../../internal/config/report.go) | the `Secret` type; `Report`, `Validator`, `CommandValidator`, `Command`, `Error` |
| [effective.go](../../internal/config/effective.go), [jsonschema.go](../../internal/config/jsonschema.go), [schemagen](../../internal/config/schemagen/main.go), [schema.json](../../internal/config/schema.json), [bastion.schema.json](../../internal/config/bastion.schema.json) | redacted view, JSON Schema generator and its committed outputs (the main tree's and the role bastion's) |
| [backup.go](../../internal/config/backup.go) | the section `backup`: target, database, copy, retention, lease and journal keys, see [Backup keys](#backup-keys) |
| [bastions.go](../../internal/config/bastions.go), [bastion_role.go](../../internal/config/bastion_role.go) | the main installation's section `bastions`, and the configuration tree of the role bastion (`BastionConfig`, `LoadBastion`), see [Bastion keys](#bastion-keys) |

Sections that exist in the specification but have no owner yet are not in the tree: `retention`,
`ci`, `proxy` (apart from the keys listed under [M2 keys](#m2-keys)), `support`,
`config_as_code` (apart from `secrets_dir`), `webhooks`, `mail`, `content_types`. Of `ui`, only the keys under
[M2 keys](#m2-keys) exist. Strict validation rejects a file that sets them
until their owner adds the section. The chart must render only keys the tree knows.

## Tags

| Tag | Meaning |
|---|---|
| `yaml:"name"` | required on every exported field; snake_case. The key path is the dotted chain of names |
| `default:"…"` | the default as text, parsed like an environment value: `10s`, `256MiB`, `true`, `["a"]`. A key without `default` has the zero value (no default) |
| `validate:"…"` | comma-separated rules: `required`, `min=<bound>`, `max=<bound>`, `oneof=a\|b\|c`. Bounds read in the unit of the type (`5s`, `5MiB`, `2`); for strings and collections they bound the length |
| `secret:"file"` | on a string field named `…_file`: a file-only secret, a path that is read again on every use. The loader does not open it |
| `doc:"…"` | description for the JSON Schema |

Supported types: `string`, `bool`, `int`, `int32`, `int64`, `float64`, `time.Duration`, `config.ByteSize`,
`[]string`, lists of flat structs (`server.tls.certificates`), `map[string]T`, nested structs, and `config.Secret`.
Lists and maps are one key; their environment value is JSON (a YAML flow list works too; a bare or comma-separated text is refused naming the variable, so `QUADER_JOBS_QUEUES='["index"]'` is the form of the worker pools' queue list, Q-ARCH-304):
`QUADER_SERVER_TLS_CERTIFICATES='[{"cert_file":"/tls/tls.crt","key_file":"/tls/tls.key"}]'` # example. A list
element has scalar fields with snake_case `yaml` names only (`Describe` refuses anything else), is decoded strictly
(an unknown field is an error), and appears in the JSON Schema as `items` with its properties; `validate:"required"`
on an element field marks it required there, and the section's `Validate` enforces it, because elements are not keys.

Cross-field rules go on the section as `func (s *Section) Validate(r *Report)` (runs on every load,
messages read `<section>.<key> <problem>`). A rule that applies only to some commands is
`ValidateFor(cmd Command, r *Report)`: `serve` requires the role, a Valkey address, the bucket and the key
ring; `migrate` requires none of them.

## Environment variables

`QUADER_` plus the key path, upper-cased, segments joined by `_`: `log.request.enabled` is
`QUADER_LOG_REQUEST_ENABLED`. The names are generated and matched exactly, never split. `Describe` fails
when two keys derive the same name (for example `a.b_c` and `a_b.c`) or a field has no yaml tag; both are
unit tests (R-ARCH-020).

Reserved, not keys: `QUADER_CONFIG_FILE`, `QUADER_POD_NAME`, `QUADER_POD_NAMESPACE`, `QUADER_NODE_NAME`,
`QUADER_POOL_NAME`, and `QUADER_TEST_*` (the integration environment, see
[build-and-test.md](build-and-test.md)). Any other `QUADER_` variable that is not a key stops the load and
names the closest valid one.

## Secrets

Two shapes:

- **File-only.** A string field `…_file` tagged `secret:"file"`: `database.password_file`,
  `valkey.password_file`, `secret_access_key_file` of an element of `storage.connections`, `metrics.bearer_token_file`,
  TLS private keys (`database.ssl_key_file`, `valkey.tls.key_file`, `key_file` of each `server.tls.certificates`
  entry, which the JSON Schema marks `x-quader-secret: file-only`). The consumer reads the file on every use, so a rotated Secret applies without a
  restart. The effective view shows the path, which is not a secret.
- **Value and file.** A field of type `config.Secret` expands to two keys, `<name>` and `<name>_file`.
  The value may come from the environment (`QUADER_<NAME>`); written inline into the YAML file it stops
  the load with an error that names `<name>_file` and the variable. Both set is an error. The loader reads
  the file once; the effective view shows `[REDACTED]` with the source `file:<path>`. No section uses this
  shape yet (the specification's example is `mail.password`); the mechanism is covered by unit tests with
  a synthetic tree.

## Precedence and sources

Defaults, then the file, then the environment, then flags (`--role` is `process.role`, `--log-level` is
`log.level`). The file is `--config`, else `QUADER_CONFIG_FILE`, else `/etc/quader/quader.yaml`. A file named
explicitly must exist; a missing default file is not an error, so a replica can run from defaults and
environment.

Every key has a source: `default`, `file`, `env`, `flag:<name>` or `file:<path>` (a value read from a
secret file). `quader admin config validate [--config <file>] [--format table|json]` prints every key with
its value, source and environment variable; `--format json` has the shape of
`GET /api/v1/system/config`. All problems are reported in one pass; a type error, a range error, an unknown
key (with its line and the closest key) and an unknown variable are all listed together.

## Adding a key

1. Add the field to the section struct with `yaml`, `default`, `validate` and `doc` tags. Use a nested
   struct for a group. Use `time.Duration` and `ByteSize`, never an integer with a unit in its name.
2. A secret path is a `…_file` string with `secret:"file"`.
3. A cross-field rule goes into the section's `Validate`; a command-dependent requirement into
   `ValidateFor`.
4. Run `go generate ./internal/config` (or `make generate`) and commit the changed
   [schema.json](../../internal/config/schema.json). A unit test fails when it is stale.
5. Add a test for the rule. A test that verifies a requirement carries the ID in a subtest name.
6. Update the owning spec page's YAML block and this table of sections when the key is new to the spec.

A new section is a new file next to the others and a field on `Config`. The key and the code that reads it are one change:
`CheckConfigKeysRead` ([configkeys.go](../../internal/archtest/configkeys.go)) names a key no code of `cmd/quader`, or for the Bastion's tree
of `cmd/quader-bastion`, reads.

## JSON Schema

`go generate ./internal/config` writes [schema.json](../../internal/config/schema.json) (draft 2020-12):
`additionalProperties: false` at every level, the entries of a map of structs included (`server.endpoints`, closed objects of
their fields, [ADR-674](../decisions.md#adr-674--the-configurations-json-schema-names-the-keys-of-a-maps-entries)), `required` for keys tagged `required`, `enum` for `oneof`,
`default`, `minimum`/`maximum` for numbers, and the extensions `x-quader-env` (the variable),
`x-quader-secret` (`env-only`, `file` or `file-only`), `x-quader-type` (`duration`, `bytes`) and, for a duration or a
size, `x-quader-minimum`/`x-quader-maximum` with the bound as written (no keyword bounds a text form). Durations
are strings, sizes are strings or integers. The chart may reference or copy the file to validate
`config:` values; the loader does not read it. The documentation's [configuration reference](../manual/reference/configuration.md)
is generated from it ([manual.md](manual.md#the-generated-reference)).

## Declared role bindings

`authz.role_bindings` ([authz.go](../../internal/config/authz.go), `AuthzRoleBinding`) is a list of structs: `role` and
exactly one of `group`, `user`, `service_account`, in the environment as JSON (`QUADER_AUTHZ_ROLE_BINDINGS`). `Authz.Validate`
checks what can be checked without a database (R-AUTHZ-010): a role of `SystemRoles()`, one principal, a valid name, never
`anonymous` or `authenticated`, no entry twice. Only `quader migrate` reads the list ([authorization.md](authorization.md#role-bindings-from-the-configuration)).

## CI keys

The `ci` section ([ci.go](../../internal/config/ci.go), [ci-federation.md](ci-federation.md)): `ci.signing_keys.*`, `ci.exchange.*` with `rate_limit.*`,
`ci.mappings.*`, `ci.token.*`, `ci.replay.*`, `ci.issuances.retention` and the list `ci.issuers` (R-CI-001, Q-CI-16), each with the default of the
specification. `Config.validateCI` refuses `ci.token.max_ttl` above `auth.tokens.cit.max_ttl` and names both keys (R-CI-016), `ci.mappings.max_per_project`
(the mappings of one project's tier on one issuer, default `100`, Q-CI-49) above `ci.mappings.max_per_issuer` and bad declared issuers (name, https URL, kind, a recipe or role claim on a named kind, algorithms, skew, a `max_ttl_seconds` outside `ci.token.min_ttl` to `ci.token.max_ttl`); the
schema bounds `ci.replay.retention_after_expiry` at `1m` at least (Q-CI-51); the retired key `ci.exchange.rate_limit.per_issuer_per_second` is refused in the
file and in the environment with the names of its replacements (`retiredKeys`, [load.go](../../internal/config/load.go), R-CI-021). A list element may hold
scalars, pointers to scalars (a key left out is nil and takes the default of R-CI-001) and lists of strings. Only `quader migrate` applies `ci.issuers`.

## Vulnerability keys

The `vulnerabilities` section ([vulnerabilities.go](../../internal/config/vulnerabilities.go), [vulnerabilities.md](vulnerabilities.md)): `enabled`, `enforcement` (`enforce` or `report`),
`stale_after`, `sources.osv.*` (`mode`, `base_url`, `ecosystems`, `repository`, `full_resync_threshold`, `overlap`, `max_shrink`, `timeout`, `max_archive_size`, `max_record_size`),
`sources.kev.*`, `sources.eol.*` (`mode`, `url`, `repository`: the runtimes' end-of-life data, R-VULN-056), `sources.epss.*` (`mode`, `url`, `repository`: the exploit probabilities, R-VULN-030; `off` by default), `matching.public_upstreams` (a map of format ID to hosts, replaced as a whole), `findings.resolved_retention` and
`export.max_rows`, each with the default of R-VULN-025. The maintenance tasks of `vuln.TaskDefaults` (`vuln-sync-osv`, `vuln-sync-osv-full`, `vuln-sync-kev`, `vuln-sync-eol`, `vuln-sync-epss`, `vuln-findings-retention`,
`vuln-image-scan`, `vuln-sync-trivy-db`, `vuln-sync-grype-db`, `vuln-dismissal-expiry`) are in the default of `maintenance.tasks`. `Vulnerabilities.Validate` refuses what R-VULN-025's criterion names, each time with the key: `max_shrink` outside 0 to 1, an `ecosystems` entry of no format of this
release (`vulnerabilityEcosystems`: the ecosystems of [format-capabilities.md](format-capabilities.md#vulnerabilities), spelled as OSV spells them), `mode: repository` without `repository` or with a `repository` that is not a qualified name `<projectKey>/<repoKey>`, and a source URL that is not an https URL (INV-20). A source URL is checked also while its source is off, so a typo does not wait for the day the mode changes.

## Backup keys

The `backup` section ([backup.go](../../internal/config/backup.go), [backup.md](backup.md)): `target.*` (endpoint, region, bucket, prefix, `force_path_style`, `allow_insecure_endpoint`,
`ca_file`, `storage_class`, `allow_same_bucket`, `credentials.*` (`source`, `role_arn`, `web_identity_token_file`, `sts_endpoint`, `access_key_id_file`, `secret_access_key_file`, `session_token_file`, the type `StorageS3Credentials`), `sse.*` with the default `s3`), `database.*` (`parallel`, `lock_timeout`,
`migration_wait`, `part_size`), `copy.*` (`concurrency`, `server_side`, `part_size`, `check_existing`, `bytes_per_second`), `compression_level`, `exclude.remote_caches`, `retention.*`
(`keep_last`, `keep_within`, `sweep_interval`), `expected_interval`, `verify_expected_interval`, `manual_run.*`, `lease_duration`, `heartbeat_interval`, `stall_timeout`, `finalize_timeout`, `verify_sample`, `run_history` and
`revocation_journal.*` (`enabled`, `ship_interval`, `replay_margin`), each with the default of R-BAK-011 and R-HA-054. `Backup.Validate` refuses the combinations R-BAK-011 names (the lease
against the heartbeat and the finalize timeout, `migration_wait` against `stall_timeout`, the target prefix and endpoint, the credential and SSE modes), and `Config.validateBackupCoupling`
refuses a target on the blob store's endpoint and bucket unless `allow_same_bucket` is set (R-BAK-002). The command `quader backup` loads the configuration as `CommandBackup`, which requires
`backup.target.bucket`; a configuration error exits 2. `recovery_window` (`0s`: undeclared) and `object_versioning` (`false`) state what the platform keeps (R-HA-023);
`Config.validateRecoveryWindow` refuses a window above `storage.gc.grace_period` without `object_versioning` (R-HA-024).

## Bastion keys

Two trees serve the Bastion ([bastion.md](bastion.md), Q-BAS-50).

**The main installation's keys** ([bastions.go](../../internal/config/bastions.go), the `bastions` section; `AuthTokenBST` in
[auth_identity.go](../../internal/config/auth_identity.go)): `bastions.max_registrations` (`16`, 1 to 256),
`bastions.feed.lookback` (`5m`, 30s to 1h) and `bastions.feed.max_page` (`1000`), `bastions.downloads.max_batch` (`1000`),
`bastions.downloads.max_age` (`720h`), `bastions.downloads.events_per_second` (`200`) and `events_burst` (`2000`, at least 100, holding `max_batch`
in units of `config.DownloadEventsPerUnit` (100), a window of at most 12 h), `auth.tokens.bst.default_ttl` (`8760h`) and `max_ttl` (`9480h`, `default_ttl` must not exceed it) and
`auth.tokens.max_active_per_principal.bst` (`3`). `bst` in an endpoint's `auth.token_types` stops startup naming the key
([endpoints.go](../../internal/config/endpoints.go), R-BAS-005). `bastions.declared` (`{}`; R-BAS-127) is a map keyed by the registration's name with
`description`, `egress`, `token_file` and `secret_name`; the load checks the form only (the name, at most 1,024 characters of description, at
most 32 networks, a clean absolute `token_file`, no more entries than `max_registrations`) and reads no file; `quader migrate` reads the
token file and applies the map ([migrate_bastions.go](../../internal/app/migrate_bastions.go)).

**The role's tree** ([bastion_role.go](../../internal/config/bastion_role.go)): a second root struct `BastionConfig` with the sections `server`
(listen, ops_listen, base_url, trusted_proxies, forwarded_header, max_in_flight, tls, ops_tls), `bastion` (main, answers, feed, cache,
audit, token, gui (the public catalogue of the web interface, R-BAS-109 to R-BAS-111), edge_limit, replicas, signing_key_file; the flood figures, the blocking and the slots are the handshake's configuration since
W34-E9a, R-BAS-093), `valkey` (the main section's keys with `mode: none` as the default),
`log`, `metrics` (`auth` and `bearer_token_file` alone, R-BAS-040), `tracing` (without `incoming_context` and `trusted_peers`: the role never continues a caller's trace context) and `runtime`.
`ValidateFor` asks for `bastion.signing_key_file` with every backend (R-BAS-032). It is
loaded by `config.LoadBastion`, which reuses the loader with `Options.Role` set: a key of any other section, in the file or the
environment, stops startup with a message that names the key and the role (`database.host is not a key of the role bastion`), a mapping
is walked so that the leaf is named. It is the only tree the binary `quader-bastion` loads, and nothing else loads it (`process.role` is not a key of the tree; the
product's binary has no role `bastion`). The only configuration flag is `--log-level`. `http` in `bastion.main.url` is refused naming the key; the defaults and ranges are those of R-BAS-046
(`TestR_BAS_001_TheRoleLoadsWithTheMinimalKeysAndTheSpecDefaults`, `TestR_BAS_046_TheRangesOfTheSpecificationAreEnforced`).

Keys the chart renders carry the tag `chart:"managed"` (on a field or a whole struct); `Key.ChartManaged` and the schema node
`x-quader-chart-managed: true` carry it to the chart, which refuses a value under `config` for them (R-BAS-046). The role's JSON
Schema is [bastion.schema.json](../../internal/config/bastion.schema.json), written by the same `go generate ./internal/config` as
`schema.json` (`schemagen -bastion-out`), committed and checked by `make generate-check`; the chart `quader-bastion` includes it as the
schema of its `config` value (R-HA-029's mechanism). The sections the role does not have (`health`, `metrics`) are used at their
defaults through `BastionConfig.HealthSection` and `MetricsSection`; `ServerSection` returns the server section in the form the
listeners read.

## Endpoint keys

`server.endpoints` (a map of endpoint name to entry) and `server.endpoint_rate_limits` are one key each, so their environment
value is JSON (`QUADER_SERVER_ENDPOINTS='{"customers":{"listen":":8443","base_url":"https://packages.example.com"}}'`
# example). A map of structs is decoded strictly like a list of structs, but its elements may be nested (`tls`, `auth`);
`Describe` accepts any `map[string]T`, and the JSON Schema shows the key as an object. The keys, their defaults and
the validation rules are on [endpoints.md](endpoints.md#configuration). Defaults that differ between the default and a
further endpoint are not `default` tags: `Endpoint` uses pointers and nil lists for "unset", `Server.ResolveEndpoints`
applies the defaults of the kind, and the root's `Finalize` writes them into the entries so that `quader admin config validate`
prints every key with its value.

## TLS keys of the listeners

`server.tls` (client listener) and `server.ops_tls` (ops listener), [tls.go](../../internal/config/tls.go). A listener
serves TLS when its `certificates` list is non-empty. Behaviour and rotation: [tls.md](tls.md).

```yaml
server:
  tls:
    certificates: []                    # default: plain HTTP; one or more pairs, SNI picks, the first is the default
    # certificates:                     # example
    #   - cert_file: /var/run/secrets/quader/tls/tls.crt
    #     key_file: /var/run/secrets/quader/tls/tls.key
    client_ca_file: ""                  # default: no client certificates
    client_auth: none                   # default; none | verify_if_given | require (needs client_ca_file)
    client_dns_names: []                # default: every certificate of the CAs; example [edge.example.com, "*.edge.example.com"]; at most 20
    client_crl_file: ""                 # default: no revocation list is read; example /var/run/secrets/quader/tls-client-crl/ca.crl
    min_version: "1.2"                  # default; "1.2" | "1.3"
    reload_interval: 10s                # default; at least 1s
  ops_tls:
    inherit: true                       # default: server.tls's certificates, min_version, reload_interval; no client certificates
    certificates: []                    # default; with inherit false: the ops listener's own pairs
    client_ca_file: ""                  # default
    client_auth: none                   # default
    client_dns_names: []                # default
    client_crl_file: ""                 # default
    min_version: "1.2"                  # default
    reload_interval: 10s                # default
```

Rules (`Server.Validate`): every entry names both files, no `cert_file` twice; `client_auth` other than `none` needs
`client_ca_file`, and `client_ca_file` with `client_auth: none` is refused (it would look like mutual TLS and be none);
`client_dns_names` and `client_crl_file` need `client_ca_file`, and every pattern is one of
[hostpattern](../../internal/hostpattern/hostpattern.go); client certificates need certificates on the listener; with `inherit: true` every other `ops_tls` key must keep its
default (it would be ignored); with `inherit: false` and no certificates the ops listener would be plain HTTP beside a
TLS client listener, which is refused. `database.ssl_cert_file` and `database.ssl_key_file` are set together.

## Memory and load protection keys

No key of its own: the memory guard of step 4 (R-ARCH-005, [architecture.md](architecture.md#stage-4-and-the-memory-guard)) is
sized from keys that exist for other reasons, on a worker too, where it holds the jobs. With the chart, `runtime.memory_limit_bytes` comes from `limits.memory`.

```yaml
runtime:
  memory_limit_ratio: 0.85            # default; the Go memory limit is this × memory_limit_bytes, unless GOMEMLIMIT is set
  memory_limit_bytes: 0               # default: none known, no Go limit and no memory guard
server:
  max_in_flight: 4096                 # default; per endpoint, asked before the memory slots
storage:
  download:
    buffer_size: 256KiB               # default; with hold_back, the buffer one download holds
    hold_back: 64KiB                  # default
  object_store:
    http:
      receive_window: 256KiB          # default; 16KiB to 1GiB; the HTTP/2 window per object, Go's default is 4 MiB
```

Memory slots = ⌊(0.8 × Go limit − the bytes the caches hold now) ÷ (class of max(`buffer_size`, 2 × `hold_back`, 4 KiB) + `receive_window` + 128 KiB)⌋,
at least 1 ([Q-ARCH-328](../spec/architecture.md#q-arch-328--admission-charges-the-bytes-a-request-holds-and-the-caches-hold-now-not-a-worst-case-per-request-and-the-caches-budgets)).
A request is charged that much at admission, and a download that knows its size settles to its buffer class, `min(size, receive_window)`
and 128 KiB. The caches count by what they hold, not by their budgets (`cache.rendition_bytes` + `cache.reading_bytes` + `proxy.metadata_cache_bytes` +
`proxy.merged_metadata_cache_bytes` + `proxy.query_cache_bytes`, 776 MiB by default, and 288 MiB of caches without a setting, [Q-ARCH-243](../spec/architecture.md#q-arch-243--the-memory-slots-leave-the-caches-byte-budgets-aside)):
empty caches 1,114 slots for 1 GiB, 278 for 256 MiB and 2,228 for 2 GiB; with the default caches full 525 for 2 GiB, the floor the chart
checks, and one for a 1 GiB container, which the chart refuses. The 80 % and 70 % of the heap gate are constants
([Q-ARCH-240](../spec/architecture.md#q-arch-240--a-replica-admits-what-its-memory-holds-memory-slots-and-a-heap-gate-in-step-4)).

`cache.rendition_bytes` counts the memory of a document and its key, and one document may take an eighth of it
([Q-ARCH-1360](../spec/architecture.md#q-arch-1360--the-rendition-cache-renders-a-key-once-while-in-flight-and-keeps-its-bound-of-an-eighth)):
raise it where large lists are downloaded often, by callers who read only some of their packages above all, whose lists are documents of
their own. A value above 0 that is too small for one entry, under about a kilobyte, keeps nothing: write 0 to turn the cache off.

## Remote curation keys

The installation's keys of the curation of a remote repository ([remote_curation.go](../../internal/config/remote_curation.go),
fields `Delivery`, `Catalogue` and `Downloads` of `Proxy`; [remote-curation.md](../spec/remote-curation.md) R-CUR-020), the queue
`downloads` (`jobs.workers.downloads`, [jobs.go](../../internal/config/jobs.go)) and the two tasks' schedules (the default map of
[maintenance.go](../../internal/config/maintenance.go)). They are read by the packages of [remote-curation.md](remote-curation.md):
`proxy.downloads`, `jobs.workers.downloads` and the schedule of `remote-downloads-dispatch` by the download queue
([wire_remote_downloads.go](../../internal/app/wire_remote_downloads.go)), `proxy.delivery.open_requests_per_person`,
`examine_versions_per_request` and `request_retention` and the schedule of `remote-examination-cleanup` by the requests and the
retention ([wire_delivery_requests.go](../../internal/app/wire_delivery_requests.go)), the rest by the packages still to come. A repository's own switches (`remote.delivery.mode`, `examineOnRequest`,
`examinedRetentionDays`) are members of its document, not keys of this file. The unit tests are in
[remote_curation_test.go](../../internal/config/remote_curation_test.go). The block below also shows `proxy.upstream_downloads`, the
key of the overview of downloads from upstreams ([outbound.go](../../internal/config/outbound.go), read by
[wire_upstream_downloads.go](../../internal/app/wire_upstream_downloads.go) and the API; [upstream-downloads.md](upstream-downloads.md)).

```yaml
proxy:
  delivery:
    max_rules: 50000                       # default; 100 to 1000000, rules per repository, at most 100 of them sections (R-CUR-006)
    open_requests_per_person: 20           # default; 1 to 1000, per repository (R-CUR-015)
    examine_versions_per_request: 1        # default; 1 to 100 (R-CUR-015)
    request_retention: 720h                # default; at least 1h (R-CUR-015)
    max_client_entries: 10000              # default; 1 to 1000000, entries without an asker per repository (R-CUR-015)
  catalogue:
    requests_per_minute: 120               # default; 1 to 100000, per repository across replicas (R-CUR-008)
    requests_per_minute_per_person: 30     # default; 1 to 100000
    cache_bytes: 32MiB                     # default; per replica, as much again for kept documents (Q-CUR-296), 0 turns both off
    cache_ttl: 300s                        # default; 0s to 1h, also when a kept document is checked again
    max_document_bytes: 64MiB              # default; at least 1KiB
    timeout: 20s                           # default; 1s to 5m
  downloads:
    per_repository: 4                      # default; 1 to 64, running rows per repository (R-CUR-011)
    max_waiting_per_repository: 10000      # default; 1 to 1000000
    max_versions_per_bulk: 10000           # default; 1 to 1000000 (R-CUR-010)
    max_bytes_per_bulk: 100GiB             # default; at least 1MiB
    max_attempts: 5                        # default; 1 to 20
    done_retention: 168h                   # default; at least 1h
    failed_retention: 720h                 # default; at least 1h
    client_failures_per_repository: 1000   # default; 1 to 100000 (Q-CUR-19)
    max_syncs_per_repository: 100          # default; 1 to 10000, downloads kept in sync per repository (R-CUR-027)
  upstream_downloads:
    publish_interval: 2s                   # default; 1s to 30s, how often a replica writes its running downloads (R-OPS-050, Q-OPS-424)
jobs:
  workers:
    downloads: 4                           # default; the job remote-download (R-CUR-011); a maximum, as mirror, index and contents: an
                                           # administrator chooses 1 to it at run time (R-ARCH-016); the chart sets the four from worker.slots
maintenance:
  tasks:
    remote-downloads-dispatch: {enabled: true, schedule: "* * * * *"}   # default (R-CUR-011)
    remote-examination-cleanup: {enabled: true, schedule: "0 4 * * *"}  # default (R-CUR-016)
```

## M2 keys

The keys of the remote engine (`proxy.*` beside `proxy.outbound`), the virtual engine, the npm format and, from M3, the NuGet format
([nuget.go](../../internal/config/nuget.go), `Config.validateNuGetCoupling`; the symbol and vulnerability keys arrive with R-NUGET-021 and R-NUGET-023). The per-repository
settings of a remote repository (timeouts, cache periods, `limits.*`) are in the repository document
([repositories.md](repositories.md)); the keys here are the system-wide values and bounds. Ranges are enforced by the
`validate` tags; the rules across keys are in `Proxy.Validate` and in `Config.validateNPMCoupling`.

```yaml
proxy:
  lock_poll_interval_ms: 1000        # default; 50 to 60000, below fetch_wait_timeout_seconds (R-REPO-026)
  fetch_wait_timeout_seconds: 120    # default; 1 to 3600 (R-REPO-026)
  negative_l1_entries: 100000        # default; 1 to 10000000, per replica (R-REPO-028)
  max_redirects: 5                   # default; 0 to 20 (R-REPO-039)
  max_artifact_bytes: 10GiB          # default; at least 1KiB (R-REPO-040)
  max_metadata_bytes: 256MiB         # default; at least 1KiB; a repository only lowers it (R-REPO-040)
  max_concurrent_fetches: 256        # default; 1 to 100000, per replica (R-REPO-040)
  max_caller_fetch_percent: 75       # default; 1 to 100, one caller's part of a repository's fetches and of the replica's (R-REPO-040)
  queue_timeout_seconds: 10          # default; 0 to 600, 0 refuses at once (R-REPO-040)
  global_offline: false              # default (R-REPO-031)
  blocked_content_types:             # default; lower-case type/subtype, no parameters (R-REPO-042)
    - text/html
    - application/xhtml+xml
  metadata_cache_bytes: 128MiB       # default; 0 turns the cache off, per replica: served metadata documents by blob digest (R-REPO-025)
  merged_metadata_cache_bytes: 256MiB  # default; 0 turns the cache off, per replica (R-REPO-020)
  query_cache_bytes: 8MiB            # default; 0 turns the cache off, per replica: answers of pass-through queries, e.g. a forwarded search (R-ARCH-013 step 6, Q-ARCH-270)
  claims:
    remote_refusal: true             # default (R-REPO-023)
  staged_fills:
    max_bytes: 1TiB                  # default; at least 1MiB, per replica: the bytes of the fills staged in the object store at once, of an unknown length what has arrived (R-STOR-118)
    max_caller_percent: 25           # default; 1 to 100, of max_bytes for the fills one caller leads
    read_window: 256MiB              # default; 0 for none, else at least 1MiB: the newest bytes of a client's staged fill kept in the spool for its readers
    stage_max_age: 20h               # default; at least 1m, below storage.orphans.multipart_max_age: how long a cut fill can be continued, from its first byte
npm:
  publish:
    max_tarball_size: 256MiB         # default; at least 1KiB and at most storage.upload.max_size (R-NPM-007)
    max_unpacked_size: 2GiB          # default; at least 1KiB; a tarball with a file of 8 GiB or more is refused whatever the value (Q-ARCH-48930)
    max_tar_entries: 100000          # default; 1 to 10000000
    manifest_consistency: reject     # default; reject | warn
    retry_window: 10m                # default; 0s to 24h, 0s turns the acknowledged retry off
  abbreviated_time: true             # default (R-NPM-011)
  document_max_age: 0s               # default; 0s to 24h (R-NPM-013)
nuget:
  archive:
    max_nuspec_bytes: 1MiB           # default; 1KiB to 1MiB, the limit of R-ARCH-028 can only be tightened (Q-NUGET-25)
    max_entries: 65535               # default; 1 to 1000000, what the central directory of a package may declare (Q-NUGET-23)
    max_uncompressed_bytes: 4GiB     # default; 1MiB to 1TiB, the sum of the declared sizes
    max_compression_ratio: 100       # default; 1 to 100, of an entry read into memory
  registration:
    page_size: 64                    # default; 1 to 1000, versions per registration page (R-NUGET-009)
    inline_below: 128                # default; 1 to 100000, a package with fewer visible versions has its pages inlined
  search:
    default_take: 20                 # default; 1 to 1000, at most max_take (R-NUGET-010)
    max_take: 1000                   # default; 1 to 10000
    max_skip: 3000                   # default; 0 to 1000000, a larger skip answers 400
    virtual_merge_window: 1000       # default; 1 to 10000, results per member a virtual repository merges (R-NUGET-018, Q-NUGET-58)
    remote_result_ttl: 60s           # default; 0s to 1h, how long a forwarded search answer is kept (R-NUGET-016, Q-NUGET-16)
oci:
  token_lifetime: 300s           # default; 60s to 3600s, the lifetime of a registry token (R-OCI-005)
  unreferenced_blob_grace: 24h     # default; at least 1m and above storage.uploads.session_max_age, the age before the sweep removes an unreferenced blob of an image or an Ollama model (R-OCI-019, R-OLL-020)
  untagged_manifest_retention: 0s  # default: declares nothing, the administrator's setting applies (90 days until changed); a declared value is whole days, 24h to 87600h, and read-only in the UI and the API (R-OCI-018)
deb:
  index_delay: 2s                  # default; 1s to 60s, the wait after the first change of a suite before its build starts (R-DEB-010)
  virtual_index_interval: 60s      # default; 10s to 1h, the least time between two builds of a virtual repository that a local member's publication triggers (R-DEB-026)
  by_hash_keep: 1h                 # default; 10m to 168h, how long the files of a superseded index generation stay served by hash (R-DEB-012)
  index_wait_max: 30s              # default; 1s to 120s, the longest wait of an index state read with waitFor, at most nine tenths of api.handler_timeout (R-DEB-014)
apk:
  index_delay: 2s                  # default; 1s to 60s, the wait after the first change of an architecture directory before its build starts (R-APK-009)
  index_wait_max: 30s              # default; 1s to 120s, the longest wait of an index state read with waitFor, at most nine tenths of api.handler_timeout (R-APK-009)
rpm:
  index_delay: 2s                  # default; 1s to 60s, the wait after the first change of a metadata root before its build starts (R-RPM-012)
  metadata_keep: 1h                # default; 10m to 168h, how long a superseded generation's files and a retired root's stay served (R-RPM-012)
  index_wait_max: 30s              # default; 1s to 120s, the longest wait of an index state read with waitFor, at most nine tenths of api.handler_timeout (R-RPM-012)
ansible:
  max_archive_bytes: 1GiB          # default; 1MiB to 16GiB, the largest collection archive a publish or an upload through /files/ accepts (R-ANS-008, R-ANS-031)
  role_archive_max_bytes: 256MiB   # default; 1MiB to 4GiB, the largest role archive a remote fetches and keeps (R-ANS-020)
  import_task_keep: 720h           # default; 24h to 8760h, how long an import task stays readable (R-ANS-009)
conda:
  virtual_index_interval: 60s      # default; 10s to 1h, the least time between two builds of a subdir's classic index of a virtual Conda repository or a remote with delivery rules (R-CONDA-018)
rubygems:
  virtual_index_interval: 60s      # default; 10s to 1h, the least time between the last build of the index of a virtual RubyGems repository or a remote with delivery rules and one a read asks for, and the most a push waits after a build that took long; a change of settings builds at once (R-GEMS-020)
ui:
  readme:
    max_source_bytes: 512KiB         # default; 1KiB to 16MiB, a longer README is cut and flagged (R-UI-008)
    external_image_origins: []       # default; exact https origins whose README images are shown, the img-src of the UI's CSP; an origin of this installation is refused
    # external_image_origins: ["https://img.shields.io"]   # example
  client_setup:
    token_env_var: QUADER_TOKEN       # default; the variable the credentials=env snippets read the token from (R-API-030)
    token_ttl: 720h                  # default; the lifetime the setup dialog asks for, at most auth.tokens.pat.max_ttl
config_as_code:
  secrets_dir: /etc/quader/cac-secrets  # default; a secretRef {"file": "<domain>/<name>"} reads <domain>/<name> below it (R-REPO-033, Q-REPO-493)
```

The three keys that carry a unit in their name (`lock_poll_interval_ms`, `fetch_wait_timeout_seconds`,
`queue_timeout_seconds`) are integers because the specification names them so (Q-REPO-85); code reads them through
`Proxy.LockPollInterval()`, `Proxy.FetchWaitTimeout()` and `Proxy.QueueTimeout()`. Every other duration is a
`time.Duration`, every size a `ByteSize` (a plain integer is bytes). Not in the tree yet, because their requirements are
P1 or later: `npm.trusted_publishing`. The `npm.audit` forwarding is built, as a setting of each remote repository (the `npm` member
of the repository document, [settings.go](../../internal/formats/npm/settings.go)), not a key of this file. `proxy.global_offline` is the configuration side of
R-REPO-031; the runtime switch beside it is the row `proxy_offline_switch` ([internal/proxy/offline](../../internal/proxy/offline/offline.go)),
and the key wins: while it is true the switch cannot be turned off (`409 offline_by_configuration`).
`config_as_code` has only `secrets_dir` so far: the secret references of remote repositories need it, and the keys of the
document mechanism (`files`, `mode`, `lock_managed_objects`, R-OPS-029, P1) arrive with it.
The unit tests are in [m2_test.go](../../internal/config/m2_test.go).

## Notes beside the key reference

Every key with its type, default and description is on the generated [Configuration keys](../manual/reference/configuration.md).
What a key's description does not say:

### The backup section

The section of [internal/config/backup.go](../../internal/config/backup.go) ([R-BAK-011](../spec/backup-and-restore.md#r-bak-011--configuration)).
Of this section the replicas use `expected_interval`, `verify_expected_interval`, `manual_run`, `revocation_journal`, `recovery_window` and `object_versioning`;
the target is used by the backup and restore pods alone, and its credential files exist only there.

The chart sets `backup.manual_run`, `backup.source`, `backup.target.ca_file` and `access_key_id_file`, `secret_access_key_file` and
`session_token_file` of `backup.target.credentials`; setting them under `config` fails the render. `backup.encryption.recipients_file`
(R-BAK-027) and `backup.signing.key_file` (R-BAK-033) are read by `create` alone: the chart sets them as variables of the backup pod, from
`backup.encryption` and `backup.signing.existingSecret`. `backup.signing.trusted_keys` is read by every backup command and set under
`config` ([backup.md](backup.md#the-signature-of-a-backup)).

### Keys without a default

These keys are required by the command that uses them, and have no default in the struct tags:
`process.role` (by `serve`), `database.host`, `database.name`, `valkey.sentinel.addresses` and `primary_name` (in sentinel mode),
`valkey.address` (in standalone mode), `storage.connections` with a `bucket` or `bucket_file` in every element (to serve), `secrets.encryption_key_files` and `active_key_id` (to
serve and to restore), `backup.target.bucket` (by every `quader backup` command). The chart sets the secret-file paths and `storage.spool.dir` of the pods; those keys must not be set under `config`
(the comment of [values.yaml](../../deploy/helm/quader/values.yaml) says so, R-HA-029).

### The vulnerabilities section

Security notes:

- `enforcement: report` turns every block off for the whole installation, malicious versions included; the would-be refusals are
  counted in `quader_vuln_downloads_blocked_total{mode="report"}` and recorded as `vulnerability.download_blocked` with
  `enforced: false`. It is the switch for an emergency and for measuring a policy before enforcing it.
- `enabled: false` also drops the default of the npm audit to the mode of a repository without the scanning: a remote or virtual
  npm repository that does not set `npm.audit.mode` then forwards the audited names to its upstream.
- `sources.*.mode: repository`: whoever holds `deploy` on the named repository decides the advisory data of the installation
  (what is reported, and which malicious versions are blocked). Every import is audited with its digest and `deployedBy`.
- `base_url`, `url`: `https` only, also for a source whose mode is not `online` when the URL is set; the refusal names the key. The
  requests go through the outbound client with the purpose `vuln_source`, under `proxy.outbound.address_policy`.
- `matching.public_upstreams`: a remote whose upstream host is listed gets public advisories with `matchPublicAdvisories: auto`.
  Listing the host of a private feed applies public advisories, and the malicious block, to its packages.
- `epss`: the operator who switches it on decides whether the data's terms permit the installation's use. FIRST publishes the EPSS
  scores without a stated licence, its site reads "All Rights Reserved", and it asks for attribution in products that use the
  scores; Quader makes no statement about what that permits ([Q-VULN-21](../spec/vulnerability-scanning.md#q-vuln-21--epss-is-an-operator-option-whose-terms-the-operator-decides)).
  The UI and the API show that attribution wherever a score shows (Q-VULN-373); switching it off removes the stored scores at the next
  run of `vuln-sync-epss`.
- `images.database.repository`: the repository decides what every image is compared with. With `upstream/scanner-trivy`, its address and
  account on **Upstream registries** decide it; with a local repository of your own, whoever may push to it does
  ([H-813](../security/image-scanning.md#h-813--the-integrity-of-the-database-is-that-of-its-repository)). Nothing falls back to the
  public registry.
- `images.database.dir`: the loader writes there and the scanner mounts it read-only, so an analyser that an image took over cannot change
  what judges the next image; the analyser's own detection of a taken-over scanner process is
  [H-1181](../security/image-scanning.md#h-1181--a-scanner-pod-whose-own-process-is-taken-over-answers-every-detection-it-serves).

### The malware section

The keys come from the struct tags of [internal/config/malware.go](../../internal/config/malware.go) (R-MAL-027). No key is required outside a
malware scanner: a worker without `scanner.url` keeps the job idle and reports it (Q-MAL-60). The member `malware` is part of the repository
document, not of `quader.yaml`
([malware.md](malware.md)).

Whatever the source, every set is kept in `upstream/clamav`: the set in use and the one before it with their files, older versions as
metadata without files for the rescan cycle (R-MAL-034). A container from the updater is stored only after its archive's MD5 and
its header's signature verified against ClamAV's public key (R-MAL-033).

When a verdict is made again is no configuration key but a setting of the installation, in the database (R-MAL-037): the rows of
`malware_settings` that the settings' API changes, with these defaults *(the defaults of migration 00150)*:

| Setting | Default | What it means |
|---|---|---|
| `rescan_cycle` | 30 days | a verdict nobody downloads is checked again once the signatures in use are this much newer than its check (1 to 365 days) |
| `rescan_shortest` | 1 day | the most downloaded content is checked again at the earliest once the signatures are this much newer (1 hour to the cycle) |
| `rescan_demand_step` | 6 days | each doubling of the downloads since a check brings the next one forward by this much (0 to the cycle; 0 switches demand off) |
| `rescan_overdue_after` | 7 days | a check due for longer counts as overdue (1 hour to 365 days) |
| `rescan_recent_within` | 7 days | whatever was downloaded within it is checked again at every new set of signatures (0 to 365 days; 0 switches it off, Q-MAL-9) |

### The signatures section

The keys come from the struct tags of [internal/config/signatures.go](../../internal/config/signatures.go) (R-SIG-040, the bounds R-SIG-013 and
[Q-SIG-45](../spec/signatures.md#q-sig-45--the-bounds-and-their-defaults)). The loader refuses, naming the key, a `max_object_size` above 1 MiB, a
`concurrency` of 0 and a `trust_root.url` that is not an `https://` URL with a host. `anchors` is a map keyed by the anchor's key, so a key cannot appear
twice; in the environment it is one JSON object (`QUADER_SIGNATURES_ANCHORS`). The loader checks the shape of each entry (the key, the title, the kind
with exactly its block, the material from exactly one place, an absolute file path, the subject attributes, an RFC 3339 `expires`); `quader migrate`
reads the files and checks the material itself with the rules of [R-SIG-015](../spec/signatures.md#r-sig-015--the-four-kinds-of-anchor-and-the-checks-on-save),
and stops with the anchor's key and the reason. In the chart, `signatures.anchors` renders the map (see [Helm values](../manual/reference/helm-values.md)); the chart refuses
`config.signatures.anchors`.

Security: an anchor decides whose signatures read **Verified · internal** in every repository, so whoever can change the values (or the
ConfigMap a `*From.configMapKeyRef` names) chooses whom the installation trusts. The material is public; a private key in any field stops
`quader migrate` (`secret_material`, R-SIG-015). With `trust_root.refresh: false` the public Sigstore root is the release's snapshot and ages with
it ([H-1170](../security/artifact-signatures.md#h-1170--without-internet-the-public-sigstore-root-is-the-releases-snapshot)).

### The signing section

The keys come from the struct tags of [internal/config/signing.go](../../internal/config/signing.go) (R-SIG-058). Quader signs with one identity
per installation, a key (ECDSA P-256 or P-384; npm signs with P-256 alone) with a code-signing
certificate of your CA (R-SIG-045). It comes from the files of the Helm
values (`identity.*`, which the chart sets from `signing.identity` and mounts into the worker pods alone, see [Helm values](../manual/reference/helm-values.md)) or from
the admin area, where an administrator creates a key and uploads the certificate the CA issued for its request (R-SIG-047). The loader refuses,
naming the key, `cert_file` without `key_file` or the reverse, `ca_file` without them, a path that is not clean and absolute, and a value out of
its range. Only the roles `worker` and `all` read the three files; the private key stays in the worker's memory and is never stored. Without
an identity Quader signs nothing. With one, the job `signing` signs every version of a local npm repository right after its publish (and,
by its discovery, what was published before), and the local keys endpoint `-/npm/v1/keys` lists the identity's key, so that `npm audit
signatures` verifies the packages of local and virtual repositories (R-SIG-050). It also signs a receipt attestation of every artifact a
repository receives (R-SIG-051 to R-SIG-054): once its checks have their first verdicts or after `attestations.wait_for_checks`, again when the
malware verdict or the identity changes.

Security: while `identity.cert_file` is set, the files are the installation's identity and uploads answer `409 signing_identity_managed`
(Helm wins). An uploaded key is sealed by the key ring in PostgreSQL and travels with every backup
([H-1188](../security/artifact-signatures.md#h-1188--an-uploaded-identity-can-be-opened-by-every-role-that-holds-the-key-ring-and-the-database));
the key of the files is in its Secret and in no backup. Whoever holds the key can make clients believe anything was received here
([H-1187](../security/artifact-signatures.md#h-1187--a-holder-of-the-signing-key-can-make-clients-believe-anything-was-received-here)); retire
an identity whose key is believed taken (`POST /api/v1/signing/identities/{id}/retire`, [runbook](../manual/operate/runbook.md)).
