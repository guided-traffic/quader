# Configuration keys

Every key of the configuration file of this version, with its type, default and environment variable.

Where Quader reads its configuration, which source wins and how a key becomes a variable: [Configuration](../operate/configuration.md). With the chart, the keys go under the value `config` ([Helm values](helm-values.md)). A duration is written `500ms`, `30s` or `1h30m`; a size `512KiB`, `16MiB`, `1GiB` or a number of bytes. A list or a map takes a JSON value in its variable.

## `agent`

<details>
<summary>2 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `agent.docs_search_ca_file` `QUADER_AGENT_DOCS_SEARCH_CA_FILE` | string; default `""` | A PEM bundle of the CAs that verify the certificate of docs\_search\_url, instead of the system roots and proxy.outbound.tls.ca\_files; only the assistant's client of that address trusts it, no other outbound client. Empty (the default): the address is verified like every outbound connection. Needs an https docs\_search\_url; a file that holds no PEM certificate refuses the start. The administrator's docsSearchUrl setting never uses it. |
| `agent.docs_search_url` `QUADER_AGENT_DOCS_SEARCH_URL` | string; default `""` | The MCP endpoint of the manual's search the assistant calls, https or http to a loopback address. Empty (the default) declares nothing: the administrator's setting applies, and without one the assistant has no docs tools. Set, it wins over the setting, which is then read-only (409 managed\_by\_config). Every question the assistant turns into a search goes to this address. |

</details>

## `ansible`

<details>
<summary>3 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `ansible.import_task_keep` `QUADER_ANSIBLE_IMPORT_TASK_KEEP` | duration, 24h to 8760h; default `720h` | How long an import task of a publish stays readable; the daily task ansible-import-task-sweep deletes older ones and keeps the versions they describe. It stays far above the longest wait of a client, which retries a task that answers 404 until its own timeout. |
| `ansible.max_archive_bytes` `QUADER_ANSIBLE_MAX_ARCHIVE_BYTES` | size, 1MiB to 16GiB; default `1GiB` | Largest collection archive a publish or an upload through /files/ accepts; a larger body is refused with 413 payload\_too\_large before it is read when its length is declared, and while it is read otherwise. The upload limit of the system and of the repository applies as well. |
| `ansible.role_archive_max_bytes` `QUADER_ANSIBLE_ROLE_ARCHIVE_MAX_BYTES` | size, 1MiB to 4GiB; default `256MiB` | Largest role archive a remote repository fetches from the host of a role's version and keeps. |

</details>

## `api`

<details>
<summary>19 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `api.cors.allowed_origins` `QUADER_API_CORS_ALLOWED_ORIGINS` | list; default `[]` | Exact origins (scheme://host\[:port\]), no wildcards. Empty: CORS is off and no Access-Control-Allow-\* header is sent. |
| `api.handler_timeout` `QUADER_API_HANDLER_TIMEOUT` | duration, at least 1s; default `25s` | Longest a synchronous /api/v1/ handler may take before its answer starts; a longer one is cut off with 503 handler\_timeout. Event streams and transfers whose length decides their time are exempt. On a role that serves /api/v1/ at most server.shutdown\_timeout, set, derived from the grace period or its 25 s default, so a drain never cuts a request its bound still lets run. |
| `api.idempotency_retention` `QUADER_API_IDEMPOTENCY_RETENTION` | duration, at least 1m; default `24h` | How long the outcome of an Idempotency-Key is replayed. |
| `api.max_configuration_body_bytes` `QUADER_API_MAX_CONFIGURATION_BODY_BYTES` | size, at least 1KiB; default `4MiB` | Largest YAML configuration body. |
| `api.max_request_body_bytes` `QUADER_API_MAX_REQUEST_BODY_BYTES` | size, at least 1KiB; default `1MiB` | Largest JSON request body of /api/v1/; larger answers 413. |
| `api.page_size_default` `QUADER_API_PAGE_SIZE_DEFAULT` | integer, at least 1; default `50` | limit of a list request that sends none. |
| `api.page_size_max` `QUADER_API_PAGE_SIZE_MAX` | integer, at least 1; default `500` | Largest limit; a larger one is clamped to it. |
| `api.rate_limits.anonymous.burst` `QUADER_API_RATE_LIMITS_ANONYMOUS_BURST` | integer, at least 1; default `20` |  |
| `api.rate_limits.anonymous.requests_per_second` `QUADER_API_RATE_LIMITS_ANONYMOUS_REQUESTS_PER_SECOND` | number, at least 0.001; default `5` |  |
| `api.rate_limits.enabled` `QUADER_API_RATE_LIMITS_ENABLED` | boolean; default `true` |  |
| `api.rate_limits.exempt_admins` `QUADER_API_RATE_LIMITS_EXEMPT_ADMINS` | boolean; default `false` | Callers who hold the admin capability bypass the limits. |
| `api.rate_limits.image.burst` `QUADER_API_RATE_LIMITS_IMAGE_BURST` | integer, at least 1; default `400` | Most pictures one window admits: a page of a list asks for one per row, and a browser keeps each. |
| `api.rate_limits.image.requests_per_second` `QUADER_API_RATE_LIMITS_IMAGE_REQUESTS_PER_SECOND` | number, at least 0.001; default `50` |  |
| `api.rate_limits.package_write.burst` `QUADER_API_RATE_LIMITS_PACKAGE_WRITE_BURST` | integer, at least 1; default `1600` | Most writes one window admits. It counts what publishes: a registry push is one per manifest, a model its commit and the few requests that prepare it; the uploads of layers and files are not counted. |
| `api.rate_limits.package_write.requests_per_second` `QUADER_API_RATE_LIMITS_PACKAGE_WRITE_REQUESTS_PER_SECOND` | number, at least 0.001; default `10` |  |
| `api.rate_limits.read.burst` `QUADER_API_RATE_LIMITS_READ_BURST` | integer, at least 1; default `200` | Most requests one window admits. |
| `api.rate_limits.read.requests_per_second` `QUADER_API_RATE_LIMITS_READ_REQUESTS_PER_SECOND` | number, at least 0.001; default `50` | Sustained rate; the window is burst divided by this, at least 1s. |
| `api.rate_limits.write.burst` `QUADER_API_RATE_LIMITS_WRITE_BURST` | integer, at least 1; default `50` |  |
| `api.rate_limits.write.requests_per_second` `QUADER_API_RATE_LIMITS_WRITE_REQUESTS_PER_SECOND` | number, at least 0.001; default `10` |  |

</details>

## `apk`

<details>
<summary>2 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `apk.index_delay` `QUADER_APK_INDEX_DELAY` | duration, 1s to 60s; default `2s` | Time a change of an architecture directory waits before the build of its two indexes starts, so a burst of uploads is one build. The delay bound of an upload to its published indexes is this value plus 5 s (jobs.poll\_interval more while Valkey is unavailable). |
| `apk.index_wait_max` `QUADER_APK_INDEX_WAIT_MAX` | duration, 1s to 120s; default `30s` | The longest wait of an index state read with waitFor on an apk repository; a longer request answers with the state it has reached. The wait ends at nine tenths of api.handler\_timeout at the latest, so the read answers before that bound cuts it off. |

</details>

## `audit`

<details>
<summary>6 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `audit.async_buffer` `QUADER_AUDIT_ASYNC_BUFFER` | integer, at least 1; default `10000` |  |
| `audit.denial_dedup_window` `QUADER_AUDIT_DENIAL_DEDUP_WINDOW` | duration, at least 0s; default `1m` |  |
| `audit.record_anonymous_denials` `QUADER_AUDIT_RECORD_ANONYMOUS_DENIALS` | boolean; default `false` |  |
| `audit.record_downloads` `QUADER_AUDIT_RECORD_DOWNLOADS` | boolean; default `false` |  |
| `audit.retention_days` `QUADER_AUDIT_RETENTION_DAYS` | integer, at least 0; default `365` |  |
| `audit.token_rejection_dedup_window` `QUADER_AUDIT_TOKEN_REJECTION_DEDUP_WINDOW` | duration, at least 0s; default `5m` |  |

</details>

## `auth`

<details>
<summary>63 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `auth.break_glass.absolute_timeout` `QUADER_AUTH_BREAK_GLASS_ABSOLUTE_TIMEOUT` | duration, 1m to 168h; default `1h` |  |
| `auth.break_glass.check_interval` `QUADER_AUTH_BREAK_GLASS_CHECK_INTERVAL` | duration, 1s to 5m; default `10s` | How often a replica of role api (or web, all) looks at the password file for a rotation. |
| `auth.break_glass.enabled` `QUADER_AUTH_BREAK_GLASS_ENABLED` | boolean; default `false` | The one local account, off unless it is asked for; true needs password\_file, or the configuration is refused. The Helm chart sets it with secrets.breakGlass. Switch it off again once an administrator signs in through a provider. |
| `auth.break_glass.idle_timeout` `QUADER_AUTH_BREAK_GLASS_IDLE_TIMEOUT` | duration, 1m to 24h; default `15m` |  |
| `auth.break_glass.lockout.duration` `QUADER_AUTH_BREAK_GLASS_LOCKOUT_DURATION` | duration, 1m to 24h; default `15m` |  |
| `auth.break_glass.lockout.threshold` `QUADER_AUTH_BREAK_GLASS_LOCKOUT_THRESHOLD` | integer, 1 to 1000; default `5` |  |
| `auth.break_glass.lockout.window` `QUADER_AUTH_BREAK_GLASS_LOCKOUT_WINDOW` | duration, 1m to 24h; default `15m` |  |
| `auth.break_glass.max_concurrent_verifications` `QUADER_AUTH_BREAK_GLASS_MAX_CONCURRENT_VERIFICATIONS` | integer, 1 to 64; default `2` |  |
| `auth.break_glass.password_file` `QUADER_AUTH_BREAK_GLASS_PASSWORD_FILE` | path of a secret file | Argon2id PHC hash or plaintext password; read by the replicas of role api (and by the development roles web and all) only. |
| `auth.break_glass.security_keys` `QUADER_AUTH_BREAK_GLASS_SECURITY_KEYS` | list of objects; default `[]` | The security keys or passkeys of the local administrator, at most 16; with one or more the local sign-in needs the password and an assertion of any one of them, and a key taken out ends the sessions it opened. Empty: the password alone signs in. Each entry has name (^\[a-z0-9\]+(-\[a-z0-9\]+)\*$, at most 64 characters, unique), credential\_id (base64url, unique) and public\_key (base64 of the SubjectPublicKeyInfo: P-256, Ed25519 or RSA of at least 2048 bits), as the page /ui/login/security-key writes them. Needs server.base\_url: its host is the relying party ID. |
| `auth.break_glass.security_keys[].credential_id` | string |  |
| `auth.break_glass.security_keys[].name` | string |  |
| `auth.break_glass.security_keys[].public_key` | string |  |
| `auth.break_glass.show_on_login_page` `QUADER_AUTH_BREAK_GLASS_SHOW_ON_LOGIN_PAGE` | boolean; default `false` |  |
| `auth.break_glass.username` `QUADER_AUTH_BREAK_GLASS_USERNAME` | string; default `admin` |  |
| `auth.cli_login.npm_web_login` `QUADER_AUTH_CLI_LOGIN_NPM_WEB_LOGIN` | boolean; default `true` | npm's web login (POST -/v1/login); off answers 404, and npm falls back to its legacy login. |
| `auth.cli_login.poll_binding.equivalent_ranges` `QUADER_AUTH_CLI_LOGIN_POLL_BINDING_EQUIVALENT_RANGES` | list; default `[]` | CIDR blocks of the egress pools whose addresses count as one network for the binding; an IPv4 entry at most /16 wide, an IPv6 entry at most /32 wide. |
| `auth.cli_login.poll_binding.ipv4_prefix` `QUADER_AUTH_CLI_LOGIN_POLL_BINDING_IPV4_PREFIX` | integer, 16 to 32; default `24` | The IPv4 bits a poll shares with the starting address in mode network. |
| `auth.cli_login.poll_binding.ipv6_prefix` `QUADER_AUTH_CLI_LOGIN_POLL_BINDING_IPV6_PREFIX` | integer, 32 to 128; default `56` | The IPv6 bits a poll shares with the starting address in mode network. |
| `auth.cli_login.poll_binding.mode` `QUADER_AUTH_CLI_LOGIN_POLL_BINDING_MODE` | one of `network`, `exact`, `off`; default `network` | Which poll of npm's web login receives the token: network (the starting address's /24 or /56, or one entry of equivalent\_ranges), exact (the address itself or one entry), off (any poll: the poll URL is then a bearer URL). |
| `auth.cli_login.token_ttl` `QUADER_AUTH_CLI_LOGIN_TOKEN_TTL` | duration, 1m to 876000h; default `720h` | Lifetime of the personal access token a command-line login mints, capped by the personal token maximum; the approver may choose a shorter one. |
| `auth.cli_login.ttl` `QUADER_AUTH_CLI_LOGIN_TTL` | duration, 1m to 1h; default `10m` | How long a started command-line login waits for its approval and its poll; also the window of auth.rate\_limit.device\_code\_failures. |
| `auth.clients.basic.enabled` `QUADER_AUTH_CLIENTS_BASIC_ENABLED` | boolean; default `true` | Off breaks NuGet restore, \_auth users, every PyPI client (pip, Twine, uv and Poetry send the token as Basic's password) and every OCI registry client (Docker, Podman, containerd: the token service takes the Quader token as Basic or as the password of the OAuth 2.0 form), and no Conan client can log in; Basic with a password is impossible regardless. Every Bastion follows at its next handshake, within a minute while it reaches the main installation. |
| `auth.clients.npm_legacy_login` `QUADER_AUTH_CLIENTS_NPM_LEGACY_LOGIN` | boolean; default `true` | npm's legacy login (PUT -/user/org.couchdb.user:\<name\>) accepts an existing personal or service-account token as password and hands that same token back; off answers 401. |
| `auth.clients.npm_logout_revokes` `QUADER_AUTH_CLIENTS_NPM_LOGOUT_REVOKES` | boolean; default `true` | npm logout revokes the token it presents (reason npm-logout); a token shared by several machines then ends everywhere at one logout. |
| `auth.clients.nuget_api_key_header` `QUADER_AUTH_CLIENTS_NUGET_API_KEY_HEADER` | boolean; default `true` | Examine X-NuGet-ApiKey on the routes that declare the API key: NuGet push, delete, relist. |
| `auth.login_page.auto_redirect` `QUADER_AUTH_LOGIN_PAGE_AUTO_REDIRECT` | boolean; default `true` | Redirect the login page to the provider when exactly one is configured. |
| `auth.oidc.providers` `QUADER_AUTH_OIDC_PROVIDERS` | map; default `{}` | Login providers by ID; see R-AUTH-004. Keys of an entry that are left out take the defaults of R-AUTH-004, R-AUTH-007 and R-AUTH-008. |
| `auth.rate_limit.device_code_failures` `QUADER_AUTH_RATE_LIMIT_DEVICE_CODE_FAILURES` | integer, at least 1; default `5` | Wrong device user codes per user within auth.cli\_login.ttl, cluster-wide. |
| `auth.rate_limit.exempt_cidrs` `QUADER_AUTH_RATE_LIMIT_EXEMPT_CIDRS` | list; default `[]` | Client addresses or CIDRs that are never throttled. |
| `auth.rate_limit.failures_per_address` `QUADER_AUTH_RATE_LIMIT_FAILURES_PER_ADDRESS` | integer, at least 1; default `300` | Rejected credentials per minute and client address (an IPv6 address as its /64), cluster-wide; a per-replica share while Valkey is unavailable. |
| `auth.rate_limit.recent_token_window` `QUADER_AUTH_RATE_LIMIT_RECENT_TOKEN_WINDOW` | duration, 1s to 1h; default `10m` | Throttle exemption of a credential validated on any replica. |
| `auth.rate_limit.starts_per_address` `QUADER_AUTH_RATE_LIMIT_STARTS_PER_ADDRESS` | integer, at least 1; default `30` | Requests per minute and address, cluster-wide, to the unauthenticated endpoints that start a sign-in, create rows or run the password hash. |
| `auth.revocation_bound` `QUADER_AUTH_REVOCATION_BOUND` | duration, 500ms to 10s; default `2s` | Revocation bound; at least 2 x cluster.epoch\_poll\_interval. |
| `auth.scim.enabled` `QUADER_AUTH_SCIM_ENABLED` | boolean; default `false` | Serve the SCIM routes below /api/v1/scim/v2/; off: they answer 404. quader migrate creates the connector account scim while on. |
| `auth.scim.external_id_claim` `QUADER_AUTH_SCIM_EXTERNAL_ID_CLAIM` | string; default `""` | The claim that carries the SCIM externalId; required with link\_by external\_id\_claim. |
| `auth.scim.link_by` `QUADER_AUTH_SCIM_LINK_BY` | string; default `username` | How the first login completes a SCIM user's pending link: username (the mapped username equals userName; works behind Dex; refused when the login provider has a public issuer) or external\_id\_claim (the claim external\_id\_claim equals externalId, for example Entra ID's oid). |
| `auth.scim.login_provider` `QUADER_AUTH_SCIM_LOGIN_PROVIDER` | string; default `""` | The OIDC provider (an ID of auth.oidc.providers) a SCIM user signs in with: SCIM creates the user with a pending link of this provider. Required while enabled. |
| `auth.scim.secret_name` `QUADER_AUTH_SCIM_SECRET_NAME` | string; default `""` | The Secret the chart mounts token\_file from; the settings page names it. Rendered by the chart. |
| `auth.scim.token_file` `QUADER_AUTH_SCIM_TOKEN_FILE` | path of a secret file; default `""` | File with the connector's token (qdr\_sat\_), read by quader migrate only: declared, it is the one token of the connector and the screen issues none; rendered by the chart from scim.token.existingSecret. |
| `auth.sessions.absolute_timeout` `QUADER_AUTH_SESSIONS_ABSOLUTE_TIMEOUT` | duration, 5m to 168h; default `12h` | Ends a session this long after its creation. |
| `auth.sessions.idle_timeout` `QUADER_AUTH_SESSIONS_IDLE_TIMEOUT` | duration, 5m to 24h; default `1h` | Ends a session this long after its last request. |
| `auth.sessions.max_per_user` `QUADER_AUTH_SESSIONS_MAX_PER_USER` | integer, 1 to 1000; default `20` | Concurrent sessions of one user; one more ends the oldest. |
| `auth.sessions.recent_auth_window` `QUADER_AUTH_SESSIONS_RECENT_AUTH_WINDOW` | duration, 1m to 24h; default `1h` | Credential-minting actions need an interactive authentication this recent. |
| `auth.tokens.bst.default_ttl` `QUADER_AUTH_TOKENS_BST_DEFAULT_TTL` | duration, at least 1h; default `8760h` | Lifetime of a Bastion token when the request names none: one year. |
| `auth.tokens.bst.max_ttl` `QUADER_AUTH_TOKENS_BST_MAX_TTL` | duration, at least 1h; default `9480h` | Ceiling of a Bastion token's lifetime: one year and a month, so a yearly renewal fits its overlap. |
| `auth.tokens.cache_ttl` `QUADER_AUTH_TOKENS_CACHE_TTL` | duration, 1s to 60s; default `15s` | SafetyTTL of the four auth caches; bounds staleness only if an invalidation were lost. |
| `auth.tokens.cit.max_ttl` `QUADER_AUTH_TOKENS_CIT_MAX_TTL` | duration, 1m to 6h; default `6h` | Hard ceiling; the CI exchange sets the issued lifetime. |
| `auth.tokens.expiry_notice` `QUADER_AUTH_TOKENS_EXPIRY_NOTICE` | duration, at least 1h; default `168h` | A token expiring within this period produces one token.expiring event; runtime-adjustable. |
| `auth.tokens.last_used_granularity` `QUADER_AUTH_TOKENS_LAST_USED_GRANULARITY` | duration, 1s to 24h; default `5m` | A token's last-used time is written at most once per this period, however often and on however many replicas the token is used. |
| `auth.tokens.max_active_per_principal.bst` `QUADER_AUTH_TOKENS_MAX_ACTIVE_PER_PRINCIPAL_BST` | integer, at least 1; default `3` | Unrevoked Bastion tokens per registration, so that a renewal's overlap fits. |
| `auth.tokens.max_active_per_principal.pat` `QUADER_AUTH_TOKENS_MAX_ACTIVE_PER_PRINCIPAL_PAT` | integer, at least 1; default `50` |  |
| `auth.tokens.max_active_per_principal.sat` `QUADER_AUTH_TOKENS_MAX_ACTIVE_PER_PRINCIPAL_SAT` | integer, at least 1; default `20` |  |
| `auth.tokens.max_technical_tokens_per_account` `QUADER_AUTH_TOKENS_MAX_TECHNICAL_TOKENS_PER_ACCOUNT` | integer, at least 1; default `100` | Technical tokens of one service account, ended ones included; those with a live secret are bounded by max\_active\_per\_principal.sat. |
| `auth.tokens.pat.allowed_groups` `QUADER_AUTH_TOKENS_PAT_ALLOWED_GROUPS` | list; default `[]` | Empty: every user may create personal tokens; otherwise only members of these groups. |
| `auth.tokens.pat.default_ttl` `QUADER_AUTH_TOKENS_PAT_DEFAULT_TTL` | duration, at least 1m; default `2160h` |  |
| `auth.tokens.pat.max_ttl` `QUADER_AUTH_TOKENS_PAT_MAX_TTL` | duration, 1m to 876000h; default `8760h` | Ceiling for the runtime setting; at most 876000h (100 years), the largest maximum the revocation journal replays. |
| `auth.tokens.retention_after_end` `QUADER_AUTH_TOKENS_RETENTION_AFTER_END` | duration, at least 1h; default `2160h` | The token-cleanup task deletes a token row this long after expiry or revocation. |
| `auth.tokens.sat.allow_non_expiring` `QUADER_AUTH_TOKENS_SAT_ALLOW_NON_EXPIRING` | boolean; default `false` | Lets an administrator create a service-account token without expiry. |
| `auth.tokens.sat.default_ttl` `QUADER_AUTH_TOKENS_SAT_DEFAULT_TTL` | duration, at least 1m; default `2160h` |  |
| `auth.tokens.sat.max_ttl` `QUADER_AUTH_TOKENS_SAT_MAX_TTL` | duration, 1m to 876000h; default `8760h` | Ceiling for the runtime setting; at most 876000h (100 years), the largest maximum the revocation journal replays. |
| `auth.users.dormancy_period` `QUADER_AUTH_USERS_DORMANCY_PERIOD` | duration; default `2160h` | The task user-dormancy disables an active user of origin jit or admin whose last interactive sign-in (or creation) is older than this, with reason dormant; its tokens stay and work again after one OIDC sign-in. 0 switches the task off. |
| `auth.users.dormancy_warning` `QUADER_AUTH_USERS_DORMANCY_WARNING` | duration; default `336h` | A user this long before the dormancy deadline gets one user.dormancy\_warning event per dormancy period. |

</details>

## `authz`

<details>
<summary>9 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `authz.audit.reads` `QUADER_AUTHZ_AUDIT_READS` | one of `none`, `denied`, `all`; default `denied` | Which reads are audited: none, denied (refused reads) or all (allowed reads too; the volume follows the downloads). |
| `authz.cache.max_staleness` `QUADER_AUTHZ_CACHE_MAX_STALENESS` | duration, at least 1s; default `10s` | No decision is made on a grant index that was not confirmed current for longer; a request waits for a confirmation, then is answered 503 authz\_stale. At least three times cluster.epoch\_poll\_interval; start-up refuses a lower value. |
| `authz.cache.safety_ttl` `QUADER_AUTHZ_CACHE_SAFETY_TTL` | duration, at least 10s; default `10m` | Full rebuild of the grant index at least this often, jittered by up to 10 percent; it bounds a write path that changed an input without notifying. |
| `authz.hide_existence` `QUADER_AUTHZ_HIDE_EXISTENCE` | boolean; default `true` | A refused read answers 404, indistinguishable from a missing resource; false answers 403 for a resource that exists, for troubleshooting only. A repository's hideExistence overrides it. |
| `authz.role_bindings` `QUADER_AUTHZ_ROLE_BINDINGS` | list of objects; default `[]` | System role bindings declared here: quader migrate applies them with source configuration and removes the configuration bindings no longer listed; the API and the UI show them read-only. Each entry names role and exactly one of group, user and service\_account. Whoever controls the membership of a declared IdP group holds the role. |
| `authz.role_bindings[].group` | string | A group; one that does not exist is created as a local group, which the login provider's group sync then fills. |
| `authz.role_bindings[].role` | string, required | A system role: admin, security-admin, auditor, repository-admin or webhook-admin. |
| `authz.role_bindings[].service_account` | string | A service account; one that does not exist stops quader migrate. |
| `authz.role_bindings[].user` | string | A user; one that does not exist stops quader migrate. |

</details>

## `backup`

<details>
<summary>60 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `backup.compression_level` `QUADER_BACKUP_COMPRESSION_LEVEL` | integer, 1 to 19; default `3` | zstd level of table files and the blob list. |
| `backup.copy.bytes_per_second` `QUADER_BACKUP_COPY_BYTES_PER_SECOND` | size, at least 0; default `0` | Transfer rate cap per run; 0 is unlimited. |
| `backup.copy.check_existing` `QUADER_BACKUP_COPY_CHECK_EXISTING` | one of `auto`, `always`, `never`; default `auto` |  |
| `backup.copy.concurrency` `QUADER_BACKUP_COPY_CONCURRENCY` | integer, at least 1; default `16` |  |
| `backup.copy.part_size` `QUADER_BACKUP_COPY_PART_SIZE` | size, at least 5MiB; default `256MiB` | Raised so that an object fits 10,000 parts. |
| `backup.copy.server_side` `QUADER_BACKUP_COPY_SERVER_SIDE` | one of `auto`, `always`, `never`; default `auto` |  |
| `backup.database.lock_timeout` `QUADER_BACKUP_DATABASE_LOCK_TIMEOUT` | duration, at least 1s; default `1m` | Wait for the table locks of the snapshot. |
| `backup.database.migration_wait` `QUADER_BACKUP_DATABASE_MIGRATION_WAIT` | duration, at least 1s; default `15m` | Wait for a running migration's lock. |
| `backup.database.parallel` `QUADER_BACKUP_DATABASE_PARALLEL` | integer, at least 1; default `2` | Export connections besides the snapshot connection. |
| `backup.database.part_size` `QUADER_BACKUP_DATABASE_PART_SIZE` | size, at least 5MiB; default `16MiB` | Multipart part size of table files. |
| `backup.encryption.recipients_file` `QUADER_BACKUP_ENCRYPTION_RECIPIENTS_FILE` | string; default `""` | A file of post-quantum age recipients (age1pq1…, made with age-keygen -pq of age 1.3 or newer), one per line, # for comments. With it set, every table file is encrypted to them after compression and the manifest names them; restore and verify then need --identity-file. Empty: the target's server-side encryption only. |
| `backup.exclude.remote_caches` `QUADER_BACKUP_EXCLUDE_REMOTE_CACHES` | boolean; default `false` | Leave out blobs that only remote-repository caches reference. |
| `backup.expected_interval` `QUADER_BACKUP_EXPECTED_INTERVAL` | duration, at least 1m; default `24h` | How often a backup is expected. QuaderBackupStale and the overdue mark of the API and the UI fire after 1.5 times this value. |
| `backup.finalize_timeout` `QUADER_BACKUP_FINALIZE_TIMEOUT` | duration, at least 1s; default `30s` | Request deadline of the manifest write; twice this value must stay below lease\_duration. |
| `backup.heartbeat_interval` `QUADER_BACKUP_HEARTBEAT_INTERVAL` | duration, at least 1s; default `15s` |  |
| `backup.lease_duration` `QUADER_BACKUP_LEASE_DURATION` | duration, at least 5s; default `5m` |  |
| `backup.manual_run.cronjob` `QUADER_BACKUP_MANUAL_RUN_CRONJOB` | string; default `""` |  |
| `backup.manual_run.namespace` `QUADER_BACKUP_MANUAL_RUN_NAMESPACE` | string; default `""` |  |
| `backup.object_versioning` `QUADER_BACKUP_OBJECT_VERSIONING` | boolean; default `false` | Asserts that the blob bucket is versioned and keeps noncurrent versions for at least recovery\_window. |
| `backup.recovery_window` `QUADER_BACKUP_RECOVERY_WINDOW` | duration, at least 0s; default `0s` | The point-in-time recovery window the platform keeps; 0s is undeclared. The task backup-check verifies it and a replica refuses to start when it exceeds storage.gc.grace\_period without object\_versioning. |
| `backup.retention.keep_last` `QUADER_BACKUP_RETENTION_KEEP_LAST` | integer, at least 1; default `7` |  |
| `backup.retention.keep_within` `QUADER_BACKUP_RETENTION_KEEP_WITHIN` | duration, at least 0; default `0s` | 0s means count only. |
| `backup.retention.sweep_interval` `QUADER_BACKUP_RETENTION_SWEEP_INTERVAL` | duration, at least 1h; default `168h` | A full pool sweep at least this often. |
| `backup.revocation_journal.enabled` `QUADER_BACKUP_REVOCATION_JOURNAL_ENABLED` | boolean; default `true` |  |
| `backup.revocation_journal.replay_margin` `QUADER_BACKUP_REVOCATION_JOURNAL_REPLAY_MARGIN` | duration, at least 1s; default `5m` | Longer than any transaction (timeouts). |
| `backup.revocation_journal.ship_interval` `QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL` | duration, at least 1s; default `5s` |  |
| `backup.run_history` `QUADER_BACKUP_RUN_HISTORY` | duration, at least 1h; default `2160h` | backup\_run and backup\_verification rows older than this are deleted by the next run or verification. |
| `backup.signing.key_file` `QUADER_BACKUP_SIGNING_KEY_FILE` | path of a secret file; default `""` | The private key quader backup create signs the manifest with, as quader backup keygen writes it, or exactly 64 random bytes. Only the pod of the backup needs it. Empty: the backup is not signed, and a restore takes it only with --accept-unauthenticated. |
| `backup.signing.trusted_keys` `QUADER_BACKUP_SIGNING_TRUSTED_KEYS` | list; default `[]` | The public keys a backup may be signed with, each the line quader backup keygen prints. With one, list, verify, retention and the next backup refuse every other backup; a restore refuses one in any case. In the environment the whole list is one JSON value (QUADER\_BACKUP\_SIGNING\_TRUSTED\_KEYS). |
| `backup.source.connections` `QUADER_BACKUP_SOURCE_CONNECTIONS` | list of objects; default `[]` | The read credential of a connection, one element per connection at most; a connection without one is read with its own credential. In the environment the whole list is one JSON value (QUADER\_BACKUP\_SOURCE\_CONNECTIONS). |
| `backup.source.connections[].access_key_id_file` | path of a secret file |  |
| `backup.source.connections[].connection` | string | The id of the connection of storage.connections the credential reads. |
| `backup.source.connections[].credentials_source` | string | default (default), webIdentity or static. |
| `backup.source.connections[].role_arn` | string |  |
| `backup.source.connections[].secret_access_key_file` | path of a secret file |  |
| `backup.source.connections[].session_token_file` | path of a secret file |  |
| `backup.source.connections[].sts_endpoint` | string | The STS that exchanges the credential, an absolute https URL; no switch allows http here. |
| `backup.source.connections[].web_identity_token_file` | path of a secret file |  |
| `backup.stall_timeout` `QUADER_BACKUP_STALL_TIMEOUT` | duration, at least 1m; default `30m` | A run without progress for this long cancels itself and exits 75. |
| `backup.target.allow_insecure_endpoint` `QUADER_BACKUP_TARGET_ALLOW_INSECURE_ENDPOINT` | boolean; default `false` | Allows http:// for endpoint and credentials.sts\_endpoint; for development only. |
| `backup.target.allow_same_bucket` `QUADER_BACKUP_TARGET_ALLOW_SAME_BUCKET` | boolean; default `false` | Allows the target on the blob store's endpoint and bucket, for single-bucket evaluation setups; the prefixes still must not contain each other. |
| `backup.target.bucket` `QUADER_BACKUP_TARGET_BUCKET` | string; default `""` | Required by every backup command. |
| `backup.target.ca_file` `QUADER_BACKUP_TARGET_CA_FILE` | string; default `""` | Empty means the system trust store. |
| `backup.target.credentials.access_key_id_file` `QUADER_BACKUP_TARGET_CREDENTIALS_ACCESS_KEY_ID_FILE` | path of a secret file; default `""` |  |
| `backup.target.credentials.role_arn` `QUADER_BACKUP_TARGET_CREDENTIALS_ROLE_ARN` | string; default `""` |  |
| `backup.target.credentials.secret_access_key_file` `QUADER_BACKUP_TARGET_CREDENTIALS_SECRET_ACCESS_KEY_FILE` | path of a secret file; default `""` |  |
| `backup.target.credentials.session_token_file` `QUADER_BACKUP_TARGET_CREDENTIALS_SESSION_TOKEN_FILE` | path of a secret file; default `""` |  |
| `backup.target.credentials.source` `QUADER_BACKUP_TARGET_CREDENTIALS_SOURCE` | one of `default`, `webIdentity`, `static`; default `default` |  |
| `backup.target.credentials.sts_endpoint` `QUADER_BACKUP_TARGET_CREDENTIALS_STS_ENDPOINT` | string; default `""` |  |
| `backup.target.credentials.web_identity_token_file` `QUADER_BACKUP_TARGET_CREDENTIALS_WEB_IDENTITY_TOKEN_FILE` | path of a secret file; default `""` |  |
| `backup.target.endpoint` `QUADER_BACKUP_TARGET_ENDPOINT` | string; default `""` | Empty means AWS endpoint resolution for the region. A host without a scheme means https://. |
| `backup.target.force_path_style` `QUADER_BACKUP_TARGET_FORCE_PATH_STYLE` | boolean; default `false` |  |
| `backup.target.prefix` `QUADER_BACKUP_TARGET_PREFIX` | string; default `quader` |  |
| `backup.target.region` `QUADER_BACKUP_TARGET_REGION` | string; default `""` |  |
| `backup.target.sse.bucket_key` `QUADER_BACKUP_TARGET_SSE_BUCKET_KEY` | boolean; default `true` |  |
| `backup.target.sse.kms_key_id` `QUADER_BACKUP_TARGET_SSE_KMS_KEY_ID` | string; default `""` |  |
| `backup.target.sse.mode` `QUADER_BACKUP_TARGET_SSE_MODE` | one of `s3`, `kms`, `none`; default `s3` |  |
| `backup.target.storage_class` `QUADER_BACKUP_TARGET_STORAGE_CLASS` | string; default `""` |  |
| `backup.verify_expected_interval` `QUADER_BACKUP_VERIFY_EXPECTED_INTERVAL` | duration, at least 1m; default `24h` | How often a verification of the backup target is expected (the CronJob \<fullname\>-backup-verify). QuaderBackupVerifyStale and the overdue mark of the API and the UI fire after 1.5 times this value. |
| `backup.verify_sample` `QUADER_BACKUP_VERIFY_SAMPLE` | integer, at least 0; default `1000` | Pool objects HEAD-checked before each manifest. |

</details>

## `bastions`

<details>
<summary>8 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `bastions.declared` `QUADER_BASTIONS_DECLARED` | map; default `{}` | Bastion registrations the configuration declares, keyed by the registration's name. Each entry names description, egress (the networks the Bastion connects from, CIDR or single addresses) and token\_file, the absolute path of a file that holds the Bastion's token (qdr\_bst\_, 57 characters, the value the Bastion's chart reads from mainToken.existingSecret), and secret\_name, the Kubernetes Secret the admin page names. quader migrate applies the map on every run, also on a fresh database: it creates a missing registration, makes its description, networks and token follow the entry, replaces the token when the file holds another value, and of a registration no longer declared revokes the token it had declared and keeps the rest. Only migrate reads the file; a value that is not a Bastion token stops migrate with the name. Limits, presets, switches and tokens issued on the screen stay an administrator's. In the chart, bastions.declared renders this map. As an environment variable the map is JSON, for example QUADER\_BASTIONS\_DECLARED='{"partners":{"egress":\["198.51.100.0/28"\],"token\_file":"/run/secrets/partners/token"}}'. |
| `bastions.downloads.events_burst` `QUADER_BASTIONS_DOWNLOADS_EVENTS_BURST` | integer, 100 to 100000; default `2000` | Download events one window of the limiter admits; at least max\_batch, so that every batch can fit. Charged in units of 100 events. |
| `bastions.downloads.events_per_second` `QUADER_BASTIONS_DOWNLOADS_EVENTS_PER_SECOND` | number, at least 1; default `200` | Download events one registration may report per second across the replicas; a batch beyond the budget is answered 429 with Retry-After and sent again by the Bastion. |
| `bastions.downloads.max_age` `QUADER_BASTIONS_DOWNLOADS_MAX_AGE` | duration, at least 1h; default `720h` | An event older than this is not recorded and counts as dropped. |
| `bastions.downloads.max_batch` `QUADER_BASTIONS_DOWNLOADS_MAX_BATCH` | integer, 1 to 10000; default `1000` | Events one request of the intake accepts. |
| `bastions.feed.lookback` `QUADER_BASTIONS_FEED_LOOKBACK` | duration, 30s to 1h; default `5m` | A feed read returns every entry newer than its cursor minus this period, so an entry whose commit became visible after a later one's is not missed: it covers the time from a transaction's last step, which stamps its events, to its commit. |
| `bastions.feed.max_page` `QUADER_BASTIONS_FEED_MAX_PAGE` | integer, 10 to 10000; default `1000` | Entries one feed read returns at most. |
| `bastions.max_registrations` `QUADER_BASTIONS_MAX_REGISTRATIONS` | integer, 1 to 256; default `16` | Bastion registrations that may exist; also bounds the bastion label of the interface metrics. |

</details>

## `cache`

<details>
<summary>4 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `cache.reading_bytes` `QUADER_CACHE_READING_BYTES` | size, at least 0; default `128MiB` | Per replica: what the formats keep parsed of stored documents. |
| `cache.rendition_bytes` `QUADER_CACHE_RENDITION_BYTES` | size, at least 0; default `256MiB` | Per replica: rendered package documents, of all formats and repositories together; the least recently used goes first. One document may take an eighth of it. A larger one is served and not kept: it is made again when a client downloads it again. |
| `cache.snapshot_safety_ttl` `QUADER_CACHE_SNAPSHOT_SAFETY_TTL` | duration, at least 10s; default `5m` | Full reload of the repository snapshot. |
| `cache.unknown_repo_keys` `QUADER_CACHE_UNKNOWN_REPO_KEYS` | integer, at least 0; default `10000` | Per replica: negative cache of unknown repository keys. |

</details>

## `ci`

<details>
<summary>64 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `ci.exchange.enabled` `QUADER_CI_EXCHANGE_ENABLED` | boolean; default `true` | false answers every exchange with 404 and registers no limiter state. |
| `ci.exchange.expose_reason` `QUADER_CI_EXCHANGE_EXPOSE_REASON` | boolean; default `true` | false leaves the reason member out of the 400 answers; logs and audit keep it. |
| `ci.exchange.max_body_bytes` `QUADER_CI_EXCHANGE_MAX_BODY_BYTES` | integer, 1024 to 1048576; default `65536` | Largest request body of the exchange. |
| `ci.exchange.max_subject_token_bytes` `QUADER_CI_EXCHANGE_MAX_SUBJECT_TOKEN_BYTES` | integer, 512 to 65536; default `16384` | Largest subject token. |
| `ci.exchange.rate_limit.exempt_cidrs` `QUADER_CI_EXCHANGE_RATE_LIMIT_EXEMPT_CIDRS` | list; default `[]` | Client addresses or CIDRs that skip the per-address limiter, for example a runner network behind NAT. They stay bounded by server.max\_in\_flight and the per-subject limiter. |
| `ci.exchange.rate_limit.per_client_ip_burst` `QUADER_CI_EXCHANGE_RATE_LIMIT_PER_CLIENT_IP_BURST` | integer, at least 1; default `100` | Burst of the per-address limiter. |
| `ci.exchange.rate_limit.per_client_ip_per_minute` `QUADER_CI_EXCHANGE_RATE_LIMIT_PER_CLIENT_IP_PER_MINUTE` | integer, at least 1; default `600` | Limiter ci\_exchange\_address: requests per client address (an IPv6 address as its /64) and minute, cluster-wide. |
| `ci.exchange.rate_limit.per_subject_burst` `QUADER_CI_EXCHANGE_RATE_LIMIT_PER_SUBJECT_BURST` | integer, at least 1; default `100` | Burst of the per-subject limiter. |
| `ci.exchange.rate_limit.per_subject_per_minute` `QUADER_CI_EXCHANGE_RATE_LIMIT_PER_SUBJECT_PER_MINUTE` | integer, at least 1; default `300` | Limiter ci\_exchange\_subject: exchanges per CI issuer and subject (the first pin claim, usually project\_id) and minute, cluster-wide. |
| `ci.issuances.retention` `QUADER_CI_ISSUANCES_RETENTION` | duration, 24h to 87600h; default `8760h` | Issuance records whose token expired longer ago than this are deleted by the task ci-issuance-retention. Go durations have no day unit. |
| `ci.issuers` `QUADER_CI_ISSUERS` | list of objects; default `[]` | CI issuers declared here: quader migrate applies them by name with source configuration, in one transaction, and disables the configuration issuers no longer listed; the API and the UI show them read-only. Each entry carries the fields of the issuer API in snake\_case with the same validation and defaults; name, kind and issuer are required. |
| `ci.issuers[].allow_missing_typ` | boolean | Default true: a token without a typ header is accepted. |
| `ci.issuers[].allowed_algorithms` | list | Default \[RS256\]; of RS256, RS384, RS512, PS256, PS384, PS512, ES256, ES384 and EdDSA, never none or an HMAC algorithm. |
| `ci.issuers[].allowed_audiences` | list | Default server.base\_url and npm:\<its host name\>: the aud values accepted, exact strings, at least one. Add a further origin a pipeline uses as its audience. |
| `ci.issuers[].allowed_typ` | list | Default \[JWT\]: the typ header values accepted, compared case-insensitively. |
| `ci.issuers[].available_to_projects` | boolean | Default false: true offers the issuer to the Owners of every project, whose mappings on it then contribute. Switched off, the project mappings of the issuer stay and contribute nothing, and the tokens they gave end. |
| `ci.issuers[].browse_provider` | string | The provider connection of ci.providers the mapping editor's picker browses this CI system with. Left out: the connection of the issuer's kind whose web address is on the host that runs it; empty: none. |
| `ci.issuers[].ca_bundle_ref` | string | A PEM bundle for an instance behind a private CA, beside the system roots: file:/path or env:NAME; never key material. |
| `ci.issuers[].clock_skew_seconds` | integer | Default 60, 0 to 300: the leeway for exp, nbf and iat. |
| `ci.issuers[].description` | string | Free text, at most 1024 characters. |
| `ci.issuers[].discovery_url` | string | Default \<issuer\>/.well-known/openid-configuration. The document's issuer must equal issuer exactly. An https URL without user information. |
| `ci.issuers[].enabled` | boolean | Default true. A disabled issuer refuses every exchange; disabling revokes the unexpired tokens issued through it. |
| `ci.issuers[].environment_claim` | list | Only for kind generic: the claim path of the deployment environment. Left out: the recipe's. |
| `ci.issuers[].exclusive_audience` | boolean | Default true: every element of aud must be an allowed audience, so a token also addressed to another service is refused. |
| `ci.issuers[].issuer` | string | The iss of the CI system's ID tokens, compared exactly, without trailing-slash or case normalization; an https URL, unique; required, never changes. For GitLab the instance's base URL, for GitHub https://token.actions.githubusercontent.com (or the enterprise's), for Bitbucket the workspace's OIDC URL. |
| `ci.issuers[].jwks_uri` | string | Default the jwks\_uri of the discovery document: where the signing keys are fetched; an https URL without user information. |
| `ci.issuers[].kind` | string | gitlab, github, bitbucket or generic; required, never changes. A generic issuer names its CI system with recipe. |
| `ci.issuers[].max_ttl_seconds` | integer | Default none: an upper bound of this issuer's CI tokens in seconds, from ci.token.min\_ttl to ci.token.max\_ttl. |
| `ci.issuers[].name` | string | The issuer's handle in the API, the audit trail and the metrics: ^\[a-z0-9\]\[a-z0-9.\_-\]{1,63}$ except new and provisioning, unique; required, never changes. |
| `ci.issuers[].pin_claims` | list | Default the profile's immutable ID claims (GitLab: project\_id, namespace\_id, job\_project\_id, job\_namespace\_id): the claims a pin may use; for a named kind only a subset of the default. |
| `ci.issuers[].protection_claim` | list | Only for kind generic: the claim path that is true when the CI system confirms the ref is protected. Left out: the recipe's; \[\] names none, and writes then pin repository and branch. |
| `ci.issuers[].public_issuer` | boolean | Default the profile's (true for the named kinds): every mapping must pin an ID claim. False only for a CI of the organization itself, an internal GitLab included: there a read-only mapping may match by path alone, and a path freed by a rename or deletion matches whoever takes it. Never false for https://gitlab.com, https://token.actions.githubusercontent.com, https://codeberg.org/api/actions or https://agent.buildkite.com. |
| `ci.issuers[].recipe` | string | Only for kind generic: the recipe that fills the defaults (forgejo, jenkins, circleci, buildkite, entra, kubernetes). |
| `ci.issuers[].ref_claim` | list | Only for kind generic: the claim path of the branch. Left out: the recipe's. |
| `ci.issuers[].repository_claim` | list | Only for kind generic: the claim path of the repository's immutable ID. Left out: the recipe's. |
| `ci.issuers[].required_claims` | list | Default the profile's (GET /api/v1/ci/profiles; GitLab: iss, aud, exp, iat, jti, sub, project\_id, namespace\_id, project\_path, namespace\_path, ref, ref\_type, ref\_protected, pipeline\_source, pipeline\_id, job\_id, user\_id, user\_login, job\_project\_id). Each must be present and not null; a generic issuer requires at least iss, aud, exp and sub, and an issuer keeps the claims of its profile the fork guard compares (GitLab: project\_id, job\_project\_id). |
| `ci.issuers[].single_use_subject_tokens` | boolean | Default the profile's: true refuses a second exchange of the same ID token. Off for GitLab, whose job has one ID token for its whole run; on for GitHub, whose job requests one per use. |
| `ci.issuers[].tolerated_audiences` | list | Globs of audiences that may stand beside Quader's own in aud without making a token non-exclusive, never alone. Default the profile's (Bitbucket: its workspace audience). |
| `ci.issuers[].use_outbound_proxy` | boolean | Default false: fetch the discovery document and the keys through the installation's outbound proxy. |
| `ci.mappings.cache_safety_ttl` `QUADER_CI_MAPPINGS_CACHE_SAFETY_TTL` | duration, 10s to 24h; default `10m` | SafetyTTL of the in-process copy of the issuers and their mappings. |
| `ci.mappings.max_per_issuer` `QUADER_CI_MAPPINGS_MAX_PER_ISSUER` | integer, 1 to 100000; default `1000` | Most mappings of one CI issuer. |
| `ci.mappings.max_per_project` `QUADER_CI_MAPPINGS_MAX_PER_PROJECT` | integer, 1 to 100000; default `100` | Most mappings of one project's tier on one CI issuer, at most max\_per\_issuer: no project fills the issuer's limit alone. |
| `ci.providers` `QUADER_CI_PROVIDERS` | list of objects; default `[]` | Provider connections: an app registration per provider instance, so users connect their account there to pick pipelines. quader migrate applies them by name; one no longer listed is deleted with the accounts users connected at it. Declared here only: the API and the UI show them read-only. |
| `ci.providers[].api_url` | string | The provider's API, https. Default per kind: https://api.github.com (an Enterprise Server: \<web\_url\>/api/v3), \<web\_url\>/api/v4, https://api.bitbucket.org/2.0, \<web\_url\>/api/v1. |
| `ci.providers[].ca_bundle_ref` | string | A PEM bundle for a provider behind a private CA, beside the system roots: file:/path; never key material. |
| `ci.providers[].client_id` | string | The client ID of the app registered at the provider (a GitHub App, a GitLab application, a Bitbucket OAuth consumer). Empty: users paste a token. Never set for forgejo. |
| `ci.providers[].client_secret_file` | path of a secret file | File with the app's client secret, mounted into the api pods only; required with client\_id. |
| `ci.providers[].kind` | string | github, gitlab, bitbucket or forgejo; required. |
| `ci.providers[].name` | string | The connection's handle in the API, the audit trail and the callback URL /auth/connect/\<name\>/callback: ^\[a-z0-9\]\[a-z0-9.\_-\]{1,63}$, unique; required. |
| `ci.providers[].use_outbound_proxy` | boolean | Default false: call the provider through the installation's outbound proxy. |
| `ci.providers[].web_url` | string | The provider's web address, https: where users sign in. Default per kind: https://github.com, https://gitlab.com, https://bitbucket.org; required for forgejo. |
| `ci.replay.retention_after_expiry` `QUADER_CI_REPLAY_RETENTION_AFTER_EXPIRY` | duration, 1m to 168h; default `15m` | How long a recorded jti is kept after the subject token's exp plus the largest clock skew an issuer can have (5m); at least 1m, so a replica whose clock lags the database's by less than that never accepts a single-use subject token whose row ci-replay-cleanup deleted. |
| `ci.replay.warn_after_exchanges` `QUADER_CI_REPLAY_WARN_AFTER_EXCHANGES` | integer, at least 1; default `10` | From this exchange count of one subject token on, every further exchange of an issuer without single use records ci.exchange.repeated. |
| `ci.signing_keys.cache_safety_ttl` `QUADER_CI_SIGNING_KEYS_CACHE_SAFETY_TTL` | duration, 10s to 24h; default `10m` | SafetyTTL of the in-process copy of the key sets. |
| `ci.signing_keys.default_refresh_interval` `QUADER_CI_SIGNING_KEYS_DEFAULT_REFRESH_INTERVAL` | duration, 1m to 168h; default `1h` | Next refresh of a key set whose response carries no Cache-Control max-age. |
| `ci.signing_keys.fetch_timeout` `QUADER_CI_SIGNING_KEYS_FETCH_TIMEOUT` | duration, 1s to 60s; default `5s` | Timeout of one discovery or key request. |
| `ci.signing_keys.max_refresh_interval` `QUADER_CI_SIGNING_KEYS_MAX_REFRESH_INTERVAL` | duration, 1m to 168h; default `24h` | Upper clamp of the refresh interval. |
| `ci.signing_keys.max_response_bytes` `QUADER_CI_SIGNING_KEYS_MAX_RESPONSE_BYTES` | integer, 4096 to 16777216; default `1048576` | Largest discovery or key response read. |
| `ci.signing_keys.max_stale` `QUADER_CI_SIGNING_KEYS_MAX_STALE` | duration, 1m to 720h; default `24h` | Age of the stored key set after which exchanges answer 503 signing\_keys\_unavailable. |
| `ci.signing_keys.min_refresh_interval` `QUADER_CI_SIGNING_KEYS_MIN_REFRESH_INTERVAL` | duration, 10s to 24h; default `5m` | Lower clamp of the refresh interval; also the retry delay after a failed fetch. |
| `ci.signing_keys.unknown_kid_refresh_interval` `QUADER_CI_SIGNING_KEYS_UNKNOWN_KID_REFRESH_INTERVAL` | duration, 1s to 1h; default `1m` | At most one on-demand fetch per issuer and replica for a token whose kid is unknown. |
| `ci.token.default_ttl` `QUADER_CI_TOKEN_DEFAULT_TTL` | duration, 30s to 6h; default `15m` | Lifetime of a CI token when the request names none. |
| `ci.token.max_ttl` `QUADER_CI_TOKEN_MAX_TTL` | duration, 30s to 6h; default `1h` | Upper bound of every CI token; at most auth.tokens.cit.max\_ttl. |
| `ci.token.min_ttl` `QUADER_CI_TOKEN_MIN_TTL` | duration, 1s to 1h; default `30s` | Shortest lifetime worth issuing; a subject token with less left answers subject\_token\_expires\_too\_soon. |

</details>

## `cleanup`

<details>
<summary>10 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `cleanup.batch_size` `QUADER_CLEANUP_BATCH_SIZE` | integer, 1 to 10000; default `500` | Versions (or files) a run removes or marks in one transaction. |
| `cleanup.error_threshold_percent` `QUADER_CLEANUP_ERROR_THRESHOLD_PERCENT` | integer, 1 to 100; default `10` | A run stops as failed when this share of its removals failed, after at least 100 attempts. |
| `cleanup.history_retention` `QUADER_CLEANUP_HISTORY_RETENTION` | duration, at least 24h; default `2160h` | How long a finished cleanup run is kept. |
| `cleanup.item_detail_retention` `QUADER_CLEANUP_ITEM_DETAIL_RETENTION` | duration, at least 1h; default `720h` | How long the versions a run selected, marked or removed are kept; the run's CSV report is read from them. |
| `cleanup.max_concurrent_runs` `QUADER_CLEANUP_MAX_CONCURRENT_RUNS` | integer, 1 to 100; default `3` | Cleanup runs (previews, applications and executions of marks) that run at the same time across the replicas; further runs wait as queued, and a free slot goes to the project with the fewest running runs. |
| `cleanup.max_kept_items_per_run` `QUADER_CLEANUP_MAX_KEPT_ITEMS_PER_RUN` | integer, 1 to 10000000; default `10000` | Kept versions (or files) one run lists as its items with why a protection kept them; it counts every one, and the ones past this bound only in keptUnlisted. |
| `cleanup.max_run_duration` `QUADER_CLEANUP_MAX_RUN_DURATION` | duration, 1m to 24h; default `2h` | How long one cleanup run may run, counted from its first start; it then stops with stopped-limit and the next run goes on. |
| `cleanup.max_versions_per_run` `QUADER_CLEANUP_MAX_VERSIONS_PER_RUN` | integer, 1 to 10000000; default `100000` | Versions (or files) one run removes or marks before it stops with stopped-limit; the next run goes on from what is left. It also bounds the audit events of one run. |
| `cleanup.min_schedule_interval` `QUADER_CLEANUP_MIN_SCHEDULE_INTERVAL` | duration, 1m to 720h; default `6h` | The shortest time between two runs a permanent cleanup rule's schedule may name; a schedule two of whose fire times in the four years after its save lie closer answers 422 schedule\_too\_frequent. |
| `cleanup.queue_size` `QUADER_CLEANUP_QUEUE_SIZE` | integer, 1 to 10000; default `10` | Cleanup runs of one project that may wait; the instance-wide rules have as many places of their own. A person's further run answers 429 cleanup\_queue\_full and a scheduled one is put off to the next dispatch. |

</details>

## `cluster`

<details>
<summary>6 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `cluster.change_retention` `QUADER_CLUSTER_CHANGE_RETENTION` | duration, at least 1m; default `1h` | Retention of the cluster-change-prune task. |
| `cluster.epoch_max_staleness` `QUADER_CLUSTER_EPOCH_MAX_STALENESS` | duration, at least 15s; default `20s` | The invalidation readiness check; at least the readiness window of R-HA-008. |
| `cluster.epoch_poll_interval` `QUADER_CLUSTER_EPOCH_POLL_INTERVAL` | duration, at least 100ms; default `1s` |  |
| `cluster.flight_lock_ttl` `QUADER_CLUSTER_FLIGHT_LOCK_TTL` | duration, at least 3s; default `30s` | Extended every ttl/3 while the fetch runs. |
| `cluster.lease_retry_interval` `QUADER_CLUSTER_LEASE_RETRY_INTERVAL` | duration, at least 1s; default `15s` |  |
| `cluster.signal_coalesce_window` `QUADER_CLUSTER_SIGNAL_COALESCE_WINDOW` | duration, at least 0s; default `50ms` |  |

</details>

## `conda`

<details>
<summary>1 key</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `conda.virtual_index_interval` `QUADER_CONDA_VIRTUAL_INDEX_INTERVAL` | duration, 10s to 1h; default `1m` | Least time between two builds of the classic index (repodata.json) of one subdir of a virtual Conda repository or of a remote with delivery rules; the old build is served until the next one is stored. |

</details>

## `config_as_code`

<details>
<summary>1 key</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `config_as_code.secrets_dir` `QUADER_CONFIG_AS_CODE_SECRETS_DIR` | string; default `/etc/quader/cac-secrets` | Directory of the files that a secretRef {"file": "\<domain\>/\<name\>"} names: one folder per domain, and a file's value goes only to that domain and the hosts below it. |

</details>

## `content_types`

<details>
<summary>1 key</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `content_types.overrides` `QUADER_CONTENT_TYPES_OVERRIDES` | map; default `{}` | Content types by file-name suffix, added to and replacing Quader's own table of raw downloads, e.g. {".mjs":"text/javascript",".sbom.json":"application/json"}. A key starts with a dot and is compared without case; the longest suffix of a name wins. Every raw download stays an attachment with nosniff and the sandboxing policy whatever its type. As an environment variable the map is JSON. |

</details>

## `database`

<details>
<summary>50 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `database.allow_insecure` `QUADER_DATABASE_ALLOW_INSECURE` | boolean; default `false` | Permits ssl\_mode disable, allow and prefer. |
| `database.backup_role` `QUADER_DATABASE_BACKUP_ROLE` | string; default `""` |  |
| `database.connect_timeout` `QUADER_DATABASE_CONNECT_TIMEOUT` | duration, at least 100ms; default `5s` |  |
| `database.control_host` `QUADER_DATABASE_CONTROL_HOST` | string; default `""` | Control pooler host; empty means host. |
| `database.control_name` `QUADER_DATABASE_CONTROL_NAME` | string; default `""` | Database entry of the control pooler; empty means name. |
| `database.control_port` `QUADER_DATABASE_CONTROL_PORT` | integer, 0 to 65535; default `0` | 0 means port. |
| `database.host` `QUADER_DATABASE_HOST` | string, required | Host name; a comma-separated list is allowed. |
| `database.keepalive.count` `QUADER_DATABASE_KEEPALIVE_COUNT` | integer, at least 1; default `3` |  |
| `database.keepalive.idle` `QUADER_DATABASE_KEEPALIVE_IDLE` | duration; default `15s` |  |
| `database.keepalive.interval` `QUADER_DATABASE_KEEPALIVE_INTERVAL` | duration; default `5s` |  |
| `database.keepalive.user_timeout` `QUADER_DATABASE_KEEPALIVE_USER_TIMEOUT` | duration; default `30s` | Linux TCP\_USER\_TIMEOUT. |
| `database.lease_check_interval` `QUADER_DATABASE_LEASE_CHECK_INTERVAL` | duration, at least 1s; default `5s` |  |
| `database.lease_pool_size` `QUADER_DATABASE_LEASE_POOL_SIZE` | integer, at least 1; default `4` | Concurrent singleton leases per replica. |
| `database.name` `QUADER_DATABASE_NAME` | string, required |  |
| `database.password_file` `QUADER_DATABASE_PASSWORD_FILE` | path of a secret file; default `/var/run/secrets/quader/database/password` |  |
| `database.pool.health_check_period` `QUADER_DATABASE_POOL_HEALTH_CHECK_PERIOD` | duration, at least 1s; default `30s` |  |
| `database.pool.max_conn_idle_time` `QUADER_DATABASE_POOL_MAX_CONN_IDLE_TIME` | duration, at least 1s; default `5m` |  |
| `database.pool.max_conn_lifetime` `QUADER_DATABASE_POOL_MAX_CONN_LIFETIME` | duration, at least 1s; default `30m` |  |
| `database.pool.max_conn_lifetime_jitter` `QUADER_DATABASE_POOL_MAX_CONN_LIFETIME_JITTER` | duration, at least 0s; default `5m` |  |
| `database.pool.max_conns` `QUADER_DATABASE_POOL_MAX_CONNS` | integer, at least 2; default `20` | At least 2: one is the control connection. |
| `database.pool.min_conns` `QUADER_DATABASE_POOL_MIN_CONNS` | integer, at least 0; default `2` |  |
| `database.pooler.mode` `QUADER_DATABASE_POOLER_MODE` | one of `none`, `session`, `transaction`; default `none` |  |
| `database.pooler.server_connections` `QUADER_DATABASE_POOLER_SERVER_CONNECTIONS` | integer, at least 0; default `0` |  |
| `database.port` `QUADER_DATABASE_PORT` | integer, 1 to 65535; default `5432` |  |
| `database.preflight.allow_superuser` `QUADER_DATABASE_PREFLIGHT_ALLOW_SUPERUSER` | boolean; default `false` |  |
| `database.preflight.connection_budget` `QUADER_DATABASE_PREFLIGHT_CONNECTION_BUDGET` | one of `enforce`, `warn`; default `enforce` |  |
| `database.preflight.expected_serving_replicas` `QUADER_DATABASE_PREFLIGHT_EXPECTED_SERVING_REPLICAS` | integer, at least 0; default `0` | The replicas of every Deployment without a lease pool (api, packages and their pools) together. Set by the chart on the migration Job. |
| `database.preflight.expected_web_replicas` `QUADER_DATABASE_PREFLIGHT_EXPECTED_WEB_REPLICAS` | integer, at least 0; default `0` | Deprecated alias of expected\_serving\_replicas, read while that key is 0. |
| `database.preflight.expected_worker_replicas` `QUADER_DATABASE_PREFLIGHT_EXPECTED_WORKER_REPLICAS` | integer, at least 0; default `0` | Set by the chart on the migration Job. |
| `database.preflight.reserved_connections` `QUADER_DATABASE_PREFLIGHT_RESERVED_CONNECTIONS` | integer, at least 0; default `10` |  |
| `database.request_statement_timeout` `QUADER_DATABASE_REQUEST_STATEMENT_TIMEOUT` | duration, at least 100ms; default `5s` | Every database statement of an HTTP request ends after this long and the request answers 503 database\_timeout; jobs and loops run under session.statement\_timeout. At most session.statement\_timeout. |
| `database.retry.initial_backoff` `QUADER_DATABASE_RETRY_INITIAL_BACKOFF` | duration, at least 1ms; default `100ms` |  |
| `database.retry.max_backoff` `QUADER_DATABASE_RETRY_MAX_BACKOFF` | duration, at least 1ms; default `2s` |  |
| `database.retry.max_elapsed` `QUADER_DATABASE_RETRY_MAX_ELAPSED` | duration, at least 1s; default `30s` | Request deadlines may cut it shorter. |
| `database.schema` `QUADER_DATABASE_SCHEMA` | string; default `quader` |  |
| `database.server_keepalive.count` `QUADER_DATABASE_SERVER_KEEPALIVE_COUNT` | integer, at least 1; default `6` |  |
| `database.server_keepalive.idle` `QUADER_DATABASE_SERVER_KEEPALIVE_IDLE` | duration; default `1m` |  |
| `database.server_keepalive.interval` `QUADER_DATABASE_SERVER_KEEPALIVE_INTERVAL` | duration; default `10s` |  |
| `database.session.client_connection_check_interval` `QUADER_DATABASE_SESSION_CLIENT_CONNECTION_CHECK_INTERVAL` | duration, at least 100ms; default `1s` | PostgreSQL's client\_connection\_check\_interval: a statement whose client went away ends within it. Through a transaction-mode pooler a role default, like the other session settings. |
| `database.session.idle_in_transaction_session_timeout` `QUADER_DATABASE_SESSION_IDLE_IN_TRANSACTION_SESSION_TIMEOUT` | duration; default `1m` |  |
| `database.session.lock_timeout` `QUADER_DATABASE_SESSION_LOCK_TIMEOUT` | duration; default `5s` |  |
| `database.session.statement_timeout` `QUADER_DATABASE_SESSION_STATEMENT_TIMEOUT` | duration; default `30s` |  |
| `database.session_host` `QUADER_DATABASE_SESSION_HOST` | string; default `""` | Direct host for session-scoped connections; empty means host. |
| `database.session_port` `QUADER_DATABASE_SESSION_PORT` | integer, 0 to 65535; default `0` | 0 means port. |
| `database.ssl_cert_file` `QUADER_DATABASE_SSL_CERT_FILE` | string; default `""` |  |
| `database.ssl_key_file` `QUADER_DATABASE_SSL_KEY_FILE` | path of a secret file; default `""` |  |
| `database.ssl_mode` `QUADER_DATABASE_SSL_MODE` | one of `verify-full`, `verify-ca`, `require`, `disable`, `allow`, `prefer`; default `verify-full` |  |
| `database.ssl_root_cert_file` `QUADER_DATABASE_SSL_ROOT_CERT_FILE` | string; default `""` |  |
| `database.target_session_attrs` `QUADER_DATABASE_TARGET_SESSION_ATTRS` | one of `read-write`, `primary`, `any`; default `read-write` |  |
| `database.username_file` `QUADER_DATABASE_USERNAME_FILE` | path of a secret file; default `/var/run/secrets/quader/database/username` |  |

</details>

## `deb`

<details>
<summary>4 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `deb.by_hash_keep` `QUADER_DEB_BY_HASH_KEEP` | duration, 10m to 168h; default `1h` | How long the files of a superseded index generation stay served by hash, so a client that read InRelease before a build can still fetch the index files it names; at least three generations are kept in any case. |
| `deb.index_delay` `QUADER_DEB_INDEX_DELAY` | duration, 1s to 60s; default `2s` | Time a change of a suite waits before the build of its indexes starts, so a burst of uploads is one build. The delay bound of an upload to its published index is this value plus 5 s (jobs.poll\_interval more while Valkey is unavailable). At least 1 s, because a Release Date and a signature time trail the database clock by a minute and a build per second is the most a suite can publish. |
| `deb.index_wait_max` `QUADER_DEB_INDEX_WAIT_MAX` | duration, 1s to 120s; default `30s` | The longest wait of an index state read with waitFor; a longer request answers with the state it has reached. The wait ends at nine tenths of api.handler\_timeout at the latest, so the read answers before that bound cuts it off. |
| `deb.virtual_index_interval` `QUADER_DEB_VIRTUAL_INDEX_INTERVAL` | duration, 10s to 1h; default `1m` | Least time between two builds of a virtual repository's indexes that a local member's publication triggers; a change of the members or the settings builds without this delay. |

</details>

## `health`

<details>
<summary>8 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `health.check_interval` `QUADER_HEALTH_CHECK_INTERVAL` | duration, at least 100ms; default `5s` |  |
| `health.check_timeout` `QUADER_HEALTH_CHECK_TIMEOUT` | duration, at least 100ms; default `2s` |  |
| `health.database_outage_grace` `QUADER_HEALTH_DATABASE_OUTAGE_GRACE` | duration, at least 0s; default `20s` | A replica that was ready stays ready while PostgreSQL has been unreachable for less than this; 0 disables it. Must be below database.retry.max\_elapsed. |
| `health.failure_threshold` `QUADER_HEALTH_FAILURE_THRESHOLD` | integer, at least 1; default `2` |  |
| `health.require_object_store` `QUADER_HEALTH_REQUIRE_OBJECT_STORE` | boolean; default `false` | True makes the object store gate readiness continuously. |
| `health.shutdown_drain_delay` `QUADER_HEALTH_SHUTDOWN_DRAIN_DELAY` | duration, at least 0s; default `5s` | Must exceed the edge's endpoint removal time. |
| `health.success_threshold` `QUADER_HEALTH_SUCCESS_THRESHOLD` | integer, at least 1; default `1` | Consecutive passes before a failing check passes again. Each pass above 1 delays the end of a failure, or of degraded, by one interval of that check (check\_interval; valkey.health\_check\_interval for Valkey). |
| `health.watchdog_timeout` `QUADER_HEALTH_WATCHDOG_TIMEOUT` | duration, at least 1s; default `2m` | Bound for the watched loops of liveness. |

</details>

## `huggingface`

<details>
<summary>1 key</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `huggingface.xet_read_threshold` `QUADER_HUGGINGFACE_XET_READ_THRESHOLD` | size, 1MiB to 50GB; default `50GB` | Size above which the HEAD and the GET of a Hugging Face file carry the Xet signals (X-Xet-Hash, Link rel=xet-auth), so that hf with hf\_xet reads it by Xet; a file at or below it is read by plain HTTP. The default is huggingface\_hub's own limit of a plain-HTTP download, 50,000,000,000 bytes. |

</details>

## `jobs`

<details>
<summary>20 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `jobs.exclude_queues` `QUADER_JOBS_EXCLUDE_QUEUES` | list; default `[]` | Queues this worker does not claim; empty: none. Mutually exclusive with queues. As an environment variable the list is written as JSON, for example QUADER\_JOBS\_EXCLUDE\_QUEUES='\["index","mirror"\]'. |
| `jobs.heartbeat_interval` `QUADER_JOBS_HEARTBEAT_INTERVAL` | duration, at least 1s; default `15s` |  |
| `jobs.lease_duration` `QUADER_JOBS_LEASE_DURATION` | duration, at least 1s; default `1m` |  |
| `jobs.poll_interval` `QUADER_JOBS_POLL_INTERVAL` | duration, at least 100ms; default `2s` |  |
| `jobs.queues` `QUADER_JOBS_QUEUES` | list; default `[]` | Queues this worker claims; empty: every queue. Mutually exclusive with exclude\_queues. As an environment variable the list is written as JSON, for example QUADER\_JOBS\_QUEUES='\["index"\]'. |
| `jobs.retention` `QUADER_JOBS_RETENTION` | duration, at least 1h; default `720h` | How long finished jobs are kept. |
| `jobs.schedule_tick` `QUADER_JOBS_SCHEDULE_TICK` | duration, at least 1s; default `10s` |  |
| `jobs.workers.contents` `QUADER_JOBS_WORKERS_CONTENTS` | integer, at least 0; default `4` | The reads of a stored package's contents, the jobs deb-contents and conda-link-scripts: a queue of its own, so that many large uploads delay only other contents reads, never the default queue's work. |
| `jobs.workers.default` `QUADER_JOBS_WORKERS_DEFAULT` | integer, at least 0; default `4` |  |
| `jobs.workers.delivery` `QUADER_JOBS_WORKERS_DELIVERY` | integer, at least 0; default `8` | Webhook deliveries (P1). |
| `jobs.workers.dispatch` `QUADER_JOBS_WORKERS_DISPATCH` | integer, at least 0; default `1` | The tasks that queue the work of other queues every minute, mirror-dispatch, remote-downloads-dispatch, cleanup-dispatch, deb-index-refresh and rpm-index-refresh: a queue of its own, so that an hours-long task of the queue maintenance (the orphan sweep, gc-full, a scrub) never holds back the mirror passes, the download queues, the cleanup runs and the Debian index builds they start; each run takes seconds, so one slot is enough. |
| `jobs.workers.downloads` `QUADER_JOBS_WORKERS_DOWNLOADS` | integer, at least 0; default `4` | The runs of the download queues of remote repositories, the job remote-download: a queue of its own, so that downloads ahead of a client never wait behind the default queue's work; each run takes one of its repository's background slots. |
| `jobs.workers.index` `QUADER_JOBS_WORKERS_INDEX` | integer, at least 0; default `2` |  |
| `jobs.workers.journal` `QUADER_JOBS_WORKERS_JOURNAL` | integer, at least 0; default `1` | The shipper of the revocation journal, the job revocation-journal-ship: a queue of its own, so that an access removal reaches object storage within backup.revocation\_journal.ship\_interval and never waits behind an hours-long task of the queue maintenance (the orphan sweep, gc-full, a scrub) or behind the dispatchers; two runs never overlap, so one slot is enough. |
| `jobs.workers.maintenance` `QUADER_JOBS_WORKERS_MAINTENANCE` | integer, at least 0; default `1` |  |
| `jobs.workers.malware` `QUADER_JOBS_WORKERS_MALWARE` | integer, at least 0; default `1` | The malware scanning's job and its database task: one job at a time in the installation, the scan controller, keeps its calls in flight to the malware scanner replicas (malware.controller.max\_in\_flight at most), so one slot is enough. |
| `jobs.workers.mirror` `QUADER_JOBS_WORKERS_MIRROR` | integer, at least 0; default `2` | The passes of mirrored remote repositories and their dispatch. |
| `jobs.workers.signatures` `QUADER_JOBS_WORKERS_SIGNATURES` | integer, at least 0; default `1` | The jobs of the signatures on artifacts, signature-verify and signature-trust, and the task signature-trust-root: a queue of its own, so neither the malware scanning nor the advisory sync waits behind a backlog of signatures; one job keeps signatures.concurrency checks in flight, so one slot is enough. |
| `jobs.workers.signing` `QUADER_JOBS_WORKERS_SIGNING` | integer, at least 0; default `1` | The job signing and its task: a queue of its own, so that a signature of a publish never waits behind the verification of signatures; one job keeps signing.concurrency operations in flight, so one slot is enough. |
| `jobs.workers.vuln` `QUADER_JOBS_WORKERS_VULN` | integer, at least 0; default `1` | The advisory sync. |

</details>

## `limits`

<details>
<summary>7 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `limits.flush_interval` `QUADER_LIMITS_FLUSH_INTERVAL` | duration, at least 100ms; default `1s` | How often a replica carries the bytes and refused requests it counted to the counters in Valkey. |
| `limits.pacing.min_bytes_per_second` `QUADER_LIMITS_PACING_MIN_BYTES_PER_SECOND` | integer, at least 1024; default `65536` | Every download proceeds at least at this rate, whatever its share, so no client's idle timeout fires. |
| `limits.parallel.lease` `QUADER_LIMITS_PARALLEL_LEASE` | duration, at least 10s; default `1m` | How long a transfer's lease of the figure parallelTransfers holds its place without a renewal; a crashed replica's leases end after it. |
| `limits.parallel.wait` `QUADER_LIMITS_PARALLEL_WAIT` | duration; default `10s` | How long a transfer beyond the figure parallelTransfers waits for a free place before it answers 429; 0 answers at once. |
| `limits.usage.flush_interval` `QUADER_LIMITS_USAGE_FLUSH_INTERVAL` | duration, at least 1s; default `10s` | How often a replica writes its usage buffer to PostgreSQL. |
| `limits.usage.max_buffered_keys` `QUADER_LIMITS_USAGE_MAX_BUFFERED_KEYS` | integer, at least 1000; default `100000` | Rows a replica's usage buffer holds; beyond, a new key is merged into an overflow row. |
| `limits.usage.summary_retention` `QUADER_LIMITS_USAGE_SUMMARY_RETENTION` | duration, at least 24h; default `9600h` | How long the daily sums without a person are kept (400 days). |

</details>

## `log`

<details>
<summary>10 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `log.add_source` `QUADER_LOG_ADD_SOURCE` | boolean; default `false` |  |
| `log.format` `QUADER_LOG_FORMAT` | one of `json`, `text`; default `json` |  |
| `log.level` `QUADER_LOG_LEVEL` | one of `debug`, `info`, `warn`, `error`; default `info` | Level of Quader's own messages and of the upstream log. The request log (log.request.enabled) and the log copy of the audit trail are written whatever it says. |
| `log.levels` `QUADER_LOG_LEVELS` | map; default `{}` | Per-component level, e.g. {"proxy":"debug"}. |
| `log.override_max_duration` `QUADER_LOG_OVERRIDE_MAX_DURATION` | duration, at least 1m; default `24h` |  |
| `log.request.enabled` `QUADER_LOG_REQUEST_ENABLED` | boolean; default `true` |  |
| `log.request.ops_listener` `QUADER_LOG_REQUEST_OPS_LISTENER` | boolean; default `false` | Also log probe and metrics requests. |
| `log.request.redact_query_params` `QUADER_LOG_REQUEST_REDACT_QUERY_PARAMS` | list; default `["token","access_token","password","secret","sig","signature","X-Amz-Signature","X-Amz-Credential","X-Amz-Security-Token","X-Goog-Signature","X-Goog-Credential","validate_token","verify","jwt","hmac","cf_sign"]` | Query parameters whose value is redacted in the request path and in logged URLs. |
| `log.ring_buffer_bytes` `QUADER_LOG_RING_BUFFER_BYTES` | size, at least 0; default `8MiB` | Upper bound of the bytes the ring buffer holds; the oldest records go first. A record above 16 KiB is kept as a stub. |
| `log.ring_buffer_records` `QUADER_LOG_RING_BUFFER_RECORDS` | integer, at least 0; default `5000` |  |

</details>

## `maintenance`

<details>
<summary>1 key</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `maintenance.tasks` `QUADER_MAINTENANCE_TASKS` | map; default `{"backup-check":{"Enabled":true,"Schedule":"40 5 * * *"},"cleanup-dispatch":{"Enabled":true,"Schedule":"* * * * *"},"conan-sweep":{"Enabled":true,"Schedule":"35 3 * * *"},"gc":{"Enabled":true,"Schedule":"*/30 * * * *"},"gc-full":{"Enabled":true,"Schedule":"0 2 * * 0"},"limits-cleanup":{"Enabled":true,"Schedule":"25 3 * * *"},"maven-sweep":{"Enabled":true,"Schedule":"30 * * * *"},"oci-sweep":{"Enabled":true,"Schedule":"0 * * * *"},"ollama-sweep":{"Enabled":true,"Schedule":"45 * * * *"},"orphan-sweep":{"Enabled":true,"Schedule":"0 5 * * 6"},"quota-watch":{"Enabled":true,"Schedule":"* * * * *"},"remote-downloads-dispatch":{"Enabled":true,"Schedule":"* * * * *"},"remote-examination-cleanup":{"Enabled":true,"Schedule":"0 4 * * *"},"scrub":{"Enabled":true,"Schedule":"7 * * * *"},"sidecar-sweep":{"Enabled":true,"Schedule":"*/10 * * * *"},"storage-reconcile":{"Enabled":true,"Schedule":"* * * * *"},"storage-summary":{"Enabled":true,"Schedule":"17 * * * *"},"vuln-dismissal-expiry":{"Enabled":true,"Schedule":"13 * * * *"},"vuln-findings-retention":{"Enabled":true,"Schedule":"50 3 * * *"},"vuln-image-scan":{"Enabled":true,"Schedule":"*/5 * * * *"},"vuln-sync-eol":{"Enabled":true,"Schedule":"29 */6 * * *"},"vuln-sync-epss":{"Enabled":true,"Schedule":"37 */6 * * *"},"vuln-sync-grype-db":{"Enabled":true,"Schedule":"53 */6 * * *"},"vuln-sync-kev":{"Enabled":true,"Schedule":"41 */6 * * *"},"vuln-sync-osv":{"Enabled":true,"Schedule":"*/15 * * * *"},"vuln-sync-osv-full":{"Enabled":true,"Schedule":"17 3 * * 0"},"vuln-sync-trivy-db":{"Enabled":true,"Schedule":"23 */6 * * *"}}` |  |

</details>

## `malware`

<details>
<summary>31 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `malware.controller.max_in_flight` `QUADER_MALWARE_CONTROLLER_MAX_IN_FLIGHT` | integer, 1 to 4096; default `256` | Calls the scan controller, the one job malware-scan of the installation, has open at most, whatever the replicas offer: the replicas the host of malware.scanner.url lists times malware.scanner.slots, one slot kept for blobs a download waits for. Model checks that outlast their calls have as many places again. It bounds the worker, not the scanning; 256 is 128 replicas of the default 2 slots. |
| `malware.database.max_file_size` `QUADER_MALWARE_DATABASE_MAX_FILE_SIZE` | size, at least 1MiB; default `512MiB` | Largest file of a signature database the task reads; a larger one is refused database\_invalid. |
| `malware.database.repository` `QUADER_MALWARE_DATABASE_REPOSITORY` | string; default `""` | With the source repository: the qualified name \<projectKey\>/\<repoKey\> of the local generic repository an administrator fills (example ops/clamav-db). Only ClamAV's signed containers are taken; an unsigned .cud there is refused database\_invalid. Not read with the source updater. |
| `malware.database.source` `QUADER_MALWARE_DATABASE_SOURCE` | one of `updater`, `repository`; default `updater` | Where the database task takes the signature database from: updater, the Deployment malware-updater-freshclam that fetches ClamAV's whole signed containers and that the worker asks every 30 minutes over malware.updater; repository, a local generic repository of an own project that an administrator fills by hand with the files of cvdupdate, for an installation without a way to ClamAV's network, where the chart renders no updater and the settings page shows the commands. |
| `malware.database.stale_after` `QUADER_MALWARE_DATABASE_STALE_AFTER` | duration, 1h to 8760h; default `48h` | A database whose build time is older than this makes the scanning stale: scanning goes on with it, the settings page says so and QuaderMalwareDatabaseStale fires. |
| `malware.download_wait` `QUADER_MALWARE_DOWNLOAD_WAIT` | duration, 0s to 60s; default `25s` | How long a download of content that is not checked yet waits for its verdict where the gate is strict, counted from the request's arrival; then 503 malware\_check\_pending with Retry-After. The default keeps the whole answer inside apt's 30-second timeout. |
| `malware.enabled` `QUADER_MALWARE_ENABLED` | boolean; default `true` | false: no scan, no verdict and no gate: nothing is refused for malware and the stored verdicts stay as they are. With the scanning on and the switch Only checked artifacts can be downloaded off (the default), only content found infected is refused. |
| `malware.max_attempts` `QUADER_MALWARE_MAX_ATTEMPTS` | integer, 1 to 100; default `5` | Attempts at a scan that ends for a reason that may pass (blob\_missing, timeout, scan\_failed, scanner\_lost, clamd\_lost); after the last the blob is failed, refused under the switch, and scanned again once its scan pressure reaches the cycle of the rescan settings. |
| `malware.max_size` `QUADER_MALWARE_MAX_SIZE` | size, at least 1KiB; default `4GiB` | Largest blob scanned at all; a larger one is unscannable too\_large without a call, refused under the switch until an instance auditor releases it. The worker checks it before the call and the malware scanner before it reads. |
| `malware.max_waiting` `QUADER_MALWARE_MAX_WAITING` | integer, 1 to 100000; default `512` | Downloads one replica holds waiting for a verdict, one caller (the principal, else the client's address) at most an eighth of them; a further one is answered 503 malware\_check\_pending at once. |
| `malware.read_timeout` `QUADER_MALWARE_READ_TIMEOUT` | duration, 1m to 1h; default `10m` | The malware scanner's read of one blob through the scan listener. The worker's call has the deadline read\_timeout plus twice scanner.scan\_timeout plus 1m; the blob token of a call lives read\_timeout plus twice scanner.scan\_timeout, an hour at most. |
| `malware.run_slice` `QUADER_MALWARE_RUN_SLICE` | duration, 10s to 24h; default `10m` | How long one job keeps its slot on the queue malware before the rest of the work goes to the next job; a call in flight is finished first. |
| `malware.scan_listener.client_name` `QUADER_MALWARE_SCAN_LISTENER_CLIENT_NAME` | string; default `""` | The name the scan listener's malware routes (the blob and the signature database) require in a client certificate, listed exactly among its DNS names, so that no other kind of pod the listener admits reads them. It must be one of server.scan\_clients when that list is set. Empty: the routes admit whatever the listener admits (the role all, and an installation that has not set it). The chart sets \<fullname\>-malware-scanner-clamav.\<namespace\>.svc. |
| `malware.scan_listener.server_name` `QUADER_MALWARE_SCAN_LISTENER_SERVER_NAME` | string; default `""` | The name the malware scanner and the updater require in the scan listener's certificate, which must chain to server.internal\_tls.ca\_file and list it exactly among its DNS names; empty is the host of url. The chart sets \<fullname\>-packages.\<namespace\>.svc, the name of packages. |
| `malware.scan_listener.updater_client_name` `QUADER_MALWARE_SCAN_LISTENER_UPDATER_CLIENT_NAME` | string; default `""` | The name the scan listener's signature database routes admit besides client\_name: the updater's, for its seed, and the name by which the listener records the updater's report of itself as the kind freshclam. The blob route never admits it. It must differ from client\_name and be one of server.scan\_clients when that list is set. The chart sets \<fullname\>-malware-updater-freshclam.\<namespace\>.svc while it renders the updater. |
| `malware.scan_listener.url` `QUADER_MALWARE_SCAN_LISTENER_URL` | string; default `""` | The scan listener of packages, an origin: https://\<fullname\>-packages-scan.\<namespace\>.svc:8082 in the chart, which sets it. Required in a malware scanner and in the updater (the role scanner of the kinds clamav and freshclam); no other role reads it, and the role all builds neither. Neither reads another address: a call cannot point them elsewhere. |
| `malware.scanner.client_name` `QUADER_MALWARE_SCANNER_CLIENT_NAME` | string; default `""` | The name the malware scanner's listener requires in a client certificate, listed exactly among its DNS names: the worker's. Required in a malware scanner while server.tls serves TLS; empty in the role all, where the CA alone admits. The chart sets \<fullname\>-worker.\<namespace\>.svc. |
| `malware.scanner.max_entries` `QUADER_MALWARE_SCANNER_MAX_ENTRIES` | integer, at least 1; default `5000000` | Entries the malware scanner's own unpacking reads from one blob; content past it is unscannable limits\_exceeded. It also bounds the files the model check reads in one blob's archives. |
| `malware.scanner.max_file_size` `QUADER_MALWARE_SCANNER_MAX_FILE_SIZE` | size, at least 1KiB; default `1GiB` | Largest part handed to clamd whole, and clamd's MaxFileSize and StreamMaxLength; the scanner unpacks every tar, cpio and ar archive and every compressed stream it reads whatever its size, and a larger part it does not open is unscannable limits\_exceeded, except a model file, bare, in an uncompressed tar or stored in a zip, which the model check reads in its place. At most 2GiB less one byte: ClamAV scans nothing larger. |
| `malware.scanner.max_files` `QUADER_MALWARE_SCANNER_MAX_FILES` | integer, 1 to 2147483647; default `1000000` | clamd's MaxFiles: the files clamd reads of one part, those of archives inside it included; more is unscannable limits\_exceeded. clamd's memory and the time of a scan grow with the files: two scans at once of a million files of a few bytes stayed within a memory limit of 1.5 GiB (measured); with a higher value raise malwareScannerClamav.clamd.resources.limits.memory. |
| `malware.scanner.max_scan_size` `QUADER_MALWARE_SCANNER_MAX_SCAN_SIZE` | size, at least 1KiB; default `2GiB` | clamd's MaxScanSize: what it unpacks of one part; content past it is unscannable limits\_exceeded. At least max\_file\_size. |
| `malware.scanner.max_uncompressed_size` `QUADER_MALWARE_SCANNER_MAX_UNCOMPRESSED_SIZE` | size, at least 1KiB; default `32GiB` | Bytes the malware scanner's own unpacking produces from one blob: what its compressed streams and the members of its zips unpack to, and the holes of sparse files in its tars; content past it is unscannable limits\_exceeded. It also bounds what the model check decompresses of one compressed joblib file, and what it reads of the files in one blob's archives. |
| `malware.scanner.scan_timeout` `QUADER_MALWARE_SCANNER_SCAN_TIMEOUT` | duration, 10s to 1h; default `5m` | clamd's MaxScanTime for one part, and the malware scanner's bound on the work of one call after its read; a call past it ends timeout. The read of the members of a zip has what is left of the call, and this time at least; past it the content is unscannable limits\_exceeded. |
| `malware.scanner.server_name` `QUADER_MALWARE_SCANNER_SERVER_NAME` | string; default `""` | The name the worker requires in the malware scanner's certificate, which must chain to server.internal\_tls.ca\_file and list it exactly among its DNS names, no wildcard standing for it; empty is the host of url. The chart sets \<fullname\>-malware-scanner-clamav.\<namespace\>.svc, the name of the malware scanner's own pair. |
| `malware.scanner.slots` `QUADER_MALWARE_SCANNER_SLOTS` | integer, 1 to 64; default `2` | Calls one malware scanner runs at a time, and clamd's MaxThreads; the scan controller sends each replica at most this many, and a call while every slot holds one is answered 503 scanner\_busy. One clamd serves every slot of its pod, so more than one slot lets the artifacts scanned at the same time reach each other through a taken-over clamd. Each slot needs 576 MiB of the malware scanner's own memory, the most the unpacking of one artifact holds: the chart refuses more slots than malwareScannerClamav.resources.limits.memory holds, and without the chart the malware scanner logs an error at its start. |
| `malware.scanner.socket` `QUADER_MALWARE_SCANNER_SOCKET` | string; default `/run/clamd/clamd.sock` | The Unix socket of the clamd beside the malware scanner, on the volume the two containers share. |
| `malware.scanner.url` `QUADER_MALWARE_SCANNER_URL` | string; default `""` | The malware scanners' listener, an origin: https://\<fullname\>-malware-scanner-clamav-pods.\<namespace\>.svc:8080 in the chart, which sets it; its host is a headless Service, which the scan controller resolves every 10 seconds to the ready replicas and calls each by its address. Empty: the worker's job makes no call and its check malwareScannerClamav reports why; the blobs wait pending. |
| `malware.updater.client_name` `QUADER_MALWARE_UPDATER_CLIENT_NAME` | string; default `""` | The name the updater's listener requires in a client certificate, listed exactly among its DNS names: the worker's. Required in the updater while server.tls serves TLS. The chart sets \<fullname\>-worker.\<namespace\>.svc. |
| `malware.updater.directory` `QUADER_MALWARE_UPDATER_DIRECTORY` | string; default `/var/lib/clamav` | In the updater: the directory freshclam writes and the updater seeds, lists and serves, the volume its two containers share. Read by the updater only. |
| `malware.updater.server_name` `QUADER_MALWARE_UPDATER_SERVER_NAME` | string; default `""` | The name the worker requires in the updater's certificate, which must chain to server.internal\_tls.ca\_file and list it exactly among its DNS names; empty is the host of url. The chart sets \<fullname\>-malware-updater-freshclam.\<namespace\>.svc, the name of the updater's own pair. |
| `malware.updater.url` `QUADER_MALWARE_UPDATER_URL` | string; default `""` | The updater's listener, an origin: https://\<fullname\>-malware-updater-freshclam.\<namespace\>.svc:8080 in the chart, which sets it. Empty with the source updater: the database task imports nothing and the check malwareUpdaterFreshclam reports the reason no\_updater, which does not gate. |

</details>

## `metrics`

<details>
<summary>10 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `metrics.auth` `QUADER_METRICS_AUTH` | one of `none`, `static`; default `none` |  |
| `metrics.bearer_token_file` `QUADER_METRICS_BEARER_TOKEN_FILE` | path of a secret file; default `""` |  |
| `metrics.db_gauge_interval` `QUADER_METRICS_DB_GAUGE_INTERVAL` | duration, at least 1s; default `30s` |  |
| `metrics.db_query_histograms` `QUADER_METRICS_DB_QUERY_HISTOGRAMS` | boolean; default `false` |  |
| `metrics.enabled` `QUADER_METRICS_ENABLED` | boolean; default `true` |  |
| `metrics.label_limits.repository` `QUADER_METRICS_LABEL_LIMITS_REPOSITORY` | integer, at least 0; default `500` |  |
| `metrics.label_limits.subscription` `QUADER_METRICS_LABEL_LIMITS_SUBSCRIPTION` | integer, at least 0; default `100` |  |
| `metrics.native_histograms` `QUADER_METRICS_NATIVE_HISTOGRAMS` | boolean; default `false` |  |
| `metrics.repository_label_include` `QUADER_METRICS_REPOSITORY_LABEL_INCLUDE` | list; default `[]` | Selectors of an instance context, such as web/npm-\* or \*/nuget-\*, that give the repositories they match a series of their own before the others; a repository is named by its qualified name \<projectKey\>/\<repoKey\>, a bare key stops startup. |
| `metrics.slow_query_threshold` `QUADER_METRICS_SLOW_QUERY_THRESHOLD` | duration, at least 0s; default `500ms` |  |

</details>

## `migrate`

<details>
<summary>3 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `migrate.advisory_lock_wait` `QUADER_MIGRATE_ADVISORY_LOCK_WAIT` | duration, at least 1s; default `5m` | How long to wait for another migrator. |
| `migrate.ddl_lock_retries` `QUADER_MIGRATE_DDL_LOCK_RETRIES` | integer, at least 1; default `20` |  |
| `migrate.ddl_lock_timeout` `QUADER_MIGRATE_DDL_LOCK_TIMEOUT` | duration, at least 100ms; default `5s` |  |

</details>

## `npm`

<details>
<summary>9 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `npm.abbreviated_time` `QUADER_NPM_ABBREVIATED_TIME` | boolean; default `true` | Add the time map to abbreviated package documents, which pnpm and Yarn need for release-age policies. |
| `npm.document_max_age` `QUADER_NPM_DOCUMENT_MAX_AGE` | duration, 0s to 24h; default `0s` | max-age of the Cache-Control header of package documents; 0 makes clients revalidate every time, which a 304 makes cheap. |
| `npm.publish.manifest_consistency` `QUADER_NPM_PUBLISH_MANIFEST_CONSISTENCY` | one of `reject`, `warn`; default `reject` | A request manifest that differs from the tarball's package.json: reject answers 400 npm\_manifest\_mismatch, warn audits the difference, accepts the publish and stores the request's manifest. |
| `npm.publish.max_tar_entries` `QUADER_NPM_PUBLISH_MAX_TAR_ENTRIES` | integer, 1 to 10000000; default `100000` | Most entries in one tarball. |
| `npm.publish.max_tarball_size` `QUADER_NPM_PUBLISH_MAX_TARBALL_SIZE` | size, at least 1KiB; default `256MiB` | Largest tarball of a publish; at most storage.upload.max\_size. |
| `npm.publish.max_unpacked_size` `QUADER_NPM_PUBLISH_MAX_UNPACKED_SIZE` | size, at least 1KiB; default `2GiB` | Largest sum of the unpacked entry sizes of a tarball. |
| `npm.publish.retry_window` `QUADER_NPM_PUBLISH_RETRY_WINDOW` | duration, 0s to 24h; default `10m` | How long a repeated publish of identical bytes is acknowledged as the first one; 0s turns the acknowledgement off. |
| `npm.trusted_publishing.enabled` `QUADER_NPM_TRUSTED_PUBLISHING_ENABLED` | boolean; default `true` | Serve the trusted-publishing exchange at the host root and below every npm registry URL; false answers it as an endpoint quader does not implement. |
| `npm.trusted_publishing.token_ttl` `QUADER_NPM_TRUSTED_PUBLISHING_TOKEN_TTL` | duration, 1s to 6h; default `15m` | Requested lifetime of the package-bound CI token; the bounds of the CI token lifetime still cut it, and it must not be below ci.token.min\_ttl. |

</details>

## `nuget`

<details>
<summary>11 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `nuget.archive.max_compression_ratio` `QUADER_NUGET_ARCHIVE_MAX_COMPRESSION_RATIO` | integer, 1 to 100; default `100` | Largest compression ratio of an entry read into memory; at most the 100:1 of R-ARCH-028. |
| `nuget.archive.max_entries` `QUADER_NUGET_ARCHIVE_MAX_ENTRIES` | integer, 1 to 1000000; default `65535` | Most entries the central directory of a package may declare. |
| `nuget.archive.max_nuspec_bytes` `QUADER_NUGET_ARCHIVE_MAX_NUSPEC_BYTES` | size, 1KiB to 1MiB; default `1MiB` | Largest .nuspec of a package; at most the 1 MiB of R-ARCH-028. |
| `nuget.archive.max_uncompressed_bytes` `QUADER_NUGET_ARCHIVE_MAX_UNCOMPRESSED_BYTES` | size, 1MiB to 1TiB; default `4GiB` | Largest sum of the declared sizes of all entries of a package. |
| `nuget.registration.inline_below` `QUADER_NUGET_REGISTRATION_INLINE_BELOW` | integer, 1 to 100000; default `128` | A package with fewer visible versions has every page inlined in its registration index; with more, the pages are fetched from their own URL. |
| `nuget.registration.page_size` `QUADER_NUGET_REGISTRATION_PAGE_SIZE` | integer, 1 to 1000; default `64` | Versions per registration page. |
| `nuget.search.default_take` `QUADER_NUGET_SEARCH_DEFAULT_TAKE` | integer, 1 to 1000; default `20` | Results of a search that names no take. |
| `nuget.search.max_skip` `QUADER_NUGET_SEARCH_MAX_SKIP` | integer, 0 to 1000000; default `3000` | Largest skip; a larger one answers 400. |
| `nuget.search.max_take` `QUADER_NUGET_SEARCH_MAX_TAKE` | integer, 1 to 10000; default `1000` | Largest take; a larger one is clamped. |
| `nuget.search.remote_result_ttl` `QUADER_NUGET_SEARCH_REMOTE_RESULT_TTL` | duration, 0s to 1h; default `1m` | How long the answer of a forwarded search is kept; 0s keeps none. The engine cuts it to one hour. |
| `nuget.search.virtual_merge_window` `QUADER_NUGET_SEARCH_VIRTUAL_MERGE_WINDOW` | integer, 1 to 10000; default `1000` | How many results of each member a search through a virtual repository merges; positions beyond it answer an empty data. |

</details>

## `oci`

<details>
<summary>3 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `oci.token_lifetime` `QUADER_OCI_TOKEN_LIFETIME` | duration, 60s to 3600s; default `5m` | Lifetime of a registry token; never beyond the expiry of the Quader token it was issued for. A longer lifetime widens the window in which a leaked registry token is usable while its Quader token stays valid. Revoking the Quader token or disabling its owner ends its registry tokens within auth.revocation\_bound, and every request is decided again on the current grants. |
| `oci.unreferenced_blob_grace` `QUADER_OCI_UNREFERENCED_BLOB_GRACE` | duration, at least 1m; default `24h` | Age a blob of an image name or of an Ollama model name must have before the sweep removes it for being referenced by no manifest of the name; must exceed storage.uploads.session\_max\_age, so a blob pushed before its manifest is never taken. |
| `oci.untagged_manifest_retention` `QUADER_OCI_UNTAGGED_MANIFEST_RETENTION` | duration; default `0s` | How long a manifest of a local repository that no tag reaches any more stays, counted from the later of the sweep finding it untagged and its last pull by digest; then oci-sweep removes it with what only it references. 0s (the default) declares nothing: the administrator's setting applies (Settings, Storage), 90 days until changed. A value declared here is a whole number of days, 24h to 87600h, wins over the administrator's setting and is read-only in the UI and the API. A repository's own value (oci.untaggedManifestRetentionDays) wins over both. Too short breaks a workload that pulls an image by digest, such as a node replaced after the window. |

</details>

## `process`

<details>
<summary>2 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `process.role` `QUADER_PROCESS_ROLE` | one of `api`, `packages`, `worker`, `scanner`, `web`, `all` | Role of this replica: api, packages, worker, scanner (a scanning tool's wrapper, the tool chosen by process.scanner\_kind, holding no secret of the installation), web (api and packages in one process, development and tests only) or all (local development only). No default. |
| `process.scanner_kind` `QUADER_PROCESS_SCANNER_KIND` | one of `grype`, `grype-db`, `trivy`, `trivy-db`, `clamav`, `freshclam`; default `grype` | The tool a process of the role scanner wraps; it must be one of vulnerabilities.images.scanner.tool's two or a malware kind: grype, the analysis of container images with Syft and the detection of their stored analyses with Grype; grype-db, the loader of Grype's database, the second container of a pod of vuln-scanner-grype, which imports the database in use into the directory the scanner mounts read-only; trivy, the analysis of container images and the detection of their stored analyses with Trivy; trivy-db, the loader of Trivy's database, the second container of a pod of vuln-scanner-trivy, which reads the database in use through the scan listener into the directory the scanner mounts read-only; clamav, the malware scanner with clamd beside it; or freshclam, the malware scanning's updater beside ClamAV's freshclam, which seeds, lists and serves freshclam's directory to the worker. The chart runs the tool's two kinds in the Deployment \<fullname\>-vuln-scanner-\<tool\> of the tool vulnerabilities.images.scanner.tool names, grype and grype-db or trivy and trivy-db, sets clamav on \<fullname\>-malware-scanner-clamav and freshclam on \<fullname\>-malware-updater-freshclam. A scanner of the kind grype-db or trivy-db reads vulnerabilities.images.registry and vulnerabilities.images.database, one of the kind clamav the section malware instead of vulnerabilities.images, one of the kind freshclam malware.updater and malware.scan\_listener. Read by the role scanner only. |

</details>

## `proxy`

<details>
<summary>47 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `proxy.blocked_content_types` `QUADER_PROXY_BLOCKED_CONTENT_TYPES` | list; default `["text/html","application/xhtml+xml"]` | Media types an upstream answer may not have where integrity.blockUnexpectedContentTypes is true; lower-case type/subtype without parameters. |
| `proxy.catalogue.cache_bytes` `QUADER_PROXY_CATALOGUE_CACHE_BYTES` | size, at least 0; default `32MiB` | Per replica: the parsed pages of the catalogue's answers (names and facts, never a document's bytes), and as much again for the whole documents and lists a format keeps parsed, such as a Helm remote's index it does not store or an image's tags; 0 turns both off. |
| `proxy.catalogue.cache_ttl` `QUADER_PROXY_CATALOGUE_CACHE_TTL` | duration, 0s to 1h; default `5m` | How long a parsed answer of the catalogue is kept, and after which a kept document is checked with the upstream again; 0s keeps no answer and checks at every call. |
| `proxy.catalogue.max_document_bytes` `QUADER_PROXY_CATALOGUE_MAX_DOCUMENT_BYTES` | size, at least 1KiB; default `64MiB` | The largest upstream document the catalogue reads; a larger one answers 502 catalogue\_answer\_too\_large. A format can read an answer under a smaller bound of its own; the answer then names that one. |
| `proxy.catalogue.requests_per_minute` `QUADER_PROXY_CATALOGUE_REQUESTS_PER_MINUTE` | integer, 1 to 100000; default `120` | Upstream requests of the catalogue per repository and minute across replicas, on the cluster limiter; one more answers 429 catalogue\_budget\_exhausted, or the part of a list read so far, which the next call reads on. |
| `proxy.catalogue.requests_per_minute_per_person` `QUADER_PROXY_CATALOGUE_REQUESTS_PER_MINUTE_PER_PERSON` | integer, 1 to 100000; default `30` | Upstream requests of the catalogue per person and minute across repositories and replicas. |
| `proxy.catalogue.timeout` `QUADER_PROXY_CATALOGUE_TIMEOUT` | duration, 1s to 5m; default `20s` | How long one catalogue call may take before it answers 502 catalogue\_answer\_too\_large. |
| `proxy.claims.remote_refusal` `QUADER_PROXY_CLAIMS_REMOTE_REFUSAL` | boolean; default `true` | A remote repository refuses a name that a global claim covers, also when addressed directly. |
| `proxy.delivery.examine_versions_per_request` `QUADER_PROXY_DELIVERY_EXAMINE_VERSIONS_PER_REQUEST` | integer, 1 to 100; default `1` | Versions a new request for a package downloads for examination: the newest that are no prereleases. |
| `proxy.delivery.max_client_entries` `QUADER_PROXY_DELIVERY_MAX_CLIENT_ENTRIES` | integer, 1 to 1000000; default `10000` | Request entries without an asker per repository; beyond it the entry with the oldest last refusal goes first. |
| `proxy.delivery.max_rules` `QUADER_PROXY_DELIVERY_MAX_RULES` | integer, 100 to 1000000; default `50000` | Delivery rules per remote repository, of which at most 100 are sections; one more answers 422 too\_many\_rules. Measured in each replica's snapshot: about 130 bytes a package rule and 185 a version rule of a package of its own, 6.5 to 9.5 MB per repository at 50000, twice that while the snapshot is rebuilt. |
| `proxy.delivery.open_requests_per_person` `QUADER_PROXY_DELIVERY_OPEN_REQUESTS_PER_PERSON` | integer, 1 to 1000; default `20` | Open requests for an allow one person may hold in one repository; one more answers 429 too\_many\_requests. |
| `proxy.delivery.request_retention` `QUADER_PROXY_DELIVERY_REQUEST_RETENTION` | duration, at least 1h; default `720h` | How long an entry with no asker and no client refusal stays before the retention task removes it. |
| `proxy.downloads.client_failures_per_repository` `QUADER_PROXY_DOWNLOADS_CLIENT_FAILURES_PER_REPOSITORY` | integer, 1 to 100000; default `1000` | Rows of clients' failed fetches per repository; beyond it the oldest is removed. |
| `proxy.downloads.done_retention` `QUADER_PROXY_DOWNLOADS_DONE_RETENTION` | duration, at least 1h; default `168h` | How long a done or cancelled row stays after it finished. |
| `proxy.downloads.failed_retention` `QUADER_PROXY_DOWNLOADS_FAILED_RETENTION` | duration, at least 1h; default `720h` | How long a failed row stays after it finished. |
| `proxy.downloads.max_attempts` `QUADER_PROXY_DOWNLOADS_MAX_ATTEMPTS` | integer, 1 to 20; default `5` | Attempts of a row whose failure a later attempt can overcome. |
| `proxy.downloads.max_bytes_per_bulk` `QUADER_PROXY_DOWNLOADS_MAX_BYTES_PER_BULK` | size, at least 1MiB; default `100GiB` | The default and the highest value of a bulk's maxBytes, which the person may lower. |
| `proxy.downloads.max_syncs_per_repository` `QUADER_PROXY_DOWNLOADS_MAX_SYNCS_PER_REPOSITORY` | integer, 1 to 10000; default `100` | Downloads kept in sync per repository; one more answers 422 too\_many\_syncs. Each runs every remote.syncs.intervalSeconds of its repository. |
| `proxy.downloads.max_versions_per_bulk` `QUADER_PROXY_DOWNLOADS_MAX_VERSIONS_PER_BULK` | integer, 1 to 1000000; default `10000` | The default and the highest value of a bulk's maxVersions, which the person may lower. |
| `proxy.downloads.max_waiting_per_repository` `QUADER_PROXY_DOWNLOADS_MAX_WAITING_PER_REPOSITORY` | integer, 1 to 1000000; default `10000` | Waiting rows of one repository; a person's download beyond it answers 429 download\_queue\_full, a bulk's expansion pauses. |
| `proxy.downloads.per_repository` `QUADER_PROXY_DOWNLOADS_PER_REPOSITORY` | integer, 1 to 64; default `4` | Rows of one repository's queue that run at once; the rest wait. Each running row takes one of the repository's background slots. |
| `proxy.fetch_wait_timeout_seconds` `QUADER_PROXY_FETCH_WAIT_TIMEOUT_SECONDS` | integer, 1 to 3600; default `120` | How long a request waits for another replica's fetch of the same path before it fetches without the cross-replica lock. A replica whose fetch of a file will take longer says so, and a request for the whole file then fetches it without waiting for the rest of this time, and one for a part that begins at or after storage.uploads.part\_size waits on while that fetch moves and no client slows it. |
| `proxy.global_offline` `QUADER_PROXY_GLOBAL_OFFLINE` | boolean; default `false` | No remote repository contacts its upstream; the runtime switch cannot lift it. |
| `proxy.lock_poll_interval_ms` `QUADER_PROXY_LOCK_POLL_INTERVAL_MS` | integer, 50 to 60000; default `1000` | How long a waiter for a flight lock waits for the outcome message before it checks the lock key again. |
| `proxy.max_artifact_bytes` `QUADER_PROXY_MAX_ARTIFACT_BYTES` | size, at least 1KiB; default `10GiB` | System value of limits.maxArtifactBytes, which applies where a repository sets none: a larger upstream artifact is refused with 502 upstream\_item\_too\_large. |
| `proxy.max_caller_fetch_percent` `QUADER_PROXY_MAX_CALLER_FETCH_PERCENT` | integer, 1 to 100; default `75` | Share of the fetches a remote repository runs at its upstream on a replica, and of the replica's max\_concurrent\_fetches, that the requests of one caller hold (a user, a service account, a CI job, an anonymous client's address), at least one; a further one waits as at a full share; 100 sets no share. |
| `proxy.max_concurrent_fetches` `QUADER_PROXY_MAX_CONCURRENT_FETCHES` | integer, 1 to 100000; default `256` | Per replica: upstream fetches in flight over all remote repositories; one repository takes at most a quarter of them. |
| `proxy.max_metadata_bytes` `QUADER_PROXY_MAX_METADATA_BYTES` | size, at least 1KiB; default `256MiB` | The most of a metadata document of an upstream a remote takes: a repository's limits.maxMetadataBytes and the format's own bound apply where they are smaller, never above it; a larger document is refused with 502 upstream\_item\_too\_large. |
| `proxy.max_redirects` `QUADER_PROXY_MAX_REDIRECTS` | integer, 0 to 20; default `5` | Redirect hops followed per upstream request; one more answers 502 too\_many\_redirects. |
| `proxy.merged_metadata_cache_bytes` `QUADER_PROXY_MERGED_METADATA_CACHE_BYTES` | size, at least 0; default `256MiB` | Per replica: merged package documents of virtual repositories; 0 turns the cache off. |
| `proxy.metadata_cache_bytes` `QUADER_PROXY_METADATA_CACHE_BYTES` | size, at least 0; default `128MiB` | Per replica: the bytes of recently served metadata documents of remote repositories by blob digest, so a fresh hit costs no object-store round trip; a document above an eighth of it is not kept; 0 turns the cache off. |
| `proxy.negative_l1_entries` `QUADER_PROXY_NEGATIVE_L1_ENTRIES` | integer, 1 to 10000000; default `100000` | Per replica: entries of the in-process copy of the negative cache of remote repositories; about 100 bytes each. |
| `proxy.outbound.address_policy.allow_cidrs` `QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_ALLOW_CIDRS` | list; default `[]` |  |
| `proxy.outbound.address_policy.deny_cidrs` `QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_DENY_CIDRS` | list; default `["127.0.0.0/8","::1/128","0.0.0.0/8","::/128","::/96","2002::/16","2001::/32","::ffff:0:0:0/96","169.254.0.0/16","fe80::/10","fd00:ec2::254/128","100.100.100.200/32","168.63.129.16/32","224.0.0.0/4","ff00::/8","255.255.255.255/32"]` |  |
| `proxy.outbound.address_policy.nat64_prefixes` `QUADER_PROXY_OUTBOUND_ADDRESS_POLICY_NAT64_PREFIXES` | list; default `["64:ff9b::/96"]` | The IPv6 prefixes the cluster's NAT64 gateway translates, each /32, /40, /48, /56, /64 or /96 (RFC 6052): an address of one is checked as the IPv4 address it embeds as well. |
| `proxy.outbound.proxy_from_environment` `QUADER_PROXY_OUTBOUND_PROXY_FROM_ENVIRONMENT` | boolean; default `false` |  |
| `proxy.outbound.tls.ca_files` `QUADER_PROXY_OUTBOUND_TLS_CA_FILES` | list; default `[]` |  |
| `proxy.outbound.tls.min_version` `QUADER_PROXY_OUTBOUND_TLS_MIN_VERSION` | one of `1.2`, `1.3`; default `1.2` |  |
| `proxy.outbound.tls.use_system_roots` `QUADER_PROXY_OUTBOUND_TLS_USE_SYSTEM_ROOTS` | boolean; default `true` | Starts the trust store from the platform's own roots: on Linux the files SSL\_CERT\_FILE and SSL\_CERT\_DIR name, else the distribution's bundle (in the image its base's); on macOS and Windows the platform's verifier, which those variables do not replace. |
| `proxy.query_cache_bytes` `QUADER_PROXY_QUERY_CACHE_BYTES` | size, at least 0; default `8MiB` | Per replica: the answers of pass-through queries to the upstreams of remote repositories, such as a package search; an answer above the whole budget is not kept; 0 turns the cache off. |
| `proxy.queue_timeout_seconds` `QUADER_PROXY_QUEUE_TIMEOUT_SECONDS` | integer, 0 to 600; default `10` | How long a fetch waits in the line for a free slot before it answers 503 with Retry-After: 5; 0 refuses at once. |
| `proxy.staged_fills.max_bytes` `QUADER_PROXY_STAGED_FILLS_MAX_BYTES` | size, at least 1MiB; default `1TiB` | Per replica: the bytes of the remote fills it stages in the object store at once, an announced length whole, a file of unknown length as it arrives; a fill beyond it answers 503 with Retry-After, a mirror's waits. |
| `proxy.staged_fills.max_caller_percent` `QUADER_PROXY_STAGED_FILLS_MAX_CALLER_PERCENT` | integer, 1 to 100; default `25` | Share of max\_bytes the fills one caller leads may hold on a replica (a user, a token, a CI project, an anonymous client's address); a fill larger than the share is refused with 502 upstream\_item\_too\_large. |
| `proxy.staged_fills.read_window` `QUADER_PROXY_STAGED_FILLS_READ_WINDOW` | size, at least 0; default `256MiB` | Of a fill staged for a client: how many of its newest bytes the replica keeps in its spool until the file is stored, so that a GET of the file or of one part of it whose next byte is among them reads it while it arrives. A larger window lets the fetch of a large file run further ahead of a slow first client. On the spool's budget and the shares of the callers that fetch and read it, and without it when the spool has no room; 0 keeps none, else at least 1MiB. |
| `proxy.staged_fills.stage_max_age` `QUADER_PROXY_STAGED_FILLS_STAGE_MAX_AGE` | duration, at least 1m; default `20h` | How long, from its first byte, a remote fill that was cut stays in the object store so that the next fetch of the file continues it; below storage.orphans.multipart\_max\_age and the bucket's own rule for unfinished uploads. |
| `proxy.upstream_downloads.publish_interval` `QUADER_PROXY_UPSTREAM_DOWNLOADS_PUBLISH_INTERVAL` | duration, 1s to 30s; default `2s` | How often a replica writes its running downloads from upstreams to PostgreSQL, and how often an open overview reads them again. |

</details>

## `repositories`

<details>
<summary>5 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `repositories.batch_limit` `QUADER_REPOSITORIES_BATCH_LIMIT` | integer, 1 to 1000; default `100` | The most entries one batch operation on repositories may name: batch-create, batch-update, batch-get and batch-delete answer 400 batch\_too\_large above it. |
| `repositories.lookup_wait` `QUADER_REPOSITORIES_LOOKUP_WAIT` | duration, at least 100ms; default `5s` | How long a request for a repository key that PostgreSQL knows and the snapshot does not waits for the change-log poll before it answers 503. |
| `repositories.max_virtual_depth` `QUADER_REPOSITORIES_MAX_VIRTUAL_DEPTH` | integer, 1 to 16; default `5` | The most virtual repositories that may stand inside each other, the outermost counted: 1 lets no virtual repository be a member of another, 5 lets five stand nested. A save that would nest deeper answers 422 virtual\_too\_deep. |
| `repositories.max_virtual_members` `QUADER_REPOSITORIES_MAX_VIRTUAL_MEMBERS` | integer, 1 to 10000; default `100` | The most members one virtual repository may list. |
| `repositories.upstream_accounts` `QUADER_REPOSITORIES_UPSTREAM_ACCOUNTS` | map; default `{}` | Accounts of the repositories of the built-in project upstream (the presets and scanner-trivy), keyed by the repository's key. Each entry names auth\_mode (basic, the default, or bearer), username\_file (basic only) and password\_file, absolute paths read at every use and never at load, and secret\_name, the Kubernetes Secret the admin page names. quader migrate applies the map: it removes an account an administrator stored and records the change; the API and the UI show the account read-only. A missing, empty or unreadable file fails that repository's fetches with 502 upstream\_secret\_unavailable and stops no role. In the chart, secrets.upstreamAccounts renders this map. As an environment variable the map is JSON, for example QUADER\_REPOSITORIES\_UPSTREAM\_ACCOUNTS='{"docker-hub":{"username\_file":"/run/secrets/docker-hub/username","password\_file":"/run/secrets/docker-hub/password"}}'. |

</details>

## `rpm`

<details>
<summary>4 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `rpm.index_delay` `QUADER_RPM_INDEX_DELAY` | duration, 1s to 60s; default `2s` | Time a change of a metadata root waits before the build of its metadata starts, so a burst of uploads is one build. The delay bound of an upload to its published metadata is this value plus 5 s (jobs.poll\_interval more while Valkey is unavailable). |
| `rpm.index_wait_max` `QUADER_RPM_INDEX_WAIT_MAX` | duration, 1s to 120s; default `30s` | The longest wait of an index state read with waitFor on an RPM repository; a longer request answers with the state it has reached. The wait ends at nine tenths of api.handler\_timeout at the latest, so the read answers before that bound cuts it off. |
| `rpm.metadata_keep` `QUADER_RPM_METADATA_KEEP` | duration, 10m to 168h; default `1h` | How long a superseded generation's metadata files stay, and a root a change of the folder depth left, so that a client that read an older repomd.xml still fetches what it names; the three newest generations stay whatever their age. |
| `rpm.virtual_index_interval` `QUADER_RPM_VIRTUAL_INDEX_INTERVAL` | duration, 10s to 1h; default `1m` | Least time between two builds of a virtual RPM repository that the periodic task rpm-index-refresh starts to look at its remote members' metadata; a local member's new metadata, a remote member's changed repomd.xml and a change of the repository build without this delay. |

</details>

## `rubygems`

<details>
<summary>1 key</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `rubygems.virtual_index_interval` `QUADER_RUBYGEMS_VIRTUAL_INDEX_INTERVAL` | duration, 10s to 1h; default `1m` | Least time between the last build of the index (versions, names and the specs files) of a virtual RubyGems repository or of a remote with delivery rules and one that a read asks for because an upstream changed; a push, a yank and a change of members, rules or claims build without this delay, but where pushes follow each other the next build starts at the earliest as long after the last one as that one took, at most this time; the old build is served until the next one is stored. |

</details>

## `runtime`

<details>
<summary>3 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `runtime.memory_limit_bytes` `QUADER_RUNTIME_MEMORY_LIMIT_BYTES` | size, at least 0; default `0` | Container memory limit; 0 means none known. |
| `runtime.memory_limit_ratio` `QUADER_RUNTIME_MEMORY_LIMIT_RATIO` | number, 0.1 to 1; default `0.85` | Share of the container memory limit given to the Go runtime. |
| `runtime.termination_grace_period` `QUADER_RUNTIME_TERMINATION_GRACE_PERIOD` | duration, at least 0s; default `0s` | Pod grace period; 0 means unknown. |

</details>

## `secrets`

<details>
<summary>2 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `secrets.active_key_id` `QUADER_SECRETS_ACTIVE_KEY_ID` | string; default `""` | Key ID used for encryption; every listed key decrypts. |
| `secrets.encryption_key_files` `QUADER_SECRETS_ENCRYPTION_KEY_FILES` | list; default `[]` | Key files: 32 random bytes, base64; the file name without .key is the key ID. |

</details>

## `server`

<details>
<summary>41 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `server.additional_base_urls` `QUADER_SERVER_ADDITIONAL_BASE_URLS` | list; default `[]` |  |
| `server.base_url` `QUADER_SERVER_BASE_URL` | string; default `""` | Canonical external origin: http or https, a DNS name or an IP address, an optional port. An international name is written in its xn-- form. Empty is allowed for development only. |
| `server.content_base_url` `QUADER_SERVER_CONTENT_BASE_URL` | string; default `""` | Separate content origin (P1); empty means one origin. |
| `server.content_url_ttl` `QUADER_SERVER_CONTENT_URL_TTL` | duration; default `5m` | Lifetime of a signed content URL. |
| `server.download_grant_ttl` `QUADER_SERVER_DOWNLOAD_GRANT_TTL` | duration, 1s to 1h; default `5m` | Lifetime of a download grant, the query of a URL a client fetches without its credential (Terraform's archives and checksum files); never longer than its token's. |
| `server.endpoint_rate_limits` `QUADER_SERVER_ENDPOINT_RATE_LIMITS` | map; default `{"external":{"burst":4000,"key":"principal","requests_per_second":200}}` | Rate-limit classes by name. |
| `server.endpoints` `QUADER_SERVER_ENDPOINTS` | map; default `{}` | Further endpoints by name: each needs listen and base\_url. The entry default may set only hosts, wildcard\_host, host\_roots, surface, auth, exposure, cache\_fill, rate\_limit\_class and replica\_header. |
| `server.forwarded_header` `QUADER_SERVER_FORWARDED_HEADER` | one of `x-forwarded-for`, `forwarded`; default `x-forwarded-for` | The one header family the edge rewrites: X-Forwarded-\* or Forwarded (RFC 7239). The other is never read. |
| `server.idle_timeout` `QUADER_SERVER_IDLE_TIMEOUT` | duration; default `2m` |  |
| `server.internal_tls.ca_file` `QUADER_SERVER_INTERNAL_TLS_CA_FILE` | string; default `""` | PEM bundle of the CA the links between quader's pods verify against, and that a client certificate of the scanner's listener and of the scan listener must chain to. Read again every server.tls.reload\_interval. The chart sets /var/run/secrets/quader/tls/ca.crt, the ca.crt of the pod's own Secret. Needs server.tls.certificates: without TLS the links are plain HTTP. |
| `server.listen` `QUADER_SERVER_LISTEN` | string; default `:8080` | Client listener: UI, API, package protocols. |
| `server.max_header_bytes` `QUADER_SERVER_MAX_HEADER_BYTES` | integer, at least 4096; default `65536` |  |
| `server.max_in_flight` `QUADER_SERVER_MAX_IN_FLIGHT` | integer, at least 1; default `4096` | Concurrent requests per replica. The client listener holds at most four times as many connections open, fewer on a small memory limit; beyond, a new connection takes the place of an idle one or waits until one closes. |
| `server.ops_listen` `QUADER_SERVER_OPS_LISTEN` | string; default `:8081` | Ops listener: probes and metrics. |
| `server.ops_tls.certificates` `QUADER_SERVER_OPS_TLS_CERTIFICATES` | list of objects; default `[]` | With inherit false: the ops listener's certificate/key pairs; empty means plain HTTP, allowed only while server.tls is plain too. |
| `server.ops_tls.certificates[].cert_file` | string, required | PEM certificate chain, leaf first. |
| `server.ops_tls.certificates[].key_file` | path of a secret file, required | PEM private key of the certificate; read again on every reload, never logged. |
| `server.ops_tls.client_auth` `QUADER_SERVER_OPS_TLS_CLIENT_AUTH` | one of `none`, `verify_if_given`, `require`; default `none` | With inherit false: client certificates on the ops listener; probes present none, so require breaks HTTPS probes. |
| `server.ops_tls.client_ca_file` `QUADER_SERVER_OPS_TLS_CLIENT_CA_FILE` | string; default `""` | With inherit false: CAs a client certificate on the ops listener must chain to. |
| `server.ops_tls.client_crl_file` `QUADER_SERVER_OPS_TLS_CLIENT_CRL_FILE` | string; default `""` | With inherit false: file with the revocation lists of the ops listener's client CAs, as in server.tls. |
| `server.ops_tls.client_dns_names` `QUADER_SERVER_OPS_TLS_CLIENT_DNS_NAMES` | list; default `[]` | With inherit false: host patterns of the DNS names admitted on the ops listener, as in server.tls. |
| `server.ops_tls.inherit` `QUADER_SERVER_OPS_TLS_INHERIT` | boolean; default `true` | true: the ops listener serves server.tls's certificates, min\_version and reload\_interval without client certificates; false: the keys below are its own block. |
| `server.ops_tls.min_version` `QUADER_SERVER_OPS_TLS_MIN_VERSION` | one of `1.2`, `1.3`; default `1.2` | With inherit false: lowest TLS version of the ops listener. |
| `server.ops_tls.reload_interval` `QUADER_SERVER_OPS_TLS_RELOAD_INTERVAL` | duration, at least 1s; default `10s` | With inherit false: reload interval of the ops listener's files. |
| `server.read_header_timeout` `QUADER_SERVER_READ_HEADER_TIMEOUT` | duration, at least 1s; default `10s` |  |
| `server.replica_header` `QUADER_SERVER_REPLICA_HEADER` | one of `authenticated`, `always`, `never`; default `authenticated` |  |
| `server.scan_clients` `QUADER_SERVER_SCAN_CLIENTS` | list; default `[]` | The names of the kinds of pod the scan listener admits: a client certificate of internal\_tls.ca\_file must list one of them exactly among its DNS names, no wildcard standing for it. Required while scan\_listen is open with TLS, except in the role all, where empty lets the CA alone admit. The chart sets the name of every kind of scanner it renders, \[\<fullname\>-vuln-scanner-trivy.\<namespace\>.svc, \<fullname\>-malware-scanner-clamav.\<namespace\>.svc\]; a route of the listener may narrow it to one of them. |
| `server.scan_listen` `QUADER_SERVER_SCAN_LISTEN` | string; default `""` | The scan listener of a packages process (and web and all): the image scanning's pull, with scan tokens only, behind a client certificate of internal\_tls.ca\_file. Empty opens none; the chart sets :8082 on the main packages Deployment while the image scanning is on. |
| `server.send_buffer` `QUADER_SERVER_SEND_BUFFER` | size, 0 to 64MiB; default `128KiB` | SO\_SNDBUF of every connection of the client listeners; the kernel doubles it for its bookkeeping, and the memory guard charges the doubled value to each request. 0 leaves the kernel's autotuning, charged at the most it may grow to (net.ipv4.tcp\_wmem). |
| `server.shutdown_timeout` `QUADER_SERVER_SHUTDOWN_TIMEOUT` | duration, at least 0s; default `0s` | Bound for in-flight requests and running work at SIGTERM. 0 derives it: runtime.termination\_grace\_period minus health.shutdown\_drain\_delay minus 5 s, or 25 s when the grace period is unknown. An explicit value must fit the grace period. |
| `server.tls.certificates` `QUADER_SERVER_TLS_CERTIFICATES` | list of objects; default `[]` | Certificate/key pairs (PEM). SNI selects the pair whose names match, wildcard certificates included; the first pair is the default. Empty means plain HTTP. |
| `server.tls.certificates[].cert_file` | string, required | PEM certificate chain, leaf first. |
| `server.tls.certificates[].key_file` | path of a secret file, required | PEM private key of the certificate; read again on every reload, never logged. |
| `server.tls.client_auth` `QUADER_SERVER_TLS_CLIENT_AUTH` | one of `none`, `verify_if_given`, `require`; default `none` | none: no client certificate is requested; verify\_if\_given: a presented certificate must chain to client\_ca\_file; require: a client without one is refused in the handshake. |
| `server.tls.client_ca_file` `QUADER_SERVER_TLS_CLIENT_CA_FILE` | string; default `""` | PEM bundle of the CAs a client certificate must chain to (mutual TLS for the edge). Required unless client\_auth is none. |
| `server.tls.client_crl_file` `QUADER_SERVER_TLS_CLIENT_CRL_FILE` | string; default `""` | File with the revocation lists (CRL) of the client CAs, PEM or DER, at most 4 MiB; a certificate its issuer's list names is refused in the handshake. A list past its next update stays in use. Empty reads none; needs client\_ca\_file. |
| `server.tls.client_dns_names` `QUADER_SERVER_TLS_CLIENT_DNS_NAMES` | list; default `[]` | Host patterns (\* and ? as wildcards): a client certificate is admitted when one of its DNS names (subject alternative names) matches one. Empty admits every certificate the CAs issued. At most 20; needs client\_ca\_file. |
| `server.tls.min_version` `QUADER_SERVER_TLS_MIN_VERSION` | one of `1.2`, `1.3`; default `1.2` | Lowest TLS version accepted; TLS 1.3 is preferred either way. |
| `server.tls.reload_interval` `QUADER_SERVER_TLS_RELOAD_INTERVAL` | duration, at least 1s; default `10s` | How often every file of the block is read and compared by content. A changed certificate serves new handshakes within this interval. |
| `server.transfer_stall_timeout` `QUADER_SERVER_TRANSFER_STALL_TIMEOUT` | duration, at least 1s; default `1m` | A write the client does not take, or a request body that does not move, for this long ends the transfer. |
| `server.trusted_proxies` `QUADER_SERVER_TRUSTED_PROXIES` | list; default `[]` | Addresses or CIDRs of the edge that sets the forwarding header. A /0 prefix is refused. |

</details>

## `signatures`

<details>
<summary>19 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `signatures.anchors` `QUADER_SIGNATURES_ANCHORS` | map; default `{}` | Trust anchors declared here, keyed by the anchor's key: quader migrate applies them with the scope configuration in one transaction, creates what is declared, removes what is no longer declared, and stops with the key and the reason when the material fails the checks of R-SIG-015. The API and the UI show them read-only. Each entry names title, kind and exactly the block of its kind (ca, openpgp, public\_key, sigstore); material is given inline or as a file (certificates\_file, keys\_file, pem\_file, trusted\_root\_file), never both. The material is public: no private key is accepted. In the chart, signatures.anchors renders this map. As an environment variable the map is JSON, for example QUADER\_SIGNATURES\_ANCHORS='{"ci-signing-ca":{"title":"CI signing CA","kind":"ca","ca":{"certificates\_file":"/etc/quader/signature-anchors/ci-signing-ca/certificates.pem"}}}'. |
| `signatures.check_timeout` `QUADER_SIGNATURES_CHECK_TIMEOUT` | duration, 100ms to 5m; default `5s` | The longest one check may take, a wait for room in memory not counted; a check past it spends an attempt, and after the last attempt the signature is failed. It is also the deadline of all attestations of one upload together, checked while the upload waits. |
| `signatures.concurrency` `QUADER_SIGNATURES_CONCURRENCY` | integer, 1 to 64; default `4` | Checks the one job of the installation has in flight at a time. At least 1: with none no signature would ever be checked. |
| `signatures.enabled` `QUADER_SIGNATURES_ENABLED` | boolean; default `true` | false: no signature is detected, checked or shown with a badge; the stored rows stay as they are and are used again when the switch is turned back on. |
| `signatures.gate.download_wait` `QUADER_SIGNATURES_GATE_DOWNLOAD_WAIT` | duration, 0s to 60s; default `25s` | How long a download from a repository that serves only artifacts with a verified signature waits for the checks of its signatures (and the background fetch of a remote), counted from the request's arrival; then 503 signature\_check\_pending with Retry-After. One wait shared with a pending malware scan of the same request; the default keeps the answer inside apt's 30-second timeout. |
| `signatures.gate.max_waiting` `QUADER_SIGNATURES_GATE_MAX_WAITING` | integer, 1 to 65536; default `512` | Downloads one replica holds waiting for the checks of their signatures; a further one is answered 503 signature\_check\_pending at once. |
| `signatures.gate.preview_limit` `QUADER_SIGNATURES_GATE_PREVIEW_LIMIT` | integer, 1000 to 10000000; default `100000` | Rows or items one preview of a repository's gate or one impact count of a change of anchors reads; beyond it the answer says complete: false and its counts are lower bounds. |
| `signatures.gate.refusals_retention` `QUADER_SIGNATURES_GATE_REFUSALS_RETENTION` | duration, 1h to 8760h; default `720h` | How long a download a gate refused stays in the list of refused downloads after its last refusal; the discovery step of the job signature-verify removes older rows. |
| `signatures.max_attempts` `QUADER_SIGNATURES_MAX_ATTEMPTS` | integer, 1 to 100; default `5` | Attempts at a check that could not run (the object store, a timeout), with a doubling back-off from one minute; after the last the signature is failed, and the discovery of the task signature-verify makes it due once a day. |
| `signatures.max_chain` `QUADER_SIGNATURES_MAX_CHAIN` | integer, 1 to 32; default `8` | Certificates in one chain, each of at most 16 KiB; a longer chain is malformed with limits\_exceeded. |
| `signatures.max_content_size` `QUADER_SIGNATURES_MAX_CONTENT_SIZE` | size, at least 1MiB; default `8GiB` | Largest content a keyless scheme, a NuGet signature or an RPM package's signature reads to compare its digest, streamed from the blob store and never written to disk; larger content leaves the signature unsupported with limits\_exceeded. |
| `signatures.max_object_size` `QUADER_SIGNATURES_MAX_OBJECT_SIZE` | size, 1KiB to 1MiB; default `256KiB` | Largest signature object that is read; a larger one is not read and is malformed with limits\_exceeded. At most 1MiB: every real signature seen is below 20 KiB, and the worker that reads them holds the installation's secrets. |
| `signatures.max_per_subject` `QUADER_SIGNATURES_MAX_PER_SUBJECT` | integer, 1 to 1000; default `32` | Signatures read per subject and repository; the rest is not read, and the details say how many of how many were read. |
| `signatures.remote.max_manifests_per_subject` `QUADER_SIGNATURES_REMOTE_MAX_MANIFESTS_PER_SUBJECT` | integer, 0 to 64; default `4` | OCI signature and attestation manifests fetched per image in the background, signature types first; each GET of one counts against the upstream's pull limit where the upstream has one. 0 fetches none. |
| `signatures.remote.refresh_after` `QUADER_SIGNATURES_REMOTE_REFRESH_AFTER` | duration, 1m to 8760h; default `24h` | An image's signatures are asked for again when a client's revalidation finds its tag unchanged and the last fetch is older than this, so a signature added upstream after the image was cached arrives within this span of use. |
| `signatures.remote.requests_per_hour` `QUADER_SIGNATURES_REMOTE_REQUESTS_PER_HOUR` | integer, 1 to 1000000; default `600` | Background requests for signatures one replica sends to one remote per hour; what is above it waits for the next hour. A client's own requests do not count. |
| `signatures.run_slice` `QUADER_SIGNATURES_RUN_SLICE` | duration, 10s to 24h; default `10m` | How long one job keeps its slot on the queue signatures before the rest of the work goes to the next job; a check in flight is finished first. |
| `signatures.trust_root.refresh` `QUADER_SIGNATURES_TRUST_ROOT_REFRESH` | boolean; default `true` | true: the task signature-trust-root fetches the public Sigstore trusted root and npm's registry keys from url once a day, verified from the TUF root embedded in the release; QuaderSignatureTrustRootStale fires when no refresh succeeded for 14 days. false: the release's snapshot holds and ages with the release; QuaderSignatureTrustRootStale fires 14 days after the release was built. |
| `signatures.trust_root.url` `QUADER_SIGNATURES_TRUST_ROOT_URL` | string; default `https://tuf-repo-cdn.sigstore.dev` | The TUF repository the task reads, through the outbound client and its egress rules: the public one, or a TUF mirror of your own for an installation without internet. https only: the chain is verified from the embedded TUF root either way, and TLS keeps the request and its answer private. |

</details>

## `signing`

<details>
<summary>11 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `signing.attestations.enabled` `QUADER_SIGNING_ATTESTATIONS_ENABLED` | boolean; default `true` | false: Quader makes no receipt attestation; npm's registry signatures go on, and the attestations made before stay stored and served. |
| `signing.attestations.fills` `QUADER_SIGNING_ATTESTATIONS_FILLS` | boolean; default `true` | false: only uploads are attested, not the artifacts a remote repository caches, for an installation whose remotes cache more than it wants to sign. |
| `signing.attestations.wait_for_checks` `QUADER_SIGNING_ATTESTATIONS_WAIT_FOR_CHECKS` | duration, 0s to 168h; default `1h` | How long a new attestation waits for its item's first verdicts (the malware scan, the vulnerability evaluation, the checks of the signatures attached at the commit) before it is made with what there is, a pending state signed as such. |
| `signing.concurrency` `QUADER_SIGNING_CONCURRENCY` | integer, 1 to 64; default `4` | Signing operations the one job of the installation has in flight at a time. |
| `signing.enabled` `QUADER_SIGNING_ENABLED` | boolean; default `true` | false: Quader signs nothing, also with an identity; the job signing takes no work, the identities stay manageable, and what is stored stays and is served. While an identity is set up its keys stay listed too, so an npm version published meanwhile reads as missing its signature; switched on again, Quader signs what arrived meanwhile. Removing the identity ends the serving of the npm keys and signatures too. |
| `signing.identity.announce_period` `QUADER_SIGNING_IDENTITY_ANNOUNCE_PERIOD` | duration, 0s to 24h; default `10m` | How long a new identity beside the current one is listed at npm's keys endpoint before it signs, so that a cache of the keys document learns the key before a signature made with it arrives. 0s: a new identity is current at once. |
| `signing.identity.ca_file` `QUADER_SIGNING_IDENTITY_CA_FILE` | string; default `""` | PEM file of the root the chain ends in (ca.crt), when tls.crt does not end in it; it may hold intermediates too. Only with cert\_file; the chart sets /var/run/secrets/quader/signing/ca.crt. |
| `signing.identity.cert_file` `QUADER_SIGNING_IDENTITY_CERT_FILE` | string; default `""` | PEM file of the identity's certificate and its intermediates, the leaf first (tls.crt of a cert-manager Secret). Empty: the identity comes from the admin area. While set, the identity of the files is the installation's: uploads and key requests are refused with 409 signing\_identity\_managed. The chart sets /var/run/secrets/quader/signing/tls.crt while signing.identity.existingSecret or signing.identity.certManager names one. |
| `signing.identity.key_file` `QUADER_SIGNING_IDENTITY_KEY_FILE` | path of a secret file; default `""` | PEM file of the identity's private key (tls.key): ECDSA P-256 or P-384, unencrypted PKCS#8 or SEC 1. Read by the worker alone, held in its memory and never stored. Set with cert\_file or not at all; the chart sets /var/run/secrets/quader/signing/tls.key. |
| `signing.identity.reload_interval` `QUADER_SIGNING_IDENTITY_RELOAD_INTERVAL` | duration, 1s to 1h; default `1m` | How often a worker reads the three files again and compares their content: a pair cert-manager renewed is announced within this interval, without a restart. |
| `signing.max_attempts` `QUADER_SIGNING_MAX_ATTEMPTS` | integer, 1 to 20; default `5` | Attempts at an operation that could not run (the database, the object store), with a doubling back-off from one minute; after the last the work is failed, signing.failed is recorded once an hour per kind and code, and the job makes it due again once a day. |

</details>

## `storage`

<details>
<summary>99 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `storage.capacity.limit_percent` `QUADER_STORAGE_CAPACITY_LIMIT_PERCENT` | integer, 0 to 100; default `0` | The refusal level in percent of the stated capacity: from it every client upload and every new cache fill of a remote is refused with 507 quota\_exceeded (scope system); what is stored stays readable. 0 (the default) declares nothing: the administrator's setting applies, 95 until changed. Above warn\_percent when both are declared. |
| `storage.capacity.warn_percent` `QUADER_STORAGE_CAPACITY_WARN_PERCENT` | integer, 0 to 100; default `0` | The warning level in percent of the stated capacity: from it Quader logs a warning, records storage.capacity.warning, shows the instance administrators a notice, and mirror passes, syncs and bulk downloads add nothing. 0 (the default) declares nothing: the administrator's setting applies, 80 until changed. |
| `storage.connections` `QUADER_STORAGE_CONNECTIONS` | list of objects; default `[]` | The object-store connections, one to eight. The list order is the write order and the read order; every connection that is not draining holds every blob. An element without id is default, and at most one element may leave it out. In the environment the whole list is one JSON value (QUADER\_STORAGE\_CONNECTIONS). |
| `storage.connections[].access_key_id_file` | path of a secret file |  |
| `storage.connections[].allow_insecure_endpoint` | boolean | Allows http:// for endpoint and sts\_endpoint; for development only. |
| `storage.connections[].batch_delete` | boolean | Default true; false for a store without DeleteObjects. |
| `storage.connections[].bucket` | string | Required unless bucket\_file. |
| `storage.connections[].bucket_file` | string | A file whose trimmed content is the bucket; excludes bucket. |
| `storage.connections[].ca_file` | string | The connection's trust anchor; empty means the outbound trust store. |
| `storage.connections[].capacity` | string | What the store may hold, as the operator states it (example: 5TiB), at least 1GiB; empty states none. Shown against the stored bytes; the smallest of the connections without drain is the base of the capacity guard (storage.capacity). |
| `storage.connections[].credentials_source` | string | default (default), webIdentity or static. |
| `storage.connections[].drain` | boolean | Takes the connection out: no upload goes to it, its blobs are copied to the others and then deleted here. |
| `storage.connections[].encrypted` | boolean | Quader encrypts every blob of the connection in its own format and keeps the keys, so the provider sees ciphertext only; fixed once the connection holds data. |
| `storage.connections[].endpoint` | string | Empty means AWS endpoint resolution for the region; a host without a scheme means https://. |
| `storage.connections[].endpoint_file` | string | A file whose trimmed content is the endpoint (a provisioner's Secret), read once at start; excludes endpoint. |
| `storage.connections[].force_path_style` | boolean | True for SeaweedFS, MinIO and Ceph RGW. |
| `storage.connections[].id` | string | Names the connection for its whole life; default for at most one element, never changes, never reused. |
| `storage.connections[].keyed_names` | boolean | Default true on an encrypted connection: object names are a keyed MAC of the digest; refused on a connection that is not encrypted; fixed once the connection holds data. |
| `storage.connections[].payload_checksum` | string | sha256 (default), md5 or none. |
| `storage.connections[].prefix` | string | Default quader; fixed once the connection holds data. |
| `storage.connections[].region` | string |  |
| `storage.connections[].region_file` | string | A file whose trimmed content is the region; excludes region. |
| `storage.connections[].request_checksum_calculation` | string | when\_supported (default) or when\_required. |
| `storage.connections[].response_checksum_validation` | string | when\_supported (default) or when\_required. |
| `storage.connections[].role_arn` | string |  |
| `storage.connections[].scrub_bytes_per_second` | size | Default 50MiB, per connection and run; at least 1MiB. |
| `storage.connections[].scrub_period` | duration | Default 720h: every copy is read whole once in this period; at least 24h. |
| `storage.connections[].secret_access_key_file` | path of a secret file |  |
| `storage.connections[].session_token_file` | path of a secret file |  |
| `storage.connections[].sse_bucket_key` | boolean | Default true. |
| `storage.connections[].sse_kms_key_id` | string |  |
| `storage.connections[].sse_mode` | string | none (default), s3 or kms. |
| `storage.connections[].storage_class` | string |  |
| `storage.connections[].sts_endpoint` | string | The STS that exchanges the credential, an absolute https URL; http only with allow\_insecure\_endpoint. |
| `storage.connections[].web_identity_token_file` | path of a secret file |  |
| `storage.delete.batch_size` `QUADER_STORAGE_DELETE_BATCH_SIZE` | integer, at least 1; default `5000` |  |
| `storage.delete.max_sync_items` `QUADER_STORAGE_DELETE_MAX_SYNC_ITEMS` | integer, at least 1; default `10000` |  |
| `storage.deploy_by_checksum.enabled` `QUADER_STORAGE_DEPLOY_BY_CHECKSUM_ENABLED` | boolean; default `true` | Off: an explicit deploy by checksum answers 404 content\_not\_found, a transparent one uploads its body. |
| `storage.deploy_by_checksum.max_candidates` `QUADER_STORAGE_DEPLOY_BY_CHECKSUM_MAX_CANDIDATES` | integer, at least 1; default `100` | Files holding the content looked at for one the caller may list and download. |
| `storage.download.buffer_size` `QUADER_STORAGE_DOWNLOAD_BUFFER_SIZE` | size, at least 4KiB; default `256KiB` |  |
| `storage.download.hold_back` `QUADER_STORAGE_DOWNLOAD_HOLD_BACK` | size, at least 1KiB; default `64KiB` | Tail withheld until the digest matched; 0 would release corrupted bytes before the check. |
| `storage.download.verify` `QUADER_STORAGE_DOWNLOAD_VERIFY` | boolean; default `true` |  |
| `storage.gc.batch_size` `QUADER_STORAGE_GC_BATCH_SIZE` | integer, at least 1; default `1000` |  |
| `storage.gc.delete_concurrency` `QUADER_STORAGE_GC_DELETE_CONCURRENCY` | integer, at least 1; default `8` |  |
| `storage.gc.delete_settle` `QUADER_STORAGE_GC_DELETE_SETTLE` | duration, at least 1s; default `30s` | Also bounds, as half of it, how long after its object write an upload may insert the blob row. |
| `storage.gc.grace_period` `QUADER_STORAGE_GC_GRACE_PERIOD` | duration, at least 0s; default `24h` |  |
| `storage.gc.handover_delay` `QUADER_STORAGE_GC_HANDOVER_DELAY` | duration, at least 0s; default `10m` |  |
| `storage.history.retention` `QUADER_STORAGE_HISTORY_RETENTION` | duration, 2208h to 26280h; default `9600h` | How long the history of the stored content is kept: 400 days by default, at least 92 days so that the storage page's 90-day period always has its data, at most three years. |
| `storage.object_store.circuit_breaker.failure_threshold` `QUADER_STORAGE_OBJECT_STORE_CIRCUIT_BREAKER_FAILURE_THRESHOLD` | integer, at least 1; default `5` |  |
| `storage.object_store.circuit_breaker.open_duration` `QUADER_STORAGE_OBJECT_STORE_CIRCUIT_BREAKER_OPEN_DURATION` | duration, at least 100ms; default `10s` |  |
| `storage.object_store.http.dial_timeout` `QUADER_STORAGE_OBJECT_STORE_HTTP_DIAL_TIMEOUT` | duration, at least 100ms; default `5s` |  |
| `storage.object_store.http.idle_conn_timeout` `QUADER_STORAGE_OBJECT_STORE_HTTP_IDLE_CONN_TIMEOUT` | duration; default `1m30s` |  |
| `storage.object_store.http.idle_transfer_timeout` `QUADER_STORAGE_OBJECT_STORE_HTTP_IDLE_TRANSFER_TIMEOUT` | duration; default `1m` |  |
| `storage.object_store.http.max_connections` `QUADER_STORAGE_OBJECT_STORE_HTTP_MAX_CONNECTIONS` | integer, at least 1; default `256` | Per connection and replica. |
| `storage.object_store.http.no_proxy` `QUADER_STORAGE_OBJECT_STORE_HTTP_NO_PROXY` | string; default `""` |  |
| `storage.object_store.http.proxy_credentials_file` `QUADER_STORAGE_OBJECT_STORE_HTTP_PROXY_CREDENTIALS_FILE` | path of a secret file; default `""` | One line user:password, sent as Proxy-Authorization: Basic to proxy\_url alone and read again within a second of a change. Needs proxy\_url. |
| `storage.object_store.http.proxy_url` `QUADER_STORAGE_OBJECT_STORE_HTTP_PROXY_URL` | string; default `""` | Empty means the environment. |
| `storage.object_store.http.receive_window` `QUADER_STORAGE_OBJECT_STORE_HTTP_RECEIVE_WINDOW` | size, 16KiB to 1GiB; default `256KiB` | HTTP/2 only: how far the store may send ahead of what Quader has read of one object; it bounds what a slow download holds. The transport's own default is 4 MiB. |
| `storage.object_store.http.response_header_timeout` `QUADER_STORAGE_OBJECT_STORE_HTTP_RESPONSE_HEADER_TIMEOUT` | duration, at least 1s; default `30s` |  |
| `storage.object_store.http.tls_handshake_timeout` `QUADER_STORAGE_OBJECT_STORE_HTTP_TLS_HANDSHAKE_TIMEOUT` | duration, at least 100ms; default `5s` |  |
| `storage.object_store.multipart.concurrency` `QUADER_STORAGE_OBJECT_STORE_MULTIPART_CONCURRENCY` | integer, at least 1; default `4` | Parallel parts per upload. |
| `storage.object_store.multipart.max_concurrent_parts` `QUADER_STORAGE_OBJECT_STORE_MULTIPART_MAX_CONCURRENT_PARTS` | integer, at least 1; default `64` | Per replica, over all connections. |
| `storage.object_store.multipart.part_size` `QUADER_STORAGE_OBJECT_STORE_MULTIPART_PART_SIZE` | size, at least 5MiB; default `16MiB` |  |
| `storage.object_store.multipart.threshold` `QUADER_STORAGE_OBJECT_STORE_MULTIPART_THRESHOLD` | size, at least 5MiB; default `100MiB` |  |
| `storage.object_store.retry.max_attempts` `QUADER_STORAGE_OBJECT_STORE_RETRY_MAX_ATTEMPTS` | integer, at least 1; default `5` |  |
| `storage.object_store.retry.max_backoff` `QUADER_STORAGE_OBJECT_STORE_RETRY_MAX_BACKOFF` | duration, at least 100ms; default `20s` |  |
| `storage.object_store.startup_check` `QUADER_STORAGE_OBJECT_STORE_STARTUP_CHECK` | boolean; default `true` | The start check of every connection before the first readiness, with its capabilities. |
| `storage.orphans.min_age` `QUADER_STORAGE_ORPHANS_MIN_AGE` | duration, at least 1s; default `24h` |  |
| `storage.orphans.multipart_max_age` `QUADER_STORAGE_ORPHANS_MULTIPART_MAX_AGE` | duration, at least 1s; default `24h` |  |
| `storage.properties.max_recursive_items` `QUADER_STORAGE_PROPERTIES_MAX_RECURSIVE_ITEMS` | integer, at least 1; default `100000` |  |
| `storage.properties.max_values_per_item` `QUADER_STORAGE_PROPERTIES_MAX_VALUES_PER_ITEM` | integer, at least 1; default `1000` |  |
| `storage.reconcile.bytes_per_second` `QUADER_STORAGE_RECONCILE_BYTES_PER_SECOND` | size, at least 1MiB; default `100MiB` | Streamed bytes per run; server-side copies are not counted. |
| `storage.reconcile.concurrency` `QUADER_STORAGE_RECONCILE_CONCURRENCY` | integer, at least 1; default `4` | Copies at a time in one run. |
| `storage.reconcile.queue_limit` `QUADER_STORAGE_RECONCILE_QUEUE_LIMIT` | integer, at least 1; default `10000` | Gaps the pass queues per connection before it waits for the copier. |
| `storage.reconcile.retry_max_backoff` `QUADER_STORAGE_RECONCILE_RETRY_MAX_BACKOFF` | duration, at least 1s; default `1h` |  |
| `storage.reconcile.run_duration` `QUADER_STORAGE_RECONCILE_RUN_DURATION` | duration, at least 1m; default `10m` | A run ends after this and the next scheduled run continues. |
| `storage.reconcile.server_side` `QUADER_STORAGE_RECONCILE_SERVER_SIDE` | one of `auto`, `never`; default `auto` | auto copies server-side between two connections on one endpoint. |
| `storage.replication.min_copies` `QUADER_STORAGE_REPLICATION_MIN_COPIES` | integer, 1 to 8; default `1` | Copies written before an upload is answered; at most the number of connections without drain: true. The reconciliation brings a blob to the other connections afterwards. |
| `storage.scrub.run_duration` `QUADER_STORAGE_SCRUB_RUN_DURATION` | duration, at least 1m; default `50m` | A run of the hourly task ends after this and the next continues. |
| `storage.sidecars.pending_ttl` `QUADER_STORAGE_SIDECARS_PENDING_TTL` | duration, at least 1m; default `1h` |  |
| `storage.spool.dir` `QUADER_STORAGE_SPOOL_DIR` | string, required; default `/var/lib/quader/spool` |  |
| `storage.spool.max_bytes` `QUADER_STORAGE_SPOOL_MAX_BYTES` | size, at least 1MiB; default `50GiB` | Budget shared by all concurrent uploads and remote fills of a replica; the chart derives it. A body larger than the whole budget is refused for good: an upload 413, a remote's fill 502 upstream\_item\_too\_large. |
| `storage.spool.max_principal_percent` `QUADER_STORAGE_SPOOL_MAX_PRINCIPAL_PERCENT` | integer, 1 to 100; default `50` | Share of max\_bytes the files one caller uploads and fetches through remotes may hold together at once on a replica, never less than one upload of upload.max\_size. A caller is a principal, a CI job's token or an anonymous client's address. Above it the next upload or uncached file answers 503 with Retry-After, and a second request for a file that is being fetched waits for the stored file. |
| `storage.spool.memory_threshold` `QUADER_STORAGE_SPOOL_MEMORY_THRESHOLD` | size, at least 0; default `1MiB` |  |
| `storage.spool.min_free_bytes` `QUADER_STORAGE_SPOOL_MIN_FREE_BYTES` | size, at least 0; default `2GiB` |  |
| `storage.spool.warn_percent` `QUADER_STORAGE_SPOOL_WARN_PERCENT` | integer, 1 to 100; default `80` |  |
| `storage.stats.flush_interval` `QUADER_STORAGE_STATS_FLUSH_INTERVAL` | duration, at least 1s; default `10s` |  |
| `storage.upload.blob_wait_timeout` `QUADER_STORAGE_UPLOAD_BLOB_WAIT_TIMEOUT` | duration, at least 1s; default `2m` |  |
| `storage.upload.commit_attempts` `QUADER_STORAGE_UPLOAD_COMMIT_ATTEMPTS` | integer, at least 1; default `5` |  |
| `storage.upload.commit_deadline` `QUADER_STORAGE_UPLOAD_COMMIT_DEADLINE` | duration, at least 1s; default `1h` |  |
| `storage.upload.max_size` `QUADER_STORAGE_UPLOAD_MAX_SIZE` | size, at least 1MiB; default `10GiB` | Largest upload of a single request; must fit spool.max\_bytes on the roles web and all (a worker accepts no uploads). An upload session is bounded by uploads.max\_size, a remote's fill by its limits.maxArtifactBytes. |
| `storage.uploads.max_open_sessions` `QUADER_STORAGE_UPLOADS_MAX_OPEN_SESSIONS` | integer, at least 1; default `100` | Most open upload sessions one principal holds on one repository; a start above it answers 429. |
| `storage.uploads.max_size` `QUADER_STORAGE_UPLOADS_MAX_SIZE` | size, at least 1MiB; default `150GiB` | Largest blob an upload session receives; at most 10,000 parts of part\_size. A session holds one part in the spool at a time, so this is not bounded by spool.max\_bytes. |
| `storage.uploads.max_staged_bytes` `QUADER_STORAGE_UPLOADS_MAX_STAGED_BYTES` | size, at least 1MiB; default `256GiB` | Most bytes the open upload sessions of one caller stage across every repository and replica; at or above it a start or a chunk answers 429 upload\_staging\_limit. At least uploads.max\_size. The number of the caller's open sessions follows it: one per 16 MiB, at least 16,384; a start above it answers 429. |
| `storage.uploads.part_size` `QUADER_STORAGE_UPLOADS_PART_SIZE` | size, 5MiB to 5GiB; default `16MiB` |  |
| `storage.uploads.session_max_age` `QUADER_STORAGE_UPLOADS_SESSION_MAX_AGE` | duration, at least 1m; default `20h` |  |
| `storage.uploads.session_ttl` `QUADER_STORAGE_UPLOADS_SESSION_TTL` | duration, at least 1m; default `4h` |  |
| `storage.uploads.writer_lease` `QUADER_STORAGE_UPLOADS_WRITER_LEASE` | duration, at least 1s; default `1m` | Also the deadline of one part upload (below it): choose it above the time one part takes to send. |
| `storage.usage.fold_interval` `QUADER_STORAGE_USAGE_FOLD_INTERVAL` | duration, at least 1s; default `5s` |  |

</details>

## `support`

<details>
<summary>3 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `support.bundle_retention_days` `QUADER_SUPPORT_BUNDLE_RETENTION_DAYS` | integer, 1 to 90; default `7` | Days a support bundle is kept; the task support-bundle-expiry deletes it after that, and its blobs follow after the grace period of the garbage collection. |
| `support.collect_timeout` `QUADER_SUPPORT_COLLECT_TIMEOUT` | duration, 10s to 30m; default `2m` | How long the replicas have to write their parts of a support bundle; a bundle whose parts are not all written by then turns partial. It bounds the capture and upload of a replica's part as well. |
| `support.max_cpu_profile_seconds` `QUADER_SUPPORT_MAX_CPU_PROFILE_SECONDS` | integer, 0 to 600; default `60` | The longest CPU profile a support bundle may ask of each replica (include.cpuProfileSeconds); 0 refuses every CPU profile. |

</details>

## `system`

<details>
<summary>5 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `system.heartbeat_interval` `QUADER_SYSTEM_HEARTBEAT_INTERVAL` | duration, at least 1s; default `10s` |  |
| `system.heartbeat_stale_after` `QUADER_SYSTEM_HEARTBEAT_STALE_AFTER` | duration, at least 1s; default `30s` |  |
| `system.public_version` `QUADER_SYSTEM_PUBLIC_VERSION` | boolean; default `false` | Expose the version to unauthenticated callers. |
| `system.release_check` `QUADER_SYSTEM_RELEASE_CHECK` | string; default `""` | The look-up of the newest released version of Quader: daily or never. Quader reads the index of the public Helm chart repository once a day and shows the newest version on the dashboard of the admin area; the request names neither this installation nor its version. Empty (the default) declares nothing: the administrator's setting applies (Settings, General), daily until changed. A value declared here wins over it and is read-only in the UI and the API. never: nothing is fetched. |
| `system.release_index_url` `QUADER_SYSTEM_RELEASE_INDEX_URL` | string; default `https://guided-traffic.github.io/quader/index.yaml` | The chart repository index the look-up reads: the public one, or a mirror's. An absolute https or http URL without user information, query or fragment. |

</details>

## `tracing`

<details>
<summary>11 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `tracing.allow_insecure` `QUADER_TRACING_ALLOW_INSECURE` | boolean; default `false` | Lets spans go to the collector in plaintext (an http:// endpoint, OTEL\_EXPORTER\_OTLP\_INSECURE=true). Span metadata crosses the network unencrypted and unauthenticated; for a collector reached over loopback or a mesh sidecar only. |
| `tracing.ca_file` `QUADER_TRACING_CA_FILE` | string; default `""` | CA bundle that verifies the collector. Refused with an http:// endpoint, where it would have no effect. |
| `tracing.enabled` `QUADER_TRACING_ENABLED` | boolean; default `false` |  |
| `tracing.endpoint` `QUADER_TRACING_ENDPOINT` | string; default `""` | Collector endpoint, e.g. https://otel-collector.observability:4318. https unless allow\_insecure is true. Without user information: credentials go into headers\_file. |
| `tracing.headers_file` `QUADER_TRACING_HEADERS_FILE` | path of a secret file; default `""` | One "Name: value" per line. |
| `tracing.incoming_context` `QUADER_TRACING_INCOMING_CONTEXT` | one of `trusted_peers`, `all`, `none`; default `trusted_peers` | trusted\_peers: continue an incoming traceparent only from tracing.trusted\_peers; all: from every client; none: never. A context that is not continued becomes a span link. |
| `tracing.propagate_to_upstreams` `QUADER_TRACING_PROPAGATE_TO_UPSTREAMS` | boolean; default `false` |  |
| `tracing.protocol` `QUADER_TRACING_PROTOCOL` | one of `grpc`, `http/protobuf`; default `http/protobuf` |  |
| `tracing.queue_size` `QUADER_TRACING_QUEUE_SIZE` | integer, at least 1; default `2048` |  |
| `tracing.sample_ratio` `QUADER_TRACING_SAMPLE_RATIO` | number, 0 to 1; default `0.1` |  |
| `tracing.trusted_peers` `QUADER_TRACING_TRUSTED_PEERS` | list; default `[]` | Addresses or CIDRs of peers that set a trace context Quader may continue (a mesh sidecar, an internal caller). Empty: every request starts a new trace. Never the edge proxy, which passes the client's header through. |

</details>

## `ui`

<details>
<summary>11 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `ui.client_setup.token_env_var` `QUADER_UI_CLIENT_SETUP_TOKEN_ENV_VAR` | string, at most 64 characters; default `QUADER_TOKEN` | Name of the environment variable that snippets with credentials=env read the token from. |
| `ui.client_setup.token_ttl` `QUADER_UI_CLIENT_SETUP_TOKEN_TTL` | duration, at least 1m; default `720h` | Lifetime the setup dialog asks for when it creates a token; at most auth.tokens.pat.max\_ttl. |
| `ui.default_locale` `QUADER_UI_DEFAULT_LOCALE` | string; default `""` | The installation's language: en or de, for a visitor whose browser names no language Quader has. Before it come a signed-in reader's saved language and the languages of the browser (Accept-Language), first served first. Empty (the default) is English. It holds for every page whose address names no language, the page of a failed sign-in, and the web interface of every Bastion, which receives it with its configuration. |
| `ui.default_theme` `QUADER_UI_DEFAULT_THEME` | string; default `""` | The installation's theme: cold or warm, the colours of every page whose reader chose no theme of their own and of every page without a signed-in reader (the sign-in page, error pages, the pages of every Bastion). Empty (the default) declares nothing: the administrator's setting applies (Settings, General), warm until changed. A theme declared here wins over it and is read-only in the UI, the API and the Terraform provider. A reader's own choice in their preferences wins over both. |
| `ui.deploy.max_upload_bytes` `QUADER_UI_DEPLOY_MAX_UPLOAD_BYTES` | size, at least 0; default `100MiB` | Largest file the UI uploads through the content route of a repository; a larger PUT is answered 413 before the body is read, and the deploy dialog refuses it before it starts. 0 is unlimited. Token clients upload through /files/ and are not bound by it. |
| `ui.legal.imprint.de` `QUADER_UI_LEGAL_IMPRINT_DE` | string, at most 65536 characters; default `""` | Markdown, at most 64 KiB; empty: the English text stands in, or the page does not exist. |
| `ui.legal.imprint.en` `QUADER_UI_LEGAL_IMPRINT_EN` | string, at most 65536 characters; default `""` | Markdown, at most 64 KiB; empty: the German text stands in, or the page does not exist. |
| `ui.legal.privacy.de` `QUADER_UI_LEGAL_PRIVACY_DE` | string, at most 65536 characters; default `""` | Markdown, at most 64 KiB; empty: the English text stands in, or the page does not exist. |
| `ui.legal.privacy.en` `QUADER_UI_LEGAL_PRIVACY_EN` | string, at most 65536 characters; default `""` | Markdown, at most 64 KiB; empty: the German text stands in, or the page does not exist. |
| `ui.readme.external_image_origins` `QUADER_UI_README_EXTERNAL_IMAGE_ORIGINS` | list; default `[]` | Exact https origins (https://host\[:port\], no path, no wildcard) whose images a README may show. Every other external image is shown as a link. The same list becomes the img-src of the UI's Content-Security-Policy. |
| `ui.readme.max_source_bytes` `QUADER_UI_README_MAX_SOURCE_BYTES` | size, 1KiB to 16MiB; default `512KiB` | Largest README source that is rendered; a longer one is cut and the answer says so. |

</details>

## `valkey`

<details>
<summary>27 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `valkey.address` `QUADER_VALKEY_ADDRESS` | string; default `""` | host:port; endpoint and standalone mode only. |
| `valkey.allow_insecure` `QUADER_VALKEY_ALLOW_INSECURE` | boolean; default `false` | Required for tls.mode disable. |
| `valkey.circuit_breaker.failure_threshold` `QUADER_VALKEY_CIRCUIT_BREAKER_FAILURE_THRESHOLD` | integer, at least 1; default `5` | Consecutive failed calls that open the circuit. |
| `valkey.circuit_breaker.open_duration` `QUADER_VALKEY_CIRCUIT_BREAKER_OPEN_DURATION` | duration, at least 100ms; default `5s` |  |
| `valkey.command_timeout` `QUADER_VALKEY_COMMAND_TIMEOUT` | duration, at least 10ms; default `500ms` |  |
| `valkey.connect_timeout` `QUADER_VALKEY_CONNECT_TIMEOUT` | duration, at least 10ms; default `2s` |  |
| `valkey.health_check_interval` `QUADER_VALKEY_HEALTH_CHECK_INTERVAL` | duration, at least 100ms; default `5s` |  |
| `valkey.key_prefix` `QUADER_VALKEY_KEY_PREFIX` | string, required; default `quader:` |  |
| `valkey.max_conn_lifetime` `QUADER_VALKEY_MAX_CONN_LIFETIME` | duration, at least 1s; default `30m` |  |
| `valkey.mode` `QUADER_VALKEY_MODE` | one of `sentinel`, `endpoint`, `standalone`; default `sentinel` | sentinel finds the primary through Sentinel; endpoint connects to address, a primary endpoint that follows a failover (a managed Valkey with cluster mode disabled); standalone is for development only. |
| `valkey.password_file` `QUADER_VALKEY_PASSWORD_FILE` | path of a secret file; default `""` |  |
| `valkey.reconnect.initial_backoff` `QUADER_VALKEY_RECONNECT_INITIAL_BACKOFF` | duration, at least 1ms; default `100ms` |  |
| `valkey.reconnect.max_backoff` `QUADER_VALKEY_RECONNECT_MAX_BACKOFF` | duration, at least 1ms; default `5s` |  |
| `valkey.sentinel.addresses` `QUADER_VALKEY_SENTINEL_ADDRESSES` | list; default `[]` | Sentinel host:port list; required in sentinel mode. |
| `valkey.sentinel.password_file` `QUADER_VALKEY_SENTINEL_PASSWORD_FILE` | path of a secret file; default `""` |  |
| `valkey.sentinel.primary_name` `QUADER_VALKEY_SENTINEL_PRIMARY_NAME` | string; default `""` | Name in the Sentinels' monitor line; required in sentinel mode. |
| `valkey.sentinel.refresh_interval` `QUADER_VALKEY_SENTINEL_REFRESH_INTERVAL` | duration, at least 1s; default `5s` | Periodic reconciliation with the Sentinels. |
| `valkey.sentinel.tls` `QUADER_VALKEY_SENTINEL_TLS` | boolean; default `true` | Use valkey.tls for Sentinel connections too. |
| `valkey.sentinel.username_file` `QUADER_VALKEY_SENTINEL_USERNAME_FILE` | string; default `""` |  |
| `valkey.sentinel_query_timeout` `QUADER_VALKEY_SENTINEL_QUERY_TIMEOUT` | duration, at least 10ms; default `300ms` | Per Sentinel tried. |
| `valkey.startup_answer_timeout` `QUADER_VALKEY_STARTUP_ANSWER_TIMEOUT` | duration, 0 to 5m; default `30s` | How long a starting replica holds its first readiness for Valkey's first answer, accepted or refused; without one it then becomes ready degraded. 0 does not wait. |
| `valkey.tls.ca_file` `QUADER_VALKEY_TLS_CA_FILE` | string; default `""` | Empty means the system roots (verify-full only); required with verify-ca. |
| `valkey.tls.cert_file` `QUADER_VALKEY_TLS_CERT_FILE` | string; default `""` |  |
| `valkey.tls.key_file` `QUADER_VALKEY_TLS_KEY_FILE` | path of a secret file; default `""` |  |
| `valkey.tls.mode` `QUADER_VALKEY_TLS_MODE` | one of `verify-full`, `verify-ca`, `disable`; default `verify-full` |  |
| `valkey.tls.server_name` `QUADER_VALKEY_TLS_SERVER_NAME` | string; default `""` | Empty means the host name of each address. |
| `valkey.username_file` `QUADER_VALKEY_USERNAME_FILE` | string; default `""` | Empty means the default user. |

</details>

## `vulnerabilities`

<details>
<summary>54 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `vulnerabilities.enabled` `QUADER_VULNERABILITIES_ENABLED` | boolean; default `true` | false: no sync, no evaluation, no block and no client-audit mode local; the stored findings stay as they are. |
| `vulnerabilities.enforcement` `QUADER_VULNERABILITIES_ENFORCEMENT` | one of `enforce`, `report`; default `enforce` | enforce refuses the downloads the findings block; report blocks nothing anywhere: the would-be blocks are counted in quader\_vuln\_downloads\_blocked\_total{mode="report"} and recorded with enforced false. The installation-wide override for an emergency and for measuring a policy before enforcing it. |
| `vulnerabilities.export.max_rows` `QUADER_VULNERABILITIES_EXPORT_MAX_ROWS` | integer, at least 1; default `100000` | An export that would exceed this answers 422 export\_too\_large before anything is streamed. |
| `vulnerabilities.findings.resolved_retention` `QUADER_VULNERABILITIES_FINDINGS_RESOLVED_RETENTION` | duration, 1h to 87600h; default `9600h` | A resolved finding and its events are kept this long (400 days) after it resolved; the task vuln-findings-retention deletes older ones. A finding that is re-detected before that is kept. Go durations have no day unit. |
| `vulnerabilities.images.binary` `QUADER_VULNERABILITIES_IMAGES_BINARY` | string; default `""` | The analyser: the scanner runs the analysis and the detection with it, and the loader of a scanner pod of Grype imports the database with it. Empty (the default) is the tool's own: /opt/trivy/trivy for trivy, where the chart's init container copies the binary of TRIVY\_IMAGE, and /usr/local/bin/quader-grype for grype, the program the release image ships. |
| `vulnerabilities.images.concurrency` `QUADER_VULNERABILITIES_IMAGES_CONCURRENCY` | integer, 1 to 64; default `2` | Calls to the scanner one job has in flight. The default scanner capacity is two replicas of one slot; a call above the capacity is put off with scanner\_busy. |
| `vulnerabilities.images.database.dir` `QUADER_VULNERABILITIES_IMAGES_DATABASE_DIR` | string; default `/var/lib/quader/scanner-db` | The directory of the scanner pod's copy of the database: the loader of the kind trivy-db or grype-db writes each database into \<dir\>/\<64 hex digits of its digest\> (Trivy's layer's, Grype's archive's), renamed into place only when it is complete, and keeps the newest and the one before it; the scanner of the kind trivy or grype mounts it read-only and detects with the database a call names. The chart mounts the volume \<tool\>-db there, grype-db or trivy-db. Read by the role scanner only; the worker reads none of it. |
| `vulnerabilities.images.database.dir_budget` `QUADER_VULNERABILITIES_IMAGES_DATABASE_DIR_BUDGET` | size, at least 1MiB; default `10GiB` | The room of the databases' files in dir: the loader of the kind trivy-db holds the sizes of a database's two files from the archive's headers before it writes a byte, the loader of the kind grype-db 20 times the archive's size before its import runs, and a database that does not fit beside the newest replaces it (detections answer database\_loading meanwhile). The chart sets it to the volume's size, vulnScannerGrype.database.sizeLimit or vulnScannerTrivy.database.sizeLimit. Read by the loaders of the kinds grype-db and trivy-db only. |
| `vulnerabilities.images.database.image` `QUADER_VULNERABILITIES_IMAGES_DATABASE_IMAGE` | string; default `aquasec/trivy-db` | Trivy only. The image of the database in that repository. Only aquasec/trivy-db is accepted while repository is upstream/scanner-trivy, whose include pattern admits that name only; another name is for a repository of an own project, for a registry that publishes the database under another name (ghcr.io: aquasecurity/trivy-db). |
| `vulnerabilities.images.database.max_archive_size` `QUADER_VULNERABILITIES_IMAGES_DATABASE_MAX_ARCHIVE_SIZE` | size, at least 1MiB; default `2GiB` | Largest database layer accepted: its declared size is checked before it is fetched or read, and a larger one fails the run with archive\_too\_large. The worker's spool must hold the unpacked database plus headroom. |
| `vulnerabilities.images.database.repository` `QUADER_VULNERABILITIES_IMAGES_DATABASE_REPOSITORY` | string; default `""` | Empty (the default) is the tool's system repository: upstream/scanner-grype for grype, a generic local repository the task vuln-sync-grype-db writes Grype's published database into, or upstream/scanner-trivy for trivy. For grype another value names a generic local repository of an own project that holds v6/latest.json and the archive it names, uploaded by an operator (air-gapped). For trivy: The qualified name \<projectKey\>/\<repoKey\> of the OCI repository the database comes from: the system repository upstream/scanner-trivy, a remote of mirror.gcr.io that is always private and only for the scanner, or a local or remote OCI repository of an own project, for an installation without the internet. Whoever may push to such a repository decides what the images are compared with. |
| `vulnerabilities.images.database.timeout` `QUADER_VULNERABILITIES_IMAGES_DATABASE_TIMEOUT` | duration, 10s to 24h; default `15m` | Time limit of one run's fetch and check of the database's layer, and of one load of it by the loader of a scanner pod. |
| `vulnerabilities.images.database.url` `QUADER_VULNERABILITIES_IMAGES_DATABASE_URL` | string; default `https://grype.anchore.io/databases/v6/latest.json` | Grype only. The listing of Grype's published database, its schema v6; https only. The task vuln-sync-grype-db fetches it and the archive it names (beside it at the same address), checks the archive's SHA-256 against the listing and writes both into repository as v6/latest.json and v6/\<archive\>. Empty: the task fetches nothing and uses what the repository holds, which an operator uploaded (an installation without the internet). The worker's outbound policy must admit the host: grype.anchore.io:443 by default. |
| `vulnerabilities.images.enabled` `QUADER_VULNERABILITIES_IMAGES_ENABLED` | boolean; default `true` | false: no image is scanned; a repository's images are not\_covered. The findings stay as they are, and the chart renders no scanner. |
| `vulnerabilities.images.max_attempts` `QUADER_VULNERABILITIES_IMAGES_MAX_ATTEMPTS` | integer, 1 to 100; default `5` | Attempts in quick succession at a scan that fails for a reason that may pass (a layer that has not arrived, an analyser that was killed, a scanner that was lost). After them the scan is tried once a day. |
| `vulnerabilities.images.max_entries` `QUADER_VULNERABILITIES_IMAGES_MAX_ENTRIES` | integer, at least 1; default `5000000` | Largest number of file entries in the layers of an image. |
| `vulnerabilities.images.max_image_size` `QUADER_VULNERABILITIES_IMAGES_MAX_IMAGE_SIZE` | size, at least 1MiB; default `3GiB` | Largest image scanned, compressed, config and layers together. An analysis holds the image's size plus 64 MiB of the scanner's spool budget while it runs; the chart refuses a scanner spool budget (vulnScannerTrivy.spool.sizeLimit minus spool.headroom) below scanner.slots times this limit plus 64 MiB. A larger image shows scan\_failed. |
| `vulnerabilities.images.max_layers` `QUADER_VULNERABILITIES_IMAGES_MAX_LAYERS` | integer, at least 1; default `256` | Images with more layers are not scanned and show scan\_failed. |
| `vulnerabilities.images.max_uncompressed_size` `QUADER_VULNERABILITIES_IMAGES_MAX_UNCOMPRESSED_SIZE` | size, at least 1MiB; default `32GiB` | Largest size the layers of an image may decompress to together; a larger image is treated as a decompression bomb. |
| `vulnerabilities.images.memory_limit` `QUADER_VULNERABILITIES_IMAGES_MEMORY_LIMIT` | size, at least 64MiB; default `512MiB` | Soft limit of the analyser's Go heap. The memory limit of the pod is the hard one: an image that passes the scanner's ends that pod's analysis (scanner\_lost). |
| `vulnerabilities.images.pull_timeout` `QUADER_VULNERABILITIES_IMAGES_PULL_TIMEOUT` | duration, 1m to 1h; default `10m` | The scanner's pull of one image through the scan listener, and the lifetime of its scan token. The worker's call has the deadline pull\_timeout plus timeout plus 1m. |
| `vulnerabilities.images.registry.client_name` `QUADER_VULNERABILITIES_IMAGES_REGISTRY_CLIENT_NAME` | string; default `""` | The name by which the scan listener knows the image scanner (the kind trivy or grype): a scanner's report of itself is recorded as a replica of vuln-scanner-\<tool\> only from a client certificate that lists it exactly among its DNS names. It must be one of server.scan\_clients when that list is set, and differ from malware.scan\_listener.client\_name. Empty: the scan listener records no image scanner (the role all, where no scanner pod runs). The chart sets \<fullname\>-vuln-scanner-\<tool\>.\<namespace\>.svc. |
| `vulnerabilities.images.registry.server_name` `QUADER_VULNERABILITIES_IMAGES_REGISTRY_SERVER_NAME` | string; default `""` | The name the scanner requires in the scan listener's certificate, which must chain to server.internal\_tls.ca\_file and list it exactly among its DNS names; empty is the host of url. The chart sets \<fullname\>-packages.\<namespace\>.svc, the name of packages. The names the scan listener admits are server.scan\_clients. |
| `vulnerabilities.images.registry.url` `QUADER_VULNERABILITIES_IMAGES_REGISTRY_URL` | string; default `""` | The scan listener of packages, an origin: https://\<fullname\>-packages-scan.\<namespace\>.svc:8082 in the chart, which sets it. Required in a scanner and in the loader of its database (the kind trivy-db or grype-db); the role all builds neither. The scanner reads no other address: a call cannot point it elsewhere. |
| `vulnerabilities.images.run_slice` `QUADER_VULNERABILITIES_IMAGES_RUN_SLICE` | duration, 10s to 24h; default `10m` | How long one job keeps its slot on the queue vuln before the rest of the work goes to the next job, so that an advisory sync gets its turn. |
| `vulnerabilities.images.scan_delay` `QUADER_VULNERABILITIES_IMAGES_SCAN_DELAY` | duration, 0 to 1h; default `30s` | Delay before a new manifest is scanned, so that a pull of a remote image has brought its layers. |
| `vulnerabilities.images.scan_dir` `QUADER_VULNERABILITIES_IMAGES_SCAN_DIR` | string; default `""` | Local directory of the scanner's working files below its spool: the analyses and the detections. Empty (the default) is \<storage.spool.dir\>/imagescan, so the files lie on the volume whose budget counts them: the compressed size of the image plus 64 MiB per analysis, 64 MiB per detection. Lost with the pod without harm. Read by the scanner only; the worker writes nothing of a scan to its disk. |
| `vulnerabilities.images.scanner.client_name` `QUADER_VULNERABILITIES_IMAGES_SCANNER_CLIENT_NAME` | string; default `""` | The name the scanner's listener requires in a client certificate, listed exactly among its DNS names: the worker's. Required in a scanner while server.tls serves TLS; empty in the role all, where the CA alone admits. The chart sets \<fullname\>-worker.\<namespace\>.svc. |
| `vulnerabilities.images.scanner.server_name` `QUADER_VULNERABILITIES_IMAGES_SCANNER_SERVER_NAME` | string; default `""` | The name the worker requires in the scanner's certificate, which must chain to server.internal\_tls.ca\_file and list it exactly among its DNS names, no wildcard standing for it; empty is the host of url. The chart sets \<fullname\>-vuln-scanner-\<tool\>.\<namespace\>.svc, the scanner's name. |
| `vulnerabilities.images.scanner.slots` `QUADER_VULNERABILITIES_IMAGES_SCANNER_SLOTS` | integer, 1 to 16; default `1` | Calls one scanner process runs at a time, analyses and detections together; a call while every slot holds one is answered 503 scanner\_busy. The chart checks the scanner's spool against it; more than one slot lets the calls of one pod reach each other, so scale by replicas. |
| `vulnerabilities.images.scanner.tool` `QUADER_VULNERABILITIES_IMAGES_SCANNER_TOOL` | one of `trivy`, `grype`; default `grype` | The tool that scans container images in this installation: grype (the default), Syft's analysis and Grype's detection in the unit vuln-scanner-grype, or trivy, Trivy's in the unit vuln-scanner-trivy. One tool per installation; the scans and the stored analyses are kept per tool, so a change scans every image again with the new one, and the findings keep their identity per advisory. The chart renders the unit of the tool its value vulnerabilities.images.scanner.tool names. |
| `vulnerabilities.images.scanner.url` `QUADER_VULNERABILITIES_IMAGES_SCANNER_URL` | string; default `""` | The scanner's listener, an origin: https://\<fullname\>-vuln-scanner-\<tool\>.\<namespace\>.svc:8080 in the chart, which sets it. Required in a worker while the image scanning is on. The role all builds no image scanner: with it empty there, the image scanning's job ends at once with the result no image scanner is configured and touches no row; set, the role all calls the scanner at that address. |
| `vulnerabilities.images.timeout` `QUADER_VULNERABILITIES_IMAGES_TIMEOUT` | duration, 10s to 24h; default `15m` | Time limit of one step of the analyser in the scanner: the analysis and the detection. The worker's call of a detection has the deadline timeout plus 1m. |
| `vulnerabilities.matching.public_upstreams` `QUADER_VULNERABILITIES_MATCHING_PUBLIC_UPSTREAMS` | map; default `{"apk":["cdn.alpinelinux.org","dl-cdn.alpinelinux.org"],"cargo":["index.crates.io","static.crates.io"],"composer":["repo.packagist.org","packages.drupal.org"],"cran":["cloud.r-project.org","cran.r-project.org"],"deb":["deb.debian.org","security.debian.org"],"go":["proxy.golang.org"],"hex":["repo.hex.pm"],"maven":["repo.maven.apache.org","repo1.maven.org"],"npm":["registry.npmjs.org"],"nuget":["api.nuget.org","www.nuget.org"],"pub":["pub.dev","pub.dartlang.org"],"pypi":["pypi.org","files.pythonhosted.org"],"rpm":["dl.rockylinux.org","repo.almalinux.org","downloadcontentcdn.opensuse.org","download.opensuse.org"],"rubygems":["rubygems.org","index.rubygems.org"],"vsx":["open-vsx.org"]}` | Per format ID, the hosts of the public registries. A remote repository whose upstream host is listed is matched with matchPublicAdvisories auto; any other remote is not\_covered until it sets always. Replaces the whole map when set. |
| `vulnerabilities.sources.eol.mode` `QUADER_VULNERABILITIES_SOURCES_EOL_MODE` | one of `online`, `repository`, `off`; default `online` | online: the task vuln-sync-eol fetches endoflife.date's document of every product (MIT licence) with If-None-Match; repository: it reads eol/products-full.json from the mirror repository, for an installation without the internet; off: the stored release lines stay as they are, and the days they name still pass, so a line ends on its day without a new download. |
| `vulnerabilities.sources.eol.repository` `QUADER_VULNERABILITIES_SOURCES_EOL_REPOSITORY` | string; default `""` | Mode repository: the qualified name \<projectKey\>/\<repoKey\> of a generic local repository that holds eol/products-full.json. Whoever holds deploy on it decides the end-of-life data of the installation. |
| `vulnerabilities.sources.eol.url` `QUADER_VULNERABILITIES_SOURCES_EOL_URL` | string; default `https://endoflife.date/api/v1/products/full` | The document of every product and its release lines; https only. Not fetched while mode is not online. |
| `vulnerabilities.sources.epss.mode` `QUADER_VULNERABILITIES_SOURCES_EPSS_MODE` | one of `online`, `repository`, `off`; default `off` | online: the task vuln-sync-epss fetches FIRST's daily EPSS file and every finding shows the exploit probability of its CVE; repository: it reads epss/epss\_scores-current.csv.gz from the mirror repository; off (the default): nothing is fetched and no score is shown. The operator who switches EPSS on decides whether the data's terms permit the installation's use: FIRST publishes the EPSS scores without a stated licence, its site reads "All Rights Reserved", and it asks for attribution in products that use the scores, which the UI and the API show; Quader makes no statement about what that permits. |
| `vulnerabilities.sources.epss.repository` `QUADER_VULNERABILITIES_SOURCES_EPSS_REPOSITORY` | string; default `""` | Mode repository: the qualified name \<projectKey\>/\<repoKey\> of a generic local repository that holds epss/epss\_scores-current.csv.gz. Whoever holds deploy on it decides the scores the installation shows. |
| `vulnerabilities.sources.epss.url` `QUADER_VULNERABILITIES_SOURCES_EPSS_URL` | string; default `https://epss.empiricalsecurity.com/epss_scores-current.csv.gz` | The daily EPSS file; https only. Not fetched while mode is not online. |
| `vulnerabilities.sources.kev.mode` `QUADER_VULNERABILITIES_SOURCES_KEV_MODE` | one of `online`, `repository`, `off`; default `online` | online, repository (kev/known\_exploited\_vulnerabilities.json in the mirror repository) or off; with off every known-exploited flag stays as it was last computed. |
| `vulnerabilities.sources.kev.repository` `QUADER_VULNERABILITIES_SOURCES_KEV_REPOSITORY` | string; default `""` | Mode repository: the qualified name \<projectKey\>/\<repoKey\> of a generic local repository. |
| `vulnerabilities.sources.kev.url` `QUADER_VULNERABILITIES_SOURCES_KEV_URL` | string; default `https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json` | The catalog; https only. |
| `vulnerabilities.sources.osv.base_url` `QUADER_VULNERABILITIES_SOURCES_OSV_BASE_URL` | string; default `https://osv-vulnerabilities.storage.googleapis.com/` | The root of the OSV export bucket; https only. The sync requests \<ecosystem\>/all.zip, \<ecosystem\>/modified\_id.csv and \<ecosystem\>/\<id\>.json below it, never the global archive. |
| `vulnerabilities.sources.osv.ecosystems` `QUADER_VULNERABILITIES_SOURCES_OSV_ECOSYSTEMS` | list; default `[]` | OSV ecosystems to import. Empty: every ecosystem of a format that has the vulnerability adapter in this release (npm, NuGet, Debian, PyPI, Go, Maven, crates.io, Rocky Linux, AlmaLinux, openSUSE, Alpine, Packagist, RubyGems, Pub, CRAN, VSCode, Hex). The list may only narrow that set; an ecosystem without an adapter is refused. A repository of an ecosystem left out is not covered: it never waits for advisory data, and onMissingData block does not refuse its versions. |
| `vulnerabilities.sources.osv.full_resync_threshold` `QUADER_VULNERABILITIES_SOURCES_OSV_FULL_RESYNC_THRESHOLD` | integer, at least 1; default `2000` | Changed records above which an incremental run turns into a full one. |
| `vulnerabilities.sources.osv.max_archive_size` `QUADER_VULNERABILITIES_SOURCES_OSV_MAX_ARCHIVE_SIZE` | size, at least 1MiB; default `1GiB` | Largest archive accepted. The worker's spool (worker.spool.sizeLimit) must hold one archive plus headroom. |
| `vulnerabilities.sources.osv.max_record_size` `QUADER_VULNERABILITIES_SOURCES_OSV_MAX_RECORD_SIZE` | size, 1KiB to 64MiB; default `8MiB` | Largest advisory record that is held whole, in the archive uncompressed and fetched singly. A larger record is read as a stream and applied with its names and ranges and as much again of the versions it lists; one that is too large even for that is rejected and counted, and the run goes on. |
| `vulnerabilities.sources.osv.max_shrink` `QUADER_VULNERABILITIES_SOURCES_OSV_MAX_SHRINK` | number, 0 to 1; default `0.2` | The share of an ecosystem's stored records a full sync may delete. A larger shrink fails the run with shrink\_refused and changes nothing; a manual run with {"acceptShrink": true} overrides it once. |
| `vulnerabilities.sources.osv.mode` `QUADER_VULNERABILITIES_SOURCES_OSV_MODE` | one of `online`, `repository`, `off`; default `online` | online: the worker role fetches the per-ecosystem archives; repository: it reads them from a generic local repository of the installation, for an air-gapped installation; off: the stored data stays as it is and ages, and is never deleted by turning the source off. |
| `vulnerabilities.sources.osv.overlap` `QUADER_VULNERABILITIES_SOURCES_OSV_OVERLAP` | duration, 0 to 168h; default `1h` | Subtracted from the time a download started to set the watermark, because the exporter writes the archive and the change file at different times. |
| `vulnerabilities.sources.osv.repository` `QUADER_VULNERABILITIES_SOURCES_OSV_REPOSITORY` | string; default `""` | Mode repository: the qualified name \<projectKey\>/\<repoKey\> of a generic local repository that holds osv/\<ecosystem\>/all.zip. Whoever holds deploy on it decides the advisory data of the installation. |
| `vulnerabilities.sources.osv.timeout` `QUADER_VULNERABILITIES_SOURCES_OSV_TIMEOUT` | duration, 10s to 24h; default `10m` | Timeout of one archive download; a record or a part of the change file has 30 s. |
| `vulnerabilities.stale_after` `QUADER_VULNERABILITIES_STALE_AFTER` | duration, 1m to 8760h; default `24h` | An ecosystem whose last successful sync is older than this is stale: evaluation and enforcement continue on the stored data, the report shows a banner and the alert QuaderVulnerabilityDataStale fires. Staleness never affects readiness. |

</details>

## Bastion

A Bastion reads a tree of its own; the chart `quader-bastion` renders it from its value `config`.

<details>
<summary>bastion · 56 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `bastion.answers.grace_period` `QUADER_BASTION_ANSWERS_GRACE_PERIOD` | duration, 0s to 24h; default `15m` | Extension of an answer's period while the main installation is unreachable. |
| `bastion.answers.max_entries` `QUADER_BASTION_ANSWERS_MAX_ENTRIES` | integer, at least 1000; default `200000` | Answers kept per replica, least recently used first. It also bounds their memory: 2 KiB per entry together, at least 1 MiB. |
| `bastion.answers.period` `QUADER_BASTION_ANSWERS_PERIOD` | duration, 30s to 1h; default `5m` | How long an answer of the main installation is usable. |
| `bastion.audit.batch_size` `QUADER_BASTION_AUDIT_BATCH_SIZE` | integer, at least 1; default `500` | Events per request to the main installation; at most bastions.downloads.max\_batch there. |
| `bastion.audit.buffer_events` `QUADER_BASTION_AUDIT_BUFFER_EVENTS` | integer, at least 1; default `100000` | Events held in memory per replica; one that finds the buffer full is dropped and counted. |
| `bastion.audit.flush_interval` `QUADER_BASTION_AUDIT_FLUSH_INTERVAL` | duration, 100ms to 1h; default `1s` |  |
| `bastion.audit.spool_max_events` `QUADER_BASTION_AUDIT_SPOOL_MAX_EVENTS` | integer, at least 0; default `1000000` | Events the drain writes to the cache backend's audit-spool at most; 0 spools nothing. |
| `bastion.cache.access_resolution` `QUADER_BASTION_CACHE_ACCESS_RESOLUTION` | duration, 1s to 24h; default `1h` | A served entry's last access is written at most this often. |
| `bastion.cache.artifact_revalidate_after` `QUADER_BASTION_CACHE_ARTIFACT_REVALIDATE_AFTER` | duration, 1s to 24h; default `10m` | A cached artifact is checked again after this period. |
| `bastion.cache.backend` `QUADER_BASTION_CACHE_BACKEND` | one of `volume`, `bucket`; default `volume` | Where the cache lives: a local volume per replica, or a bucket of the Bastion's own shared by its replicas. |
| `bastion.cache.bucket.bucket` `QUADER_BASTION_CACHE_BUCKET_BUCKET` | string; default `""` | The Bastion's own bucket; required with the bucket backend. |
| `bastion.cache.bucket.ca_file` `QUADER_BASTION_CACHE_BUCKET_CA_FILE` | string; default `""` | CA bundle that verifies the bucket endpoint, added to the system roots (trustedCA of the chart). |
| `bastion.cache.bucket.credentials.access_key_id_file` `QUADER_BASTION_CACHE_BUCKET_CREDENTIALS_ACCESS_KEY_ID_FILE` | path of a secret file; default `""` |  |
| `bastion.cache.bucket.credentials.role_arn` `QUADER_BASTION_CACHE_BUCKET_CREDENTIALS_ROLE_ARN` | string; default `""` |  |
| `bastion.cache.bucket.credentials.secret_access_key_file` `QUADER_BASTION_CACHE_BUCKET_CREDENTIALS_SECRET_ACCESS_KEY_FILE` | path of a secret file; default `""` |  |
| `bastion.cache.bucket.credentials.source` `QUADER_BASTION_CACHE_BUCKET_CREDENTIALS_SOURCE` | one of `static`, `webIdentity`, `default`; default `static` |  |
| `bastion.cache.bucket.credentials.web_identity_token_file` `QUADER_BASTION_CACHE_BUCKET_CREDENTIALS_WEB_IDENTITY_TOKEN_FILE` | path of a secret file; default `""` | The projected service account token of the workload identity; set by the operator (the chart renders no volume for it). |
| `bastion.cache.bucket.endpoint` `QUADER_BASTION_CACHE_BUCKET_ENDPOINT` | string; default `""` | Empty means AWS endpoint resolution for the region; https only. |
| `bastion.cache.bucket.force_path_style` `QUADER_BASTION_CACHE_BUCKET_FORCE_PATH_STYLE` | boolean; default `false` | True for SeaweedFS, MinIO and Ceph RGW. |
| `bastion.cache.bucket.prefix` `QUADER_BASTION_CACHE_BUCKET_PREFIX` | string; default `quader-bastion` |  |
| `bastion.cache.bucket.region` `QUADER_BASTION_CACHE_BUCKET_REGION` | string; default `""` |  |
| `bastion.cache.documents_max_bytes` `QUADER_BASTION_CACHE_DOCUMENTS_MAX_BYTES` | size, at least 1MiB; default `2GiB` | A share of max\_bytes for shared documents, so that documents never evict artifacts; the artifacts get the rest less bastion.gui.max\_bytes, which must hold one object of max\_object\_bytes. |
| `bastion.cache.encryption_key_file` `QUADER_BASTION_CACHE_ENCRYPTION_KEY_FILE` | path of a secret file; default `""` | File with the cache key (32 random bytes, raw or base64): with it every object of the cache store is encrypted or sealed below a tree named by the key's identifier, and a new key is an empty cache; empty keeps the cache plain. Rendered by the chart from secrets.cacheKey; read at start. |
| `bastion.cache.fill_wait_max` `QUADER_BASTION_CACHE_FILL_WAIT_MAX` | duration, 30s to 1h; default `10m` | How long a replica waits for another replica's fill of the same cache key while that replica keeps extending its fetch lock, sending nothing, before it fetches itself; the bucket backend with Valkey only. |
| `bastion.cache.max_bytes` `QUADER_BASTION_CACHE_MAX_BYTES` | size, at least 1MiB; default `20GiB` | Artifacts, documents and the public catalogue stay below this; a sweep evicts by last access. Less documents\_max\_bytes and bastion.gui.max\_bytes it holds at least one object of max\_object\_bytes: the artifacts' room, or the role does not start. |
| `bastion.cache.max_object_bytes` `QUADER_BASTION_CACHE_MAX_OBJECT_BYTES` | size, at least 1KiB; default `2GiB` | Larger answers are passed through and not kept. At most max\_bytes less documents\_max\_bytes less bastion.gui.max\_bytes. |
| `bastion.cache.metadata_revalidate_after` `QUADER_BASTION_CACHE_METADATA_REVALIDATE_AFTER` | duration, 1s to 24h; default `1m` | A shared document is asked about again after this period. |
| `bastion.cache.negative_max_entries` `QUADER_BASTION_CACHE_NEGATIVE_MAX_ENTRIES` | integer, at least 0; default `100000` | Negative entries per replica; 0 keeps none. It also bounds their memory: 2 KiB per entry together, at least 1 MiB. |
| `bastion.cache.negative_period` `QUADER_BASTION_CACHE_NEGATIVE_PERIOD` | duration, 1s to 24h; default `1m` | How long a 404 marked absent is replayed. |
| `bastion.cache.private_documents_max_bytes` `QUADER_BASTION_CACHE_PRIVATE_DOCUMENTS_MAX_BYTES` | size, at least 0; default `256MiB` | Memory per replica for the callers' private document copies. |
| `bastion.cache.spool_max_bytes` `QUADER_BASTION_CACHE_SPOOL_MAX_BYTES` | size, at least 1MiB; default `2GiB` | The bytes all fills in progress of a replica may hold in temporary storage together. A file takes its whole size at its start; one that does not fit is served and not kept. Raise it when large files are fetched at the same time. At least max\_object\_bytes. With the bucket backend the chart sizes the pod's tmp volume from it. |
| `bastion.cache.sweep_interval` `QUADER_BASTION_CACHE_SWEEP_INTERVAL` | duration, 10s to 24h; default `5m` | How often the eviction sweep runs. |
| `bastion.cache.volume.dir` `QUADER_BASTION_CACHE_VOLUME_DIR` | string; default `/var/cache/quader-bastion` | Mount point of the cache volume; rendered by the chart. |
| `bastion.cache.volume.persistent` `QUADER_BASTION_CACHE_VOLUME_PERSISTENT` | boolean; default `false` | Rendered by the chart: true for cacheVolume.type persistent. The replica reports from it whether its copy of the public catalogue survives a restart. |
| `bastion.edge_limit.connections` `QUADER_BASTION_EDGE_LIMIT_CONNECTIONS` | integer, at least 0; default `0` | The requests in flight per address the ingress admits (edgeLimit.connections); 0 sets none. |
| `bastion.edge_limit.enabled` `QUADER_BASTION_EDGE_LIMIT_ENABLED` | boolean; default `false` | Whether the ingress limits per address (edgeLimit.enabled). |
| `bastion.edge_limit.requests_per_second` `QUADER_BASTION_EDGE_LIMIT_REQUESTS_PER_SECOND` | integer, at least 0; default `0` | The requests a second per address the ingress admits (edgeLimit.requestsPerSecond); 0 sets none. |
| `bastion.feed.poll_interval` `QUADER_BASTION_FEED_POLL_INTERVAL` | duration, 1s to 10s; default `2s` | How often every replica reads the feed. |
| `bastion.gui.docs_index_max_bytes` `QUADER_BASTION_GUI_DOCS_INDEX_MAX_BYTES` | size, at least 1MiB; default `128MiB` | Memory per replica for the index of the public packages' documentation, which the documentation search, the search of a Terraform provider by its resources and the sitemap read. Above it the packages with the largest documentation are left out of them, their own pages keep it, and QuaderBastionDocsIndexCut fires. Raise the memory limit of the pod with it. |
| `bastion.gui.max_bytes` `QUADER_BASTION_GUI_MAX_BYTES` | size, at least 1MiB; default `4GiB` | A share of cache.max\_bytes for the public catalogue's documents as stored (compressed), reserved whether or not the web interface is on; a catalogue above it is kept and raises QuaderBastionCatalogueOverBound. The artifacts get max\_bytes less documents\_max\_bytes less this, which must hold one object of max\_object\_bytes. |
| `bastion.gui.poll_interval` `QUADER_BASTION_GUI_POLL_INTERVAL` | duration, 1s to 10m; default `10s` | How often the replica reads the change list of the public catalogue while the web interface is on; a feed entry of the kinds grants, settings, content and catalogue makes it read at once. |
| `bastion.gui.stale_after` `QUADER_BASTION_GUI_STALE_AFTER` | duration, 1m to 720h; default `1h` | The age of the catalogue's last confirmation after which the web interface says its information is old and QuaderBastionCatalogueStale fires; the pages are served whatever the age. |
| `bastion.main.ca_file` `QUADER_BASTION_MAIN_CA_FILE` | string; default `""` | CA bundle that verifies the main installation, added to the system roots (trustedCA of the chart). |
| `bastion.main.connect_timeout` `QUADER_BASTION_MAIN_CONNECT_TIMEOUT` | duration, 100ms to 2m; default `5s` |  |
| `bastion.main.handshake_interval` `QUADER_BASTION_MAIN_HANDSHAKE_INTERVAL` | duration, 5s to 1m; default `1m` | How often the handshake is repeated; at most 1m, so the main installation counts a live deployment within its window of 3m. |
| `bastion.main.max_forwarded_body` `QUADER_BASTION_MAIN_MAX_FORWARDED_BODY` | size, at least 0; default `8MiB` | Largest body the Bastion forwards on a read route that takes one, npm's bulk audit. |
| `bastion.main.packages_url` `QUADER_BASTION_MAIN_PACKAGES_URL` | string; default `""` | The Service of the main installation's role packages, for example https://quader-packages.quader.svc:8080; the forwarded package and raw-file requests and the probes go there, everything else to url. Empty means url for both; https only. |
| `bastion.main.response_header_timeout` `QUADER_BASTION_MAIN_RESPONSE_HEADER_TIMEOUT` | duration, 1s to 10m; default `30s` | How long the main installation may take to answer a request before the Bastion answers 504 gateway\_timeout. |
| `bastion.main.token_file` `QUADER_BASTION_MAIN_TOKEN_FILE` | path of a secret file; default `""` | File with the qdr\_bst\_ token, read again every token\_reload\_interval; required to serve. |
| `bastion.main.token_reload_interval` `QUADER_BASTION_MAIN_TOKEN_RELOAD_INTERVAL` | duration, 1s to 10m; default `10s` | How often the token file is read again. |
| `bastion.main.unreachable_after` `QUADER_BASTION_MAIN_UNREACHABLE_AFTER` | duration, at least 3s; default `10s` | No answered handshake or no successful feed poll for this long makes the replica treat the main installation as unreachable; at least 3 x bastion.feed.poll\_interval. |
| `bastion.main.url` `QUADER_BASTION_MAIN_URL` | string, required; default `""` | The main endpoint of the main installation, for example https://quader.example.com; https only. |
| `bastion.min_replicas` `QUADER_BASTION_MIN_REPLICAS` | integer, 0 to 1000; default `0` | Rendered by the chart: replicaCount, or autoscaling.minReplicas with autoscaling. The Bastions page of the main installation warns when fewer replicas run; 0 is not known, and at most replicas. |
| `bastion.replicas` `QUADER_BASTION_REPLICAS` | integer, 1 to 1000; default `1` | Rendered by the chart: replicaCount, or autoscaling.maxReplicas with autoscaling. |
| `bastion.signing_key_file` `QUADER_BASTION_SIGNING_KEY_FILE` | path of a secret file; default `""` | File with the HMAC-SHA-256 key (32 random bytes) that signs every record the replica serves from: cache entries, the stored configuration, the catalogue's state record, and negative entries and answers in Valkey; required to serve. Rendered by the chart from secrets.signingKey; read at start. |
| `bastion.token.warn_before` `QUADER_BASTION_TOKEN_WARN_BEFORE` | duration, at least 1h; default `720h` | The log warns and QuaderBastionTokenExpiresSoon fires below this remaining lifetime of the token. |

</details>

<details>
<summary>log · 10 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `log.add_source` `QUADER_LOG_ADD_SOURCE` | boolean; default `false` |  |
| `log.format` `QUADER_LOG_FORMAT` | one of `json`, `text`; default `json` |  |
| `log.level` `QUADER_LOG_LEVEL` | one of `debug`, `info`, `warn`, `error`; default `info` | Level of Quader's own messages and of the upstream log. The request log (log.request.enabled) and the log copy of the audit trail are written whatever it says. |
| `log.levels` `QUADER_LOG_LEVELS` | map; default `{}` | Per-component level, e.g. {"proxy":"debug"}. |
| `log.override_max_duration` `QUADER_LOG_OVERRIDE_MAX_DURATION` | duration, at least 1m; default `24h` |  |
| `log.request.enabled` `QUADER_LOG_REQUEST_ENABLED` | boolean; default `true` |  |
| `log.request.ops_listener` `QUADER_LOG_REQUEST_OPS_LISTENER` | boolean; default `false` | Also log probe and metrics requests. |
| `log.request.redact_query_params` `QUADER_LOG_REQUEST_REDACT_QUERY_PARAMS` | list; default `["token","access_token","password","secret","sig","signature","X-Amz-Signature","X-Amz-Credential","X-Amz-Security-Token","X-Goog-Signature","X-Goog-Credential","validate_token","verify","jwt","hmac","cf_sign"]` | Query parameters whose value is redacted in the request path and in logged URLs. |
| `log.ring_buffer_bytes` `QUADER_LOG_RING_BUFFER_BYTES` | size, at least 0; default `8MiB` | Upper bound of the bytes the ring buffer holds; the oldest records go first. A record above 16 KiB is kept as a stub. |
| `log.ring_buffer_records` `QUADER_LOG_RING_BUFFER_RECORDS` | integer, at least 0; default `5000` |  |

</details>

<details>
<summary>metrics · 2 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `metrics.auth` `QUADER_METRICS_AUTH` | one of `none`, `static`; default `none` | Authentication of /metrics on the ops listener: none, or static, a bearer token. The probes stay open. |
| `metrics.bearer_token_file` `QUADER_METRICS_BEARER_TOKEN_FILE` | path of a secret file; default `""` | File with the bearer token of auth static, read at every scrape; rendered by the chart from secrets.metricsToken. |

</details>

<details>
<summary>runtime · 3 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `runtime.memory_limit_bytes` `QUADER_RUNTIME_MEMORY_LIMIT_BYTES` | size, at least 0; default `0` | Container memory limit; 0 means none known. |
| `runtime.memory_limit_ratio` `QUADER_RUNTIME_MEMORY_LIMIT_RATIO` | number, 0.1 to 1; default `0.85` | Share of the container memory limit given to the Go runtime. |
| `runtime.termination_grace_period` `QUADER_RUNTIME_TERMINATION_GRACE_PERIOD` | duration, at least 0s; default `0s` | Pod grace period; 0 means unknown. |

</details>

<details>
<summary>server · 25 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `server.base_url` `QUADER_SERVER_BASE_URL` | string, required; default `""` | The origin this Bastion answers for, for example https://packages.example.com; the Bastion sends it to the main installation as the forwarded host and requires the handshake to honour it. |
| `server.forwarded_header` `QUADER_SERVER_FORWARDED_HEADER` | one of `x-forwarded-for`, `forwarded`; default `x-forwarded-for` | The one header family the ingress rewrites; the other is never read. |
| `server.listen` `QUADER_SERVER_LISTEN` | string; default `:8443` | Client listener: the Bastion's read flow (TLS). |
| `server.max_in_flight` `QUADER_SERVER_MAX_IN_FLIGHT` | integer, at least 1; default `1024` | Concurrent requests per replica. The client listener holds at most four times as many connections open, fewer on a small memory limit; beyond, a new connection takes the place of an idle one or waits until one closes. |
| `server.ops_listen` `QUADER_SERVER_OPS_LISTEN` | string; default `:8081` | Ops listener: probes and metrics. |
| `server.ops_tls.certificates` `QUADER_SERVER_OPS_TLS_CERTIFICATES` | list of objects; default `[]` | With inherit false: the ops listener's certificate/key pairs; empty means plain HTTP, allowed only while server.tls is plain too. |
| `server.ops_tls.certificates[].cert_file` | string, required | PEM certificate chain, leaf first. |
| `server.ops_tls.certificates[].key_file` | path of a secret file, required | PEM private key of the certificate; read again on every reload, never logged. |
| `server.ops_tls.client_auth` `QUADER_SERVER_OPS_TLS_CLIENT_AUTH` | one of `none`, `verify_if_given`, `require`; default `none` | With inherit false: client certificates on the ops listener; probes present none, so require breaks HTTPS probes. |
| `server.ops_tls.client_ca_file` `QUADER_SERVER_OPS_TLS_CLIENT_CA_FILE` | string; default `""` | With inherit false: CAs a client certificate on the ops listener must chain to. |
| `server.ops_tls.client_crl_file` `QUADER_SERVER_OPS_TLS_CLIENT_CRL_FILE` | string; default `""` | With inherit false: file with the revocation lists of the ops listener's client CAs, as in server.tls. |
| `server.ops_tls.client_dns_names` `QUADER_SERVER_OPS_TLS_CLIENT_DNS_NAMES` | list; default `[]` | With inherit false: host patterns of the DNS names admitted on the ops listener, as in server.tls. |
| `server.ops_tls.inherit` `QUADER_SERVER_OPS_TLS_INHERIT` | boolean; default `true` | true: the ops listener serves server.tls's certificates, min\_version and reload\_interval without client certificates; false: the keys below are its own block. |
| `server.ops_tls.min_version` `QUADER_SERVER_OPS_TLS_MIN_VERSION` | one of `1.2`, `1.3`; default `1.2` | With inherit false: lowest TLS version of the ops listener. |
| `server.ops_tls.reload_interval` `QUADER_SERVER_OPS_TLS_RELOAD_INTERVAL` | duration, at least 1s; default `10s` | With inherit false: reload interval of the ops listener's files. |
| `server.tls.certificates` `QUADER_SERVER_TLS_CERTIFICATES` | list of objects; default `[]` | Certificate/key pairs (PEM). SNI selects the pair whose names match, wildcard certificates included; the first pair is the default. Empty means plain HTTP. |
| `server.tls.certificates[].cert_file` | string, required | PEM certificate chain, leaf first. |
| `server.tls.certificates[].key_file` | path of a secret file, required | PEM private key of the certificate; read again on every reload, never logged. |
| `server.tls.client_auth` `QUADER_SERVER_TLS_CLIENT_AUTH` | one of `none`, `verify_if_given`, `require`; default `none` | none: no client certificate is requested; verify\_if\_given: a presented certificate must chain to client\_ca\_file; require: a client without one is refused in the handshake. |
| `server.tls.client_ca_file` `QUADER_SERVER_TLS_CLIENT_CA_FILE` | string; default `""` | PEM bundle of the CAs a client certificate must chain to (mutual TLS for the edge). Required unless client\_auth is none. |
| `server.tls.client_crl_file` `QUADER_SERVER_TLS_CLIENT_CRL_FILE` | string; default `""` | File with the revocation lists (CRL) of the client CAs, PEM or DER, at most 4 MiB; a certificate its issuer's list names is refused in the handshake. A list past its next update stays in use. Empty reads none; needs client\_ca\_file. |
| `server.tls.client_dns_names` `QUADER_SERVER_TLS_CLIENT_DNS_NAMES` | list; default `[]` | Host patterns (\* and ? as wildcards): a client certificate is admitted when one of its DNS names (subject alternative names) matches one. Empty admits every certificate the CAs issued. At most 20; needs client\_ca\_file. |
| `server.tls.min_version` `QUADER_SERVER_TLS_MIN_VERSION` | one of `1.2`, `1.3`; default `1.2` | Lowest TLS version accepted; TLS 1.3 is preferred either way. |
| `server.tls.reload_interval` `QUADER_SERVER_TLS_RELOAD_INTERVAL` | duration, at least 1s; default `10s` | How often every file of the block is read and compared by content. A changed certificate serves new handshakes within this interval. |
| `server.trusted_proxies` `QUADER_SERVER_TRUSTED_PROXIES` | list; default `[]` | Addresses or CIDRs of the Bastion's own ingress that set the forwarding header. A /0 prefix is refused. |

</details>

<details>
<summary>tracing · 8 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `tracing.allow_insecure` `QUADER_TRACING_ALLOW_INSECURE` | boolean; default `false` | Lets spans go to the collector in plaintext; for a collector on loopback or behind a sidecar only. |
| `tracing.ca_file` `QUADER_TRACING_CA_FILE` | string; default `""` | CA bundle that verifies the collector, added to the system roots (trustedCA of the chart). |
| `tracing.enabled` `QUADER_TRACING_ENABLED` | boolean; default `false` |  |
| `tracing.endpoint` `QUADER_TRACING_ENDPOINT` | string; default `""` | Collector endpoint, for example https://otel-collector.observability:4318; https unless allow\_insecure is true. |
| `tracing.headers_file` `QUADER_TRACING_HEADERS_FILE` | path of a secret file; default `""` | One "Name: value" per line. |
| `tracing.protocol` `QUADER_TRACING_PROTOCOL` | one of `grpc`, `http/protobuf`; default `http/protobuf` |  |
| `tracing.queue_size` `QUADER_TRACING_QUEUE_SIZE` | integer, at least 1; default `2048` |  |
| `tracing.sample_ratio` `QUADER_TRACING_SAMPLE_RATIO` | number, 0 to 1; default `0.1` |  |

</details>

<details>
<summary>ui · 4 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `ui.legal.imprint.de` `QUADER_UI_LEGAL_IMPRINT_DE` | string, at most 65536 characters; default `""` | Markdown, at most 64 KiB; empty: the English text stands in, or the page does not exist. |
| `ui.legal.imprint.en` `QUADER_UI_LEGAL_IMPRINT_EN` | string, at most 65536 characters; default `""` | Markdown, at most 64 KiB; empty: the German text stands in, or the page does not exist. |
| `ui.legal.privacy.de` `QUADER_UI_LEGAL_PRIVACY_DE` | string, at most 65536 characters; default `""` | Markdown, at most 64 KiB; empty: the English text stands in, or the page does not exist. |
| `ui.legal.privacy.en` `QUADER_UI_LEGAL_PRIVACY_EN` | string, at most 65536 characters; default `""` | Markdown, at most 64 KiB; empty: the German text stands in, or the page does not exist. |

</details>

<details>
<summary>valkey · 26 keys</summary>

| Key and variable | Type and default | Description |
|---|---|---|
| `valkey.address` `QUADER_VALKEY_ADDRESS` | string; default `""` | host:port; endpoint and standalone mode only. |
| `valkey.allow_insecure` `QUADER_VALKEY_ALLOW_INSECURE` | boolean; default `false` | Required for tls.mode disable. |
| `valkey.circuit_breaker.failure_threshold` `QUADER_VALKEY_CIRCUIT_BREAKER_FAILURE_THRESHOLD` | integer, at least 1; default `5` | Consecutive failed calls that open the circuit. |
| `valkey.circuit_breaker.open_duration` `QUADER_VALKEY_CIRCUIT_BREAKER_OPEN_DURATION` | duration, at least 100ms; default `5s` |  |
| `valkey.command_timeout` `QUADER_VALKEY_COMMAND_TIMEOUT` | duration, at least 10ms; default `500ms` |  |
| `valkey.connect_timeout` `QUADER_VALKEY_CONNECT_TIMEOUT` | duration, at least 10ms; default `2s` |  |
| `valkey.health_check_interval` `QUADER_VALKEY_HEALTH_CHECK_INTERVAL` | duration, at least 100ms; default `5s` |  |
| `valkey.key_prefix` `QUADER_VALKEY_KEY_PREFIX` | string; default `""` | Part of every key, quader-bastion:\<key\_prefix\>:…; empty means the host of server.base\_url. |
| `valkey.max_conn_lifetime` `QUADER_VALKEY_MAX_CONN_LIFETIME` | duration, at least 1s; default `30m` |  |
| `valkey.mode` `QUADER_VALKEY_MODE` | one of `none`, `sentinel`, `endpoint`, `standalone`; default `none` | none: no Valkey (the default); sentinel; endpoint: a primary endpoint that follows a failover; standalone is for development only. |
| `valkey.password_file` `QUADER_VALKEY_PASSWORD_FILE` | path of a secret file; default `""` |  |
| `valkey.reconnect.initial_backoff` `QUADER_VALKEY_RECONNECT_INITIAL_BACKOFF` | duration, at least 1ms; default `100ms` |  |
| `valkey.reconnect.max_backoff` `QUADER_VALKEY_RECONNECT_MAX_BACKOFF` | duration, at least 1ms; default `5s` |  |
| `valkey.sentinel.addresses` `QUADER_VALKEY_SENTINEL_ADDRESSES` | list; default `[]` | Sentinel host:port list; required in sentinel mode. |
| `valkey.sentinel.password_file` `QUADER_VALKEY_SENTINEL_PASSWORD_FILE` | path of a secret file; default `""` |  |
| `valkey.sentinel.primary_name` `QUADER_VALKEY_SENTINEL_PRIMARY_NAME` | string; default `""` | Name in the Sentinels' monitor line; required in sentinel mode. |
| `valkey.sentinel.refresh_interval` `QUADER_VALKEY_SENTINEL_REFRESH_INTERVAL` | duration, at least 1s; default `5s` | Periodic reconciliation with the Sentinels. |
| `valkey.sentinel.tls` `QUADER_VALKEY_SENTINEL_TLS` | boolean; default `true` | Use valkey.tls for Sentinel connections too. |
| `valkey.sentinel.username_file` `QUADER_VALKEY_SENTINEL_USERNAME_FILE` | string; default `""` | Empty means the default user; rendered by the chart from secrets.valkeySentinel. |
| `valkey.sentinel_query_timeout` `QUADER_VALKEY_SENTINEL_QUERY_TIMEOUT` | duration, at least 10ms; default `300ms` | Per Sentinel tried. |
| `valkey.tls.ca_file` `QUADER_VALKEY_TLS_CA_FILE` | string; default `""` | CA bundle that verifies Valkey and the Sentinels, added to the system roots; rendered by the chart from secrets.valkeyCA or trustedCA. |
| `valkey.tls.cert_file` `QUADER_VALKEY_TLS_CERT_FILE` | string; default `""` |  |
| `valkey.tls.key_file` `QUADER_VALKEY_TLS_KEY_FILE` | path of a secret file; default `""` |  |
| `valkey.tls.mode` `QUADER_VALKEY_TLS_MODE` | one of `verify-full`, `verify-ca`, `disable`; default `verify-full` |  |
| `valkey.tls.server_name` `QUADER_VALKEY_TLS_SERVER_NAME` | string; default `""` | Empty means the host name of each address. |
| `valkey.username_file` `QUADER_VALKEY_USERNAME_FILE` | string; default `""` | Empty means the default user; rendered by the chart from secrets.valkey. |

</details>

This page is generated from `internal/config/schema.json` and `bastion.schema.json` by `go generate ./internal/manual`; change the source, not the page.
