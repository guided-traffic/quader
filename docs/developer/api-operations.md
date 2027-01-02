# Management API operations

Every operation of the management API with its permission and what it does, by family, checked against `api/openapi.yaml`;
the generated [Management API](../manual/reference/api.md) reference lists the declaration alone.

The operations below are the paths of [api/openapi.yaml](../../api/openapi.yaml), grouped by family, as the document declares them. The
document is the source: `GET /api/v1/openapi.json` serves it, and the operations declare their capability in an
`x-quader-permission` block; `Document.CheckRoutes` checks the routes against the document at start-up. The table lists every operation with its
`x-quader-permission`, whether it requires a recent sign-in (`x-quader-recent-auth`, R-API-007), and whether a token must inherit its owner's
rights because the operation acts on the caller's own account (`x-quader-owner-rights`, R-API-021). A family is the operation's
first tag, in the order of the document's `tags`. `TestR_API_008_TheOperationsTableListsEveryOperationWithItsPermission`
([operations_table_test.go](../../internal/api/v1/operations_table_test.go)) holds the table to the document: each operation once, under its
family, with its `operationId`, a permission column that begins with its declaration, and the two marks exactly where the document
sets them; what follows the declaration in a row is written by hand. `TestR_API_008_NoOtherTableOfThePageListsAnOperation` keeps every
operation in this one table.

"or Owner of the project" and "or a member of the project" are the second way in of a declaration with `project: path.projectKey` and `projectRole: owner`, `maintainer` (the project's CI operations, Q-CI-97) or `reader` (R-AUTHZ-026, Q-AUTHZ-207): the shared step admits the holder of the capability, or a member of the project the path names whose role is at least the declared one; the Owner's administration needs a session or a token with `admin: true`, through any other token an Owner counts as a Maintainer. A project the caller is no member of answers `404` like a missing one, a role below the declared one `403`. The repository-content operations declare their action on `path.projectKey`/`path.repoKey` and are decided with the roles, the policies and the token scope.

"or the delegate of the delegation" is the second way in of a declaration with `ciDelegation: query.tier` or `path.id` (R-CI-023): the shared step admits the holder of the capability, or a caller whose user or one of whose groups is the delegate of the delegation the value names on the path's issuer, through a session or a token with `admin: true`. The handler then addresses that delegation's tier only, and the service bounds every save by it (`403 outside_delegation`).

<details>
<summary>Every operation with its permission (checked against api/openapi.yaml)</summary>

**system**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/system/ping` | `getPing` | public; answers on the client port |
| `GET /api/v1/system/version` | `getVersion` | authenticated, public with `system.public_version`; the version and the revision |
| `GET /api/v1/system/banner` | `getSystemBanner` | public; the system banner |
| `PUT /api/v1/system/banner` | `putSystemBanner` | `settings:write`; set the system banner |
| `GET /api/v1/system/maintenance` | `getSystemMaintenance` | authenticated; the maintenance mode |
| `PUT /api/v1/system/maintenance` | `putSystemMaintenance` | `settings:write`; switch the maintenance mode |
| `GET /api/v1/system/maintenance/deletions` | `getDeletionPause` | `settings:read`; the deletion pause (R-HA-025): `paused`, and while set `since`, `reason` and a restore's `restore` (`backupId`, `orphans`, `orphanBytes`, Q-BAK-131), from PostgreSQL ([system_deletions_api.go](../../internal/api/v1/system_deletions_api.go)) |
| `POST /api/v1/system/maintenance/deletions/resume` | `resumeDeletions` | role `admin`; ends the pause as the caller, `system.deletions_resumed`; `{"resumed": false}` when none was set; refused in read-only mode (Q-BAK-130) |
| `GET /api/v1/system/proxy-offline` | `getProxyOffline` | `settings:read`; the runtime offline switch of remote repositories with its reason, last change and `ETag`, and `fromConfiguration` ([R-REPO-031](../spec/repositories-and-proxy.md#r-repo-031--global-offline-switch), [system_proxy_offline_api.go](../../internal/api/v1/system_proxy_offline_api.go)) |
| `PUT /api/v1/system/proxy-offline` | `putProxyOffline` | `settings:write`; `If-Match` required (`*` the blind write of a script); `409 offline_by_configuration` to switch off what the configuration switched on; allowed in read-only mode; audited as `proxy.global_offline_changed`; never on a CI token |
| `GET /api/v1/system/time-format` | `getSystemTimeFormat` | public; the installation's default form of a time |
| `PUT /api/v1/system/time-format` | `putSystemTimeFormat` | `settings:write`; set the installation's default form of a time |
| `GET /api/v1/system/theme` | `getSystemTheme` | public; the installation's theme (`cold`, `warm`), `declared` when `ui.default_theme` sets it, and `managedBy` for a caller with `settings:read` when a pipeline set it ([R-UI-294](../spec/api-and-ui.md#r-ui-294--the-installations-theme-warm-unless-set)) |
| `PUT /api/v1/system/theme` | `putSystemTheme` | `settings:write`; set the installation's theme; `409 managed_by_config` while the configuration declares it; audited as `system.theme_changed` |
| `GET /api/v1/system/release-check` | `getReleaseCheck` | `settings:read`; the version that answers and the newest released one, as the last daily check stored them; `state`, and `reason` of a failed check ([R-OPS-1080](../spec/operations-and-observability.md#r-ops-1080--the-newest-released-version)) |
| `PUT /api/v1/system/release-check` | `putReleaseCheck` | `settings:write`; turn the daily check on or off; `409 managed_by_config` while `system.release_check` declares it; audited as `system.release_check_changed` |
| `GET /api/v1/system/upstream-contact` | `getUpstreamContact` | `settings:read`; the contact address for the public registries that ask every client for one, `""` for none, and the `registries` that receive it ([R-REPO-11280](../spec/repositories-and-proxy.md#r-repo-11280--the-installations-contact-address-for-registries-that-ask-for-one)) |
| `PUT /api/v1/system/upstream-contact` | `putUpstreamContact` | `settings:write`; set or clear it; `422` with the reason `email` at `/address`; audited as `system.upstream_contact_changed` |
| `GET /api/v1/system/info` | `getSystemInfo` | `settings:read`; the installation's facts: version, base URL, replicas per role, database and schema versions, Valkey facts, the answering replica's object-store connections in their order (`objectStore.connections[]`: id, endpoint, bucket, prefix, credential source, `encrypted`, `drain`), and `vulnerabilityData` (the enforcement mode and the state of each advisory source; never affects readiness) |
| `GET /api/v1/system/replicas` | `listReplicas` | `settings:read`; anonymous as `info`; the replica registry: name, instance, node, version, revision, roles, state, checks, degraded checks, leases and the Valkey view of each replica |
| `GET /api/v1/system/locks` | `listSystemLocks` | `settings:read`; `?category=lease\|migration\|config\|repository\|deb_coordinates\|deb_remote_directory\|go_module_fold\|repository_settings`; the advisory locks held or awaited, from `pg_locks` with `pg_stat_activity` in one transaction ([R-OPS-026](../spec/operations-and-observability.md#r-ops-026--coordination-lock-diagnostics), [system_locks_api.go](../../internal/api/v1/system_locks_api.go)) |
| `GET /api/v1/system/log-levels` | `getLogLevels` | `settings:read`; the registered log components with their configured levels and the override in force ([R-OPS-012](../spec/operations-and-observability.md#r-ops-012--log-levels-and-temporary-overrides)) |
| `PUT /api/v1/system/log-levels/override` | `putLogLevelOverride` | `settings:write`; replaces the override; allowed in read-only mode; audited as `system.log_levels_changed`; never on a CI token |
| `DELETE /api/v1/system/log-levels/override` | `deleteLogLevelOverride` | `settings:write`; `204` also without an override; allowed in read-only mode; never on a CI token |
| `POST /api/v1/system/caches/flush` | `flushCaches` | role `admin`; optional body `{inProcess, negative}` (both `true` by default, both `false` is `422`); in one transaction a `flush` entry of the area `cache` that every `FlushListener` turns into `FlushAll(admin)` and a `negative` row for every active remote; `system.caches_flushed`; allowed in read-only mode; synchronous ([R-OPS-047](../spec/operations-and-observability.md), [system_caches_api.go](../../internal/api/v1/system_caches_api.go), [cache_flush.go](../../internal/sysstate/cache_flush.go)) |
| `GET /api/v1/system/workers` | `getWorkerLoad` | `settings:read`; `no-store`; per long queue the maximum, the number in force, the running and the waiting jobs, per worker its download speed and its busy slots ([R-OPS-003](../spec/operations-and-observability.md), [system_workers_api.go](../../internal/api/v1/system_workers_api.go), [load.go](../../internal/jobs/load.go)) |
| `PUT /api/v1/system/workers/slots` | `putWorkerSlots` | `settings:write`; how many jobs of each long queue a worker runs at once, 1 to the maximum, else `422`; a queue left out runs its maximum; audited as `system.worker_slots_changed`; [how it reaches the workers](coordination.md#the-slots-of-the-long-queues-follow-an-administrators-choice) |
| `POST /api/v1/system/support-bundles` | `createSupportBundle` | role `admin`; body `{name, description, include}` (absent members take the example's values, `cpuProfileSeconds` at most `support.max_cpu_profile_seconds`); in one transaction the row with one expected part per live replica, the job `support-bundle-collect` and a change of the area `support`; `202 {id, job}`; allowed in read-only mode; `system.support_bundle_created` ([R-OPS-027](../spec/operations-and-observability.md), [system_support_bundles_api.go](../../internal/api/v1/system_support_bundles_api.go), [store.go](../../internal/support/store.go)) |
| `GET /api/v1/system/support-bundles` | `listSupportBundles` | role `admin`; every bundle, newest first, with the bytes of its collected parts |
| `GET /api/v1/system/support-bundles/{id}` | `getSupportBundle` | role `admin`; the bundle, its `include` and its part list (`collected`, `pending`, `missing`, each file `included`, `excluded`, `absent`, `failed`) |
| `GET /api/v1/system/support-bundles/{id}/download` | `downloadSupportBundle` | role `admin`; `x-quader-duration: transfer`; a tar of `MANIFEST.json` and `<part>.tar.gz` read from the blob store, by any replica; `409 support_bundle_collecting` while it collects; `system.support_bundle_downloaded` before the first byte ([download.go](../../internal/support/download.go)) |
| `DELETE /api/v1/system/support-bundles/{id}` | `deleteSupportBundle` | role `admin`; `204`, `404`; the parts' blobs follow through garbage collection; allowed in read-only mode; `system.support_bundle_deleted` |
| `GET /api/v1/system/scanners` | `listScanners` | `settings:read`; the kinds of scanner, each with whether its pods report here, and every scanner pod that reported itself through the scan listener: kind (from its certificate), name, node, version, state and reason, since when, heartbeat, the tool's version, slots and ClamAV's database ([R-OPS-048](../spec/operations-and-observability.md)) |
| `GET /api/v1/system/migrations` | `getMigrationStatus` | `settings:read`; never anonymous; the migration report: schema version and compatibility floor, the answering replica's binary, pending steps with what the contract guard checks, applied steps, background data migrations with their states; the report of `quader migrate status` |
| `GET /api/v1/system/overview` | `getSystemOverview` | `settings:read` |
| `GET /api/v1/system/upstream-downloads` | `listUpstreamDownloads` | `content:metadata-read`; the running downloads from the upstreams of remote repositories and the last 100 finished |
| `GET /api/v1/system/upstream-downloads/summary` | `getUpstreamDownloadSummary` | `content:metadata-read`; how many downloads from upstreams run now |
| `GET /api/v1/system/storage-connections` | `listStorageConnections` | `settings:read`; every object-store connection Quader has seen, the answering replica's in the order of its configuration first: its state (`filling`, `active`, `draining`, `drained`, `detached`, `retired`), the live replicas that configure it and those with its circuit open, the reconciliation's queue, the capabilities of its start check, `keyedNames`, its storage keys by identifier, generation, state (`active`, `retired`, `destroyed` with `destroyedAt`), creation time and the copies that name each, the answering replica's non-secret settings and the latest summary's figures; no credential, file path, key or sealed value; `404` for an id never seen ([R-STOR-061](../spec/storage.md), [R-STOR-088](../spec/storage.md#r-stor-088--what-an-encrypted-connection-changes-elsewhere)) |
| `GET /api/v1/system/storage-connections/{id}` | `getStorageConnection` | `settings:read`; one connection as the list shows it; `404` for an id never seen |
| `GET /api/v1/system/outbound-proxies` | `listOutboundProxies` | `settings:read`; every named outbound proxy ([R-REPO-037](../spec/repositories-and-proxy.md#r-repo-037--outbound-http-proxies)) with the remote repositories that name it; the password as `{"set": true}` or its reference, never the value |
| `POST /api/v1/system/outbound-proxies` | `createOutboundProxy` | `settings:write` · recent sign-in; `Idempotency-Key`; `409 already_exists`, `409 proxy_default_taken` when another proxy is the default of a scope; audited as `outbound_proxy.created`; never on a CI token |
| `GET /api/v1/system/outbound-proxies/{name}` | `getOutboundProxy` | `settings:read`; `ETag` |
| `PATCH /api/v1/system/outbound-proxies/{name}` | `updateOutboundProxy` | `settings:write` · recent sign-in · `If-Match`; a JSON merge patch; `409 proxy_default_taken`; audited as `outbound_proxy.updated` with the changed fields; never on a CI token |
| `DELETE /api/v1/system/outbound-proxies/{name}` | `deleteOutboundProxy` | `settings:write` · optional `If-Match`; `409 proxy_in_use` with the repositories that name it; audited as `outbound_proxy.deleted`; never on a CI token |
| `GET /api/v1/system/client-certificates` | `listClientCertificates` | `settings:read`; every client certificate for upstreams ([R-REPO-034](../spec/repositories-and-proxy.md#r-repo-034--client-tls-certificates-for-upstreams)) by name: subject, issuer, validity, SHA-256 fingerprint and the remote repositories that name it; never the key |
| `POST /api/v1/system/client-certificates` | `createClientCertificate` | `settings:write`; `Idempotency-Key`; the PEM bundle (chain, leaf first, and its unencrypted key, at most 64 KiB) in `pem.value` and the 1 to 20 host patterns it is presented to in `hosts`, fixed with it (Q-API-558); `409 already_exists`, `422 encrypted_key_unsupported`, `422 key_mismatch`; the key is sealed; audited as `client_certificate.created`; never on a CI token |
| `DELETE /api/v1/system/client-certificates/{name}` | `deleteClientCertificate` | `settings:write`; `409 certificate_in_use` with the repositories that name it; audited as `client_certificate.deleted`; never on a CI token |
| `GET /api/v1/system/encryption` | `getEncryptionStatus` | `settings:read` |
| `GET /api/v1/legal` | `getLegal` | public; read the imprint and the privacy notice |
| `GET /api/v1/system/backups` | `listBackupRuns` | `settings:read`; the runs of the backup job (`create`, `delete`) from `backup_run`, newest first: state, trigger, pod, progress, result, error and `leaseExpired` for a run whose process is gone; what the runs recorded, not the live target: the replicas hold no target credential; filters `operation`, `state`, `trigger`, `startedFrom`, `startedTo`; cursor paging, `includeTotal` |
| `GET /api/v1/system/backups/summary` | `getBackupSummary` | `settings:read`; `expectedIntervalSeconds`, `lastSuccessAt`, `overdue` (the last success older than 1.5 times the interval, the condition of `QuaderBackupStale`), `lastFailure`, `active`, `target`, `retention`, `storedBackups` (from the newest run that listed the target, each with its signature's state, and the newest ten it `refused` with `refusedTotal`), `restoredFrom`, `manualRun` (the `kubectl` command of a manual run), `verification` (the newest verification, its overdue mark, the condition of `QuaderBackupVerifyStale`, `targetBehind`, the condition of `QuaderBackupTargetBehind`, and whether the backup has a login of its own) |
| `GET /api/v1/system/backups/verifications` | `listBackupVerifications` | `settings:read`; the verifications of the target from `backup_verification`, newest first, written by the verify pod with the replicas' login, which the backup's own login cannot write (H-555): trigger, scope, the newest backup found, findings (the first 1,000 stored), error; filters `state`, `trigger`; cursor paging, `includeTotal` |
| `GET /api/v1/system/backups/{runId}` | `getBackupRun` | `settings:read`; one run |

**meta**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/openapi.json` | `getOpenApiJson` | public |
| `GET /api/v1/openapi.yaml` | `getOpenApiYaml` | public |
| `GET /api/v1/problems/{code}` | `getProblemType` | public; the description of a problem code |

**audit**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/audit/events` | `listAuditEvents` | `audit:read` |
| `GET /api/v1/audit/events/export` | `exportAuditEvents` | `audit:read` |
| `GET /api/v1/audit/events/{id}` | `getAuditEvent` | `audit:read` |
| `GET /api/v1/audit/rows` | `listAuditRows` | `audit:read`; read the audit log's rows |
| `GET /api/v1/audit/rows/{id}/events` | `listAuditRowEvents` | `audit:read`; list the events of one row |
| `GET /api/v1/audit/timeline` | `getAuditTimeline` | `audit:read` |

**jobs**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/system/jobs` | `listJobs` | authenticated |
| `GET /api/v1/system/jobs/{id}` | `getJob` | authenticated |
| `POST /api/v1/system/jobs/{id}/cancel` | `cancelJob` | authenticated; `settings:write`, or the starter through a session or an inheriting token, decided in the handler |
| `GET /api/v1/system/tasks` | `listTasks` | `settings:read` |
| `POST /api/v1/system/tasks/{name}/run` | `runTask` | `settings:write`; the body `{"acceptShrink": true}` overrides the shrink guard of `vuln-sync-osv` and `vuln-sync-osv-full` once |

**storage**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/storage/damaged-blobs` | `listDamagedBlobs` | `settings:read`; `scope=blobs` (default: no connection holds the blob whole) or `scope=copies` (a copy is damaged), `connection`, `status`, each entry with its copies and its first 20 items ([R-STOR-027](../spec/storage.md#r-stor-027--integrity-scrub)) |
| `POST /api/v1/storage/damaged-blobs/{sha256}/recheck` | `recheckDamagedBlob` | `settings:write`; reads every copy of the blob whole now and answers the copies; writes no object |
| `GET /api/v1/storage/overview` | `getStorageOverview` | `settings:read`; the storage overview |
| `GET /api/v1/storage/history` | `getStorageHistory` | `settings:read`; per connection the cells of a period (`period=24h|7d|30d|90d|1y`) with their tone, and the totals of the period's findings ([R-STOR-111](../spec/storage.md)) |
| `GET /api/v1/storage/problems` | `listStorageProblems` | `settings:read`; the period's problems, newest first, paged; derived at read time from the history's records |
| `GET /api/v1/storage/findings` | `listStorageFindings` | `settings:read`; the damaged copies of the period with up to three items each, `state=open` or all |
| `POST /api/v1/storage/findings/{id}/acknowledge` | `acknowledgeStorageFinding` | `settings:write`; an optional note of at most 500 characters; `409 finding_resolved` for a resolved finding; audited as `storage.finding.acknowledged` |
| `GET /api/v1/storage/summary` | `getStorageSummary` | `settings:read`; the latest result of the task `storage-summary`, `404` before the first run; a read never computes, `POST /api/v1/system/tasks/storage-summary/run` starts one ([R-STOR-028](../spec/storage.md)) |
| `GET /api/v1/settings/oci` | `getOciSettings` | `settings:read`; the installation's retention of untagged images in days and `declared` while `oci.untagged_manifest_retention` sets it ([R-OCI-018](../spec/formats/oci.md)) |
| `PUT /api/v1/settings/oci` | `putOciSettings` | `settings:write`; `untaggedManifestRetentionDays` 1 to 3650 (`422` otherwise), `409 managed_by_config` while the configuration declares it; audited as `oci.settings.changed` |
| `GET /api/v1/settings/storage` | `getStorageSettings` | `settings:read`; one document with its revision as `ETag` (no `304`, Q-API-531): the capacity guard (its two levels in percent, `declared` per level, the answering replica's stated capacity, the stored bytes and the state `none`, `ok`, `warning`, `limit`, [R-STOR-029](../spec/storage.md)) and `trash` (`enabled`, `retentionDays`, R-STOR-022) |
| `PUT /api/v1/settings/storage` | `putStorageSettings` | `settings:write` · recent sign-in; `If-Match` required (428, 412 with `currentEtag`, `*`); both members required; `capacity.warnPercent` and `capacity.limitPercent` 1 to 100, the warning below the refusal, `trash.retentionDays` 0 to 365 (`422` otherwise), `409 managed_by_config` for a declared level the body changes; one transaction (`items.Store.SetStorageSettings` with `quota.Service.SetLevelsTx`); audited as `storage.capacity.changed` and `storage.trash.changed` |

**users**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/users` | `listUsers` | `identities:read` |
| `POST /api/v1/users` | `createUser` | `identities:write` |
| `GET /api/v1/users/me` | `getCurrentUser` | authenticated |
| `GET /api/v1/users/me/avatar` | `getOwnAvatar` | authenticated; the cut and the size of the picture, `ETag` · a session or an inheriting token (`x-quader-owner-rights`) |
| `PUT /api/v1/users/me/avatar` | `setAvatar` | authenticated; the body is a PNG, JPEG or WebP of at most 1 MiB, `zoom`, `x` and `y` are the cut; a new PNG of the whole picture and one of 256 x 256 are stored ([security](../security/user-avatars.md)) · a session or an inheriting token (`x-quader-owner-rights`) |
| `PATCH /api/v1/users/me/avatar` | `updateAvatar` | authenticated; another cut of the stored picture, `If-Match` required · a session or an inheriting token (`x-quader-owner-rights`) |
| `DELETE /api/v1/users/me/avatar` | `removeAvatar` | authenticated · a session or an inheriting token (`x-quader-owner-rights`) |
| `DELETE /api/v1/users/{username}/avatar` | `removeUserAvatar` | `identities:write` |
| `GET /api/v1/users/me/avatar/source` | `getOwnAvatarSource` | authenticated; the whole stored picture, `Cache-Control: no-store` · a session or an inheriting token (`x-quader-owner-rights`) |
| `GET /api/v1/avatars/{digest}` | `getUserAvatarImage` | authenticated; `image/png`, immutable private cache |
| `GET /api/v1/users/{username}` | `getUser` | `identities:read` |
| `DELETE /api/v1/users/{username}` | `deleteUser` | `identities:write` |
| `PATCH /api/v1/users/{username}` | `updateUser` | `identities:write` · recent sign-in |
| `POST /api/v1/users/{username}/disable` | `disableUser` | `identities:write` |
| `POST /api/v1/users/{username}/enable` | `enableUser` | `identities:write` · recent sign-in |
| `PATCH /api/v1/users/{username}/groups` | `patchUserGroups` | `identities:write` · recent sign-in |
| `POST /api/v1/users/{username}/unlock` | `unlockBreakGlass` | role `admin` |

**groups**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/groups` | `listGroups` | `identities:read` |
| `POST /api/v1/groups` | `createGroup` | `identities:write` |
| `GET /api/v1/groups/{name}` | `getGroup` | `identities:read` |
| `DELETE /api/v1/groups/{name}` | `deleteGroup` | `identities:write` · recent sign-in |
| `PATCH /api/v1/groups/{name}` | `updateGroup` | `identities:write` · recent sign-in |
| `GET /api/v1/groups/{name}/members` | `listGroupMembers` | `identities:read` |
| `PATCH /api/v1/groups/{name}/members` | `patchGroupMembers` | `identities:write` · recent sign-in |

**service-accounts**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/service-accounts` | `listServiceAccounts` | `identities:read` |
| `POST /api/v1/service-accounts` | `createServiceAccount` | `identities:write` |
| `GET /api/v1/projects/{projectKey}/service-accounts` | `listProjectServiceAccounts` | `identities:read` or Owner of the project |
| `POST /api/v1/projects/{projectKey}/service-accounts` | `createProjectServiceAccount` | `identities:write` or Owner of the project |
| `GET /api/v1/service-accounts/{name}` | `getServiceAccount` | `identities:read` |
| `DELETE /api/v1/service-accounts/{name}` | `deleteServiceAccount` | `identities:write` |
| `PATCH /api/v1/service-accounts/{name}` | `updateServiceAccount` | `identities:write` |
| `GET /api/v1/projects/{projectKey}/service-accounts/{name}` | `getProjectServiceAccount` | `identities:read` or Owner of the project |
| `DELETE /api/v1/projects/{projectKey}/service-accounts/{name}` | `deleteProjectServiceAccount` | `identities:write` or Owner of the project |
| `PATCH /api/v1/projects/{projectKey}/service-accounts/{name}` | `updateProjectServiceAccount` | `identities:write` or Owner of the project |
| `POST /api/v1/service-accounts/{name}/disable` | `disableServiceAccount` | `identities:write` |
| `POST /api/v1/projects/{projectKey}/service-accounts/{name}/disable` | `disableProjectServiceAccount` | `identities:write` or Owner of the project |
| `POST /api/v1/service-accounts/{name}/enable` | `enableServiceAccount` | `identities:write` · recent sign-in |
| `POST /api/v1/projects/{projectKey}/service-accounts/{name}/enable` | `enableProjectServiceAccount` | `identities:write` or Owner of the project · recent sign-in |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts` | `listRepositoryServiceAccounts` | `identities:read` or Owner of the project; list the service accounts of a repository |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts` | `createRepositoryServiceAccount` | `identities:write` or Owner of the project; create a service account of a repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}` | `getRepositoryServiceAccount` | `identities:read` or Owner of the project; read a service account of a repository |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}` | `deleteRepositoryServiceAccount` | `identities:write` or Owner of the project; delete a service account of a repository |
| `PATCH /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}` | `updateRepositoryServiceAccount` | `identities:write` or Owner of the project; change a service account of a repository · recent sign-in |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}/disable` | `disableRepositoryServiceAccount` | `identities:write` or Owner of the project; disable a service account of a repository |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}/enable` | `enableRepositoryServiceAccount` | `identities:write` or Owner of the project; enable a service account of a repository · recent sign-in |
| `GET /api/v1/service-accounts/{name}/technical-tokens` | `listServiceAccountTechnicalTokens` | `identities:read`; list the technical tokens of an instance-wide service account |
| `POST /api/v1/service-accounts/{name}/technical-tokens` | `createServiceAccountTechnicalToken` | authenticated: an administrator, or a token of the account itself, decided in the handler; create a technical token of an instance-wide service account · recent sign-in |
| `GET /api/v1/service-accounts/{name}/technical-tokens/{tokenName}` | `getServiceAccountTechnicalToken` | `identities:read`; read a technical token of an instance-wide service account |
| `DELETE /api/v1/service-accounts/{name}/technical-tokens/{tokenName}` | `deleteServiceAccountTechnicalToken` | `tokens:revoke`; delete a technical token of an instance-wide service account |
| `PATCH /api/v1/service-accounts/{name}/technical-tokens/{tokenName}` | `updateServiceAccountTechnicalToken` | `identities:write`; change a technical token of an instance-wide service account |
| `POST /api/v1/service-accounts/{name}/technical-tokens/{tokenName}/secrets` | `createServiceAccountTechnicalTokenSecret` | authenticated: as the `POST` of a technical token; `409 technical_token_active` while a secret is live · recent sign-in |
| `GET /api/v1/projects/{projectKey}/service-accounts/{name}/technical-tokens` | `listProjectServiceAccountTechnicalTokens` | `identities:read` or Owner of the project; list the technical tokens of a project's service account |
| `POST /api/v1/projects/{projectKey}/service-accounts/{name}/technical-tokens` | `createProjectServiceAccountTechnicalToken` | authenticated; create a technical token of a project's service account · recent sign-in |
| `GET /api/v1/projects/{projectKey}/service-accounts/{name}/technical-tokens/{tokenName}` | `getProjectServiceAccountTechnicalToken` | `identities:read` or Owner of the project; read a technical token of a project's service account |
| `DELETE /api/v1/projects/{projectKey}/service-accounts/{name}/technical-tokens/{tokenName}` | `deleteProjectServiceAccountTechnicalToken` | `tokens:revoke` or Owner of the project; delete a technical token of a project's service account |
| `PATCH /api/v1/projects/{projectKey}/service-accounts/{name}/technical-tokens/{tokenName}` | `updateProjectServiceAccountTechnicalToken` | `identities:write` or Owner of the project; change a technical token of a project's service account |
| `POST /api/v1/projects/{projectKey}/service-accounts/{name}/technical-tokens/{tokenName}/secrets` | `createProjectServiceAccountTechnicalTokenSecret` | authenticated; issue a new secret of a technical token of a project's service account · recent sign-in |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}/technical-tokens` | `listRepositoryServiceAccountTechnicalTokens` | `identities:read` or Owner of the project; list the technical tokens of a repository's service account |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}/technical-tokens` | `createRepositoryServiceAccountTechnicalToken` | authenticated; create a technical token of a repository's service account · recent sign-in |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}/technical-tokens/{tokenName}` | `getRepositoryServiceAccountTechnicalToken` | `identities:read` or Owner of the project; read a technical token of a repository's service account |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}/technical-tokens/{tokenName}` | `deleteRepositoryServiceAccountTechnicalToken` | `tokens:revoke` or Owner of the project; delete a technical token of a repository's service account |
| `PATCH /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}/technical-tokens/{tokenName}` | `updateRepositoryServiceAccountTechnicalToken` | `identities:write` or Owner of the project; change a technical token of a repository's service account |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/service-accounts/{name}/technical-tokens/{tokenName}/secrets` | `createRepositoryServiceAccountTechnicalTokenSecret` | authenticated; issue a new secret of a technical token of a repository's service account · recent sign-in |

**tokens**

| Method and path | Operation | Permission |
|---|---|---|
| `POST /api/v1/authz/validate-token-scope` | `validateTokenScope` | authenticated; answers the warnings of a token scope over what its owner may read, stores nothing; with `account`, who may issue the account's technical tokens, decided in the handler |
| `POST /api/v1/ollama-keys` | `createOllamaKey` | authenticated; a user registers an Ollama server's public key, through a session or a PAT under the derivation rule · recent sign-in |
| `GET /api/v1/ollama-keys` | `listOllamaKeys` | authenticated; the caller's own Ollama keys, a token that does not inherit its owner's rights only those derived from it |
| `DELETE /api/v1/ollama-keys/{id}` | `revokeOllamaKey` | authenticated; the owner or a holder of `tokens:revoke`, as `revokeToken` |
| `GET /api/v1/tokens` | `listTokens` | authenticated; a token that does not inherit its owner's rights lists only itself and its derived tokens |
| `POST /api/v1/tokens` | `createToken` | authenticated · recent sign-in |
| `GET /api/v1/tokens/current` | `getCurrentToken` | authenticated |
| `DELETE /api/v1/tokens/current` | `revokeCurrentToken` | authenticated |
| `POST /api/v1/tokens/current/rotate` | `rotateCurrentToken` | authenticated |
| `POST /api/v1/tokens/revoke` | `revokeTokenByValue` | public |
| `GET /api/v1/tokens/{id}` | `getToken` | authenticated; a token that does not inherit its owner's rights sees only itself and its derived tokens (404 otherwise) |
| `DELETE /api/v1/tokens/{id}` | `revokeToken` | authenticated; the owner, a holder of `tokens:revoke` or an Owner of the account's project, decided in the handler; a token that does not inherit its owner's rights revokes only itself and its derived tokens (404 otherwise) |
| `POST /api/v1/tokens/{id}/rotate` | `rotateToken` | authenticated; a token that does not inherit its owner's rights rotates only itself and its derived tokens · recent sign-in |
| `DELETE /api/v1/users/me/tokens` | `revokeOwnTokens` | authenticated · a session or an inheriting token (`x-quader-owner-rights`) |
| `DELETE /api/v1/users/{username}/tokens` | `revokeUserTokens` | `tokens:revoke` |
| `DELETE /api/v1/service-accounts/{name}/tokens` | `revokeServiceAccountTokens` | `tokens:revoke` |
| `DELETE /api/v1/projects/{projectKey}/service-accounts/{name}/tokens` | `revokeProjectServiceAccountTokens` | `tokens:revoke` or Owner of the project |

**limits**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/limits/profiles` | `listLimitProfiles` | `limits:read` or an Owner of any project; list the profiles of the download limits |
| `POST /api/v1/limits/profiles` | `createLimitProfile` | `limits:write` · idempotent; create a profile |
| `GET /api/v1/limits/profiles/{key}` | `getLimitProfile` | `limits:read` or an Owner of any project; read a profile |
| `PUT /api/v1/limits/profiles/{key}` | `replaceLimitProfile` | `limits:write`; replace a profile |
| `DELETE /api/v1/limits/profiles/{key}` | `deleteLimitProfile` | `limits:write`; delete a profile |
| `GET /api/v1/limits/assignments` | `listInstanceLimitAssignments` | `limits:read`; list the rules of the instance |
| `POST /api/v1/limits/assignments` | `createInstanceLimitAssignment` | `limits:write` · idempotent; create a rule at the instance |
| `GET /api/v1/limits/assignments/{id}` | `getInstanceLimitAssignment` | `limits:read`; read a rule of the instance |
| `PUT /api/v1/limits/assignments/{id}` | `replaceInstanceLimitAssignment` | `limits:write`; replace a rule of the instance |
| `DELETE /api/v1/limits/assignments/{id}` | `deleteInstanceLimitAssignment` | `limits:write`; delete a rule of the instance |
| `GET /api/v1/bastions/{name}/limits/assignments` | `listBastionLimitAssignments` | `limits:read` |
| `POST /api/v1/bastions/{name}/limits/assignments` | `createBastionLimitAssignment` | `limits:write` · idempotent |
| `GET /api/v1/bastions/{name}/limits/assignments/{id}` | `getBastionLimitAssignment` | `limits:read` |
| `PUT /api/v1/bastions/{name}/limits/assignments/{id}` | `replaceBastionLimitAssignment` | `limits:write` · `If-Match` |
| `DELETE /api/v1/bastions/{name}/limits/assignments/{id}` | `deleteBastionLimitAssignment` | `limits:write` |
| `GET /api/v1/projects/{projectKey}/limits/assignments` | `listProjectLimitAssignments` | `limits:read` or Owner of the project; list the rules of a project |
| `POST /api/v1/projects/{projectKey}/limits/assignments` | `createProjectLimitAssignment` | `limits:write` or Owner of the project · idempotent; create a rule at a project |
| `GET /api/v1/projects/{projectKey}/limits/assignments/{id}` | `getProjectLimitAssignment` | `limits:read` or Owner of the project; read a rule of a project |
| `PUT /api/v1/projects/{projectKey}/limits/assignments/{id}` | `replaceProjectLimitAssignment` | `limits:write` or Owner of the project; replace a rule of a project |
| `DELETE /api/v1/projects/{projectKey}/limits/assignments/{id}` | `deleteProjectLimitAssignment` | `limits:write` or Owner of the project; delete a rule of a project |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/limits/assignments` | `listRepositoryLimitAssignments` | `limits:read` or Owner of the project; list the rules of a repository |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/limits/assignments` | `createRepositoryLimitAssignment` | `limits:write` or Owner of the project · idempotent; create a rule at a repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/limits/assignments/{id}` | `getRepositoryLimitAssignment` | `limits:read` or Owner of the project; read a rule of a repository |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/limits/assignments/{id}` | `replaceRepositoryLimitAssignment` | `limits:write` or Owner of the project; replace a rule of a repository |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/limits/assignments/{id}` | `deleteRepositoryLimitAssignment` | `limits:write` or Owner of the project; delete a rule of a repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/limits/ceilings` | `getLimitCeilings` | `repositories:read-config` or Owner of the project; read the ceilings of a remote repository |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/limits/ceilings` | `replaceLimitCeilings` | `repositories:write-config` or Owner of the project; replace the ceilings of a remote repository |
| `GET /api/v1/limits/settings` | `getLimitSettings` | `limits:read`; read the mode and the block time |
| `PATCH /api/v1/limits/settings` | `updateLimitSettings` | `limits:write`; change the mode or the block time · recent sign-in |
| `GET /api/v1/limits/mode-preview` | `getLimitModePreview` | `limits:read`; what enforce would have done |
| `GET /api/v1/projects/{projectKey}/limits/maximum` | `getLimitProjectMaximum` | `limits:read` or Owner of the project; read a project's maximum |
| `PUT /api/v1/projects/{projectKey}/limits/maximum` | `setLimitProjectMaximum` | `limits:write`; set a project's maximum |
| `DELETE /api/v1/projects/{projectKey}/limits/maximum` | `deleteLimitProjectMaximum` | `limits:write`; remove a project's maximum |
| `GET /api/v1/limits/blocks` | `listLimitBlocks` | `limits:read` or an Owner of any project; list blocks |
| `DELETE /api/v1/limits/blocks/{id}` | `liftLimitBlock` | `limits:write` or an Owner of any project; lift a block |
| `GET /api/v1/limits/explain` | `explainLimits` | `limits:read` or an Owner of any project; which limit applies |
| `GET /api/v1/limits/subjects` | `suggestLimitSubjects` | `limits:read` or an Owner of any project; suggest technical tokens and CI projects |
| `GET /api/v1/limits/projects` | `listLimitProjects` | `limits:read`; every project's maximum and rule counts |
| `GET /api/v1/usage` | `listUsage` | `usage:read`; every subject's usage |
| `GET /api/v1/usage/export` | `exportUsage` | `usage:read`; every subject's usage as CSV |
| `GET /api/v1/usage/subjects/{kind}/{id}` | `getUsageSubject` | `usage:read`; one subject's usage |
| `GET /api/v1/projects/{projectKey}/usage` | `listProjectUsage` | `usage:read` or Owner of the project; usage in a project |
| `GET /api/v1/projects/{projectKey}/usage/export` | `exportProjectUsage` | `usage:read` or Owner of the project; usage in a project as CSV |
| `GET /api/v1/projects/{projectKey}/usage/subjects/{kind}/{id}` | `getProjectUsageSubject` | `usage:read` or Owner of the project; one subject's usage in a project |
| `GET /api/v1/users/me/usage` | `getMyUsage` | authenticated; the caller's own usage |
| `GET /api/v1/users/me/limits` | `getMyLimits` | authenticated; which limit applies to the caller |

**auth-settings**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/settings/auth` | `getAuthSettings` | `settings:read` |
| `PATCH /api/v1/settings/auth` | `updateAuthSettings` | `settings:write` · recent sign-in |
| `POST /api/v1/settings/auth/scim/token` | `issueScimToken` | `settings:write` · recent sign-in; the SCIM connector's token, 409 while the values declare it |

**scim** (R-AUTH-039; SCIM's own media type and error shape)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/scim/v2/ServiceProviderConfig` | `getScimServiceProviderConfig` | authenticated; the SCIM connector's token only |
| `GET /api/v1/scim/v2/ResourceTypes` | `listScimResourceTypes` | authenticated; the SCIM connector's token only |
| `GET /api/v1/scim/v2/Schemas` | `listScimSchemas` | authenticated; the SCIM connector's token only |
| `GET /api/v1/scim/v2/Users` | `listScimUsers` | authenticated; the SCIM connector's token only |
| `POST /api/v1/scim/v2/Users` | `createScimUser` | authenticated; the SCIM connector's token only |
| `GET /api/v1/scim/v2/Users/{id}` | `getScimUser` | authenticated; the SCIM connector's token only |
| `PUT /api/v1/scim/v2/Users/{id}` | `replaceScimUser` | authenticated; the SCIM connector's token only |
| `PATCH /api/v1/scim/v2/Users/{id}` | `patchScimUser` | authenticated; the SCIM connector's token only |
| `DELETE /api/v1/scim/v2/Users/{id}` | `deleteScimUser` | authenticated; the SCIM connector's token only |
| `GET /api/v1/scim/v2/Groups` | `listScimGroups` | authenticated; the SCIM connector's token only |
| `POST /api/v1/scim/v2/Groups` | `createScimGroup` | authenticated; the SCIM connector's token only |
| `GET /api/v1/scim/v2/Groups/{id}` | `getScimGroup` | authenticated; the SCIM connector's token only |
| `PUT /api/v1/scim/v2/Groups/{id}` | `replaceScimGroup` | authenticated; the SCIM connector's token only |
| `PATCH /api/v1/scim/v2/Groups/{id}` | `patchScimGroup` | authenticated; the SCIM connector's token only |
| `DELETE /api/v1/scim/v2/Groups/{id}` | `deleteScimGroup` | authenticated; the SCIM connector's token only |

**visibility** (R-API-056, R-API-057, R-API-075, R-API-076)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/settings/visibility` | `getVisibilitySettings` | `settings:read` |
| `PATCH /api/v1/settings/visibility` | `updateVisibilitySettings` | `security-settings:write`; `defaultLevel` and `restrictedLevels` · recent sign-in |
| `GET /api/v1/visibility-choices` | `getVisibilityChoices` | authenticated; the levels the caller may choose |
| `PUT /api/v1/projects/{projectKey}/visibility` | `setProjectVisibility` | `projects:write` · recent sign-in; a restricted level also `security-settings:write` |

**auth**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/auth/login-options` | `getLoginOptions` | public; reports `publicContent` |
| `GET /api/v1/auth/whoami` | `getWhoami` | authenticated |

**cli-login** (the browser login of command-line tools, R-AUTH-034, R-AUTH-036)

| Method and path | Operation | Permission |
|---|---|---|
| `POST /api/v1/auth/device/authorize` | `authorizeDevice` | public; RFC 8628 device authorization, form body, OAuth error shape, `auth.flow_starts` per address; `unauthorized_client` where the endpoint offers no browser login (Q-EP-113) |
| `POST /api/v1/auth/device/token` | `exchangeDeviceCode` | public; RFC 8628 token request: `authorization_pending`, `slow_down` within 5 s, `access_denied`, `expired_token`, `invalid_grant`; one PAT per approval |
| `GET /api/v1/auth/code/authorize` | `authorizeCode` | public; credentials ignored (`x-quader-credentials: ignored`, Q-AUTH-13850); the authorization request of `terraform login` and `tofu login` (PKCE S256, loopback redirect of Q-AUTH-690), 302 to the approval page, `auth.flow_starts` per address; `unauthorized_client` as above |
| `POST /api/v1/auth/code/token` | `exchangeAuthorizationCode` | public; the code for one PAT, once, with the verifier, client and redirect of the start (Q-AUTH-689), OAuth error shape |
| `POST /api/v1/auth/device/verify` | `verifyDeviceCode` | authenticated; the handler takes a UI session only (`session_required`); a wrong user code counts against `auth.device_code_failures` per user |
| `GET /api/v1/auth/cli-logins/{publicId}` | `getCliLogin` | authenticated; the handler takes a UI session only (`session_required`); the record of the approval page, no secret |
| `POST /api/v1/auth/cli-logins/{publicId}/approve` | `approveCliLogin` | authenticated · recent sign-in; the handler takes a UI session only (`session_required`); never the local administrator; final; a terraform login's answer names the loopback redirect (Q-API-567) |
| `POST /api/v1/auth/cli-logins/{publicId}/deny` | `denyCliLogin` | authenticated · recent sign-in; the handler takes a UI session only (`session_required`); final |

**sessions**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/users/me/sessions` | `listOwnSessions` | authenticated · a session or an inheriting token (`x-quader-owner-rights`) |
| `DELETE /api/v1/users/me/sessions` | `endOwnSessions` | authenticated · a session or an inheriting token (`x-quader-owner-rights`) |
| `DELETE /api/v1/users/me/sessions/{id}` | `endOwnSession` | authenticated · a session or an inheriting token (`x-quader-owner-rights`) |
| `GET /api/v1/users/{username}/sessions` | `listUserSessions` | `identities:read` |
| `DELETE /api/v1/users/{username}/sessions` | `endUserSessions` | `identities:write` |

**ci-accounts**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/users/me/ci-providers` | `listOwnCiProviders` | authenticated · a session or an inheriting token (`x-quader-owner-rights`) |
| `GET /api/v1/users/me/ci-accounts` | `listOwnCiAccounts` | authenticated · a session or an inheriting token (`x-quader-owner-rights`); the handler then takes a UI session only (`session_required`) |
| `POST /api/v1/users/me/ci-accounts` | `connectOwnCiAccount` | authenticated · a session or an inheriting token (`x-quader-owner-rights`); the handler then takes a UI session only (`session_required`) |
| `DELETE /api/v1/users/me/ci-accounts/{id}` | `disconnectOwnCiAccount` | authenticated · a session or an inheriting token (`x-quader-owner-rights`); the handler then takes a UI session only (`session_required`) |
| `GET /api/v1/users/me/ci-accounts/{id}/browse/tenants` | `browseCiTenants` | authenticated · a session or an inheriting token (`x-quader-owner-rights`); the handler then takes a UI session only (`session_required`) |
| `GET /api/v1/users/me/ci-accounts/{id}/browse/repositories` | `browseCiRepositories` | authenticated · a session or an inheriting token (`x-quader-owner-rights`); the handler then takes a UI session only (`session_required`) |
| `GET /api/v1/users/me/ci-accounts/{id}/browse/branches` | `browseCiBranches` | authenticated · a session or an inheriting token (`x-quader-owner-rights`); the handler then takes a UI session only (`session_required`) |
| `GET /api/v1/users/me/ci-accounts/{id}/browse/environments` | `browseCiEnvironments` | authenticated · a session or an inheriting token (`x-quader-owner-rights`); the handler then takes a UI session only (`session_required`) |
| `GET /api/v1/users/{username}/ci-accounts` | `listUserCiAccounts` | `identities:read` |
| `DELETE /api/v1/users/{username}/ci-accounts/{id}` | `disconnectUserCiAccount` | `identities:write` |

**preferences**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/users/me/preferences` | `getPreferences` | authenticated |
| `PATCH /api/v1/users/me/preferences` | `updatePreferences` | authenticated · a session or an inheriting token (`x-quader-owner-rights`) |

**permissions**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/permission-policies` | `listPermissionPolicies` | `policies:read` |
| `POST /api/v1/permission-policies` | `createPermissionPolicy` | `policies:write` · recent sign-in |
| `GET /api/v1/projects/{projectKey}/policies` | `listProjectPermissionPolicies` | `policies:read` or Owner of the project |
| `POST /api/v1/projects/{projectKey}/policies` | `createProjectPermissionPolicy` | `policies:write` or Owner of the project · recent sign-in |
| `GET /api/v1/permission-policies/{name}` | `getPermissionPolicy` | `policies:read` |
| `PUT /api/v1/permission-policies/{name}` | `replacePermissionPolicy` | `policies:write` · recent sign-in |
| `DELETE /api/v1/permission-policies/{name}` | `deletePermissionPolicy` | `policies:write` · recent sign-in |
| `PATCH /api/v1/permission-policies/{name}` | `patchPermissionPolicy` | `policies:write` · recent sign-in |
| `GET /api/v1/projects/{projectKey}/policies/{name}` | `getProjectPermissionPolicy` | `policies:read` or Owner of the project |
| `PUT /api/v1/projects/{projectKey}/policies/{name}` | `replaceProjectPermissionPolicy` | `policies:write` or Owner of the project · recent sign-in |
| `DELETE /api/v1/projects/{projectKey}/policies/{name}` | `deleteProjectPermissionPolicy` | `policies:write` or Owner of the project · recent sign-in |
| `PATCH /api/v1/projects/{projectKey}/policies/{name}` | `patchProjectPermissionPolicy` | `policies:write` or Owner of the project · recent sign-in |
| `POST /api/v1/authz/validate-policy` | `validatePermissionPolicy` | authenticated; `policies:read`, or for a policy of a project (`"project"` in the body) an Owner of it, decided in the handler |
| `GET /api/v1/roles` | `listRoles` | authenticated |
| `GET /api/v1/role-bindings` | `listRoleBindings` | `roles:read` |
| `PUT /api/v1/role-bindings/{role}/{principalRef}` | `bindRole` | `roles:write` · recent sign-in |
| `DELETE /api/v1/role-bindings/{role}/{principalRef}` | `unbindRole` | `roles:write` · recent sign-in |
| `GET /api/v1/authz/me` | `getAuthzMe` | authenticated |
| `POST /api/v1/authz/check` | `checkPermissions` | authenticated |
| `GET /api/v1/authz/effective` | `getAuthzEffective` | authenticated; `policies:read`, or `manage` on the coordinate, decided in the handler |
| `POST /api/v1/authz/explain` | `explainPermissions` | authenticated; another principal needs `policies:read` and `identities:read`, a token not the caller's `tokens:read` as well, decided in the handler |

**projects**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects` | `listProjects` | public; the handler narrows the list: a holder of `projects:read` sees every project, any other caller its own projects and those its level admits (`internal` for an internal subject, `public` for everyone, R-AUTHZ-033); `visibility` filters what is left (Q-API-52000) |
| `POST /api/v1/projects` | `createProject` | `projects:write`; `owners` names the first Owners (users and groups) · recent sign-in |
| `GET /api/v1/projects/{projectKey}` | `getProject` | public; readable with `projects:read`, by a member of the project and by any caller the project's level admits (R-AUTHZ-035 rule 8), `404` for anyone else |
| `GET /api/v1/projects/{projectKey}/storage-quota` | `getProjectStorageQuota` | public; a member of the project or `projects:read` (`403` for another caller who sees the project); the project's storage quota and gross size (storage.md R-STOR-029) |
| `PUT /api/v1/projects/{projectKey}/storage-quota` | `setProjectStorageQuota` | `limits:write`; set a project's storage quota, the first without `If-Match` |
| `DELETE /api/v1/projects/{projectKey}/storage-quota` | `deleteProjectStorageQuota` | `limits:write`; remove a project's storage quota |
| `PUT /api/v1/projects/{projectKey}` | `replaceProject` | `projects:write` or Owner of the project · recent sign-in |
| `DELETE /api/v1/projects/{projectKey}` | `deleteProject` | `projects:write` · recent sign-in |
| `GET /api/v1/projects/{projectKey}/avatar` | `getProjectAvatar` | `projects:write` or Owner of the project; the cut and the size of the picture, `ETag` |
| `PUT /api/v1/projects/{projectKey}/avatar` | `setProjectAvatar` | `projects:write` or Owner of the project; as `setAvatar`; not in `upstream` (`409 managed_by_product`) |
| `PATCH /api/v1/projects/{projectKey}/avatar` | `updateProjectAvatar` | `projects:write` or Owner of the project; another cut, `If-Match` required; not in `upstream` |
| `DELETE /api/v1/projects/{projectKey}/avatar` | `removeProjectAvatar` | `projects:write` or Owner of the project; not in `upstream` |
| `GET /api/v1/projects/{projectKey}/avatar/source` | `getProjectAvatarSource` | `projects:write` or Owner of the project; the whole stored picture, `Cache-Control: no-store` |
| `GET /api/v1/projects/{projectKey}/avatar/{digest}` | `getProjectAvatarImage` | public; whoever reads the project, others get the answer of a missing one; `image/png`, immutable private cache |
| `GET /api/v1/projects/{projectKey}/members` | `listProjectMembers` | `projects:read` or a member of the project |
| `PUT /api/v1/projects/{projectKey}/members/{principalRef}` | `setProjectMember` | `projects:write` or Owner of the project; the body `{"role": "<role>"}` with `reader`, `developer`, `maintainer` or `owner`; `201` added, `200` changed; the last Owner too (Q-AUTHZ-360) · recent sign-in |
| `DELETE /api/v1/projects/{projectKey}/members/{principalRef}` | `removeProjectMember` | `projects:write` or Owner of the project; the last Owner too (Q-AUTHZ-360) · recent sign-in |
| `GET /api/v1/projects/{projectKey}/bastions` | `listProjectBastions` | `repositories:read-config` or Owner of the project |
| `GET /api/v1/projects/{projectKey}/principals` | `lookupProjectPrincipals` | `identities:read` or Owner of the project |

**ci**

The operations of GitLab CI federation ([docs/developer/ci-federation.md](ci-federation.md), [admin manual](../manual/administer/ci-systems.md)). A CI token is refused on every operation of this document except the repository-content operations and `GET` and `DELETE /api/v1/tokens/current` (`403 ci_token_restricted`). The operations under `/api/v1/projects/{projectKey}/ci/` manage the mappings of the tier `project:<projectKey>`, named within the project (`ci:<issuer>/<projectKey>/<mapping>`, Q-AUTHZ-214).

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/ci/providers` | `listCiProviders` | `ci:read` |
| `GET /api/v1/ci/issuers` | `listCiIssuers` | `ci:read` |
| `POST /api/v1/ci/issuers` | `createCiIssuer` | `ci:write` · recent sign-in · idempotent; never a CI token |
| `POST /api/v1/ci/issuers:test` | `testCiIssuer` | `ci:write` |
| `GET /api/v1/ci/profiles` | `listCiProfiles` | authenticated |
| `GET /api/v1/ci/issuers/{name}` | `getCiIssuer` | `ci:read` |
| `PUT /api/v1/ci/issuers/{name}` | `replaceCiIssuer` | `ci:write` · recent sign-in |
| `DELETE /api/v1/ci/issuers/{name}` | `deleteCiIssuer` | `ci:write` · recent sign-in |
| `GET /api/v1/ci/issuers/{name}/keys` | `getCiIssuerKeys` | `ci:read` |
| `POST /api/v1/ci/issuers/{name}/keys/refresh` | `refreshCiIssuerKeys` | `ci:write` |
| `GET /api/v1/ci/issuers/{issuer}/mappings` | `listCiMappings` | `ci:read`, or the delegate of the delegation `?tier=delegation:<id>` names |
| `POST /api/v1/ci/issuers/{issuer}/mappings` | `createCiMapping` | `ci:write`, or the delegate of the delegation `?tier=delegation:<id>` names · recent sign-in · idempotent |
| `GET /api/v1/ci/issuers/{issuer}/mappings/{name}` | `getCiMapping` | `ci:read`, or the delegate of the delegation `?tier=delegation:<id>` names |
| `PUT /api/v1/ci/issuers/{issuer}/mappings/{name}` | `replaceCiMapping` | `ci:write`, or the delegate of the delegation `?tier=delegation:<id>` names · recent sign-in |
| `DELETE /api/v1/ci/issuers/{issuer}/mappings/{name}` | `deleteCiMapping` | `ci:write`, or the delegate of the delegation `?tier=delegation:<id>` names · recent sign-in |
| `GET /api/v1/ci/issuers/{issuer}/delegations` | `listCiDelegations` | `ci:read` |
| `POST /api/v1/ci/issuers/{issuer}/delegations` | `createCiDelegation` | `ci:write` · recent sign-in |
| `GET /api/v1/ci/issuers/{issuer}/delegations/{id}` | `getCiDelegation` | `ci:read`, or the delegation's delegate |
| `PUT /api/v1/ci/issuers/{issuer}/delegations/{id}` | `replaceCiDelegation` | `ci:write` · recent sign-in |
| `DELETE /api/v1/ci/issuers/{issuer}/delegations/{id}` | `deleteCiDelegation` | `ci:write` · recent sign-in |
| `GET /api/v1/ci/issuers/{issuer}/every-job` | `getCiEveryJob` | `ci:read` |
| `PUT /api/v1/ci/issuers/{issuer}/every-job` | `putCiEveryJob` | `ci:write` · recent sign-in; creates without `If-Match`, replaces with it |
| `DELETE /api/v1/ci/issuers/{issuer}/every-job` | `deleteCiEveryJob` | `ci:write` · recent sign-in |
| `GET /api/v1/ci/provisioning` | `listCiProvisioning` | `ci:read` |
| `GET /api/v1/ci/issuers/{issuer}/provisioning/{name}` | `getCiProvisioning` | `ci:read` |
| `PUT /api/v1/ci/issuers/{issuer}/provisioning/{name}` | `putCiProvisioning` | `roles:write` and `ci:write` · recent sign-in; creates without `If-Match`, replaces with it; never a CI token |
| `DELETE /api/v1/ci/issuers/{issuer}/provisioning/{name}` | `deleteCiProvisioning` | `roles:write` and `ci:write` · recent sign-in; never a CI token |
| `POST /api/v1/ci/issuers/{issuer}/evaluate` | `evaluateCiMappings` | `ci:read`, or the delegate of the delegation `?tier=delegation:<id>` names |
| `POST /api/v1/ci/issuers/{issuer}/conditions:from-pick` | `ciConditionFromPick` | `ci:read` |
| `GET /api/v1/ci/issuers/{issuer}/snippets/{kind}` | `getCiSnippet` | `ci:read`, or the delegate of the delegation `?tier=delegation:<id>` names |
| `GET /api/v1/ci/view/pipelines` | `listCiViewPipelines` | `ci:read` |
| `GET /api/v1/ci/view/repositories` | `listCiViewRepositories` | `ci:read` |
| `GET /api/v1/ci/issuances` | `listCiIssuances` | `tokens:read` |
| `GET /api/v1/ci/issuances/{tokenId}` | `getCiIssuance` | `tokens:read` |
| `POST /api/v1/ci/issuances/revoke` | `revokeCiIssuances` | `tokens:revoke` |
| `POST /api/v1/auth/oidc/token` | `exchangeCiToken` | public: the subject token is the credential; no Quader credential, session or CSRF token is read |
| `GET /api/v1/projects/{projectKey}/ci/issuers` | `listProjectCiIssuers` | `ci:read` or Maintainer or Owner of the project |
| `GET /api/v1/projects/{projectKey}/ci/mappings` | `listProjectCiMappings` | `ci:read` or Maintainer or Owner of the project |
| `POST /api/v1/projects/{projectKey}/ci/mappings` | `createProjectCiMapping` | `ci:write` or Maintainer or Owner of the project (a Maintainer within its own rights, Q-CI-98) · recent sign-in · idempotent |
| `GET /api/v1/projects/{projectKey}/ci/mappings/{issuer}/{name}` | `getProjectCiMapping` | `ci:read` or Maintainer or Owner of the project |
| `PUT /api/v1/projects/{projectKey}/ci/mappings/{issuer}/{name}` | `replaceProjectCiMapping` | `ci:write` or Maintainer or Owner of the project · recent sign-in |
| `DELETE /api/v1/projects/{projectKey}/ci/mappings/{issuer}/{name}` | `deleteProjectCiMapping` | `ci:write` or Maintainer or Owner of the project · recent sign-in |
| `GET /api/v1/projects/{projectKey}/ci/provisioning` | `listProjectCiProvisioning` | `ci:read` or Maintainer or Owner of the project |
| `GET /api/v1/projects/{projectKey}/ci/provisioning/{issuer}/{name}` | `getProjectCiProvisioning` | `ci:read` or Maintainer or Owner of the project |
| `PUT /api/v1/projects/{projectKey}/ci/provisioning/{issuer}/{name}` | `putProjectCiProvisioning` | `ci:write` or Owner of the project · recent sign-in; only an Owner of the project chooses (Q-CI-141); creates without `If-Match`, replaces with it; never a CI token |
| `DELETE /api/v1/projects/{projectKey}/ci/provisioning/{issuer}/{name}` | `deleteProjectCiProvisioning` | `ci:write` or Owner of the project · recent sign-in; never a CI token |
| `POST /api/v1/projects/{projectKey}/ci/issuers/{issuer}/evaluate` | `evaluateProjectCiMappings` | `ci:read` or Maintainer or Owner of the project |
| `POST /api/v1/projects/{projectKey}/ci/issuers/{issuer}/conditions:from-pick` | `projectCiConditionFromPick` | `ci:read` or Maintainer or Owner of the project |
| `GET /api/v1/projects/{projectKey}/ci/issuers/{issuer}/snippets/{kind}` | `getProjectCiSnippet` | `ci:read` or Maintainer or Owner of the project |
| `GET /api/v1/projects/{projectKey}/ci/issuances` | `listProjectCiIssuances` | `tokens:read` or Maintainer or Owner of the project |

**repositories**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/formats` | `listFormats` | public; also carries `baseUrl`, the configured base URL of the endpoint (`null` when none is configured); each format's `upstreamPresets`, the well-known registries of a remote; `screenUpload`, whether this endpoint takes the format's upload from the screen and, for a signed-in caller, the hosts that do (Q-EP-25990); `clientsBaseUrl`, the base URL its clients use (Q-EP-65420) |
| `GET /api/v1/formats/{format}/upstream-presets/{preset}/settings` | `getUpstreamPresetSettings` | public like `listFormats`; the settings an upstream preset carries, which the list names (`settingNames`) |
| `GET /api/v1/repositories` | `listRepositories` | public; the repositories of every project the caller may see, each with its `project`; filters `project`, `name` (up to 50 qualified names, R-API-063), `q` (the key, `<project>/<key>` or the description) |
| `GET /api/v1/projects/{projectKey}/repository-defaults` | `getRepositoryDefaults` | `repositories:write-config` or Owner of the project; `format` and `class` in the query; what a create of only key, class and format would store, and a free key |
| `GET /api/v1/projects/{projectKey}/repositories` | `listProjectRepositories` | public; the repositories of the project the caller may see |
| `POST /api/v1/projects/{projectKey}/repositories` | `createProjectRepository` | `repositories:write-config` or Owner of the project |
| `POST /api/v1/projects/{projectKey}/repositories/batch-create` | `batchCreateRepositories` | `repositories:write-config` or Owner of the project |
| `POST /api/v1/projects/{projectKey}/repositories/batch-update` | `batchUpdateRepositories` | `repositories:write-config` or Owner of the project |
| `POST /api/v1/projects/{projectKey}/repositories/batch-get` | `batchGetRepositories` | public; each key as `getRepository` answers it, a key the caller may not see under `missing` |
| `POST /api/v1/projects/{projectKey}/repositories/batch-delete` | `batchDeleteRepositories` | `repositories:write-config` or Owner of the project · recent sign-in |
| `POST /api/v1/projects/{projectKey}/repositories/quick-setup` | `quickSetupRepositories` | `repositories:write-config` or Owner of the project |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}` | `getRepository` | public; the full document for `repositories:read-config` or an Owner of the project, otherwise the consumer view |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/storage-quota` | `getRepositoryStorageQuota` | public; whoever reads the repository: its storage quota, gross size and scheduled bytes, the project's figures for a member or `projects:read` (R-STOR-029) |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}` | `replaceRepository` | `repositories:write-config` or Owner of the project |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}` | `deleteRepository` | `repositories:write-config` or Owner of the project · recent sign-in |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar` | `getRepositoryAvatar` | `repositories:write-config` or Owner of the project; the cut and the size of the picture, `ETag` |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar` | `setRepositoryAvatar` | `repositories:write-config` or Owner of the project; as `setAvatar`; not in `upstream` (`409 managed_by_product`) |
| `PATCH /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar` | `updateRepositoryAvatar` | `repositories:write-config` or Owner of the project; another cut, `If-Match` required; not in `upstream` |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar` | `removeRepositoryAvatar` | `repositories:write-config` or Owner of the project; not in `upstream` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar/source` | `getRepositoryAvatarSource` | `repositories:write-config` or Owner of the project; the whole stored picture, `Cache-Control: no-store` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/avatar/{digest}` | `getRepositoryAvatarImage` | public; whoever reads the repository, others get the answer of a missing one; `image/png`, immutable private cache |
| `PATCH /api/v1/projects/{projectKey}/repositories/{repoKey}` | `updateRepository` | `repositories:write-config` or Owner of the project |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/move` | `moveRepository` | `repositories:write-config` or Owner of the project; the body `{"project": "<target>"}`; an Owner must be Owner of the target too (`404` for a target it is no member of, `403` below Owner); `409 repository_in_use` with `references`, `409 already_exists` · recent sign-in |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/upload-tokens` | `createUploadToken` | action `deploy` on `path.projectKey`/`path.repoKey`; issue the short-lived token of an upload from the screen |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/client-setup` | `getClientSetup` | action `read` on `path.projectKey`/`path.repoKey`; the publish snippets need `deploy` on the publish target; `bastion=<name>` renders on the address of a [Bastion](../manual/bastion/what-a-bastion-is.md) and has no publish snippets; `host` names the endpoint of the addresses where the one asked does not serve the format, as in the guides (Q-EP-64020) |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/guide` | `getRepositoryGuide` | action `read` on `path.projectKey`/`path.repoKey` |
| `GET /api/v1/formats/{format}/guide` | `getFormatGuide` | public |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/cache/invalidate` | `invalidateRepositoryCache` | action `manage` on `path.projectKey`/`path.repoKey` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/cache/entries` | `listCacheEntries` | authenticated; `repositories:read-config`, or `manage` on the repository, decided in the handler |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/cache` | `deleteRepositoryCache` | action `delete` on `path.projectKey`/`path.repoKey`; a disabled remote only (`409 repository_enabled`), `202` with the job `remote-cache-delete` |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream-test` | `testRepositoryUpstream` | `repositories:write-config` or Owner of the project; the saved settings of a remote repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream-signatures` | `getUpstreamSignatures` | `repositories:read-config` or Owner of the project; a remote repository of a format whose remotes store their upstream's signatures (Q-UI-2379) |
| `POST /api/v1/projects/{projectKey}/upstream-tests` | `testUpstream` | `repositories:write-config` or Owner of the project; settings that are not saved; an Owner without `repositories:write-config` gives secrets as values (`secret_value_required`) |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/claims` | `getRepositoryClaims` | action `read` on `path.projectKey`/`path.repoKey` |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/claims` | `putRepositoryClaims` | action `manage` on `path.projectKey`/`path.repoKey`; a global claim also `repositories:write-config`, in the handler · recent sign-in (a reservation decides who may publish) |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/resolution` | `getRepositoryResolution` | action `read` on `path.projectKey`/`path.repoKey` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/mirror` | `getRepositoryMirror` | authenticated; `repositories:read-config`, an Owner of the project, or `manage` on the repository, decided in the handler; `404` where the repository is hidden from the caller, `422 not_applicable` for a local or virtual repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/mirror/failures` | `listRepositoryMirrorFailures` | authenticated; as `getRepositoryMirror`, decided in the handler · the failed packages, the latest first, cursor paging; the upstream's words only to `manage` or `repositories:write-config` (R-REPO-086) |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/mirror/skipped` | `listRepositoryMirrorSkipped` | authenticated; as `getRepositoryMirror`, decided in the handler · the versions the passes left out, by package and version, cursor paging (Q-REPO-69110) |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/mirror/run` | `runRepositoryMirror` | authenticated; `repositories:write-config`, an Owner of the project, or `manage` on the repository, decided in the handler · idempotent; optional body `{"full": false}` (`MirrorRunRequest`); `202` with the `mirror-pass` job; `409 mirror_pass_running` naming it while one is queued or running, `409 mirror_off`, `409 mirror_paused`, `422 not_applicable` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/reindex` | `getRepositoryReindex` | action `manage` on `path.projectKey`/`path.repoKey` · the newest job of the format's reindex kind for the repository or `null`; `triggeredBy` and `replica` only for a holder of `settings:read` or the job's starter, `triggeredBy` as the job's read tells it (Q-API-15270); `422 not_applicable` as the `POST` (Q-NUGET-183) |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/reindex` | `reindexRepository` | action `manage` on `path.projectKey`/`path.repoKey` · idempotent; `202` with the job; `409 reindex_running`; `422 not_applicable` for a remote or a virtual repository whose format keeps it no index (`OwnIndexer`) and for a local one of a format without a reindex (Q-REPO-603, Q-REPO-681, Q-API-575) |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/index` | `getIndexState` | action `read` on `path.projectKey`/`path.repoKey`; `waitFor`; a local or virtual repository of a format that builds an index, and a Debian remote, which lists the suites it holds (R-API-090) |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys` | `listSigningKeys` | action `read` on `path.projectKey`/`path.repoKey` |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys` | `createNextSigningKey` | action `manage` on `path.projectKey`/`path.repoKey` · recent sign-in |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys/promote` | `promoteSigningKey` | action `manage` on `path.projectKey`/`path.repoKey` |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys/{fingerprint}` | `retireSigningKey` | action `manage` on `path.projectKey`/`path.repoKey` |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/signing-keys/{fingerprint}/reinstate` | `reinstateSigningKey` | action `manage` on `path.projectKey`/`path.repoKey` · recent sign-in |

**deb**

| Method and path | Operation | Permission |
|---|---|---|
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/deb/coordinates` | `putDebCoordinates` | authenticated; `deploy` for an added coordinate and `delete` for a removed one, with ownership, decided in the handler |

**terraform** (the signing keys of a local repository and their rotation, [formats/terraform.md](../spec/formats/terraform.md) R-TF-008, R-TF-021)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys` | `listTerraformSigningKeys` | action `read` on `path.projectKey`/`path.repoKey` |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys` | `createTerraformSigningKey` | action `manage` on `path.projectKey`/`path.repoKey` · recent sign-in |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys/resign` | `resignTerraformSigningKey` | action `manage` on `path.projectKey`/`path.repoKey` |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys/promote` | `promoteTerraformSigningKey` | action `manage` on `path.projectKey`/`path.repoKey` |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/terraform/signing-keys/{fingerprint}` | `retireTerraformSigningKey` | action `manage` on `path.projectKey`/`path.repoKey` |

**ollama** (the own key of a remote repository, [formats/ollama.md](../spec/formats/ollama.md) R-OLL-011)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/ollama/remote-key` | `getOllamaRemoteKey` | action `read` on `path.projectKey`/`path.repoKey` |

**ansible**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/imports` | `listAnsibleImportTasks` | action `read` on `path.projectKey`/`path.repoKey`; list the import tasks of an Ansible Galaxy repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/tombstones` | `listAnsibleTombstones` | action `manage` on `path.projectKey`/`path.repoKey`; list the tombstones of an Ansible Galaxy repository |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/tombstones/{collection}/{version}` | `clearAnsibleTombstone` | action `manage` on `path.projectKey`/`path.repoKey`; clear the tombstone of a deleted version |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/imports/{taskId}` | `getAnsibleImportTask` | action `read` on `path.projectKey`/`path.repoKey`; read one import task of an Ansible Galaxy repository |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/collections/{collection}/versions/{version}/signatures` | `addAnsibleVersionSignature` | action `deploy` on `path.projectKey`/`path.repoKey`; add a detached signature to a version of a local Ansible Galaxy repository |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/collections/{collection}/versions/{version}/signatures/{fingerprint}` | `removeAnsibleVersionSignature` | action `delete` on `path.projectKey`/`path.repoKey`; remove a signature of a version of a local Ansible Galaxy repository |

**npm** (the build tool's lookup of one version, [formats/npm.md](../spec/formats/npm.md) R-NPM-039)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/npm/packages/{packageName}/versions/{version}` | `getNpmVersion` | action `read` on `path.projectKey`/`path.repoKey`; the package's, decided per member through a virtual repository |

**generic** (the latest version of a module in a repository whose module layout names a layout, [formats/generic.md](../spec/formats/generic.md) R-GENERIC-012)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/generic/latest-version` | `getGenericLatestVersion` | action `read` on `path.projectKey`/`path.repoKey`; a version folder counts only while the caller may read a file in it |

**upstream** (the well-known repositories of the built-in project `upstream`, R-API-083; a caller without the read capability gets 403 on the list and on an item, Q-API-362)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/settings/registry-presets` | `getRegistryPresets` | `repositories:read-config`; read the installation's registry presets |
| `PUT /api/v1/settings/registry-presets` | `setRegistryPresets` | `repositories:write-config`; replace the installation's registry presets |
| `GET /api/v1/upstream-repositories` | `listUpstreamRepositories` | `repositories:read-config` |
| `GET /api/v1/upstream-repositories/{key}` | `getUpstreamRepository` | `repositories:read-config` |
| `PUT /api/v1/upstream-repositories/{key}/state` | `setUpstreamRepositoryState` | `repositories:write-config` |
| `POST /api/v1/upstream-repositories/switch-on-all` | `switchOnAllUpstreamRepositories` | `repositories:write-config` · idempotent |
| `PUT /api/v1/upstream-repositories/{key}/visibility` | `setUpstreamRepositoryVisibility` | `repositories:write-config`; a raised level asks for a recent sign-in inside the write |
| `PUT /api/v1/upstream-repositories/{key}/clients` | `setUpstreamRepositoryClients` | `repositories:write-config`; switch ClamAV definition updates on or off |
| `POST /api/v1/upstream-repositories/set-visibility` | `setAllUpstreamRepositoriesVisibility` | `repositories:write-config` · idempotent |
| `PUT /api/v1/upstream-repositories/{key}/address` | `setUpstreamRepositoryAddress` | `repositories:write-config` · recent sign-in · `If-Match` |
| `DELETE /api/v1/upstream-repositories/{key}/address` | `resetUpstreamRepositoryAddress` | `repositories:write-config` · recent sign-in · `If-Match` |
| `PUT /api/v1/upstream-repositories/{key}/account` | `setUpstreamRepositoryAccount` | `repositories:write-config` · recent sign-in · `If-Match` |
| `DELETE /api/v1/upstream-repositories/{key}/account` | `removeUpstreamRepositoryAccount` | `repositories:write-config` · recent sign-in · `If-Match` |
| `GET /api/v1/formats/{format}/upstream-repositories` | `listFormatUpstreamRepositories` | `repositories:write-config` or an Owner of any project; the preset repositories of the format that are not retired, with their state and level only (Q-API-364) |

**remote-curation**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-rules` | `listDeliveryRules` | authenticated; list the delivery rules of a remote repository |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-rules` | `putDeliveryRule` | authenticated; create or replace the delivery rule of a subject |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-rules/check` | `checkDeliveryRules` | authenticated; ask which delivery rule decides a package or a version |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-rules/switch` | `switchDeliveryRule` | authenticated; turn the switch of a package or a version |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-rules/summary` | `getDeliveryRulesSummary` | authenticated; what a change of the delivery mode affects |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-rules/allow-stored` | `allowStoredPackages` | authenticated; allow every stored package the mode decides |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-rules/{ruleId}` | `deleteDeliveryRule` | authenticated; remove a delivery rule |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-requests` | `listDeliveryRequests` | authenticated; list the requests for an allow of a remote repository |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-requests` | `askDeliveryRequest` | authenticated; ask for an allow of a package or a version |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-requests/{requestId}/allow` | `allowDeliveryRequest` | authenticated; allow a request |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-requests/{requestId}/decline` | `declineDeliveryRequest` | authenticated; decline a request with a reason |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/delivery-requests/{requestId}/withdraw` | `withdrawDeliveryRequest` | authenticated; withdraw from a request |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/examinations/discard` | `discardExaminations` | authenticated; discard what a remote stores and does not deliver |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/downloads/preview` | `previewRemoteDownload` | authenticated; preview a download ahead of a client |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/downloads` | `listRemoteDownloads` | authenticated; list the download queue of a remote repository |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/downloads` | `startRemoteDownload` | authenticated; start a download ahead of a client |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/downloads/retry` | `retryRemoteDownloads` | authenticated; retry every failed download that matches |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/downloads/{downloadId}` | `getRemoteDownload` | authenticated; read one row of the download queue |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/downloads/{downloadId}/retry` | `retryRemoteDownload` | authenticated; retry a failed or cancelled download |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/downloads/{downloadId}/cancel` | `cancelRemoteDownload` | authenticated; cancel a download |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/download-bulks` | `listRemoteDownloadBulks` | authenticated; list the bulk downloads of a remote repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/download-bulks/{bulkId}` | `getRemoteDownloadBulk` | authenticated; read a bulk download |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/download-bulks/{bulkId}/cancel` | `cancelRemoteDownloadBulk` | authenticated; cancel a bulk download |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/download-syncs` | `listRemoteDownloadSyncs` | authenticated; list the downloads a remote repository keeps in sync |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/download-syncs` | `createRemoteDownloadSync` | authenticated; keep a package or a sub-section of a remote repository in sync |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/download-syncs/{syncId}` | `updateRemoteDownloadSync` | authenticated; change the bounds of a sync |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/download-syncs/{syncId}` | `deleteRemoteDownloadSync` | authenticated; stop keeping a package or a sub-section in sync |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/download-syncs/{syncId}/run` | `runRemoteDownloadSync` | authenticated; run a sync now |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/download-syncs/{syncId}/pause` | `pauseRemoteDownloadSync` | authenticated; pause a sync |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/download-syncs/{syncId}/resume` | `resumeRemoteDownloadSync` | authenticated; resume a sync |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream` | `getUpstreamCatalogue` | authenticated; the upstream catalogue's capabilities of a remote repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream/search` | `searchUpstreamCatalogue` | authenticated; search the upstream of a remote repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream/levels` | `listUpstreamLevel` | authenticated; list a level of the upstream of a remote repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream/package` | `getUpstreamPackage` | authenticated; look a package of the upstream up by its exact name |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream/readme` | `getUpstreamReadme` | authenticated; the README of a package of the upstream, read through |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/upstream/vulnerabilities` | `evaluateUpstreamVulnerabilities` | authenticated; the vulnerability verdicts of versions the repository has not stored |

**cleanup** (the cleanup rules, [storage.md](../spec/storage.md) R-STOR-037 to R-STOR-042; a repository's rule needs `manage` on the repository to read and `manage` and `delete` to write, run and execute, which the role `admin` holds)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules` | `listRepositoryCleanupRules` | authenticated; the repository's rules and the instance-wide ones that reach it |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules` | `createRepositoryCleanupRule` | authenticated · idempotent; create a rule of the repository |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/preview` | `previewRepositoryCleanupRule` | authenticated; what create needs, nothing stored |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/{ruleKey}` | `getRepositoryCleanupRule` | authenticated; read a rule with its ETag |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/{ruleKey}` | `replaceRepositoryCleanupRule` | authenticated · `If-Match`; replace a rule |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/{ruleKey}` | `deleteRepositoryCleanupRule` | authenticated; delete a rule with its marks and exceptions |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/{ruleKey}/runs` | `listRepositoryCleanupRuleRuns` | authenticated; the rule's runs |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/{ruleKey}/runs` | `runRepositoryCleanupRule` | authenticated; run the rule, or preview it with `dryRun` |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/{ruleKey}/execute` | `executeRepositoryCleanupRule` | authenticated; delete the versions the rule scheduled for deletion |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/{ruleKey}/marks` | `listRepositoryCleanupRuleMarks` | authenticated; the versions the rule scheduled for deletion |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/{ruleKey}/exceptions` | `listRepositoryCleanupRuleExceptions` | authenticated; the versions kept against the rule |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/cleanup-rules/{ruleKey}/exceptions/{exceptionId}` | `deleteRepositoryCleanupRuleException` | authenticated; remove a kept version's exception |
| `GET /api/v1/cleanup-rules` | `listCleanupRules` | role `admin` |
| `POST /api/v1/cleanup-rules` | `createCleanupRule` | role `admin` · idempotent |
| `POST /api/v1/cleanup-rules/preview` | `previewCleanupRule` | role `admin` |
| `POST /api/v1/cleanup-rules/disable-all` | `disableAllCleanupRules` | role `admin` |
| `GET /api/v1/cleanup-rules/{ruleKey}` | `getCleanupRule` | role `admin` |
| `PUT /api/v1/cleanup-rules/{ruleKey}` | `replaceCleanupRule` | role `admin` · `If-Match` |
| `DELETE /api/v1/cleanup-rules/{ruleKey}` | `deleteCleanupRule` | role `admin` |
| `GET /api/v1/cleanup-rules/{ruleKey}/runs` | `listCleanupRuleRuns` | role `admin` |
| `POST /api/v1/cleanup-rules/{ruleKey}/runs` | `runCleanupRule` | role `admin` |
| `POST /api/v1/cleanup-rules/{ruleKey}/execute` | `executeCleanupRule` | role `admin` |
| `GET /api/v1/cleanup-rules/{ruleKey}/marks` | `listCleanupRuleMarks` | role `admin` |
| `GET /api/v1/cleanup-rules/{ruleKey}/exceptions` | `listCleanupRuleExceptions` | role `admin` |
| `DELETE /api/v1/cleanup-rules/{ruleKey}/exceptions/{exceptionId}` | `deleteCleanupRuleException` | role `admin` |
| `GET /api/v1/cleanup-runs` | `listCleanupRuns` | role `admin` |
| `GET /api/v1/cleanup-runs/{runId}` | `getCleanupRun` | authenticated; `manage` on the run's repository or the role `admin` |
| `GET /api/v1/cleanup-runs/{runId}/items` | `listCleanupRunItems` | authenticated; as the run |
| `GET /api/v1/cleanup-runs/{runId}/report` | `getCleanupRunReport` | authenticated; as the run |
| `POST /api/v1/cleanup-runs/{runId}/stop` | `stopCleanupRun` | authenticated; `manage` and `delete` on the run's repository or the role `admin` |
| `POST /api/v1/cleanup-marks/{markId}/keep` | `keepCleanupMark` | authenticated; `delete` on the marked version |

**items**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/items` | `getItem` | action `read` on `path.projectKey`/`path.repoKey` |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/items` | `deleteItem` | action `delete` on `path.projectKey`/`path.repoKey` |
| `POST /api/v1/content/copy` | `copyContent` | authenticated; the files service decides `read` on each source item and `deploy` on each target path (R-STOR-019) |
| `POST /api/v1/content/move` | `moveContent` | authenticated; as copy, with `delete` on each source item |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/links` | `listFileLinks` | action `deploy` on `path.projectKey`/`path.repoKey`; each link decided on its file's path (R-API-088) |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/links` | `createFileLink` | action `deploy` on `path.projectKey`/`path.repoKey`; `security-settings:write` too while `public` is restricted; a session only · recent sign-in |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/links/{linkId}` | `getFileLink` | action `deploy` on `path.projectKey`/`path.repoKey`, then on the link's file |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/links/{linkId}/reveal` | `revealFileLink` | action `deploy` on `path.projectKey`/`path.repoKey`, then on the link's file; its creator in a session only · recent sign-in |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/links/{linkId}` | `revokeFileLink` | action `deploy` on `path.projectKey`/`path.repoKey`, then on the link's file |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/children` | `listChildren` | action `read` on `path.projectKey`/`path.repoKey` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/stats` | `getItemStats` | action `read` on `path.projectKey`/`path.repoKey` |

**properties**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/properties` | `getItemProperties` | action `read` on `path.projectKey`/`path.repoKey`; through a virtual repository the serving member's item ([R-STOR-020](../spec/storage.md#r-stor-020--item-properties)) |
| `PATCH /api/v1/projects/{projectKey}/repositories/{repoKey}/properties` | `patchItemProperties` | action `read` on `path.projectKey`/`path.repoKey`; the files service decides `annotate` on the path and, with `recursive`, on every item below it (a virtual repository answers `422 not_applicable`) |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/properties` | `deleteItemProperties` | action `read` on `path.projectKey`/`path.repoKey`; `annotate` as the merge patch |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/properties/reach` | `getItemPropertiesReach` | action `read` on `path.projectKey`/`path.repoKey`; `annotate` on the path and every item below it, as the merge patch with `recursive` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/property-sets` | `listRepositoryPropertySets` | action `read` on `path.projectKey`/`path.repoKey` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/property-sets/available` | `listAvailableRepositoryPropertySets` | action `manage` on `path.projectKey`/`path.repoKey` |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/property-sets` | `setRepositoryPropertySets` | action `manage` on `path.projectKey`/`path.repoKey` |
| `GET /api/v1/property-sets` | `listPropertySets` | `repositories:read-config` |
| `POST /api/v1/property-sets` | `createPropertySet` | `repositories:write-config` · idempotent |
| `GET /api/v1/property-sets/{name}` | `getPropertySet` | `repositories:read-config` |
| `PUT /api/v1/property-sets/{name}` | `replacePropertySet` | `repositories:write-config` |
| `DELETE /api/v1/property-sets/{name}` | `deletePropertySet` | `repositories:write-config`; `409 property_set_in_use` while assigned |

**files**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /files/{projectKey}/{repoKey}/{path}` | `downloadFile` | action `read` on `path.projectKey`/`path.repoKey` |
| `PUT /files/{projectKey}/{repoKey}/{path}` | `deployFile` | action `deploy` on `path.projectKey`/`path.repoKey` |
| `DELETE /files/{projectKey}/{repoKey}/{path}` | `deleteFile` | action `delete` on `path.projectKey`/`path.repoKey` |
| `HEAD /files/{projectKey}/{repoKey}/{path}` | `headFile` | action `read` on `path.projectKey`/`path.repoKey` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/content/{path}` | `downloadContent` | action `read` on `path.projectKey`/`path.repoKey` |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/content/{path}` | `deployContent` | action `deploy` on `path.projectKey`/`path.repoKey` |
| `HEAD /api/v1/projects/{projectKey}/repositories/{repoKey}/content/{path}` | `headContent` | action `read` on `path.projectKey`/`path.repoKey` |

**trash-can** (R-STOR-022, R-STOR-023)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/trash-can/operations` | `listTrashOperations` | authenticated; each deletion listed where the caller holds `deploy` or `manage` on the path it named (Q-STOR-768) |
| `GET /api/v1/trash-can/items` | `listTrashItems` | authenticated; each entry listed where the caller holds `deploy` or `manage` on its path |
| `DELETE /api/v1/trash-can/items` | `deleteTrashItems` | authenticated; `delete` or `manage` on every entry's path, else 403 and nothing removed |
| `POST /api/v1/trash-can/restorations` | `restoreTrash` | authenticated; `deploy` and `delete` on every entry's path, else 403 and nothing restored |
| `POST /api/v1/trash-can/purge` | `purgeTrash` | role `admin` · recent sign-in |
| `GET /api/v1/trash-can/settings` | `getTrashSettings` | authenticated; the installation's two trash settings, the same for every caller (Q-API-539) |

**endpoints**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/endpoints` | `listEndpoints` | `endpoints:read` |
| `GET /api/v1/endpoints/{endpoint}` | `getEndpoint` | `endpoints:read` |
| `GET /api/v1/endpoints/{endpoint}/exposure-rules` | `listExposureRules` | `endpoints:read` |
| `POST /api/v1/endpoints/{endpoint}/exposure-rules` | `createExposureRule` | `endpoints:write` · recent sign-in |
| `GET /api/v1/endpoints/{endpoint}/exposure-rules/{name}` | `getExposureRule` | `endpoints:read` |
| `PUT /api/v1/endpoints/{endpoint}/exposure-rules/{name}` | `replaceExposureRule` | `endpoints:write` · recent sign-in |
| `DELETE /api/v1/endpoints/{endpoint}/exposure-rules/{name}` | `deleteExposureRule` | `endpoints:write` · recent sign-in |
| `PATCH /api/v1/endpoints/{endpoint}/exposure-rules/{name}` | `patchExposureRule` | `endpoints:write` · recent sign-in |
| `POST /api/v1/endpoints/{endpoint}/check-exposure` | `checkExposure` | `endpoints:read` |

**packages**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/packages` | `listPackages` | public; lists and counts only the versions the caller may read |
| `GET /api/v1/packages/namespace` | `getPackageNamespace` | public; who may publish into a namespace |
| `GET /api/v1/packages/lookup` | `lookupPackage` | public; as above |
| `GET /api/v1/packages/{packageId}` | `getPackage` | public; as above |
| `GET /api/v1/packages/{packageId}/versions/{version}/dependents` | `listPackageVersionDependents` | public; list the packages that depend on a package, each marked whether its range holds the version |
| `GET /api/v1/packages/{packageId}/versions/{version}/images` | `listPackageVersionImages` | public; list the images a Helm chart names, each with the version held here that the caller may read, its malware state and its grade |
| `GET /api/v1/packages/{packageId}/versions/{version}/layers/{layerDigest}/files` | `listPackageVersionLayerFiles` | public; list the files in an uncompressed tar layer of an image or a model, for whoever may download the layer |
| `GET /api/v1/packages/{packageId}/versions` | `listPackageVersions` | public; as above |
| `GET /api/v1/packages/{packageId}/versions/{version}` | `getPackageVersion` | public; as above |
| `GET /api/v1/packages/{packageId}/versions/{version}/readme` | `getPackageVersionReadme` | public; as above |
| `GET /api/v1/packages/{packageId}/versions/{version}/icon` | `getPackageVersionIcon` | public; as above; a PNG or a JPEG by its bytes, `private, no-cache` (R-NUGET-038) |
| `GET /api/v1/packages/{packageId}/versions/{version}/license` | `getPackageVersionLicense` | public; as above; UTF-8 text, never markup (R-NUGET-038) |
| `GET /api/v1/packages/{packageId}/versions/{version}/contents` | `getPackageVersionContents` | public; read what Quader read from a version's package file |
| `GET /api/v1/packages/{packageId}/versions/{version}/scripts` | `getPackageVersionScripts` | public; read the scripts a package file of a version carries (R-UI-221) |
| `GET /api/v1/packages/{packageId}/versions/{version}/docs` | `getPackageVersionDocs` | public; read the documentation tree of a version |
| `GET /api/v1/packages/{packageId}/versions/{version}/docs/entries/{type}/{name}` | `getPackageVersionDocEntry` | public; read the documentation page of one module, plugin or role |
| `GET /api/v1/packages/{packageId}/versions/{version}/docs/files/{file}` | `getPackageVersionDocFile` | public; read the README, a Markdown file or the changelog of the documentation of a version |
| `GET /api/v1/packages/{packageId}/versions/{version}/provider-docs` | `getTerraformProviderDocs` | public; read the index of the documentation of a Terraform provider version |
| `GET /api/v1/packages/{packageId}/versions/{version}/module-views/{kind}/{name}` | `getTerraformModuleView` | public; read a submodule or an example of a Terraform module version with its README |
| `GET /api/v1/packages/{packageId}/versions/{version}/provider-docs/{kind}/{slug}` | `getTerraformProviderDocPage` | public; read one page of the documentation of a Terraform provider version |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/badges/{badge}` | `getStatusBadge` | public; credentials ignored (`x-quader-credentials: ignored`): a public package's status badge, every refusal the same **not found** picture, loadable by any site (R-API-087) |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/versions/{version}/copy` | `copyPackageVersion` | authenticated; copy a version with its closure to another repository (R-STOR-119) |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/deprecation` | `setPackageDeprecation` | authenticated; deprecate a version or a package |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/deprecation` | `clearPackageDeprecation` | authenticated; undo the deprecation of a version or a package |
| `PUT /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/yank` | `setPackageYank` | authenticated; yank a version |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/yank` | `clearPackageYank` | authenticated; undo the yank of a version |

**ownership**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/owners` | `getPackageOwners` | action `read` on `path.projectKey`/`path.repoKey`; `read` on the package in the handler |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/owners` | `addPackageOwner` | authenticated; an owner (through a token that does not inherit, only where its scope lists `manage` on the name), `manage` or `content:bypass` in the handler · recent sign-in |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/packages/{packageName}/owners/{owner}` | `removePackageOwner` | authenticated; as adding, `release=true` needs `manage` · recent sign-in |
| `GET /api/v1/package-owners` | `listOwnedPackages` | authenticated; `policies:read`, or the caller's own identity or group |

**bastions**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/bastions` | `listBastions` | `endpoints:read` |
| `POST /api/v1/bastions` | `createBastion` | `endpoints:write` |
| `GET /api/v1/bastions/presets` | `listBastionPresets` | `limits:read` |
| `GET /api/v1/bastions/{name}` | `getBastion` | authenticated; `endpoints:read` (every member) or `limits:read` (`id`, `name`, `limits`, `status`), decided in the handler |
| `DELETE /api/v1/bastions/{name}` | `deleteBastion` | `endpoints:write` |
| `PATCH /api/v1/bastions/{name}` | `updateBastion` | authenticated; `limits:write` for the member `limits`, `endpoints:write` for every other member, decided in the handler (a patch of both needs both) · `If-Match`; a change of `limits.mode` needs a recent sign-in |
| `POST /api/v1/bastions/{name}/tokens` | `createBastionToken` | `endpoints:write` · recent sign-in · idempotent · the secret once |
| `DELETE /api/v1/bastions/{name}/tokens/{id}` | `revokeBastionToken` | authenticated; `endpoints:write` or `tokens:revoke`, decided in the handler |
| `POST /api/v1/bastions/{name}/signs/{rule}/acknowledge` | `acknowledgeBastionSign` | `endpoints:write`; the `firstAt` that was read; `409 sign_reopened` for a later opening |
| `GET /api/v1/bastions/{name}/projects` | `listBastionProjects` | `endpoints:read` |
| `PUT /api/v1/bastions/{name}/projects/{projectKey}` | `allowBastionProject` | `endpoints:write` · recent sign-in |
| `DELETE /api/v1/bastions/{name}/projects/{projectKey}` | `removeBastionProject` | `endpoints:write` |

**bastion**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/bastion/handshake` | `bastionHandshake` | a recognized Bastion (the Bastion interface) |
| `POST /api/v1/bastion/check` | `bastionCheck` | a recognized Bastion (the Bastion interface) |
| `GET /api/v1/bastion/feed` | `bastionFeed` | a recognized Bastion (the Bastion interface) |
| `POST /api/v1/bastion/downloads` | `bastionDownloads` | a recognized Bastion (the Bastion interface) |
| `GET /api/v1/bastion/catalogue` | `bastionCatalogue` | a recognized Bastion (the Bastion interface) |
| `POST /api/v1/bastion/catalogue/documents` | `bastionCatalogueDocuments` | a recognized Bastion (the Bastion interface) |
| `GET /api/v1/bastion/catalogue/public` | `bastionCataloguePublic` | a recognized Bastion (the Bastion interface) |

**vulnerabilities**

The operations of the vulnerability scanning ([docs/developer/vulnerabilities.md](vulnerabilities.md#api), [who reads and who triages](../security/vulnerability-scanning.md#who-reads-and-who-triages-findings)). "Readable" means the findings of the repositories the caller holds `read` on, narrowed by the package patterns of the grant, in SQL; a cursor grants nothing.

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/vulnerabilities/database` | `getVulnerabilityDatabase` | public; today's database of the image scanning (scanner, digest, build time, sync time, stale), `503` while the image scanning is off ([R-VULN-052](../spec/vulnerability-scanning.md)) |
| `GET /api/v1/vulnerabilities/image-scans` | `getVulnerabilityImageScans` | `settings:read`; what the image scanning does now: waiting, scanning, scanned and failed manifests, why by code, the oldest waiting and the last failure, whose repository and image only a holder of `content:metadata-read` reads, and of which an image that waits for a decision gives a caller who does not decide the code, the attempts and the time alone ([R-VULN-053](../spec/vulnerability-scanning.md)) |
| `GET /api/v1/vulnerabilities/findings` | `listVulnerabilityFindings` | authenticated; the readable findings; without a `status` filter the resolved ones are left out |
| `GET /api/v1/vulnerabilities/findings/export` | `exportVulnerabilityFindings` | authenticated; the list's filters as CSV; above `vulnerabilities.export.max_rows` `422 export_too_large` |
| `POST /api/v1/vulnerabilities/findings/set-status` | `setVulnerabilityFindingsStatus` | `vulnerabilities:triage` and `read` on each finding · idempotent; up to 500 ids in one transaction, one result per id |
| `GET /api/v1/vulnerabilities/findings/{id}` | `getVulnerabilityFinding` | authenticated; `404` for a finding the caller cannot read; who triaged and the comment are `null` for a caller who is not internal (`internalCaller`, Q-VULN-15330) |
| `PATCH /api/v1/vulnerabilities/findings/{id}` | `updateVulnerabilityFinding` | `vulnerabilities:triage` and `read` on the finding · `If-Match`; a JSON merge patch with `status`, `dismissalReason`, `comment` |
| `GET /api/v1/vulnerabilities/advisories/{ecosystem}/{id}` | `getVulnerabilityAdvisory` | public, decided as the package reads; its findings are the readable ones, an anonymous caller's the open ones; an advisory the caller reads none of is its `404`, unless the caller reads every repository |
| `GET /api/v1/vulnerabilities/summary` | `getVulnerabilitySummary` | authenticated; counted over the readable findings |
| `GET /api/v1/vulnerabilities/trend` | `getVulnerabilityTrend` | authenticated; as above, at most 400 days |
| `GET /api/v1/vulnerabilities/sources` | `listVulnerabilitySources` | `settings:read` |
| `GET /api/v1/vulnerabilities/claimed-name-matches` | `listClaimedNameMatches` | `repositories:read-config` |
| `GET /api/v1/packages/{packageId}/versions/{version}/vulnerabilities` | `getPackageVersionVulnerabilities` | public, decided as the package reads; per readable repository that holds the version: evaluation, block and findings (at most 1,000 each); an anonymous caller's are the open ones, with the public state of the check |
| `GET /api/v1/packages/{packageId}/vulnerabilities` | `getPackageVulnerabilities` | public, decided as the package reads; the grade of every readable version |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/vulnerabilities/rescan` | `rescanRepositoryVulnerabilities` | action `manage` on `path.projectKey`/`path.repoKey` · idempotent; `202` with the `vuln-rescan` job, `409` while one is queued or running |

**malware**

The operations of the malware scanning ([docs/developer/malware.md](malware.md#the-api), [the gate and the release](../security/malware-scanning.md#the-gate-and-why-a-refusal-is-visible)).

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/malware/switch` | `getMalwareSwitch` | authenticated; `enabled` and `onlyChecked` only |
| `GET /api/v1/malware/signatures` | `getMalwareSignatures` | public, an anonymous caller where the endpoint admits one; today's set, the unit, the engine the ready scanners state, the bounds (R-MAL-040) |
| `GET /api/v1/malware/settings` | `getMalwareSettings` | `settings:read` |
| `PATCH /api/v1/malware/settings` | `updateMalwareSettings` | `settings:write` · recent sign-in · `If-Match`; a JSON merge patch with `onlyChecked`, journaled when it turns on |
| `GET /api/v1/malware/controller` | `getMalwareController` | `settings:read`; read what the scan controller sees |
| `GET /api/v1/malware/coverage` | `getMalwareCoverage` | `content:metadata-read`; read how current the malware checks are |
| `GET /api/v1/malware/finds` | `listMalwareFinds` | authenticated; the items the caller may read, every item for a holder of `content:metadata-read` |
| `GET /api/v1/malware/blobs/{sha256}` | `getMalwareBlob` | public; `read` on a repository that holds the blob, `404` otherwise |
| `POST /api/v1/malware/releases` | `createMalwareRelease` | `vulnerabilities:triage` and `content:metadata-read`; `409 nothing_to_release`, `409 already_released` |
| `DELETE /api/v1/malware/releases/{sha256}` | `deleteMalwareRelease` | `vulnerabilities:triage` and `content:metadata-read`; journaled |
| `POST /api/v1/malware/rescan` | `rescanMalware` | `settings:write` · idempotent; `202` with the `malware-scan` job and the rows marked |

**download-links**

The operations of the delivery by signed links of the object store ([docs/developer/download-links.md](download-links.md),
[the security of a link](../security/download-links.md), [the manual](../manual/administer/download-links.md)).

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/download-links/settings` | `getDownloadLinkSettings` | `settings:read`; the switch, `minSize`, `linkLifeSeconds`, each connection with `usable` and `reasons` (`encrypted`, `not_https`, `quader_host`, `link_check_failed`) of the answering replica, its saved `publicAddress` or `null`, and the `routes` whose clients check a digest |
| `PATCH /api/v1/download-links/settings` | `updateDownloadLinkSettings` | `settings:write` · recent sign-in · `If-Match`; a JSON merge patch of `enabled`, `minSize`, `linkLifeSeconds` and `publicAddresses` (`null` returns a connection to its endpoint); `422 invalid_value` at the pointer; journaled when it switches off |
| `POST /api/v1/download-links/test` | `testDownloadLink` | `settings:write`; `{"connection", "publicAddress"}`, a link to a probe valid for 60 s with its `curl` command; `422` for an address a save refuses, `409 connection_unavailable` for a failing connection |
| `GET /api/v1/download-links/switch` | `getDownloadLinkSwitch` | authenticated; `enabled` and the `formats` it reaches only |

**signatures**

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/packages/{packageId}/versions/{version}/signatures` | `getPackageVersionSignatures` | public; the signatures of one version, per repository |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures` | `getFileSignatures` | action `read` on `path.projectKey`/`path.repoKey`; the signatures of one stored file |
| `GET /api/v1/signatures/objects/{sha256}` | `getSignatureObject` | public; download the original of a signature |
| `GET /api/v1/signatures/settings` | `getSignatureSettings` | `settings:read`; read the switch for project trust anchors and the state of the signatures |
| `PATCH /api/v1/signatures/settings` | `updateSignatureSettings` | `security-settings:write`; allow or forbid project trust anchors · recent sign-in |
| `GET /api/v1/signatures/anchors` | `listSignatureAnchors` | `settings:read`; list the trust anchors |
| `POST /api/v1/signatures/anchors` | `createSignatureAnchor` | `security-settings:write` · recent sign-in; add a trust anchor of the installation |
| `GET /api/v1/signatures/anchors/{id}` | `getSignatureAnchor` | `settings:read`; read one trust anchor |
| `DELETE /api/v1/signatures/anchors/{id}` | `deleteSignatureAnchor` | `security-settings:write`; remove a trust anchor |
| `PATCH /api/v1/signatures/anchors/{id}` | `updateSignatureAnchor` | `security-settings:write` · recent sign-in; change or switch a trust anchor |
| `GET /api/v1/projects/{projectKey}/signatures/anchors` | `listProjectSignatureAnchors` | `settings:read` or a member of the project; list the trust anchors of a project |
| `POST /api/v1/projects/{projectKey}/signatures/anchors` | `createProjectSignatureAnchor` | `security-settings:write` or Owner of the project · recent sign-in; add a trust anchor of a project |
| `DELETE /api/v1/projects/{projectKey}/signatures/anchors/{id}` | `deleteProjectSignatureAnchor` | `security-settings:write` or Owner of the project; remove a trust anchor of a project |
| `PATCH /api/v1/projects/{projectKey}/signatures/anchors/{id}` | `updateProjectSignatureAnchor` | `security-settings:write` or Owner of the project · recent sign-in; change or switch a trust anchor of a project |
| `GET /api/v1/signatures/blocks` | `listSignatureBlocks` | `settings:read`; list the blocked signers |
| `POST /api/v1/signatures/blocks` | `createSignatureBlock` | `security-settings:write`; block a signer |
| `DELETE /api/v1/signatures/blocks/{id}` | `deleteSignatureBlock` | `security-settings:write` · recent sign-in; lift a block |
| `GET /api/v1/signatures/findings` | `listSignatureFindings` | authenticated; list invalid signatures and the signatures of blocked signers |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/preview` | `previewRepositorySignatureGate` | `repositories:read-config` or Owner of the project; what the repository's signature gate would refuse |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/releases` | `listSignatureReleases` | authenticated; the releases of the repository's signature gate |
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/releases` | `createSignatureRelease` | `vulnerabilities:triage`; release an artifact the repository's signature gate does not pass |
| `DELETE /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/releases/{sha256}` | `deleteSignatureRelease` | `vulnerabilities:triage`; withdraw a release of the repository's signature gate |
| `GET /api/v1/signatures/releases` | `listAllSignatureReleases` | authenticated; list the releases of every repository's signature gate |
| `GET /api/v1/signatures/refusals` | `listSignatureRefusals` | authenticated; list the downloads the repositories' signature gates refused |
| `POST /api/v1/signatures/impact` | `countSignatureImpact` | `security-settings:write` or an Owner of any project; count what a change of anchors, blocks or the switch makes the signature gates refuse |
| `GET /api/v1/signing/identity` | `getSigningIdentity` | `settings:read`; read Quader's signing identity |
| `DELETE /api/v1/signing/identity` | `removeSigningIdentity` | `security-settings:write`; remove the current uploaded signing identity · recent sign-in |
| `POST /api/v1/signing/identity/key` | `createSigningKey` | `security-settings:write`; create a signing key and its certificate request · recent sign-in |
| `PUT /api/v1/signing/identity/certificate` | `uploadSigningCertificate` | `security-settings:write`; upload the certificate the CA issued for the pending key · recent sign-in |
| `POST /api/v1/signing/identity/import` | `importSigningIdentity` | `security-settings:write`; import a signing key and its certificate · recent sign-in |
| `DELETE /api/v1/signing/identity/pending` | `discardSigningKey` | `security-settings:write`; discard the pending signing key · recent sign-in |
| `POST /api/v1/signing/identities/{id}/retire` | `retireSigningIdentity` | `security-settings:write`; retire a previous signing identity · recent sign-in |
| `GET /api/v1/signing/trusted-root.json` | `getSigningTrustedRoot` | public; the trusted root of Quader's signatures |
| `GET /api/v1/signing/chain.pem` | `getSigningChain` | public; the certificate chain of the current signing identity |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/attestation` | `getAttestation` | action `read` on `path.projectKey`/`path.repoKey`; quader's receipt attestation of one stored file |

**search** (R-API-028, R-API-060 to R-API-064)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/search/suggestions` | `getSearchSuggestions` | public; the best matches of `q` per `kind` among what the caller may read, decided as the lists decide; `kind` `user`, `group` and `service_account` need `identities:read` ([security](../security/search.md)) |
| `GET /api/v1/search/documentation` | `searchDocumentation` | public; find modules, plugins and roles across collections |
| `GET /api/v1/search/items` | `searchItems` | public; files of every format by name, checksum or path glob, each row decided as the Files listing decides it ([security](../security/search.md)) |

**agent** (the assistant of the UI, [agent.md](../spec/agent.md) R-AGENT-001, R-AGENT-002, R-AGENT-009)

| Method and path | Operation | Permission |
|---|---|---|
| `GET /api/v1/settings/agent` | `getAgentSettings` | `settings:read`; the model endpoint, the model, the key as `{"set": true}` or its reference (never the value), the docs address, the daily limits, the retention of the usage, who may use the assistant (the switch of the signed-in users, the allow and deny lists of users and groups, the switch of the anonymous visitors) and the anonymous visitors' limits; `ETag` |
| `PATCH /api/v1/settings/agent` | `updateAgentSettings` | `settings:write` · recent sign-in · `If-Match`; a JSON merge patch; `400 agent_endpoint_insecure` for an endpoint that is neither https nor http on loopback; `409 managed_by_config` for the docs address the configuration declares; `409 agent_anonymous_unavailable` for the anonymous switch while the default endpoint admits no anonymous request; a list's entry is a ref `user:<name>` or `group:<name>`; audited as `settings.agent.changed` with the changed fields; never on a CI token |
| `POST /api/v1/settings/agent/test` | `testAgentEndpoint` | `settings:write`; tests the typed endpoint and model with the typed or the stored key in the stages of R-UI-288, streamed as `text/event-stream` (`x-quader-duration: stream`), nothing stored; allowed in maintenance mode; never on a CI token |
| `GET /api/v1/agent` | `getAgentStatus` | public; whether the assistant is on (`available`) and whether the caller may use it (`allowed`) |
| `POST /api/v1/agent/turns` | `createAgentTurn` | public; a UI session or a caller without a credential, never a token (`403 session_required`); `403 agent_not_allowed` for a caller the setting keeps out; one turn as `text/event-stream`; `409 agent_off`, `429 agent_limit_reached` with `Retry-After`, `409 agent_turn_running` while the user's previous turn, or as many anonymous turns as the setting allows, run on any replica; read tools run with the caller's rights |
| `GET /api/v1/agent/usage` | `listAgentUsage` | `usage:read`; each user's turns, prompt and completion tokens, tool calls and last use of a period (`period` `today`, `7d`, `30d`, `90d`, or `from` and `to`), the anonymous visitors as one row; sortable, paged, with the period's sums |
</details>

## The system API and errors

The OpenAPI 3.1 document is [api/openapi.yaml](../../api/openapi.yaml); the binary serves it at `/api/v1/openapi.json` and
`/api/v1/openapi.yaml`.

The system operations (`/api/v1/system/…`) are the rows of the family **system**, the description of a problem code (`GET /api/v1/problems/{code}`) a row of the family **meta**, of the table of every operation above, held to the document like every other row.

Errors are `application/problem+json` (RFC 9457): `type` is `/api/v1/problems/<code>`, `code` is the stable identifier,
`requestId` equals `X-Request-Id`, and `errors` lists the fields of a `422`. A request that cannot be read answers
`400 malformed_request`, a value that is read and refused `422 validation_failed` with its entry in `errors`
(Q-ARCH-1518). A replica at its concurrency bound answers `503 server_busy`, and a statement over its time limit
`503 database_timeout`; a change that waited too long for a repository answers `503 repository_busy`, for any other change
`503 change_in_progress` with `waitedFor` ([database.md](database.md#what-a-save-of-a-repository-waits-for)). A foreign host on an endpoint answers `421 misdirected_request`. See [Q-API-13](../spec/api-and-ui.md).
