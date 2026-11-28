# Configuration

This page explains where Quader reads its configuration from, how configuration keys map to environment variables and Helm values, how the configuration is validated at start-up, which changes need a restart and which apply while Quader runs, and which settings you change in the UI instead of the file. It closes with the important keys of each area and their defaults.

## Where configuration comes from

Quader reads one YAML file, `quader.yaml`, and then the environment. Every key has a built-in default unless it says otherwise, so a file only needs the keys you change.

| Source | Precedence | Notes |
|---|---|---|
| Built-in defaults | lowest | The defaults below and in the full reference |
| The configuration file | overrides the defaults | `--config <file>`, else the variable `QUADER_CONFIG_FILE`, else `/etc/quader/quader.yaml`. A file you name must exist; a missing default file is not an error. |
| Environment variables | override the file | `QUADER_<KEY PATH>`, see below |
| Command-line flags | highest | `--role` sets `process.role`, `--log-level` sets `log.level` |

On the screens, **Helm configuration** means the values of the chart `quader`; a key under `config` is a key of Quader's configuration file.

With the Helm chart, the `config` value is rendered into the ConfigMap `<fullname>-config` and mounted at `/etc/quader/quader.yaml` in every pod and in the migration Job. Environment overrides go into `extraEnv` (or `web.extraEnv`, `worker.extraEnv`, `migrations.extraEnv`). The chart manages some keys itself and fails the render when you set them inside `config`: the file paths of every mounted Secret, `storage.spool.dir`, the encryption key list, `server.tls` and `server.ops_tls` while `tls.enabled` is on (from the `tls` values) and `server.endpoints` (from the `endpoints` values). It also sets a few variables from the pod, such as the memory limit (`QUADER_RUNTIME_MEMORY_LIMIT_BYTES`) and the termination grace period.

Some settings are not configuration at all but data in PostgreSQL, changed through the UI or the management API: repositories, users, groups, service accounts, tokens, permission policies and role bindings, the exposure rules of endpoints, and the runtime authentication settings described [below](configuration.md#settings-in-the-ui-versus-the-configuration-file).

## Environment variables

The variable of a key is `QUADER_` followed by the key path in upper case, with dots replaced by underscores.

| Key | Variable |
|---|---|
| `log.level` | `QUADER_LOG_LEVEL` |
| `database.ssl_mode` | `QUADER_DATABASE_SSL_MODE` |
| `auth.break_glass.password_file` | `QUADER_AUTH_BREAK_GLASS_PASSWORD_FILE` |
| `server.trusted_proxies` (a list) | `QUADER_SERVER_TRUSTED_PROXIES='["10.244.3.17"]'` |
| `log.levels` (a map) | `QUADER_LOG_LEVELS='{"proxy":"debug"}'` |

A list or a map is one key, and its variable takes a JSON value. A `QUADER_` variable that is not a key stops the start with an error that suggests the closest valid variable. A few names are reserved and are not keys: `QUADER_CONFIG_FILE`, `QUADER_POD_NAME`, `QUADER_POD_NAMESPACE`, `QUADER_NODE_NAME` and `QUADER_POOL_NAME`, which the chart sets.

Keys that hold a secret end in `_file` and take a file path only, never the secret itself. Quader reads the file where the key says, usually again on every use. With the chart you never set these paths: you name an existing Secret under `secrets` and the chart mounts it and fills in the path.

## Validation at start-up

Every command (`serve`, `migrate`, `admin`) validates the file and the environment before it does anything else, and reports every problem in one pass: an unknown key (with its line and the closest valid key), an unknown `QUADER_` variable, a value of the wrong type or outside its range, and rules across keys, such as a TLS client certificate without its key. `serve` additionally requires a role, the Valkey addresses, the bucket and the encryption keys. A replica with an invalid configuration does not start. Under `maintenance.tasks` a name that is no task of the version (a misspelt `gc_full` for `gc-full`) also stops the start, with the key and the list of tasks there are: the task you meant would otherwise run on its default schedule.

Check a configuration without starting anything:

```shell
quader admin config validate --config quader.yaml                    # table: key, value, source, variable
quader admin config validate --config quader.yaml --format json      # the same as JSON
```

The output shows every key with its effective value and its source (`default`, `file`, `env`, `flag:<name>` or `file:<path>`); secrets are redacted. One rule is checked only where the sign-in is built and therefore not by this command: `server.base_url` must suit the configured OIDC providers.

With the chart, `values.schema.json` checks the chart's own values during `helm install` and `helm upgrade`, but the `config` subtree is checked by Quader itself. With the default `migrations.mode: hook`, the migration Job loads the same file first, so a misspelled key in `config` stops `helm install` or `helm upgrade` at the Job, before any Deployment changes. Read the Job's log to find the key.

## What needs a restart and what applies live

Quader reads the configuration file and the environment once, at start. A change to either needs new pods; the chart rolls the pods by itself when the rendered `quader.yaml` or the list of encryption key names changes. Files that hold credentials and certificates are read again while Quader runs, so rotating a Secret needs no restart.

| What changes | When it takes effect |
|---|---|
| Any key in `quader.yaml` or in the environment | At the next start of the process; the chart rolls the pods |
| The encryption keys (`secrets.encryption_key_files`, `secrets.active_key_id`) | At the next start; the keys are read once. Adding or removing a key name in `secrets.encryption.keys` rolls the pods |
| Listener certificates (`server.tls`, `server.ops_tls`, endpoint certificates) | Live: polled every `reload_interval` (10 s by default) once the kubelet has updated the mounted Secret |
| PostgreSQL credentials and TLS files | Live: read again for every new connection |
| Valkey and Sentinel credentials, Valkey TLS files | Live: credentials on every connection attempt, TLS files on every handshake; connections are renewed every `valkey.max_conn_lifetime` (30 min) |
| Object-store credential files (`credentials_source: static` of a connection) | Live: read again at most once per second |
| Object-store CA (`ca_file` of a connection) and outbound CA files (`proxy.outbound.tls.ca_files`) | Live: used for the next connection |
| OIDC client secret file | Live: read again when the file changes |
| Break-glass password file | Live: checked every `auth.break_glass.check_interval` (10 s); a rotation refuses the local sign-in for `auth.break_glass.rotation_hold` (2 min) and ends the break-glass sessions |
| Metrics bearer token file (`metrics.bearer_token_file`) | Live: read on each scrape |
| Tracing CA file (`tracing.ca_file`) | At the next start; read once |
| Settings changed in **Admin area › Settings › Authentication** | Live on every replica within `auth.revocation_bound` (2 s) |

## Settings in the UI versus the configuration file

**Admin area › Settings › General** opens **General settings**, whose section **Visibility**, open when the page opens, holds the **Default project visibility** of new projects and repositories (**Private** after installation; **Public** is available only while `endpoints.default.auth.anonymous` is `true`), the **Restricted visibility levels** that only an administrator may choose (none after installation, see [Permissions](../administer/permissions.md#restrict-who-opens-content)) and lists what is public now, and **Authentication settings**. **Admin area › Settings › Authentication** holds the runtime settings, which are stored in PostgreSQL, apply to every replica and survive restarts and upgrades:

| Setting in the UI | What it does | Bounded by the file key |
|---|---|---|
| **New users are external** | The external flag every user created later starts with; existing users keep theirs. Off after installation. | none |
| **Token lifetimes** › **Personal tokens**: **Default lifetime (days)**, **Maximum lifetime (days)** | The lifetime a new personal token gets when none is asked for, and the longest one allowed | `auth.tokens.pat.default_ttl`, `auth.tokens.pat.max_ttl` |
| **Token lifetimes** › **Service account tokens**: the same two values | As above, for service-account tokens | `auth.tokens.sat.default_ttl`, `auth.tokens.sat.max_ttl` |
| **Expiry notice** | How many days before expiry a token produces its expiry event | `auth.tokens.expiry_notice` |

The file values are ceilings. Until you save a value in the UI, the file value applies. A value above its ceiling is refused, and if you lower a ceiling in the file later, the lower value wins. Saving needs the `settings:write` capability and a recent sign-in, and writes an audit event. The **Status (read only)** part of the page shows **Identity providers**, the **Break-glass account**, **Sessions** and **Clients**; these come from the configuration file and change only with it.

Endpoints are split the same way: an endpoint's listener, hosts, certificates and accepted credentials are configuration (the chart's `endpoints` values), while its exposure rules are data you manage in the UI. See [Endpoints and exposure rules](endpoints.md).

## Important keys by area

The tables below list the keys an installation most often sets. Every key with its default, including the Helm values, is in the [full reference](https://github.com/guided-traffic/quader/blob/main/README.md#-full-reference). Durations take units such as `500ms`, `30s`, `1h`; sizes take `KiB`, `MiB`, `GiB` or a plain number of bytes.

<details>
<summary>Server, base URL and client address</summary>

| Key | Default | Meaning |
|---|---|---|
| `server.base_url` | empty | The HTTPS origin users and clients reach, such as `https://quader.example.com`. Empty is for development only and logs a warning every hour; the chart requires it. |
| `server.additional_base_urls` | `[]` | Further origins a trusted proxy may select through the forwarded host and scheme |
| `server.trusted_proxies` | `[]` | Addresses or CIDRs of the edge that sets the forwarding header. Without them, the TCP peer is the client. A `/0` prefix is refused. |
| `server.forwarded_header` | `x-forwarded-for` | The one header family the edge rewrites: `x-forwarded-for` or `forwarded`. The other is never read. |
| `server.listen`, `server.ops_listen` | `:8080`, `:8081` | The client and ops listeners |
| `server.max_in_flight` | `4096` | Concurrent requests per replica; beyond it, and beyond what the memory limit admits, a request gets `503` |
| `server.replica_header` | `authenticated` | When responses carry `X-Quader-Replica`: `authenticated`, `always` or `never` |
| `health.shutdown_drain_delay` | `5s` | How long a stopping `api` or `packages` replica keeps serving; must exceed the time your ingress controller needs to drop an endpoint |

</details>

<details>
<summary>Database</summary>

| Key | Default | Meaning |
|---|---|---|
| `database.host` | none, required | Host name of the PostgreSQL primary or its pooler; a comma-separated list is allowed |
| `database.port` | `5432` | Port |
| `database.name` | none, required | Database name |
| `database.schema` | `quader` | Schema Quader creates and uses |
| `database.session_host` | empty (`host`) | A direct host for the connections that hold session locks (the migration and the job leases), when `host` is a pooler |
| `database.pooler.mode` | `none` | `none`, `session` or `transaction`: the kind of pooler `host` points at |
| `database.pool.health_check_period` | `30s` | How often idle connections past `max_conn_lifetime` are closed; it adds to the time a connection needs to leave a draining pooler instance |
| `database.ssl_mode` | `verify-full` | `verify-full`, `verify-ca`, `require`; `disable`, `allow` and `prefer` also need `allow_insecure: true` |
| `database.ssl_root_cert_file` | empty (system roots) | CA of the server; the chart sets it from `secrets.databaseCA` |
| `database.pool.max_conns` | `20` | Connections per replica |
| `database.preflight.connection_budget` | `enforce` | The migration Job checks that `max_connections` covers every replica's pools: `enforce` fails, `warn` logs |

</details>

<details>
<summary>Valkey</summary>

| Key | Default | Meaning |
|---|---|---|
| `valkey.mode` | `sentinel` | `sentinel`, or `standalone` for development only |
| `valkey.sentinel.addresses` | `[]`, required in Sentinel mode | `host:port` of each Sentinel |
| `valkey.sentinel.primary_name` | empty, required in Sentinel mode | The name in the Sentinels' monitor line |
| `valkey.sentinel.tls` | `true` | Use TLS for the Sentinel connections too |
| `valkey.address` | empty | The server in standalone mode |
| `valkey.tls.mode` | `verify-full` | `verify-full`, `verify-ca` (needs `ca_file`) or `disable` (needs `allow_insecure`) |
| `valkey.tls.ca_file` | empty (system roots) | CA of the servers; the chart sets it from `secrets.valkeyCA` |
| `valkey.key_prefix` | `quader:` | Prefix of every key Quader writes; must end in `:` |
| `valkey.command_timeout` | `500ms` | Time limit of one command |
| `valkey.startup_answer_timeout` | `30s` | How long a starting replica stays unready while it waits for Valkey's first answer; a refused password, certificate or ACL user then keeps it unready, no answer at all lets it become ready degraded. `0` to `5m`; `0` does not wait, so a wrong password behind an unanswered first attempt shows only after the first requests. Raise it for a Valkey whose failover takes longer than about 20 s |

</details>

<details>
<summary>Object storage</summary>

| Key | Default | Meaning |
|---|---|---|
| `storage.connections` | `[]`; serving needs one element | The object-store connections, one to eight, each a bucket and prefix of its own. Every connection without `drain: true` gets every blob; the list order is the order of writes and reads. One store is one element. As an environment variable the whole list is one JSON value, `QUADER_STORAGE_CONNECTIONS='[{"bucket":"quader-blobs"}]'` |
| `storage.connections[].id` | `default` for the one element that leaves it out | Names the connection for its whole life: never change it, never use it again for another store. A second element needs an id of its own |
| `storage.connections[].bucket` | empty, required | Bucket of the connection; with the chart it may come from an S3 provisioner's Secret (`bucketKey` of the connection's entry in `secrets.storageConnections`) |
| `storage.connections[].region` | empty | Region; required when the environment names none |
| `storage.connections[].endpoint` | empty | Endpoint of an S3-compatible store; empty uses AWS endpoint resolution, a host without a scheme means `https://` |
| `storage.connections[].prefix` | `quader` | Key prefix inside the bucket; fixed, like the bucket, once the connection holds a copy |
| `storage.connections[].force_path_style` | `false` | `true` for SeaweedFS, MinIO and Ceph RGW |
| `storage.connections[].credentials_source` | `default` | `default` (the SDK's chain, which can reach the node's metadata service), `static` (key files; with the chart the `existingSecret` of the connection's entry in `secrets.storageConnections`) or `webIdentity` |
| `storage.connections[].sse_mode` | `none` | Server-side encryption: `none`, `s3` or `kms` |
| `storage.connections[].encrypted` | `false` | Set it when the provider of a connection must not read the artifacts: Quader encrypts every blob of the connection in its own format and keeps the keys, so the provider sees ciphertext only. It costs: no client's signed link from this connection (a Bastion with [direct reads](../bastion/bastion.md#direct-reads-from-the-object-store) on gets a link with each file's key), the CPU of encryption on every write and read, the scrub reading and authenticating every segment of every copy, and the key ring and the export of the storage keys become the key to its blobs: without the key ring every blob of every encrypted connection is lost, in the bucket and in every backup ([keep the keys](backup-and-restore.md#set-up-the-backup)). Fixed once the connection holds a copy; switching it on or off is a new connection. A copy of the bucket made by a tool that drops object metadata cannot be read: copy it with `quader admin storage offline pull`, or with a tool that keeps metadata ([read a bucket without Quader](backup-and-restore.md#read-an-encrypted-bucket-without-quader)). The store must keep object metadata, which the start check tests. With the Helm chart it is a key of the connection's element in `config.storage.connections`; the chart adds no Secret for it |
| `storage.connections[].keyed_names` | `true` with `encrypted: true` | Object names are a keyed hash of the content's digest, so a lister of the bucket cannot confirm that a known file is stored; `false` keeps the digest as the name. Refused on a connection that is not encrypted; fixed with the connection |
| `storage.connections[].capacity` | empty | What the store may hold, with its unit, for example `5TiB` (at least `1GiB`). An object store does not report its size, so the storage page shows the stored bytes against this figure. Nothing is refused when the use passes it, and nothing checks it against your provider's quota; empty states none |
| `storage.replication.min_copies` | `1` | How many connections an upload is written to before it is answered; at most the number of connections without `drain: true` |
| `storage.history.retention` | `9600h` | How long the history of the stored content (damaged copies, outages, what the reads and writes absorbed) is kept for the [storage page](storage.md)'s periods, 400 days; `2208h` to `26280h`. An open damaged copy stays whatever its age. No chart value: set it in `config` |
| `storage.object_store.startup_check` | `true` | Check every connection before the first readiness |
| `storage.upload.max_size` | `10GiB` | Largest single upload; must fit the spool of a `packages` pod (the UI's uploads, bounded by `ui.deploy.max_upload_bytes`, use the spool of an `api` pod) |
| `health.require_object_store` | `false` | `true` makes readiness depend at all times on at least one connection without `drain: true` answering, not only at start |

Every further key of a connection (the file variants of bucket, region and endpoint, the CA, checksums, `batch_delete`, `drain`, the scrub's period) and the client settings all connections share (`storage.object_store`: HTTP, retries, circuit breaker, multipart) are in the [full reference](https://github.com/guided-traffic/quader/blob/main/README.md#-full-reference).

**Leaving the provider of an encrypted connection.** When you leave a provider, drain its connection, remove it, and run `quader admin storage keys destroy`: Quader forgets that connection's storage keys, and what the provider still holds of it (objects nobody deleted, old versions, the provider's own copies) becomes ciphertext that neither the provider, nor whoever obtains it, nor Quader can read. It stays readable only to someone who has your key ring together with a copy of those keys made before the destruction: an export of the storage keys, a Quader backup, or a PostgreSQL backup or point-in-time archive that is still within its retention. A file whose data key a Bastion received through its direct reads stays readable without the key ring to whoever kept that key; the dry run counts those files and the handovers in the audit log ([Direct reads from the object store](../bastion/bastion.md#direct-reads-from-the-object-store)). Destroy those exports; the promise is complete once those backups have aged out, and the ciphertext itself stays at the provider until you empty the bucket. The steps in their order (`drain: true` and **Drained**, remove the element, the retained backups the dry run names, the dry run, the run with `--confirm`, the old exports, the bucket, a new export) and what the command refuses are in [Backup and restore](backup-and-restore.md), "Leaving a provider". The connection's id is retired for good: a configuration that names it again stops the start.

</details>

<details>
<summary>Sign-in and sessions</summary>

| Key | Default | Meaning |
|---|---|---|
| `auth.oidc.providers` | `{}` | The OIDC providers, keyed by provider ID: `display_name`, `issuer`, `client_id`, the client secret and claim mapping. See [Sign-in and identities](../administer/sign-in-and-identity.md). |
| `auth.login_page.auto_redirect` | `true` | Redirect the sign-in page to the provider when exactly one is configured; `/ui/login?auto_sign_in=false` shows the page anyway. Helm: `config.auth.login_page.auto_redirect` |
| `auth.sessions.idle_timeout` | `1h` | A browser session ends this long after its last request |
| `auth.sessions.absolute_timeout` | `12h` | A browser session ends this long after sign-in |
| `auth.sessions.max_per_user` | `20` | Concurrent sessions of one user; one more ends the oldest |
| `auth.sessions.recent_auth_window` | `1h` | Actions that create credentials need a sign-in this recent |
| `auth.break_glass.enabled` | `true` | The local administrator account; the chart sets `false` without `secrets.breakGlass` |
| `auth.break_glass.username` | `admin` | Its username |
| `auth.break_glass.show_on_login_page` | `false` | Show the local form on the sign-in page; it is always reachable with `?auto_sign_in=false` |
| `auth.revocation_bound` | `2s` | Time within which a revocation or settings change is in force on every replica |
| `auth.clients.basic.enabled` | `true` | Accept tokens in HTTP Basic authentication, which some package clients need |
| `auth.rate_limit.failures_per_address` | `300` | Rejected credentials per minute and client address, across all replicas |
| `auth.rate_limit.exempt_cidrs` | `[]` | Client addresses that are never throttled |

</details>

<details>
<summary>Tokens</summary>

| Key | Default | Meaning |
|---|---|---|
| `auth.tokens.pat.default_ttl` | `2160h` (90 days) | The default lifetime of a personal token, and the ceiling of the value in the UI |
| `auth.tokens.pat.max_ttl` | `8760h` (365 days) | The longest personal-token lifetime, and the ceiling of the value in the UI |
| `auth.tokens.pat.allowed_groups` | `[]` | Empty: every user may create personal tokens; otherwise only members of these groups |
| `auth.tokens.sat.default_ttl`, `auth.tokens.sat.max_ttl` | `2160h`, `8760h` | The same for service-account tokens |
| `auth.tokens.sat.allow_non_expiring` | `false` | Allow administrators to create service-account tokens without expiry |
| `auth.tokens.expiry_notice` | `168h` (7 days) | How long before expiry a token produces its expiry event, and the ceiling of the value in the UI |
| `auth.tokens.retention_after_end` | `2160h` | How long an expired or revoked token's record is kept |
| `auth.tokens.last_used_granularity` | `5m` | A token's last-used time is written at most once per this period (1 second to 24 hours); a longer period means fewer database writes and a less exact time |
| `auth.tokens.max_active_per_principal.pat`, `.sat` | `50`, `20` | Active tokens per user and per service account |
| `auth.users.dormancy_period` | `2160h` (90 days) | A user who has not signed in to the UI for this long is disabled; the tokens stay and work again after one sign-in. `0` switches it off |
| `auth.users.dormancy_warning` | `336h` (14 days) | How long before that the user gets one dormancy warning event |

</details>

<details>
<summary>GitLab CI federation</summary>

[GitLab CI federation](../administer/gitlab-ci.md#configuration-keys) lists every key of the section and explains how to register a GitLab instance.

| Key | Default | Meaning |
|---|---|---|
| `ci.issuers` | `[]` | GitLab instances declared as trusted CI issuers (`name`, `kind: gitlab`, `issuer`, and the optional fields of the issuer API in snake_case). The migration Job applies them; they are read-only in the UI. With the chart: `config.ci.issuers`. |
| `ci.token.default_ttl`, `ci.token.max_ttl`, `ci.token.min_ttl` | `15m`, `1h`, `30s` | Lifetime of a CI token; `max_ttl` must not exceed `auth.tokens.cit.max_ttl` (`6h`), or the start fails naming both keys |
| `ci.exchange.enabled` | `true` | The token exchange endpoint |
| `ci.exchange.rate_limit.per_client_ip_per_minute`, `.per_subject_per_minute` | `600`, `300` | Cluster-wide limits per client address and per issuer and project |
| `ci.exchange.rate_limit.exempt_cidrs` | `[]` | Runner networks that skip the per-address limit |
| `ci.signing_keys.max_stale` | `24h` | A key set older than this fails closed with `503` |
| `ci.mappings.max_per_issuer` | `1000` | Mappings of one issuer |
| `ci.mappings.max_per_project` | `100` | Mappings of one project's tier on one issuer; at most `ci.mappings.max_per_issuer`, or the start fails naming both keys |
| `ci.replay.retention_after_expiry` | `15m` | How long a used subject token is remembered; at least `1m` |
| `ci.issuances.retention` | `8760h` | How long the record of an issued CI token is kept |

</details>

<details>
<summary>Vulnerability scanning</summary>

The keys of the scanning of stored packages against public advisory data are read and checked at start-up. A source URL that is not an `https` URL, an ecosystem no format of this release has an adapter for, `max_shrink` outside 0 to 1, a source in mode `repository` without a `repository`, and an `epss` mode other than `off` stop the start and name the key.

| Key | Default | Meaning |
|---|---|---|
| `vulnerabilities.enabled` | `true` | `false`: no sync, no evaluation and no block |
| `vulnerabilities.enforcement` | `enforce` | `report` blocks nothing anywhere and only counts what would have been blocked |
| `vulnerabilities.stale_after` | `24h` | Advisory data older than this is shown as stale; evaluation continues |
| `vulnerabilities.sources.osv.mode`, `.kev.mode` | `online` | `online`, `repository` (air-gapped: files uploaded to a generic repository) or `off` |
| `vulnerabilities.sources.osv.base_url`, `.kev.url` | the OSV export bucket, the CISA catalog | `https` only |
| `vulnerabilities.sources.osv.ecosystems` | `[]` | Narrows the imported ecosystems (`npm`, `NuGet`); empty means all of them |
| `vulnerabilities.sources.osv.max_shrink` | `0.2` | The share of an ecosystem's records a full sync may delete before it is refused |
| `vulnerabilities.sources.osv.max_archive_size`, `.max_record_size` | `1GiB`, `8MiB` | Largest archive (a larger one fails the run) and largest record (a larger one is rejected and counted, the run goes on) |
| `vulnerabilities.matching.public_upstreams` | npm `registry.npmjs.org`; NuGet `api.nuget.org`, `www.nuget.org` | The hosts of the public registries; a remote repository whose upstream is not listed is not scanned until it sets `matchPublicAdvisories: always` |
| `vulnerabilities.findings.resolved_retention` | `9600h` | How long a resolved finding is kept |
| `vulnerabilities.export.max_rows` | `100000` | The most rows of a findings export |
| `maintenance.tasks.vuln-sync-osv`, `vuln-sync-osv-full`, `vuln-sync-kev`, `vuln-findings-retention` | `*/15 * * * *`, `17 3 * * 0`, `41 */6 * * *`, `50 3 * * *` | The schedules of the scanning's tasks |

</details>

<details>
<summary>UI</summary>

| Key | Default | Meaning |
|---|---|---|
| `ui.readme.max_source_bytes` | `512KiB` | Largest README that is rendered; a longer one is cut |
| `ui.readme.external_image_origins` | `[]` | Exact `https` origins whose images a README may show; every other external image is shown as a link |
| `ui.deploy.max_upload_bytes` | `100MiB` | Largest file the UI uploads; a larger upload through the UI is answered `413` before its body is read, `0` is unlimited. Package clients and `curl` with a token upload through `/files/` and are bound by `storage.upload.max_size` only |
| `ui.client_setup.token_env_var` | `QUADER_TOKEN` | The environment variable the client setup snippets read a token from |
| `ui.client_setup.token_ttl` | `720h` | Lifetime of a token the setup dialog creates; at most the personal-token maximum |
| `ui.legal.imprint.en`, `.de`, `ui.legal.privacy.en`, `.de` | empty | The imprint and the privacy notice as Markdown, at most 64 KiB each; see [Imprint and privacy notice](#imprint-and-privacy-notice) |

</details>

### Imprint and privacy notice

If you run Quader where people outside your company reach it, you probably have to name yourself (an imprint, in German an Impressum)
and say what the installation records about its visitors (a privacy notice, Datenschutzhinweise). Quader serves both pages itself, from
Markdown you put into the chart's values; you answer for what they say, and Quader neither checks nor completes them.

```yaml
config:
  ui:
    legal:
      imprint:
        en: |
          Example Operations GmbH\
          Musterstraße 1\
          12345 Berlin

          Contact: <legal@example.com>
        de: |
          Example Operations GmbH\
          Musterstraße 1\
          12345 Berlin

          Kontakt: <legal@example.com>
      privacy:
        de: |
          ## Verantwortlicher
          …
```

- Every screen then ends with the links **Imprint** and **Privacy notice**, the sign-in screen included, and the pages are at
  `/ui/en/legal/imprint` and `/ui/en/legal/privacy` (`/ui/de/…` in German). Anyone can read them, signed in or not.
- The page shows its own heading ("Imprint", "Privacy notice"); start your text below it, without a heading of your own.
- A language without a text of its own shows the other language's text, with a line that says so. A page with no text in any language
  has no link, and its address says **Page not found**. With neither page there is no line at all.
- The text is rendered like a README: tables, lists, links (`https`, `http` and `mailto`) and line breaks (a backslash at a line's
  end) stay; scripts, styles and SVG are removed; an image is shown as a link, never loaded. A relative link is removed.
- The values are configuration, not a Secret: a change rolls the pods. Open windows show the new text within half a minute.
- The keys are `config.ui.legal.imprint.en`, `.de`, `config.ui.legal.privacy.en` and `.de` of the chart `quader`. A Bastion's web
  interface shows its own texts, set with the same keys in the chart `quader-bastion`, never these
  ([Imprint and privacy notice of the web interface](../bastion/bastion.md#imprint-and-privacy-notice-of-the-web-interface)).


<details>
<summary>Rate limits</summary>

Each class allows `requests_per_second` on average and `burst` at once; a refused request counts nothing, so a caller that waits the `Retry-After` of a refusal is admitted. The limits are counted across all replicas in Valkey; while Valkey is unavailable, each replica enforces its share.

| Key | Default | Applies to |
|---|---|---|
| `api.rate_limits.enabled` | `true` | Every class below |
| `api.rate_limits.exempt_admins` | `false` | Whether administrators bypass the limits |
| `api.rate_limits.read`, `.write` | `50`/`200`, `10`/`50` | Reading and changing requests to the management API |
| `api.rate_limits.anonymous` | `5`/`20` | Management API requests without a credential, per client address |
| `api.rate_limits.package_write` | `10`/`1600` | Changing requests (publish, delete) on the package and registry addresses, per caller, while the download limits are in **Enforce**; reading requests there are limited by the download limits ([Download limits](../administer/download-limits.md)), and in **Audit** nothing there is limited |
| `server.endpoint_rate_limits.external` | `50`/`200`, per principal | The class further endpoints use by default |

</details>

<details>
<summary>Logging, metrics, tracing and audit</summary>

| Key | Default | Meaning |
|---|---|---|
| `log.format` | `json` | `json` or `text`; a replica writes its log to standard output |
| `log.level` | `info` | `debug`, `info`, `warn` or `error` |
| `log.levels` | `{}` | Level per component, such as `{proxy: debug}` |
| `log.request.enabled` | `true` | One log record per request |
| `metrics.enabled` | `true` | Serve `/metrics` on the ops listener |
| `metrics.auth` | `none` | `static` requires a bearer token (`secrets.metricsToken` in the chart) |
| `tracing.enabled` | `false` | Export OpenTelemetry spans |
| `tracing.endpoint` | empty | The OTLP endpoint, `https://` unless `tracing.allow_insecure` |
| `tracing.sample_ratio` | `0.1` | Share of requests traced |
| `audit.retention_days` | `365` | How long audit events are kept; `0` keeps them all |
| `audit.record_downloads` | `false` | Record every download as an audit event |

</details>

<details>
<summary>Stored-secret encryption and system</summary>

| Key | Default | Meaning |
|---|---|---|
| `secrets.encryption_key_files` | `[]`, required to serve | The key files; the chart fills it from `secrets.encryption` |
| `secrets.active_key_id` | empty, required to serve | The key that encrypts; every listed key decrypts. The chart uses the first entry of `secrets.encryption.keys`. |
| `system.public_version` | `false` | Show the version to callers without a credential |

</details>

## Behind a transaction-mode pooler

With `database.pooler.mode: transaction` the installation has to provide what the chart cannot (the full rules are R-HA-058 and R-HA-059 rule 5 of the specification):

- Role defaults for the login of the application: `ALTER ROLE <login> IN DATABASE <database> SET statement_timeout = '30s'`, and the same for `lock_timeout` (`5s`), `idle_in_transaction_session_timeout` (`60s`), `client_connection_check_interval` (`1s`) and `search_path` (the schema). Quader refuses to start, naming the login and the setting, when one differs from its configuration. The check interval ends a request's database statement once the request has given it up, also when its cancel request reaches a pooler instance that does not hold the connection; the instances need not be configured as peers.
- `database.session_host` (direct) and `database.control_host` (a second pooler with a pool of its own). The pooler's certificate must name its Services when `ssl_mode` is `verify-full`.
- At least two instances of each pooler on different nodes and a PodDisruptionBudget.
- A stop that waits for Quader's connections: a `preStop` sleep on the pooler container of at least `max_conn_lifetime` + `max_conn_lifetime_jitter` + `health_check_period` (390 s with the recommended `5m`, `1m` and the default `30s`), and a termination grace period longer than the sleep. The CloudNativePG pooler does not wait for clients on `SIGTERM`; without the sleep a node drain drops the connections of the instance and some requests fail.
- PgBouncer's `server_login_retry` set to `1` on each pooler (in a CloudNativePG `Pooler`: `spec.pgbouncer.parameters.server_login_retry: "1"`). After a failed server login PgBouncer refuses every client for that many seconds, 15 by default, and a PostgreSQL switchover fails the login twice: once while the old primary stops, and once on the new primary, where CloudNativePG sets the application password again with a new SCRAM salt. At the default a switchover means about 30 s without a database (26.7 s measured): every replica turns unready and the ingress answers `503` for everything. At `1` the poolers serve again about a second after the new primary accepts connections (8 to 9 s after the old primary went away on the CI runners, nearly all of it the promotion; 30.1 s at the default in the same test), which Quader rides out as a stall below the 20 s grace. PgBouncer tries again only when a client asks, so a pooler instance that no client reached since the switchover refuses its next client once, even minutes later; Quader retries it.
- PgBouncer's `server_connect_timeout` set to `5` on each pooler (`spec.pgbouncer.parameters.server_connect_timeout: "5"`). A connect to PostgreSQL that gets no answer holds its pool for that many seconds, 15 by default, and the pool tries nothing else meanwhile; for the pool that looks up passwords, no new client can log in for that long. At 15 s such a connect during a switchover takes an instance past the 20 s grace.
