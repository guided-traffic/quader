# Errors and troubleshooting

Read what Quader answers when a request fails, pass the request ID on, and fix the refusals clients meet most.

## How Quader reports an error

Every error has a status, a sentence and a **code** in snake_case. Quote the code: its meaning never changes. The management API and
`/files/…` answer with problem details ([RFC 9457](https://www.rfc-editor.org/rfc/rfc9457)); `GET /api/v1/problems/<code>` describes
any code without sign-in, and [Error codes](../reference/error-codes.md) lists them all.

```json
{
  "type": "/api/v1/problems/not_found",
  "title": "Not found",
  "status": 404,
  "detail": "The resource does not exist.",
  "code": "not_found",
  "requestId": "4bf92f3577b34da6a3ce929d0e0e4736"
}
```

npm repositories answer `{"error": …, "message": …, "code": …}`; npm prints `E404` and the message. NuGet and APT clients print only the
status: ask for the body with `curl` (without `-f`). Registry clients get `UNAVAILABLE` or `DENIED` with Quader's sentence.

## Give the request ID to an administrator

Every answer carries `X-Request-Id`, 32 hexadecimal digits, which leads an administrator to the request's log records ([Follow one
request](monitor.md#follow-one-request)). The UI shows it as **Request ID** with a **Copy** button; `curl --include` prints it. A
package client hides it: give the time, address, command and your user name instead. For a file Quader cannot read from its storage, a
client that shows the server's message shows the ID.

## Status codes

| Status | Means in Quader | Do |
|---|---|---|
| `400` | The request cannot be read, or a package file is refused by its format | Read the message; correct the request or build the package again |
| `401` | No credential where one is needed, a token that is malformed, unknown, expired or revoked (`invalid_token` does not say which), a disabled owner, or an ended session | Set the token, [create a new one](../use/access-tokens.md#create-a-token), or sign in again ([When your session ends](../get-started/sign-in-and-find-your-way.md#when-your-session-ends)) |
| `403` | The credential lacks the permission, or a rule refuses: package owners, the shadowing check, a read-only endpoint, a download gate | Read the code; ask for the permission; on `shadowing_withheld` an Owner or administrator makes the change |
| `404` | The resource does not exist **or is hidden from you** | Check the address with project key, repository key and name; ask the project's Owner |
| `405` | A write to a remote repository, or to a virtual one without a deployment target | Publish to a local repository |
| `409` | A conflict: a version that exists or was deleted, a stale revision, a path that is a folder | Publish a new version, or retry |
| `412` | The resource changed since you loaded it | Read again and decide |
| `421` | The host is not one the endpoint answers for | Use the address of **Set up client** |
| `422` | A value is refused, or the operation does not apply to a repository of this class or format | `errors` names each refused field or parameter; correct it; a retry does not help |
| `429` | Too many requests, too many rejected credentials from your address, or your unfinished uploads hold too many bytes (`upload_staging_limit`) or are too many | Wait `Retry-After`; fix a wrong token first; finish or cancel uploads |
| `500` | A fault in Quader. `blob_unreadable`: every stored copy is damaged, which copy and move report per file; a download above `storage.download.hold_back` (64 KiB) is cut first | Out of a remote, download the file, then copy again. Else an administrator finds the copies by the request ID in the log and restores the file |
| `502`, `504` | A remote repository's upstream failed for content that is not cached, or Quader [refused what it sent](#a-remotes-file-is-refused) | Retry later; tell an administrator if it stays |
| `503` | Temporarily unavailable, always with `Retry-After` | Retry; [below](#requests-answered-503) by code |
| `507` | Storage is full: a quota, or the object store itself (`quota_exceeded`; `scope` says which, `connection` and `storeCode` name a full store). Nothing was stored | Retry after an administrator has freed space or raised the limit |

## Requests answered 503

| Code | Means | Do |
|---|---|---|
| `database_unavailable`, `database_timeout`, `authz_stale` | PostgreSQL did not answer, a statement ran out of time, or the permission index may be stale | Retry; an administrator: [Runbook](runbook.md#replicas-jobs-and-postgresql) |
| `repository_busy`, `change_in_progress` | Writes or another change outlasted `database.request_statement_timeout` (jobs: `database.session.lock_timeout`); nothing stored | Retry; if busy, later |
| `object_store_unavailable` | The object store cannot be reached | [Runbook](runbook.md#object-store-and-storage) |
| `content_unavailable` | No stored copy just now (copy and move answer it too), or a remote could not fetch a lost copy again; the message says which and whose failure it was. A mirror's pass or a download that refetched one says so first | [Lost objects](maintenance.md#when-a-dependency-is-unavailable); from a remote, download it first |
| `server_busy`, `shutting_down` | The replica is at its limit, or draining | Retry; [scale](maintenance.md#scale-the-roles) if it stays |
| `unavailable` | Maintenance mode (the sentence is its message), a full spool, many large downloads, or your share of either in use, colliding writes, a remote just changed, the wrong role for the path, or an APT, RPM or Alpine index being rebuilt after a restore | Wait for the maintenance or your transfers to end, or retry; an index that stays refused: the repository's **Indexes** section says why |
| `upstream_assumed_offline`, `upstream_pause`, `upstream_rate_limited` | The upstream is down, or limits Quader | Wait `Retry-After` |
| `fetch_queue_timeout` | Every fetch slot, or your share of them, stayed busy, as the message says | Wait `Retry-After`; if it stays, raise the remote's `limits.maxConcurrentFetches` if the upstream allows (a remote gets at most a quarter of `proxy.max_concurrent_fetches` per replica) or, for your share, `proxy.max_caller_fetch_percent` |
| `upstream_paced` | The remote's requests per minute to its upstream are used up; nothing was fetched | Wait `Retry-After`. If it stays, raise the remote's **Requests to the upstream per minute, at most** as far as the upstream allows |
| `shadow_check_unavailable` | Unclear whether a remote serves the name | Retry; if refused, test its connection; a manager can claim it |
| `vulnerability_data_unavailable` | The ecosystem's advisory data is not imported yet | Wait for the first import |
| `malware_check_pending`, `signature_check_pending` | The artifact is still being checked | [Below](#a-download-is-refused) |
| `provider_unavailable` | Browser sign-in cannot start now; tokens keep working | Retry; check the identity provider |
| `break_glass_rotating` | The replica still holds a replaced local administrator password | Wait `Retry-After`; if it stays, restart that pod |
| `temporarily_unavailable` | The CI token exchange could not finish; `reason` says why | [Refused exchanges](../administer/ci-systems.md#troubleshoot-refused-exchanges) |
| `busy` | A Bastion's budget of requests to the main installation is used up | [Run a Bastion](../bastion/run-a-bastion.md#alerts) |

## A download is refused

Every client gets the same sentence for a version or file Quader refuses. npm prints it after `E403`, Docker after `error from
registry:`, Kubernetes after `denied:`, `dotnet restore` as a `warning :` line, and `ansible-galaxy` after `Message:`; APT shows the
status only. The sentence names the artifact, its repository, the reason and the page about it. An answer of a gate is never cached,
and through a virtual repository the member that stores the artifact decides.

| Code | Status | Why | Do |
|---|---|---|---|
| `vulnerability_blocked` | 403 | A finding blocks this version: a known malicious package, or a triager's block | Use another version; only a triager lifts it ([Vulnerabilities](../security/vulnerabilities.md)) |
| `vulnerability_data_missing` | 403 | Not checked yet: no advisory data, or an unscanned image | Follow the sentence: an image scan takes minutes; one that keeps failing repeats daily; otherwise ask an administrator |
| `malware_found` | 403 | The malware scan found a signature | Use another version; an auditor can release a false find ([Malware scanning](../security/malware-scanning.md#the-finds)) |
| `malware_not_checked` | 403 | Only checked artifacts are served, and the scan could not read the file | Ask an auditor ([Could not be checked](../security/malware-scanning.md#could-not-be-checked)) |
| `malware_check_pending` | 503 | The file is scanned for the first time | Repeat in a minute; npm, NuGet and APT retry, Docker and `ansible-galaxy` do not |
| `signature_not_verified` | 403 | Only verified artifacts are served; `reason` says `missing`, `untrusted`, `not_chosen`, `invalid`, `blocked` or `not_checked` | Sign it with a key the repository's anchors know, or ask an administrator, security administrator or auditor to release it ([Signatures](../security/signatures.md#repositories-that-serve-only-verified-artifacts)) |
| `signature_check_pending` | 503 | Its signatures are checked or fetched | Repeat in a minute; Docker and Podman show only `503 Service Unavailable` |
| `not_allowed_in_repository` | 403 | The remote's delivery rules do not deliver it | Ask for it on the tab **Upstream** ([Curating a remote repository](../security/remote-curation.md)) |

## A remote's file is refused

A `502` can be Quader's own: the upstream's file breaks a rule of its format, is above a limit or does not match its digest. The
message says which, and the tab **Downloads** lists the fetch with the origin **Client** ([Downloads into a remote's
cache](../administer/remote-downloads.md#the-tab-downloads)). Quader repeats the answer for five minutes without a new
download. A file whose digest did not match is downloaded twice first.

| To ask the upstream sooner | Who |
|---|---|
| **Retry** at its row in **Downloads** | Whoever could fetch the version; Maintainers and Owners |
| Change the refusing setting, such as **Largest file in bytes** | The project's Owner, holders of `repositories:write-config` |
| **Invalidate cache** with the misses | Holders of `manage` on the repository |

## A first download waits

Clients receive a file while a remote fetches it, its end after the checks. They wait until it is stored if it is:

- up to 64 KiB, or behind a strict malware or signature gate;
- above 16 MiB, in most formats, and asked for 256 MiB behind the fetch;
- being fetched by another replica, up to 2 minutes (`proxy.fetch_wait_timeout_seconds`): then this replica fetches. Whole
  downloads do not wait longer; later parts do.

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

## Who holds a lock

`GET /api/v1/system/locks` (`settings:read`) lists the locks replicas hold or wait for. Each has its `category`
(`lease`, `migration`, `config`, `repository`, `deb_coordinates`, `deb_remote_directory`, `go_module_fold`,
`repository_settings`), `replica`, `class` and `granted`, `heldSince` for a lease and `waitStart` for a waiter. Its `key` is a lease's
name, a repository's id, or `<repository id>:<name>` for a Debian remote's release directory and a Go module path's fold.
`?category=lease` narrows it. If a job does not start, this shows which replica holds its lease.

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

## Browser login of a command-line tool

| You see | Cause | Do |
|---|---|---|
| `npm login` asks for a password; `terraform login` says the host does not support it; the device login answers `unauthorized_client` | No login is offered: the address names no UI page or takes no unbound personal token, as a further endpoint by default; `terraform login` needs a host bound to a Terraform repository | Store a token the address accepts in the client's configuration, or let the operator [offer the login](endpoints.md#accepted-credentials) |
| `terraform init` finds no registry at a bound host | The repository is not public and the client lacks a valid token | [Log in again](../formats/terraform.md#configure-the-client) |
| The approval page says "This address names no npm repository you can see"; `npm login --auth-type=legacy`, `yarn npm login` or `conan remote login` ends in `404` | The address is mistyped, or its repository of another format, disabled or hidden from you | Compare it with **Set up client**; if right, ask a project Owner |

## npm, pnpm and Yarn

| You see | Cause | Do |
|---|---|---|
| `E401` with a token configured | `QUADER_TOKEN` is unset where the client runs; the credential line misses the exact address with its trailing slash; Yarn lacks `always-auth=true` or `npmAlwaysAuth: true`; the token is invalid; a further endpoint accepts only service-account tokens bound to it | Fix the line or the token |
| `E404` for a package that exists | Unpublished, or withdrawn upstream before Quader cached it; a namespace claim keeps the name to a local repository; a member you cannot read; an exposure rule or a name pattern; an offline remote without a copy (`not_cached_offline`); a public registry of the project `upstream` not switched on (the sentence says so); the address lacks the project key | Check each; Quader never says which |
| `E403` `forbidden` on publish | Publishing needs deploy, unpublishing delete | Ask for it, or use a token whose scope has it |
| `E403` `package_owned_by_other_owner`, `name_reserved`, `shadows_remote_package` | The name, whatever its case, `-`, `_` and `.`, is owned or reserved; or it hides a remote's package | An owner adds you; a holder of manage publishes or claims it first |
| `E403` `endpoint_read_only`, `populate_not_permitted` | A write on an endpoint with exposure rules; no right to fill the cache | Publish through the default endpoint; ask for the permission |
| `E409` `npm_version_exists`, `npm_version_unpublished` | The number is taken for good | Publish a new version |
| `E409` `npm_stale_rev` | Another change came between read and write | Run the command again |
| `EINTEGRITY` | The lockfile was written against a registry that served other bytes | Check where the lockfile came from |
| Audit `501` `npm_audit_unavailable` | Audit mode `disabled`, the cache view, or an endpoint with exposure rules | Audit through the repository itself |

Quader never asks a client for a one-time password; npm's token and profile commands are not built ([Known limitations](limitations.md)).

## NuGet

| Answer | Code | Do |
|---|---|---|
| `400` | `nuget_invalid_package`, `nuget_invalid_id`, `nuget_invalid_version` | Build the package again; push `.snupkg` after its package |
| `403` | `forbidden`, `package_owned_by_other_owner`, `shadows_remote_package` | Ask for deploy or ownership; push to a local repository or a virtual one with a target |
| `404` on a symbol push | `not_found` | Push the `.nupkg` first |
| `409` | `nuget_version_exists`, `nuget_symbol_package_exists`, `nuget_version_deleted`, `nuget_version_reserved` | A version never changes and a deleted number never returns: push a new version (`--skip-duplicate` accepts an equal one). Wrong symbols alone: delete the `.snupkg`, then push the right one |
| `502` | `upstream_error` naming `PackageBaseAddress/3.0.0` | `remote.url` must be the `index.json` of a v3 feed |
| `502` | `foreign_host_denied` | Add the host to the remote's extra hosts; for nuget.org `*.nuget.org` |
| `502` | `upstream_package_mismatch`, `nuget_invalid_upstream_document` | The upstream serves something wrong; tell its owner |

`dotnet nuget delete` unlists unless the repository's delete mode is `delete`. Debian's answers are in the guide of **Set up client** and
[Debian (APT)](../formats/apt-packages.md#keys-and-clocks).
