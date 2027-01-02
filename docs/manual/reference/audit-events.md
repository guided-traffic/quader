# Audit events

Every event type the audit log of this version stores, by category, with the details each event carries.

The log is under **Admin area › System › Audit log** (the capability `audit:read`); [Audit log](../operate/audit-log.md) says how to filter and export it. An event names its actor, outcome, source and target beside the details listed here.

| Recorded | Meaning |
|---|---|
| with the change | In the transaction of the change: the change and its event are stored together or not at all |
| after the request | Through a buffer of the replica; while the buffer is full, the event reaches only the log stream, as the log `audit` |

`artifact.downloaded` is recorded only while `audit.record_downloads` is on, and `authz.denied` of an anonymous caller only while `audit.record_anonymous_denials` is on ([Configuration keys](configuration.md#audit)).

## `auth`

<details>
<summary>19 events</summary>

| Event | Recorded | Details |
|---|---|---|
| `auth.breakglass.locked` | with the change | `failures`, `locked_until` |
| `auth.breakglass.login` | after the request | `check`, `factor`, `securityKey`, `session_id`, `signatureCounter`, `usernameMatched` |
| `auth.breakglass.unlocked` | with the change | `was_locked` |
| `auth.csrf_failed` | after the request | `check`, `method`, `path`, `session_id` |
| `auth.login.failed` | after the request | `idp_endpoint`, `idp_error`, `idp_error_code`, `idp_failure`, `idp_status`, `issuer`, `method`, `provider`, `purpose` |
| `auth.login.succeeded` | after the request | `issuer`, `method`, `provider`, `purpose`, `session_id` |
| `auth.logout` | after the request | `rp_initiated`, `session_id` |
| `auth.registry_token.denied` | after the request | `count`, `credential`, `reason`, `repeat_of` |
| `auth.session.ended` | with the change | `count`, `provider`, `reason`, `session_ids`, `withdrawn_count`, `withdrawn_ids` |
| `ci.exchange.denied` | after the request | `claimGroups`, `claimGroupsIgnored`, `claims`, `count`, `detail`, `exchangeCount`, `grantedScope`, `iss`, `issuer`, `jti`, `kid`, `mappings`, `network`, `package`, `reason`, `repeatOf`, `requestedScope`, `serviceAccounts`, `tokenId`, `triggeringUserBound`, `ttlSeconds` |
| `ci.exchange.repeated` | after the request | `claimGroups`, `claimGroupsIgnored`, `claims`, `count`, `detail`, `exchangeCount`, `grantedScope`, `iss`, `issuer`, `jti`, `kid`, `mappings`, `network`, `package`, `reason`, `repeatOf`, `requestedScope`, `serviceAccounts`, `tokenId`, `triggeringUserBound`, `ttlSeconds` |
| `ci.exchange.replayed` | after the request | `claimGroups`, `claimGroupsIgnored`, `claims`, `count`, `detail`, `exchangeCount`, `grantedScope`, `iss`, `issuer`, `jti`, `kid`, `mappings`, `network`, `package`, `reason`, `repeatOf`, `requestedScope`, `serviceAccounts`, `tokenId`, `triggeringUserBound`, `ttlSeconds` |
| `ci.exchange.succeeded` | with the change | `claimGroups`, `claimGroupsIgnored`, `claims`, `count`, `detail`, `exchangeCount`, `grantedScope`, `iss`, `issuer`, `jti`, `kid`, `mappings`, `network`, `package`, `reason`, `repeatOf`, `requestedScope`, `serviceAccounts`, `tokenId`, `triggeringUserBound`, `ttlSeconds` |
| `ci.keys.refresh_failed` | with the change | `changed`, `errorClass`, `host`, `httpStatus`, `issuer`, `kids`, `trigger` |
| `ci.keys.refreshed` | with the change | `changed`, `errorClass`, `host`, `httpStatus`, `issuer`, `kids`, `trigger` |
| `cli_login.approved` | with the change | `client`, `kind`, `registry`, `requestedAddress`, `scope`, `selfRotatable`, `ttlSeconds` |
| `cli_login.denied` | with the change | `client`, `kind`, `registry`, `requestedAddress`, `scope`, `selfRotatable`, `ttlSeconds` |
| `cli_login.poll_refused` | with the change | `refusedAddress`, `refusedPolls`, `registry`, `requestedAddress` |
| `npm.trusted_publishing.exchange` | with the change | `issuer`, `mapping`, `package` |

</details>

## `token`

<details>
<summary>6 events</summary>

| Event | Recorded | Details |
|---|---|---|
| `ci.token.revoked` | with the change | `cause`, `filter`, `issuer`, `mapping`, `tokenIds` |
| `token.created` | with the change | `bastion`, `ciClaims`, `ciIssuer`, `ciMappings`, `createdVia`, `derivedFrom`, `description`, `expiresAt`, `fingerprint`, `owner`, `project`, `rotatedFrom`, `scope`, `technicalToken`, `tokenId`, `type` |
| `token.expiring` | with the change | `description`, `expiresAt`, `hint`, `owner` |
| `token.rejected` | after the request | `hint`, `owner`, `reason`, `refusal`, `tokenType` |
| `token.revoked` | with the change | `bastion`, `cascaded`, `fingerprint`, `owner`, `project`, `reason`, `technicalToken`, `tokenId` |
| `token.rotated` | with the change | `overlapSeconds`, `predecessor`, `predecessorExpiresAt` |

</details>

## `identity`

<details>
<summary>54 events</summary>

| Event | Recorded | Details |
|---|---|---|
| `bastion.configuration.changed` | with the change | `after`, `before`, `kindRules`, `parts`, `profile`, `resolveAgain`, `rule` |
| `bastion.created` | with the change | `description`, `egress`, `source` |
| `bastion.deleted` | with the change | `tokensRevoked` |
| `bastion.disabled` | with the change | `mode` |
| `bastion.enabled` | with the change |  |
| `bastion.handover.disabled` | with the change |  |
| `bastion.handover.enabled` | with the change |  |
| `bastion.project.allowed` | with the change | `project`, `projectId`, `repositories` |
| `bastion.project.removed` | with the change | `project`, `projectId`, `repositories` |
| `bastion.updated` | with the change | `egressAfter`, `egressBefore`, `fields`, `reason`, `reinstated`, `tokenId` |
| `ci.delegation.created` | with the change | `after`, `before`, `delegate`, `id`, `issuer`, `mappings`, `version` |
| `ci.delegation.deleted` | with the change | `after`, `before`, `delegate`, `id`, `issuer`, `mappings`, `version` |
| `ci.delegation.updated` | with the change | `after`, `before`, `delegate`, `id`, `issuer`, `mappings`, `version` |
| `ci.issuer.created` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci.issuer.deleted` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci.issuer.disabled` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci.issuer.enabled` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci.issuer.updated` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci.mapping.created` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci.mapping.deleted` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci.mapping.disabled` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci.mapping.enabled` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci.mapping.updated` | with the change | `after`, `before`, `cascade`, `delegation`, `id`, `issuer`, `mappingsDeleted`, `name`, `priority`, `project`, `source`, `tier`, `version` |
| `ci_account.connected` | with the change | `accountId`, `by`, `call`, `count`, `how`, `login`, `object`, `outcome`, `provider`, `providerAccountId`, `status`, `trigger` |
| `ci_account.disconnected` | with the change | `accountId`, `by`, `call`, `count`, `how`, `login`, `object`, `outcome`, `provider`, `providerAccountId`, `status`, `trigger` |
| `ci_account.provider_revocation` | after the request | `accountId`, `by`, `call`, `count`, `how`, `login`, `object`, `outcome`, `provider`, `providerAccountId`, `status`, `trigger` |
| `ci_account.used` | after the request | `accountId`, `by`, `call`, `count`, `how`, `login`, `object`, `outcome`, `provider`, `providerAccountId`, `status`, `trigger` |
| `group.created` | with the change | `autoJoin`, `members`, `origin` |
| `group.deleted` | with the change | `membersExternal`, `membershipsDeleted` |
| `group.external_changed` | with the change | `after`, `before` |
| `group.members.changed` | with the change | `added`, `membersExternal`, `removed` |
| `group.updated` | with the change | `fields` |
| `serviceaccount.created` | with the change | `actions`, `admin`, `level`, `project`, `repository`, `source` |
| `serviceaccount.deleted` | with the change | `level`, `membershipsDeleted`, `project`, `repository`, `repositoryDeleted`, `tokensDeleted` |
| `serviceaccount.disabled` | with the change | `level`, `project`, `repository`, `tokensRevoked` |
| `serviceaccount.updated` | with the change | `actions`, `fields`, `level`, `moved`, `project`, `repository` |
| `technicaltoken.created` | with the change | `account`, `fields`, `level`, `name`, `project`, `repository`, `secretsRevoked`, `technicalToken` |
| `technicaltoken.deleted` | with the change | `account`, `fields`, `level`, `name`, `project`, `repository`, `secretsRevoked`, `technicalToken` |
| `technicaltoken.updated` | with the change | `account`, `fields`, `level`, `name`, `project`, `repository`, `secretsRevoked`, `technicalToken` |
| `user.avatar.removed` | with the change | `sha256`, `source` |
| `user.avatar.set` | with the change | `change`, `sha256`, `size`, `source` |
| `user.created` | with the change | `provider`, `source` |
| `user.deleted` | with the change | `identitiesDeleted`, `membershipsDeleted`, `sessionsEnded`, `source`, `tokensDeleted` |
| `user.disabled` | with the change | `note`, `reason`, `sessionsEnded`, `source`, `tokensRevoked` |
| `user.dormancy_warning` | with the change | `deadline` |
| `user.enabled` | with the change | `source` |
| `user.external_changed` | with the change | `after`, `before`, `source` |
| `user.groups.claim_missing` | with the change | `onMissingClaim`, `previousReason`, `provider`, `reason` |
| `user.groups.claim_returned` | with the change | `missingSince`, `onMissingClaim`, `provider`, `reason` |
| `user.groups.result_skipped` | with the change | `count`, `provider`, `skipped` |
| `user.groups.synced` | with the change | `added`, `externalAdded`, `provider`, `removed` |
| `user.rename_conflict` | with the change | `source`, `wanted` |
| `user.renamed` | with the change | `from`, `source`, `to` |
| `user.updated` | with the change | `fields`, `identitiesAdded`, `originBefore`, `source` |

</details>

## `authz`

<details>
<summary>27 events</summary>

| Event | Recorded | Details |
|---|---|---|
| `authz.denied` | after the request | `actions`, `class`, `client_cert_serial`, `count`, `credential`, `endpoint`, `epoch`, `format`, `package`, `path`, `permission`, `project`, `reason`, `repeat_of`, `replica`, `repository`, `required_action`, `reservation`, `sources`, `spelling`, `status` |
| `authz.ownership.added` | with the change | `ciIssuerId`, `ciRepositoryId`, `claim`, `domain`, `format`, `owner`, `ownerId`, `owners`, `package`, `reason`, `repository`, `reservation`, `spelling` |
| `authz.ownership.claimed` | with the change | `ciIssuerId`, `ciRepositoryId`, `claim`, `domain`, `format`, `owner`, `ownerId`, `owners`, `package`, `reason`, `repository`, `reservation`, `spelling` |
| `authz.ownership.released` | with the change | `ciIssuerId`, `ciRepositoryId`, `claim`, `domain`, `format`, `owner`, `ownerId`, `owners`, `package`, `reason`, `repository`, `reservation`, `spelling` |
| `authz.ownership.removed` | with the change | `ciIssuerId`, `ciRepositoryId`, `claim`, `domain`, `format`, `owner`, `ownerId`, `owners`, `package`, `reason`, `repository`, `reservation`, `spelling` |
| `authz.policy.created` | with the change | `after`, `as`, `before`, `epoch`, `project`, `version` |
| `authz.policy.deleted` | with the change | `after`, `as`, `before`, `epoch`, `project`, `version` |
| `authz.policy.updated` | with the change | `after`, `as`, `before`, `epoch`, `project`, `version` |
| `authz.project.avatar_removed` | with the change | `project`, `projectId`, `sha256`, `size` |
| `authz.project.avatar_set` | with the change | `change`, `project`, `projectId`, `sha256`, `size` |
| `authz.project.created` | with the change | `after`, `before`, `epoch`, `policiesDeleted`, `project`, `projectId`, `version` |
| `authz.project.deleted` | with the change | `after`, `before`, `epoch`, `policiesDeleted`, `project`, `projectId`, `version` |
| `authz.project.member_added` | with the change | `after`, `before`, `epoch`, `principal`, `principalId`, `project`, `projectId`, `role` |
| `authz.project.member_changed` | with the change | `after`, `before`, `epoch`, `principal`, `principalId`, `project`, `projectId`, `role` |
| `authz.project.member_removed` | with the change | `after`, `before`, `epoch`, `principal`, `principalId`, `project`, `projectId`, `role` |
| `authz.project.updated` | with the change | `after`, `before`, `epoch`, `policiesDeleted`, `project`, `projectId`, `version` |
| `authz.project.visibility_changed` | with the change | `after`, `before`, `epoch`, `lowered`, `project`, `projectId` |
| `authz.read.allowed` | after the request | `actions`, `class`, `client_cert_serial`, `credential`, `endpoint`, `epoch`, `format`, `package`, `path`, `reason`, `replica`, `repository`, `required_action`, `sources`, `status`, `unit` |
| `authz.role.bound` | with the change | `epoch`, `previousSource`, `principal`, `principalId`, `role`, `source` |
| `authz.role.unbound` | with the change | `epoch`, `previousSource`, `principal`, `principalId`, `role`, `source` |
| `authz.settings.changed` | with the change | `after`, `before`, `cause`, `epoch`, `repository`, `repositoryId` |
| `authz.write.allowed` | with the change | `actions`, `askedBy`, `askedById`, `class`, `client_cert_serial`, `credential`, `endpoint`, `epoch`, `format`, `package`, `path`, `reason`, `replica`, `repository`, `required_action`, `sources`, `status`, `unit` |
| `ci.package_ownership.claimed` | with the change | `epoch`, `owner`, `owners`, `package`, `repository`, `tokenId` |
| `ci.package_ownership.conflict` | after the request | `epoch`, `owner`, `owners`, `package`, `repository`, `tokenId` |
| `endpoint.exposure.created` | with the change | `after`, `before`, `cause`, `changes`, `endpoint`, `epoch`, `name`, `repository`, `revision` |
| `endpoint.exposure.deleted` | with the change | `after`, `before`, `cause`, `changes`, `endpoint`, `epoch`, `name`, `repository`, `revision` |
| `endpoint.exposure.updated` | with the change | `after`, `before`, `cause`, `changes`, `endpoint`, `epoch`, `name`, `repository`, `revision` |

</details>

## `repository`

<details>
<summary>54 events</summary>

| Event | Recorded | Details |
|---|---|---|
| `ansible.hub.exchange_failed` | after the request | `reason`, `status` |
| `deb.upstream_signature_invalid` | after the request | `dir`, `reason` |
| `mirror.bound_reached` | after the request | `bound`, `limitBytes`, `usedBytes` |
| `mirror.pass_completed` | after the request | `bytesStored`, `discoveryComplete`, `itemsStored`, `job`, `kind`, `method`, `outcome`, `packages`, `packagesFailed`, `versionsSkipped` |
| `mirror.pass_failed` | after the request | `code`, `failures`, `job`, `nextPassAt` |
| `mirror.pass_requested` | with the change | `full`, `job` |
| `mirror.rate_limited` | after the request | `hinted`, `host`, `reason`, `status`, `waitSeconds` |
| `npm.remote.version_removed` | with the change | `count`, `integrity`, `package`, `version`, `versions` |
| `proxy.egress_denied` | after the request | `address`, `host`, `rule` |
| `proxy.integrity_mismatch` | after the request | `announced`, `computedSha256`, `path` |
| `proxy.tls_untrusted` | after the request | `host`, `via` |
| `proxy.upstream_digest_changed` | after the request | `announced`, `cachedSha256`, `fetchedSha256`, `path` |
| `proxy.upstream_gone` | with the change | `path`, `variant` |
| `proxy.upstream_replaced` | with the change | `announcedSha256`, `cachedEtag`, `cachedLastModified`, `cachedSha256`, `cachedSize`, `package`, `path`, `target`, `upstreamEtag`, `upstreamLastModified`, `upstreamSize`, `version` |
| `remote.download.cancelled` | with the change | `bounds`, `bulk`, `count`, `level`, `row`, `subject`, `sync`, `version` |
| `remote.download.retried` | with the change | `bounds`, `bulk`, `count`, `level`, `row`, `subject`, `sync`, `version` |
| `remote.download.started` | with the change | `bounds`, `bulk`, `count`, `level`, `row`, `subject`, `sync`, `version` |
| `remote.request.allowed` | with the change | `name`, `reason`, `requestId`, `version` |
| `remote.request.created` | with the change | `name`, `reason`, `requestId`, `version` |
| `remote.request.declined` | with the change | `name`, `reason`, `requestId`, `version` |
| `remote.request.withdrawn` | with the change | `name`, `reason`, `requestId`, `version` |
| `remote.rule.created` | with the change | `effect`, `kind`, `note`, `previousEffect`, `previousRange`, `range`, `requestId`, `ruleId`, `subject` |
| `remote.rule.deleted` | with the change | `effect`, `kind`, `note`, `previousEffect`, `previousRange`, `range`, `requestId`, `ruleId`, `subject` |
| `remote.rule.updated` | with the change | `effect`, `kind`, `note`, `previousEffect`, `previousRange`, `range`, `requestId`, `ruleId`, `subject` |
| `remote.sync.created` | with the change | `bounds`, `level`, `subject`, `sync` |
| `remote.sync.deleted` | with the change | `bounds`, `level`, `subject`, `sync` |
| `remote.sync.paused` | with the change | `bounds`, `level`, `subject`, `sync` |
| `remote.sync.resumed` | with the change | `bounds`, `level`, `subject`, `sync` |
| `remote.sync.updated` | with the change | `after`, `before`, `level`, `subject`, `sync` |
| `repository.avatar_removed` | with the change | `project`, `sha256`, `size` |
| `repository.avatar_set` | with the change | `change`, `project`, `sha256`, `size` |
| `repository.bastion.added` | with the change | `bastion`, `bastionId`, `cause` |
| `repository.bastion.removed` | with the change | `bastion`, `bastionId`, `cause` |
| `repository.cache_deleted` | with the change | `bytes`, `files`, `job` |
| `repository.cache_invalidated` | with the change | `count`, `path`, `scope` |
| `repository.claims_changed` | with the change | `added`, `claimsVersion`, `part`, `parts`, `removed`, `reservations`, `source` |
| `repository.created` | with the change | `account`, `accountRemoved`, `anotherAddress`, `block`, `bulkId`, `changes`, `class`, `format`, `membersAdded`, `phase`, `project`, `reason`, `upstream`, `weakened` |
| `repository.deleted` | with the change | `account`, `accountRemoved`, `anotherAddress`, `block`, `bulkId`, `changes`, `class`, `format`, `membersAdded`, `phase`, `project`, `reason`, `upstream`, `weakened` |
| `repository.disabled` | with the change | `bulkId`, `class`, `format`, `listedBy`, `listedByCount`, `project`, `reason` |
| `repository.moved` | with the change | `configVersion`, `epoch`, `from`, `fromId`, `repository`, `repositoryId`, `to`, `toId` |
| `repository.moved_in` | with the change | `configVersion`, `epoch`, `from`, `fromId`, `repository`, `repositoryId`, `to`, `toId` |
| `repository.narrowed` | with the change | `class`, `format`, `parts`, `project` |
| `repository.remote_package_shadowed` | with the change | `change`, `claimedBy`, `exposure`, `package`, `unchecked` |
| `repository.signing_key.created` | with the change | `fingerprint`, `format`, `kind`, `origin`, `state` |
| `repository.signing_key.promoted` | with the change | `format`, `kind`, `newFingerprint`, `oldFingerprint` |
| `repository.signing_key.reinstated` | with the change | `fingerprint`, `format`, `kind`, `state` |
| `repository.signing_key.retired` | with the change | `fingerprint`, `format`, `kind` |
| `repository.updated` | with the change | `account`, `accountRemoved`, `anotherAddress`, `block`, `bulkId`, `changes`, `class`, `format`, `membersAdded`, `phase`, `project`, `reason`, `upstream`, `weakened` |
| `repository.upstream_account.credential_changed` | with the change | `file`, `replaced`, `secretName` |
| `repository.upstream_terms.accepted` | with the change | `preset`, `remote`, `url`, `version` |
| `terraform.signing_key.created` | with the change | `algorithm`, `fingerprint`, `origin`, `state` |
| `terraform.signing_key.promoted` | with the change | `newFingerprint`, `oldFingerprint` |
| `terraform.signing_key.retired` | with the change | `fingerprint` |
| `vulnerability.claimed_name_match` | after the request | `advisory`, `claimRepository`, `kind`, `package` |

</details>

## `content`

<details>
<summary>54 events</summary>

| Event | Recorded | Details |
|---|---|---|
| `ansible.import_task.failed` | after the request | `code`, `name`, `reason`, `version` |
| `ansible.signature.added` | with the change | `fingerprint`, `name`, `replaced`, `version` |
| `ansible.signature.removed` | with the change | `fingerprint`, `name`, `version` |
| `ansible.tombstone.cleared` | with the change | `name`, `version` |
| `ansible.version.deleted` | with the change | `job`, `name`, `sha256`, `stored`, `unit`, `version` |
| `artifact.copied` | with the change | `sha256`, `shadowCheck`, `size`, `source`, `target` |
| `artifact.delete_stopped` | after the request | `job`, `path`, `reason`, `removed` |
| `artifact.deleted` | with the change | `job`, `operation`, `package`, `path`, `reason`, `sha256`, `size`, `trashed`, `unit`, `version` |
| `artifact.deployed` | with the change | `overwritten`, `package`, `path`, `properties`, `propertiesTruncated`, `sha256`, `size`, `unit`, `version` |
| `artifact.downloaded` | after the request | `bastion`, `connection`, `delivery`, `encrypted`, `linkExpiresAt`, `origin`, `package`, `path`, `replica`, `sha256`, `size`, `unit`, `version` |
| `artifact.moved` | with the change | `sha256`, `shadowCheck`, `size`, `source`, `target` |
| `artifact.properties_changed` | with the change | `deploy`, `items`, `path`, `recursive`, `removed`, `set`, `truncated` |
| `artifact.purged` | with the change | `job`, `operation`, `package`, `path`, `sha256`, `size`, `unit`, `version` |
| `artifact.restored` | with the change | `job`, `operation`, `package`, `path`, `sha256`, `size`, `unit`, `version` |
| `bastion.data_key.handed` | with the change | `bastion`, `connection`, `linkExpiresAt`, `package`, `replica`, `sha256`, `storageKeyId`, `unit`, `version` |
| `cleanup.exception.removed` | with the change | `exception`, `key`, `mark`, `package`, `path`, `scope`, `version` |
| `cleanup.marks.executed` | with the change | `bytes`, `bytesFreed`, `errorCode`, `evaluated`, `failed`, `kept`, `key`, `kind`, `marked`, `removed`, `run`, `scope`, `selected`, `status`, `unmarked`, `unmatched` |
| `cleanup.run.finished` | with the change | `bytes`, `bytesFreed`, `errorCode`, `evaluated`, `failed`, `kept`, `key`, `kind`, `marked`, `removed`, `run`, `scope`, `selected`, `status`, `unmarked`, `unmatched` |
| `cleanup.run.started` | with the change | `bytes`, `bytesFreed`, `errorCode`, `evaluated`, `failed`, `kept`, `key`, `kind`, `marked`, `removed`, `run`, `scope`, `selected`, `status`, `unmarked`, `unmatched` |
| `cleanup.run.stopped` | with the change | `bytes`, `bytesFreed`, `errorCode`, `evaluated`, `failed`, `kept`, `key`, `kind`, `marked`, `removed`, `run`, `scope`, `selected`, `status`, `unmarked`, `unmatched` |
| `cleanup.version.kept` | with the change | `exception`, `key`, `mark`, `package`, `path`, `scope`, `version` |
| `cleanup.version.marked` | with the change | `count`, `key`, `run`, `scope` |
| `deb.coordinates.changed` | with the change | `added`, `path`, `removed` |
| `deb.package.deleted` | with the change | `architecture`, `job`, `package`, `path`, `sha256`, `unit`, `version` |
| `file.link.created` | with the change | `hint`, `linkId`, `path` |
| `file.link.revoked` | with the change | `linkIds`, `path`, `reason` |
| `malware.cleared` | with the change | `database`, `sha256`, `signature` |
| `malware.download_blocked` | after the request | `path`, `reason`, `sha256` |
| `malware.found` | with the change | `database`, `part`, `repositories`, `repositoryCount`, `sha256`, `signature` |
| `malware.release.granted` | with the change | `limit`, `reason`, `reason_code`, `sha256`, `signature`, `state` |
| `malware.release.withdrawn` | with the change | `reason`, `sha256` |
| `npm.deprecate` | with the change | `message`, `package`, `version` |
| `npm.dist_tag.delete` | with the change | `package`, `previous`, `tag`, `version` |
| `npm.dist_tag.set` | with the change | `package`, `previous`, `tag`, `version` |
| `npm.publish` | with the change | `claim`, `integrity`, `latest_guard`, `package`, `shadowCheck`, `source`, `tag`, `unit`, `version` |
| `npm.publish.manifest_mismatch` | after the request | `fields`, `mode`, `package`, `version` |
| `npm.unpublish` | with the change | `integrity`, `job`, `package`, `unit`, `version` |
| `npm.version.restored` | with the change | `integrity`, `package`, `unit`, `version` |
| `oci.manifest.deleted` | with the change | `deleted`, `digest`, `job`, `name`, `unit` |
| `ollama.manifest.deleted` | with the change | `deleted`, `digest`, `name`, `unit` |
| `package.deleted` | with the change | `job`, `package`, `unit`, `version` |
| `package.metadata_changed` | with the change | `alternatePackage`, `change`, `message`, `package`, `platform`, `reason`, `reasons`, `version` |
| `package.published` | with the change | `claim`, `copiedFrom`, `files`, `format`, `leftOut`, `modHash`, `package`, `shadowCheck`, `unit`, `version`, `zipHash` |
| `remote.delivery.refused` | after the request | `kind`, `package`, `path`, `reason`, `version` |
| `remote.examination.discarded` | with the change | `cause`, `files`, `name`, `version` |
| `signature.attestation_refused` | after the request | `attestation`, `identity`, `path`, `publisher`, `reason`, `repository` |
| `signature.download_by_writer` | after the request | `artifact`, `path`, `reason`, `repository`, `sha256` |
| `signature.download_refused` | after the request | `path`, `reason`, `repository`, `sha256` |
| `signature.invalid` | with the change | `object`, `reason`, `repositories`, `repositoryCount`, `role`, `scheme`, `signer`, `subject`, `subjectName` |
| `signature.release.granted` | with the change | `reason`, `refusedReason`, `repository`, `sha256` |
| `signature.release.withdrawn` | with the change | `block`, `cause`, `reason`, `repository`, `sha256` |
| `vulnerability.download_blocked` | after the request | `advisory`, `enforced`, `missingData`, `package`, `reason`, `scanError`, `stored`, `version` |
| `vulnerability.finding.reopened` | with the change | `advisory`, `block`, `change`, `finding`, `from`, `to`, `until` |
| `vulnerability.finding.status_changed` | with the change | `advisory`, `block`, `bulk`, `cause`, `finding`, `from`, `package`, `reason`, `to`, `until`, `version` |

</details>

## `system`

<details>
<summary>55 events</summary>

| Event | Recorded | Details |
|---|---|---|
| `audit.exported` | with the change | `filters`, `format`, `from`, `row`, `to` |
| `audit.read` | with the change | `event`, `filters`, `from`, `read`, `row`, `to` |
| `bastion.contact` | after the request | `catalogueKept`, `clientAddress`, `edgeLimit`, `interfaceVersion`, `release`, `replica`, `responseBaseUrl` |
| `bastion.deployments.changed` | with the change | `after`, `before`, `replica`, `responseBaseUrl` |
| `bastion.downloads.dropped` | after the request | `count`, `expired`, `invalid`, `replica`, `reported`, `since` |
| `bastion.sign.closed` | with the change | `count`, `firstAt`, `reason`, `rule` |
| `bastion.sign.continued` | with the change | `count`, `lastAt`, `rule` |
| `bastion.sign.opened` | with the change | `address`, `expected`, `firstAt`, `kind`, `replica`, `rule`, `seen` |
| `limits.usage.set_aside` | after the request | `bucketStart`, `count`, `counts`, `day`, `error`, `figure`, `mode`, `place`, `repository`, `subject`, `subjectKind`, `table` |
| `malware.database.failed` | after the request | `code`, `detail` |
| `malware.database.imported` | with the change | `builtAt`, `files`, `version` |
| `signature.trust_root.failed` | after the request | `code`, `detail` |
| `signature.trust_root.updated` | with the change | `letGo`, `narrowed`, `source`, `targets`, `tufVersion` |
| `signing.failed` | after the request | `code`, `count`, `kind` |
| `storage.blob.rechecked` | with the change | `contentStatus`, `copies`, `sha256` |
| `storage.capacity.cleared` | with the change | `capacityBytes`, `levelBytes`, `limitPercent`, `usedBytes`, `warnPercent` |
| `storage.capacity.limit_reached` | with the change | `capacityBytes`, `levelBytes`, `limitPercent`, `usedBytes`, `warnPercent` |
| `storage.capacity.warning` | with the change | `capacityBytes`, `levelBytes`, `limitPercent`, `usedBytes`, `warnPercent` |
| `storage.finding.acknowledged` | with the change | `connection`, `finding`, `note`, `sha256` |
| `storage.quota.cleared` | with the change | `limitBytes`, `quota`, `scope`, `usedBytes` |
| `storage.quota.reached` | with the change | `limitBytes`, `quota`, `scope`, `usedBytes` |
| `system.backup.completed` | with the change | `backupId`, `blobsCopied`, `damaged`, `databaseBytes`, `manifestSha256`, `outcome`, `snapshotAt` |
| `system.backup.deleted` | with the change | `backupId`, `reason` |
| `system.backup.failed` | with the change | `backupId`, `code` |
| `system.backup.target_adopted` | with the change | `previousIncarnation` |
| `system.banner_changed` | with the change | `changes` |
| `system.caches_flushed` | with the change | `inProcess`, `negativeRepositories` |
| `system.deletions_paused` | with the change | `reason` |
| `system.deletions_resumed` | with the change | `pausedAt`, `reason` |
| `system.job.cancelled` | with the change | `jobId`, `kind` |
| `system.log_levels_changed` | with the change | `expires_at`, `levels` |
| `system.maintenance_mode_changed` | with the change | `from`, `message`, `to` |
| `system.release_check_changed` | with the change | `from`, `to` |
| `system.restore.journal_replayed` | with the change | `alreadyInEffect`, `applied`, `refused`, `skipped`, `subjectUnknown`, `suspended`, `unreadable`, `warnings` |
| `system.restored` | with the change | `acceptedUnauthenticated`, `backupId`, `backupRecord`, `blobs`, `connections`, `deletionsPaused`, `existingBlobs`, `journal`, `newerBackups`, `signature`, `signatureKeyId`, `snapshotAt`, `source` |
| `system.storage.blob_damaged` | after the request | `sha256`, `status` |
| `system.storage.connection_added` | with the change | `connection` |
| `system.storage.connection_drained` | with the change | `connection`, `copiesDeleted` |
| `system.storage.connection_forgotten` | with the change | `blobsMissing`, `connection`, `copies`, `queued`, `releasedLeft` |
| `system.storage.key_generation_added` | with the change | `connection`, `generation`, `keyId`, `retiredKeyId` |
| `system.storage.keys_destroyed` | with the change | `backupListing`, `connection`, `exports`, `keyIds`, `retainedHoldingSealed` |
| `system.storage.keys_exported` | with the change | `connection`, `keyIds`, `keys`, `rootKeyIds` |
| `system.storage.keys_imported` | with the change | `connections`, `destroyed`, `inserted`, `kept`, `otherInstallation`, `sourceInstallation`, `stillSealed` |
| `system.storage.versions_restored` | with the change | `before`, `markersRemoved`, `remaining`, `restored` |
| `system.support_bundle_created` | with the change | `bundle_id`, `include` |
| `system.support_bundle_deleted` | with the change | `bundle_id`, `include` |
| `system.support_bundle_downloaded` | with the change | `bundle_id`, `include` |
| `system.task_triggered` | with the change | `args`, `jobId`, `task` |
| `system.theme_changed` | with the change | `from`, `to` |
| `system.time_format_changed` | with the change | `from`, `to` |
| `system.upstream_contact_changed` | with the change | `from`, `to` |
| `system.worker_slots_changed` | with the change | `from`, `to` |
| `vulnerability.advisory.kind_changed` | with the change | `advisory`, `ecosystem`, `from`, `members`, `previous`, `to` |
| `vulnerability.source.failed` | after the request | `code`, `ecosystem`, `source` |
| `vulnerability.source.imported` | with the change | `acceptShrink`, `deployedBy`, `ecosystem`, `sha256`, `source` |

</details>

## `config`

<details>
<summary>50 events</summary>

| Event | Recorded | Details |
|---|---|---|
| `cleanup.rule.changed` | with the change | `key`, `revision`, `rule`, `scope` |
| `cleanup.rule.created` | with the change | `key`, `revision`, `rule`, `scope` |
| `cleanup.rule.deleted` | with the change | `key`, `revision`, `rule`, `scope` |
| `cleanup.rules.disabled` | with the change | `disabled`, `stopped` |
| `client_certificate.created` | with the change | `fingerprint`, `hosts`, `name` |
| `client_certificate.deleted` | with the change | `name` |
| `endpoint.access.changed` | with the change | `after`, `before`, `endpoint`, `phase` |
| `endpoint.host_roots.changed` | with the change | `after`, `before`, `endpoint` |
| `limits.assignment.created` | with the change | `capped`, `id`, `overrides`, `place`, `profile`, `reason`, `who` |
| `limits.assignment.deleted` | with the change | `capped`, `id`, `overrides`, `place`, `profile`, `reason`, `who` |
| `limits.assignment.updated` | with the change | `capped`, `id`, `overrides`, `place`, `profile`, `reason`, `who` |
| `limits.block.lifted` | with the change | `block`, `limit`, `place`, `refused`, `subject`, `until` |
| `limits.block.started` | after the request | `block`, `limit`, `place`, `refused`, `subject`, `until` |
| `limits.ceiling.changed` | with the change | `after`, `before`, `project`, `repository` |
| `limits.mode.changed` | with the change | `after`, `before`, `project`, `repository` |
| `limits.profile.created` | with the change | `changes`, `key` |
| `limits.profile.deleted` | with the change | `changes`, `key` |
| `limits.profile.updated` | with the change | `changes`, `key` |
| `limits.project_maximum.changed` | with the change | `after`, `before`, `project`, `repository` |
| `limits.settings.changed` | with the change | `after`, `before`, `project`, `repository` |
| `malware.settings.changed` | with the change | `after`, `before` |
| `oci.settings.changed` | with the change | `untaggedManifestRetentionDays` |
| `outbound_proxy.created` | with the change | `name` |
| `outbound_proxy.deleted` | with the change | `name` |
| `outbound_proxy.updated` | with the change | `changes`, `name` |
| `property_set.created` | with the change | `name` |
| `property_set.deleted` | with the change | `name` |
| `property_set.repositories_changed` | with the change | `added`, `name`, `removed` |
| `property_set.updated` | with the change | `name` |
| `proxy.global_offline_changed` | with the change | `from`, `reason`, `to` |
| `settings.agent.changed` | with the change | `changes` |
| `settings.auth.changed` | with the change | `after`, `before` |
| `settings.registry_presets.changed` | with the change | `after`, `before` |
| `settings.visibility.changed` | with the change | `after`, `before` |
| `signature.anchor.created` | with the change | `fingerprints`, `id`, `kind`, `narrows`, `project`, `scope`, `title` |
| `signature.anchor.removed` | with the change | `fingerprints`, `id`, `project`, `scope` |
| `signature.anchor.updated` | with the change | `after`, `before`, `id`, `narrows` |
| `signature.settings.changed` | with the change | `after`, `before` |
| `signature.signer.blocked` | with the change | `id`, `issuer`, `kind`, `reason`, `value` |
| `signature.signer.unblocked` | with the change | `id`, `issuer`, `kind`, `value` |
| `signing.identity.installed` | with the change | `fingerprint`, `id`, `issuer`, `keyType`, `notAfter`, `npmKeyId`, `source`, `state`, `subject` |
| `signing.identity.key_created` | with the change | `id`, `keySha256`, `keyType`, `names`, `subject` |
| `signing.identity.refused` | after the request | `check`, `fingerprint`, `reason` |
| `signing.identity.removed` | with the change | `fingerprint`, `id` |
| `signing.identity.retired` | with the change | `fingerprint`, `id`, `signatures` |
| `signing.identity.switched` | with the change | `id`, `previous` |
| `storage.capacity.changed` | with the change | `limitPercent`, `warnPercent` |
| `storage.download_links.changed` | with the change | `after`, `before` |
| `storage.quota.changed` | with the change | `after`, `before`, `project` |
| `storage.trash.changed` | with the change | `enabled`, `retentionDays` |

</details>

This page is generated from the event registry of `internal/audit` by `go generate ./internal/manual`; change the source, not the page.
