# Configure

Set Quader's configuration in the chart's values, check it before a rollout, and know which changes need new pods and which apply live.

## Where configuration comes from

| Source | Precedence |
|---|---|
| Built-in defaults | lowest; every key and its default: [Configuration keys](../reference/configuration.md) |
| The file `--config <file>`, else `QUADER_CONFIG_FILE`, else `/etc/quader/quader.yaml` | over the defaults; a file you name must exist |
| Environment variables `QUADER_<KEY PATH>` | over the file |
| The flags `--role` and `--log-level` | highest |

With the chart, the value `config` becomes the ConfigMap `<fullname>-config`, mounted as `/etc/quader/quader.yaml` in every pod and in
the migration Job; variables go into `extraEnv` (or a role's own `extraEnv`). **Helm configuration** on a screen means these values, and
a key under `config` is a key of the file.

The chart sets some keys itself and fails the render when `config` sets them: the paths of every mounted Secret, `storage.spool.dir`,
`server.tls` and `server.ops_tls` (from `tls`), `server.endpoints` (from `endpoints`). Repositories, users, tokens, policies, exposure
rules and the settings of the admin area are data in PostgreSQL, not configuration.

## Environment variables

A key's variable is `QUADER_` and its path in upper case with dots as underscores: `log.level` is `QUADER_LOG_LEVEL`. A list or a map
takes JSON: `QUADER_SERVER_TRUSTED_PROXIES='["10.244.3.17"]'` *(example)*. A `QUADER_` variable that is no key stops the start and
names the closest one; the chart's own (`QUADER_POD_NAME`, `QUADER_POOL_NAME` and a few more) are reserved. A key that holds a secret
ends in `_file` and takes a path, never the value; the chart fills it from the Secret named under `secrets`.

## Mounted secrets of remote repositories

A remote repository's password can be a file the operator mounts instead of a value typed in: `{"secretRef": {"file":
"<domain>/<name>"}}` reads `<domain>/<name>` below `config_as_code.secrets_dir` (default `/etc/quader/cac-secrets`). The folder decides
where the value may go: to that domain and the hosts below it, nowhere else, whoever configures the repository. Put each partner's
Secret in the folder of its domain, with one projected volume in `extraVolumes`:

```yaml
extraVolumes:                                   # example
  - name: cac-secrets
    projected:
      sources:
        - secret:
            name: partner-registry-token        # example: the Secret holding partner.example's token
            items: [{key: token, path: partner.example/token}]
        - secret:
            name: vendor-feed-token             # example
            items: [{key: token, path: feed.vendor.example/token}]
extraVolumeMounts:
  - {name: cac-secrets, mountPath: /etc/quader/cac-secrets, readOnly: true}
```

A repository at `https://registry.partner.example/` then names `partner.example/token`; the same reference on any other host is
refused when saved, as is an `http://` upstream (loopback addresses aside). A token whose service lives on a second domain needs the
common parent as the folder. A rotated Secret applies within the kubelet's sync and 10 s. The accounts of the well-known registries come from `secrets.upstreamAccounts` and are no references
([Upstream registries](../administer/upstream-registries.md)).

## Validation at start-up

Every command validates the file and the environment first and reports every problem at once: an unknown key with its line and the
closest valid one, a wrong type or range, a rule across keys. An invalid configuration starts no replica. With the chart's default
`migrations.mode: hook` the migration Job loads the file first, so a misspelt key stops `helm install` or `helm upgrade` at the Job,
before a Deployment changes; the chart's own values are checked by its schema.

```shell
quader admin config validate --config quader.yaml     # every key, its value and source
quader admin config validate --config quader.yaml --format json
```

## What needs a restart and what applies live

The file and the environment are read once, at start; the chart rolls the pods when the rendered `quader.yaml` or the list of key-ring
files changes. Files that hold credentials and certificates are read again while Quader runs, so a rotated Secret needs no restart.

| Change | Takes effect |
|---|---|
| A key of `quader.yaml` or a variable | At the next start; the chart rolls the pods |
| The key ring (`secrets.encryption`) | At the next start ([Rotate it](key-ring.md#rotate-the-key-ring)) |
| Listener certificates and client CAs | Within `reload_interval` once the kubelet updated the mount ([TLS and certificates](tls-and-certificates.md#rotate-a-listener-certificate)) |
| PostgreSQL, Valkey and object-store credentials and CA files, the OIDC client secret, the metrics token | At the next connection or use |
| The local administrator's password | Within `auth.break_glass.check_interval`; its sessions end |
| A setting of **Admin area › Settings** | On every replica within `auth.revocation_bound` |

## Settings in the UI versus the configuration file

**Admin area › Settings › Authentication** holds settings stored in PostgreSQL, bounded by the file: a token lifetime saved there may
not exceed `auth.tokens.pat.max_ttl` or `auth.tokens.sat.max_ttl`, and until one is saved the file's value applies
([Tokens](../administer/tokens.md)). Its read-only section **Status** shows what only the Helm configuration changes: the identity providers, the
local administrator, sessions and clients.

![Admin area, Settings, Authentication: the runtime settings and the read-only status that comes from the Helm configuration](../shots/auth-settings.light.webp)

**Admin area › Settings › General** holds the default and restricted visibility levels ([Permissions](../administer/permissions.md)), the
time format and theme, [the version check](../administer/dashboard.md#the-check-for-newer-versions) and
[the contact address](../administer/outbound-proxies.md#a-contact-address-for-registries-that-ask). An endpoint's
listener, hosts and credentials are configuration, its exposure rules data ([Endpoints](endpoints.md)).

## The installation's theme

The theme is the UI's colours, **Cold** or **Warm**. A person picks their own under **Settings ›
Preferences**. The installation's theme is for everyone who picked none, for the sign-in page and for the pages of every Bastion. Unset,
it is Warm. Three places set it:

| Where | How | Then |
|---|---|---|
| The chart's values | `config.ui.default_theme: cold` *(example)* | Wins; read-only in the admin area, the API and Terraform; a change rolls the pods |
| **Admin area › Settings › General › Theme** | **Default theme**, **Save changes** | Every open window follows within a minute |
| Terraform | `resource "quader_default_theme" "this" { theme = "cold" }` *(example)* | As the admin area; a change there lasts until the next apply, and the section [names the pipeline](../administer/pipeline-managed-objects.md) |

![Admin area, Settings, General: the section Theme with the default theme Warm](../shots/general-theme.light.webp)

## The installation's language

A page opened without a language in its address takes the reader's saved one, else their browser's, else the installation's. The main
installation's chart sets it, also for its Bastions:

```yaml
config:
  ui:
    default_locale: de   # example; "" is the default and means English
```

Quader has `en` and `de`; another value stops the start.

## Imprint and privacy notice

Where people outside your company reach Quader you may have to name yourself and say what it records about visitors. Quader serves
both pages from Markdown in the values; you answer for their text.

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
          …
      privacy:
        de: |
          ## Verantwortlicher
          …
```

- Every screen, the sign-in screen included, then links **Imprint** and **Privacy notice**, at `/ui/en/legal/imprint` and
  `/ui/en/legal/privacy`, readable without signing in. Start the text below the page's own heading.
- A language without its own text shows the other's, with a line that says so; a page with no text has no link.
- The text is rendered like a README: links (`https`, `http`, `mailto`), tables and line breaks stay; scripts, styles and images do not load.
- A change rolls the pods; open windows show it within half a minute. A Bastion shows the texts of its own chart
  ([Bastion](../bastion/web-interface.md#imprint-and-privacy-notice)).
- Left of the two links every screen shows a note on professional support for Quader with a link to guided-traffic.com. No setting
  turns it off.

## Behind a transaction-mode pooler

With `database.pooler.mode: transaction` the installation provides what the chart cannot:

| What | Why |
|---|---|
| `ALTER ROLE <login> IN DATABASE <db> SET` `statement_timeout`, `lock_timeout`, `idle_in_transaction_session_timeout`, `client_connection_check_interval`, `search_path` to the values of the configuration | Quader cannot set them per session through the pooler and refuses to start, naming the setting, when one differs |
| `database.session_host` (direct) and `database.control_host` (a second pooler) | Session locks and leases need a session; a `verify-full` certificate must name the poolers' Services |
| Two instances per pooler on different nodes, a PodDisruptionBudget | A drain leaves one instance |
| A `preStop` sleep on the pooler of at least `max_conn_lifetime` + `max_conn_lifetime_jitter` + `health_check_period` (390 s with `5m`, `1m`, `30s`), a longer grace period | The CloudNativePG pooler drops its clients on `SIGTERM` |
| PgBouncer's `server_login_retry: "1"` | At the default 15 a PostgreSQL switchover leaves about 30 s without a database (26.7 s measured); at 1 a few seconds |
| PgBouncer's `server_connect_timeout: "5"` | At the default 15 an unanswered connect during a switchover outlasts the 20 s grace of the replicas |
