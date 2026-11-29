# Known limitations

Plan around what this version of Quader does not do, and use the way around each where one exists.

## Package formats

| Not done | Instead |
|---|---|
| Formats beyond generic files, npm, NuGet, container images, Debian, Ansible and ClamAV's databases (no Python, no Maven) | — |
| Remote or virtual generic repositories | Local generic repositories |
| `npm login`, `adduser`, `search`, `token`, `access`, `org`, `team`, staged and trusted publishing: `404`, or `501` for a `POST` | A Quader token in `.npmrc`, as **Set up client** shows |
| npm 6's legacy audit (`501`) | npm 7 or later, pnpm, Yarn |
| What the formats leave out | [Container images](../formats/container-images.md#not-available), [Debian](../formats/apt-packages.md#not-available), [Ansible](../formats/ansible-collections.md#not-available), [NuGet](../formats/nuget.md#not-available) |

## CI, scanning and the UI

| Not done | Instead |
|---|---|
| CI issuers other than GitLab (`422 kind_not_available`), the `CI_JOB_TOKEN` fallback, webhooks | A narrow service-account token in a masked CI variable |
| Content analysis of npm and NuGet packages: they match advisories by identity; Debian and Ansible are not scanned | Container images are analysed ([Container images](../security/vulnerability-sources.md#container-images)) |
| Advisories for internal names: an audit reports names a namespace claim covers as clean | Watch `quader_npm_audit_names_withheld_total` |
| A search over files from the top bar, a warning before a session ends, a trash can | A repository's file pages; deleted files cannot be restored |
| Binding a token to an endpoint on the token screens | `quader admin token` or the API ([Endpoints](endpoints.md#bind-a-token-to-an-endpoint)) |

## Backup and restore

| Not done | Instead |
|---|---|
| A journal of how a repository talks to its upstream and what it accepts (hosts that get the credential, checksum and content-type policies, offline mode, upload limits, npm and NuGet member settings) | They return as at the restore point: review them after a restore |
| Verifying on a schedule, restoring one repository, restoring onto a prefix that holds objects, a target other than S3 | [Backup and restore](backup-and-restore.md#check-that-a-backup-restores) by hand |
| Proving a backup authentic: whoever writes the target can forge a consistent one | Object Lock and few writers |
| Noticing an encrypted blob damaged before its first backup | `quader backup verify --deep --key-ring <dir>` |

## Upgrades and high availability

| Not done | Instead |
|---|---|
| Backward compatibility before the first stable release: an upgrade may need a fresh database, no rollback | [Upgrade](upgrades.md#before-the-first-stable-release) |
| A fix for pods killed for memory under drains with heavy npm load | Keep the `packages` memory limit at 2 GiB or more |
| A drain delay for every ingress: the default was measured against HAProxy Ingress (removal at most 1.8 s) | Raise `health.shutdown_drain_delay` if drains cut connections |
| An egress NetworkPolicy, in both charts | Your own |
| Sharing a database or a Valkey user between installations: locks delay each other, keys are readable | One of each per installation |
| Stopping every task in read-only mode: audit retention, the advisory sync, session cleanup and, with cache filling, mirror passes continue | The deletion pause of `quader admin maintenance pause-deletions` stops deletion only |

## Audit trail

| Not done | Instead |
|---|---|
| Tamper evidence: the database owner can change audit rows, in single-role mode Quader's own login too | Ship the log stream `audit` out ([Audit log](audit-log.md#what-is-recorded-and-for-how-long)) |
| Auditing reads of the log; only exports are recorded | — |
| Keeping buffered events, and a token's last use, when a replica is killed | A normal shutdown writes them |

## Storage

| Not done | Instead |
|---|---|
| More than eight object-store connections | — |
| Live storage figures: the summary, damaged copies and `QuaderStorageCopyDamaged` lag up to an hour | — |
| A safe backup while one rollout adds a connection and drains another | Two rollouts ([connections](maintenance.md#object-store-connections)) |
| Quotas: a repository has no size limit | Grant deploy only to accounts that publish |

## Access, TLS and endpoints

| Not done | Instead |
|---|---|
| Refusing a break-glass account without a password file: it starts and refuses every local login | Test the break-glass login once |
| Protecting the break-glass account from being kept locked by wrong passwords | Restrict `/auth/local/` at the edge; `quader admin break-glass unlock` |
| Keeping the last administrator when group sync removes it | The break-glass account |
| A separate migration login by default: the runtime login owns the schema | Set `secrets.databaseMigration` |
| A Valkey user of its own by default (`default` holds every right) | An ACL user with the key, counter, sorted-set, Pub/Sub, `EVAL` and `EVALSHA` commands |
| Refusing Sentinels without a password, or Valkey certificates checked against the system roots (only logged) | `secrets.valkeySentinel`, `secrets.valkeyCA` |
| Keeping the cloud SDK's default chain off the node's metadata service | `credentials_source: static` or `webIdentity` |
| Revocation checks of client certificates (no CRL, OCSP); reloading stored-secret key files without a restart | — |
| A sign-in on the ops listener | The chart's NetworkPolicy; optionally `metrics.auth: static` |
| Container images, Debian and Ansible on an endpoint with `exposure: rules` | An endpoint with `exposure: all` |
| Separate credentials for endpoint pools: they hold those of every `api` and `packages` pod | — |
| Noticing a missing upstream secret at start: the first request answers `502 upstream_secret_unavailable` | The repository's upstream test after a rollout |
| Limiting which mounted upstream secret an administrator points at which host | Mount only secrets those administrators may use |
