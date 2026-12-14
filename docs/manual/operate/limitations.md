# Known limitations

Plan around what this version of Quader does not do, and use the way around each where one exists.

This page lists what a user meets; the open gaps with their causes end each page of the
[security architecture](security-overview.md#the-security-architecture), under "What this does not cover".

## Package formats

| Not done | Instead |
|---|---|
| A format without a page under Formats, such as Cargo or RubyGems | — |
| Remote or virtual generic repositories | Local generic repositories |
| npm's `adduser`, `search`, `token`, `access`, `org`, `team`, staged and trusted publishing: `404`, or `501` for a `POST` | A Quader token in `.npmrc`, as **Set up client** shows, or `npm login` |
| npm 6's legacy audit (`501`) | npm 7 or later, pnpm, Yarn |
| Uploading an npm tarball or a Debian package on the screen | `npm publish`; Debian's [upload through the API](../formats/apt-packages.md#upload-and-install) |
| Giving an Ansible collection's signature on the screen | [Post it through the API](../formats/ansible-collections.md#sign-a-collection), from CI for example |
| Mounting a container image layer from another repository while its malware or signature check is pending: the client uploads it again | — |
| What the formats leave out | [Container images](../formats/container-images.md#not-available), [Debian](../formats/apt-packages.md#not-available), [Ansible](../formats/ansible-collections.md#not-available), [NuGet](../formats/nuget.md#not-available) |

## CI, scanning and the UI

| Not done | Instead |
|---|---|
| CI issuers other than GitLab (`422 kind_not_available`), the `CI_JOB_TOKEN` fallback, webhooks | A narrow service-account token in a masked CI variable |
| Checking Debian packages and Ansible collections for vulnerabilities; npm and NuGet packages match advisories by name and version, their content is not analysed | Container images are analysed ([Container images](../security/vulnerability-sources.md#container-images)) |
| Telling ClamAV's false alarm on Go programs from content made to pass a scan limit: both are **Not checkable** | Release it with a reason ([Malware scanning](../security/malware-scanning.md#could-not-be-checked)) |
| Advisories for internal names: an audit through the claiming repository, or a virtual repository that holds it, reports the names its claims cover as clean | Watch `quader_npm_audit_names_withheld_total` |
| A search over files from the top bar, a warning before a session ends | A repository's file pages |
| A search takes no `ss` for `ß`: `strasse` does not find `Straße` | Type `ß` |
| Binding a token to an endpoint on the token screens | `quader admin token` or the API ([Endpoints](endpoints.md#bind-a-token-to-an-endpoint)) |
| Package lists whose time does not grow with a package's versions: with 100,000 versions or image tags of one package a page took 0.2 to 0.4 s | — |

## Remote repositories and Bastions

| Not done | Instead |
|---|---|
| A fair share of a replica's fetch slots: a remote whose upstream answers slowly can hold them all, and the other remotes' uncached requests answer `503 fetch_queue_timeout` | — |
| An anonymous first fetch through a Bastion: what the remote has not cached is refused with `403 populate_not_permitted` | A mirror or a token ([Anonymous clients](../bastion/limits-and-blocking.md#anonymous-clients-and-remote-repositories)) |
| A Debian package file Quader does not hold yet, whose delivery rules name versions, right after its upstream's index changed: `404` until a background job has parsed the index | Retry later |
| Judging a Bastion's contact by the server's clock on its card: a browser more than about five minutes ahead says no replica has made contact beside **Connected** | Set the computer's clock |

## Backup and restore

| Not done | Instead |
|---|---|
| A journal of how a repository talks to its upstream and what it accepts (hosts that get the credential, checksum and content-type policies, offline mode, upload limits, npm and NuGet member settings) | They return as at the restore point: review them after a restore |
| A journal of Terraform's key rotations; Debian's covers only keys the backup holds | Repeat the promotions after a restore ([Backup and restore](backup-and-restore.md#after-the-restore)) |
| Verifying on a schedule, restoring one repository, restoring onto a prefix that holds objects, a target other than S3 | [Backup and restore](backup-and-restore.md#check-that-a-backup-restores) by hand |
| Proving a backup authentic: whoever writes the target can forge a consistent one | Object Lock and few writers |
| Noticing an encrypted blob damaged before its first backup | `quader backup verify --deep --key-ring <dir>` |

## Upgrades and high availability

| Not done | Instead |
|---|---|
| Backward compatibility before the first stable release: an upgrade may need a fresh database, no rollback | [Upgrade](upgrades.md#before-the-first-stable-release) |
| A fix for pods killed for memory under drains with heavy npm load | Keep the `packages` memory limit at 2 GiB or more |
| A drain delay for every ingress: the default was measured against HAProxy Ingress (removal at most 1.8 s) | Raise `health.shutdown_drain_delay` if drains cut connections |
| npm's trusted publishing below a registry URL (pnpm 11.28.7 and later, Yarn 4) on Traefik, ingress-nginx, a further endpoint, or HAProxy Ingress with its default `path-type-order`: the edge sends the exchange to `packages`, which answers `404` | HAProxy Ingress with `path-type-order: regex,exact,prefix,begin` (this also ranks every regex path and wildcard host of the controller first), or a Gateway that ranks a `RegularExpression` match above `PathPrefix`; npm itself exchanges at the host root and works on every edge |
| An egress NetworkPolicy, in both charts | Your own |
| Sharing a database or a Valkey user between installations: locks delay each other, keys are readable | One of each per installation |
| Valkey Cluster and services that speak only its protocol (a managed Valkey with cluster mode enabled, serverless offers); Redis, also as a managed cache | Valkey with Sentinel, or a managed Valkey with cluster mode disabled behind its primary endpoint |
| A bound of its own for a failover behind a primary endpoint: Quader follows the name once the provider's DNS and the cluster's DNS cache name the new primary | Sentinel, whose failover Quader follows within `valkey.sentinel.refresh_interval` |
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
| Refusing a local administrator without a password file: it starts and refuses every local login | Test the local administrator login once |
| Protecting the local administrator from being kept locked by wrong passwords | Restrict `/auth/local/` at the edge; `quader admin break-glass unlock` |
| Keeping an administrator or a project's Owner: any change, group sync and dormancy included, may remove the last one | The local administrator |
| A separate migration login by default: the runtime login owns the schema | Set `secrets.databaseMigration` |
| A Valkey user of its own by default (`default` holds every right) | An ACL user with the key, counter, sorted-set, Pub/Sub, `EVAL` and `EVALSHA` commands |
| Refusing Sentinels without a password, or Valkey certificates checked against the system roots (only logged) | `secrets.valkeySentinel`, `secrets.valkeyCA` |
| Keeping the cloud SDK's default chain off the node's metadata service (the log names the provider it used, once per connection) | `credentials_source: static` or `webIdentity` |
| Revocation checks of client certificates (no CRL, OCSP); reloading stored-secret key files without a restart | — |
| A sign-in on the ops listener | The chart's NetworkPolicy; optionally `metrics.auth: static` |
| Container images, Debian and Ansible on an endpoint with `exposure: rules` | An endpoint with `exposure: all` |
| Separate credentials for endpoint pools: they hold those of every `api` and `packages` pod | — |
| An unguessable address per file, an expiry or a withdrawal per file of an unlisted repository: its path is the secret | A random segment in the path; delete or move the file, which a Bastion may serve for ten more minutes |
| Unlisting a repository of a package format: its clients read the listings | A generic repository |

## Not verified

No test runs these; what is tested instead is named beside each.

| Not verified | Tested |
|---|---|
| nuget.exe and the .NET SDK on Windows; Visual Studio 2022 against Quader | The .NET SDK on Linux, nuget.exe on Mono |
| A sign-in provider other than Keycloak | Keycloak and the tests' own OpenID provider |
| A restore of a backup taken by an older release, or onto a newer PostgreSQL major version | A restore with the release and the PostgreSQL version that took the backup |
