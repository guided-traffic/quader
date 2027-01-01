# Known limitations

Plan around what this version of Quader does not do, and use the way around each where one exists.

This page lists what a user meets; the open gaps with their causes end each page of the
[security architecture](security-overview.md#the-security-architecture), under "What this does not cover".

## Package formats

| Not done | Instead |
|---|---|
| npm's `adduser`, `search`, `token`, `access`, `org`, `team` and staged publishing: `404`, or `501` for a `POST` | A Quader token in `.npmrc`, as **Set up client** shows, or `npm login` |
| npm 6's legacy audit (`501`) | npm 7 or later, pnpm, Yarn |
| Uploading on the screen to a repository of a format without **Upload on the page** ([What works with which format](../reference/formats.md#repositories)) | The client's push or publish, or a `PUT` ([Managing repositories](../administer/repositories.md#file-operations)) |
| VS Code extensions: upload on the page | `ovsx publish` ([VS Code extensions](../formats/vsx.md#publish-an-extension)) |
| Hex: **Set up client**, a release's own page | The Mix and rebar3 settings of the format's page ([Hex](../formats/hex.md#what-works-today)) |
| Mounting a container image layer from another repository while its malware or signature check is pending: the client uploads it again | — |
| What the formats leave out | [Container images](../formats/container-images.md#not-available), [Debian](../formats/apt-packages.md#not-available), [Ansible](../formats/ansible-collections.md#not-available), [Hugging Face](../formats/hugging-face.md#limits) |

## CI, scanning and the UI

| Not done | Instead |
|---|---|
| The `CI_JOB_TOKEN` fallback, webhooks | A narrow service-account token in a masked CI variable |
| Checking the formats without a check ([What works with which format](../reference/formats.md#security-and-access)) and OpenWrt's packages for vulnerabilities; the other formats match advisories by name and version, their content is not analysed | Container images are analysed ([Container images](../security/vulnerability-sources.md#container-images)) |
| Telling ClamAV's false alarm on Go programs from content made to pass a scan limit: both are **Not checkable** | Release it with a reason ([Malware scanning](../security/malware-scanning.md#could-not-be-checked)) |
| Advisories for internal names: an audit through the claiming repository, or a virtual repository that holds it, reports the repository's own versions under the names its claims cover as clean; it names versions copied from an upstream | Watch `quader_npm_audit_names_withheld_total` |
| Keeping a library's own line out of a worker's log: `Failed to verify signature with default verifier, trying compatibility verifier` comes from the library that judges Sigstore signatures, after Quader found the signature to match | Nothing to do: the artifact's tab **Signatures** shows the result |
| A search over files from the top bar, a warning before a session ends | A repository's file pages |
| A search takes no `ss` for `ß`: `strasse` does not find `Straße` | Type `ß` |
| Binding a token to an endpoint on the token screens | `quader admin token` or the API ([Endpoints](endpoints.md#bind-a-token-to-an-endpoint)) |
| Package lists whose time does not grow with a package's versions: with 100,000 versions or image tags of one package a page took 0.2 to 0.4 s | — |

## Remote repositories and Bastions

| Not done | Instead |
|---|---|
| A caller's share of a remote's fetches over all replicas: it holds for each replica, and several callers together can use up what one remote fetches at a time | Raise the remote's `limits.maxConcurrentFetches`, or lower `config.proxy.max_caller_fetch_percent` |
| An anonymous first fetch through a Bastion: what the remote has not cached is refused with `403 populate_not_permitted` | A mirror or a token ([Anonymous clients](../bastion/limits-and-blocking.md#anonymous-clients-and-remote-repositories)) |
| A Debian package file Quader does not hold yet, whose delivery rules name versions, right after its upstream's index changed: `404` until a background job has parsed the index | Retry later |
| Comparing a first publish with a package an upstream gained while it cannot be reached (Alpine, Conda, CRAN, Debian, Helm, RPM). Quader reads the upstream's package list again before it says that a name is free. If the upstream cannot be reached, the list it has decides. A first publish beside a Debian or RPM remote goes by the list read before and has it read again for the next one | [Claim](../administer/repositories.md#protection-against-dependency-confusion) the names of your own packages before their first publish |
| Waiting longer than 10 seconds for the remote members when a change could let local packages stand in front of theirs: **Names not checked** are those a remote repository was not asked about or did not answer for, and it may serve them too | Where a remote did not answer in time, cancel and save again in a moment: its index may be read by then. Where the change also sets a credential or the format settings of a remote, save those first, then the rest; a script sends a stored credential value as `{"set": true}` with the rest. Another upstream address of a remote that stands behind local repositories asks the same way. Its new upstream is asked only once the address is stored: to have the names compared first, disable the remote, save the address and enable it. Enabling a remote reads its package index first, before clients reach it: if names are listed as not checked, cancel and enable it again in a moment. If an upstream stays silent, confirm only if the local packages may answer for these names. A name you confirmed is not asked about again until you enable a virtual repository, or a member of one, that was disabled, or give the remote another address. A confirmation that a script or the argument `confirm_shadowing` of Quader's Terraform provider keeps and sends again confirms a later change only where it puts the same names in front of the same members at the same addresses: take it out once the change is stored |
| An RPM package no folder's metadata list, or not yet, in a remote with delivery rules, whose header Quader cannot read or whose remote stores no packages: `404` | Read the folder's index on the tab **Upstream**, then retry |
| A download through a remote in the moment the remote is changed (a write of a delivery rule alone aside) or deleted, or the caches are flushed: `503`, once | Retry; clients that retry by themselves do not show it |
| Forgetting what a remote holds when its upstream address changes: the new address is asked for the packages the repository holds, and a download or sync ahead that runs at that moment goes on there | A new repository for another registry, or delivery rules that name what may be fetched, set before the change |
| Judging a Bastion's contact by the server's clock on its card: a browser more than about five minutes ahead says no replica has made contact beside **Connected** | Set the computer's clock |

## Backup and restore

| Not done | Instead |
|---|---|
| A journal of Terraform's key rotations; Debian's covers only keys the backup holds | Repeat the promotions after a restore ([Backup and restore](backup-and-restore.md#after-the-restore)) |
| A membership added since the backup. Who a group had made external gets **External user** instead | Add them to the group again, then clear **External user** ([Internal and external users](../administer/sign-in-and-identity.md#internal-and-external-users)) |
| The external status of an account created since the backup, where only a group gave it: the next sign-in creates it anew, not external | Add the person to the group again |
| Bringing back an Alpine remote's directories changed since the backup. Only a mirror that would keep a directory taken off since is disabled | Compare them with the directories the remote should name when the replay's output and the restore's report warn of them; the repository's page does not |
| Showing the last value of a setting tightened more than once since the backup: the `suspended` line names, under `setBy`, the ID of the entry that set it | Find the event of that ID in the `log: audit` stream: it leads to the day and the entry |
| Verifying on a schedule, restoring one repository, restoring onto a prefix that holds objects, a target other than S3 | [Backup and restore](backup-and-restore.md#check-that-a-backup-restores) by hand |
| Proving a backup authentic without a [signing key](protect-backups.md#sign-the-backups); stopping a restore when newer backups are missing: it warns | Set the key; Object Lock, few writers, and [read the restore's first lines](protect-backups.md#what-the-restore-knows-of-the-backup) |
| Noticing an encrypted blob damaged before its first backup | `quader backup verify --deep --key-ring <dir>` |

### A timestamping authority that ends

After a timestamping authority among the [trust anchors](../security/signatures.md#trust-anchors) is switched off, removed or changed, a
download whose signature was judged at a time it proved waits (`503`, the client retries) until Quader has judged it again, usually within
minutes. A signature whose certificate had expired when Quader received it is then no longer trusted, and a gate refuses it.

### Trust anchors after a restore

A restore takes from a [trust anchor](../security/signatures.md#trust-anchors) what was removed or tightened since the backup, and adds
nothing to it. An anchor added since the backup is gone, and no line names it: add it again. Until a timestamping authority is back, a signature
is judged at the time Quader received it. Three lines of the [replay's output](backup-and-restore.md#access-removed-after-the-restore-point) ask for a look:

| Line | The anchor | Do |
|---|---|---|
| `applied` with a warning | Lost the named certificate or key, which the journaled state of that change holds in another form | Compare the two; add it again if it belongs there |
| `suspended`, or `already in effect` with a note | Is off, marked **Switched off by a restore** on its page, and still holds the backup's certificates, keys and restrictions | Compare it with the printed fingerprints and restrictions, and switch it on only if what it holds is what you trust today; else remove it and add it anew. A project's anchor has no switch on the page |
| `suspended` for the public Sigstore root or npm's registry signing keys | Out of use, because a refresh or an upgrade after the backup had taken something away: what needs it reads **Signed · signer not trusted**, and a gate refuses it | Nothing where a refresh succeeds: Quader asks for one every hour, and **Admin area › Settings › Signatures › Public Sigstore root** shows it, and it is in use again once **Version** reaches the printed one. **Last failure** about older metadata: the source lags, or the update repository numbers its metadata anew since a change of its keys; the root is in use again once **Version** reaches the printed one. **Last failure** about metadata of before a change of keys: the source is behind that change; where the source is current, install a release of Quader built after the refresh that the restore's line names. Without internet name a mirror (`signatures.trust_root.url`) or install a release that ships that state. With `signatures.trust_root.refresh: false` no refresh runs, and the page says so: switch it on, or install such a release. Where **Version** stays below the printed one although the source is current, the update repository has started its numbers again: install a release of Quader built after the refresh that the restore's line names |

An anchor of the Helm values needs nothing: the next upgrade stores it as declared and switches it on. An anchor shipped with Quader
cannot be removed: the next upgrade stores the release's material again and leaves it off until you switch it on. A shipped anchor that was
switched off after the backup is off again; switch it on if you had done so since.

## Upgrades and high availability

| Not done | Instead |
|---|---|
| Backward compatibility before the first stable release: an upgrade may need a fresh database, no rollback | [Upgrade](upgrades.md#before-the-first-stable-release) |
| A fix for pods killed for memory under drains with heavy npm load | Keep the `packages` memory limit at 2 GiB or more |
| A drain delay for every ingress: the default was measured against HAProxy Ingress (removal at most 1.8 s) | Raise `health.shutdown_drain_delay` if drains cut connections |
| An egress NetworkPolicy, in both charts | Your own |
| Sharing a database or a Valkey user between installations: locks delay each other, keys are readable | One of each per installation |
| Valkey Cluster and services that speak only its protocol (a managed Valkey with cluster mode enabled, serverless offers); Redis, also as a managed cache | Valkey with Sentinel, or a managed Valkey with cluster mode disabled behind its primary endpoint |
| A bound of its own for a failover behind a primary endpoint: Quader follows the name once the provider's DNS and the cluster's DNS cache name the new primary | Sentinel, whose failover Quader follows within `valkey.sentinel.refresh_interval` |
| Stopping every task in read-only mode: audit retention, the advisory sync, session cleanup and, with cache filling, mirror passes continue | The deletion pause of `quader admin maintenance pause-deletions` stops deletion only |

## Audit trail

| Not done | Instead |
|---|---|
| Tamper evidence: the database owner can change audit rows, in single-role mode Quader's own login too | Ship the log stream `audit` out ([Audit log](audit-log.md#ship-the-events-to-another-store)) |
| Auditing reads of the log; only exports are recorded | — |
| Keeping buffered events, and a token's last use, when a replica is killed | A normal shutdown writes them |

## Storage

| Not done | Instead |
|---|---|
| More than eight object-store connections | — |
| Live storage figures: the summary, damaged copies and `QuaderStorageCopyDamaged` lag up to an hour | — |
| A safe backup while one rollout adds a connection and drains another | Two rollouts ([connections](maintenance.md#object-store-connections)) |

## Access, TLS and endpoints

| Not done | Instead |
|---|---|
| Protecting the local administrator from being kept locked by wrong passwords | Restrict `/auth/local/` at the edge; `quader admin break-glass unlock` |
| Keeping an administrator or a project's Owner: any change, group sync and dormancy included, may remove the last one | The local administrator |
| A separate migration login by default: the runtime login owns the schema | Set `secrets.databaseMigration` |
| A Valkey user of its own by default (`default` holds every right) | An ACL user with the key, counter, sorted-set, Pub/Sub, `EVAL` and `EVALSHA` commands |
| Refusing Sentinels without a password, or Valkey certificates checked against the system roots (only logged) | `secrets.valkeySentinel`, `secrets.valkeyCA` |
| Keeping the cloud SDK's default chain off the node's metadata service (the log names the provider it used, once per connection) | `credentials_source: static` or `webIdentity` |
| Revocation checks of client certificates (no CRL, OCSP); reloading stored-secret key files without a restart | — |
| A sign-in on the ops listener | The chart's NetworkPolicy; optionally `metrics.auth: static` |
| The formats without **Endpoint rules** ([What works with which format](../reference/formats.md#security-and-access)) on an endpoint with `exposure: rules` | An endpoint with `exposure: all` |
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
