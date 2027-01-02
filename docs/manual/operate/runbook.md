# Runbook

Every alert of the chart, once.

## Start here

| Look at | How | Answers |
|---|---|---|
| The pods | `kubectl -n quader get pods,pdb` | A role down, restarting or `Terminating`; a drain that would block |
| One replica | `/readyz?verbose=1` on port 8081 (below) | Which check fails and why; works while PostgreSQL is down |
| **System status** | [Monitor](monitor.md#system-status) | Every replica, Valkey, tasks, jobs; needs PostgreSQL |
| One request | `X-Request-Id`, then the log records with that `trace_id` | [What failed for it](monitor.md#follow-one-request) |
| An error code | [Errors and troubleshooting](troubleshooting.md#requests-answered-503), [Error codes](../reference/error-codes.md) | What the code means |

```shell
# example: any pod; -k, since the certificate names the Service
kubectl -n quader port-forward pod/quader-api-6f7c9d-x2k8p 8081:8081 &
curl -sk "https://localhost:8081/readyz?verbose=1" | jq .
```

Never restart Quader when a dependency fails: readiness returns by itself; restarting only drops caches.

## Alerts

**C** is critical, **W** a warning. A cause in the platform goes to its team; otherwise give the maintainers the alert,
`/readyz?verbose=1` and the replica's log.

### Replicas, jobs and PostgreSQL

While PostgreSQL is gone, **System status** and sign-in answer `503`: use the ops port. A write whose connection dropped after its
commit answers `503`: repeat it.

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderReplicasNotReady` | C | A role or pool has fewer than two available replicas (needs kube-state-metrics) | The pod's events and `/readyz?verbose=1` |
| `QuaderDatabaseUnreachable` | C | Replicas retry PostgreSQL and answer `503 database_unavailable` | The primary, its Service and the pooler (`kubectl cnpg status`). A PgBouncer pooler needs `server_login_retry` 1 and `server_connect_timeout` 5 ([Configure](configuration.md#behind-a-transaction-mode-pooler)) |
| `QuaderDatabasePoolSaturated` | W | A replica waits over 100 ms for a request connection | Database CPU; `database.pool.max_conns` within the [budget](maintenance.md#scale-the-roles) |
| `QuaderControlConnectionWaits` | W | A replica waits over a second for its control connection, nearly failing its readiness | The pooler endpoint, the database latency |
| `QuaderJobsStuck` | W | A job waited over 15 minutes | A worker (or `worker.pools`) claims the queue in the label `kind`; the Jobs tab |
| `QuaderLeaseLost` | W | A singleton task lost its lease over three times in 15 minutes | A transaction-mode pooler on the session endpoint, idle timeouts, resets |
| `QuaderMixedVersions` | W | Two versions run for two hours | Each Deployment's image; a stuck rollout ([Upgrade](upgrades.md)) |
| `QuaderSpoolNearlyFull` | W | A spool is over 90 % used; `role` names the unit | [Spool full](#without-an-alert) |
| `QuaderGCStale` | W | No garbage collection succeeded for two days | The `gc` jobs, the object store |
| `QuaderDeletionsPaused` | W | Deletions paused over a day | [Storage](storage.md#deletions-paused) says why |
| `QuaderAuditEventsDropped` | C | Access events missed the audit table this hour; the log has them (`log: audit`), `reason` says why | `buffer_full`: PostgreSQL did not take them; the database alerts; a larger `audit.async_buffer`. `refused`: the app log's `an event the table refuses was dropped`, often a clock months off. `shutdown`: a drain ended without PostgreSQL; the last warning counts them |
| `QuaderLocalAdministratorSignedIn` | W | The local administrator signed in this hour | Expected in a recovery, else an incident: `auth.breakglass.login` names address, session and key. [End the sessions, rotate the Secret, drop a lost key](../administer/sign-in-and-identity.md#the-local-administrator) |
| `QuaderSecurityKeyCounterStalled` | C | A security key's signature counter did not grow: it may have a copy | As above; replace the key |

### Valkey

Valkey holds no only copy: without it nothing fails, replicas run degraded ([Maintenance](maintenance.md#when-a-dependency-is-unavailable)).

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderValkeyUnavailable` | C | Every replica runs without Valkey | The Sentinels and the primary. `auth_failed` or `config_error`: a rotated credential, certificate or ACL user does not match (`secrets.valkey`, `secrets.valkeyCA`); new pods stay unready until it does |
| `QuaderValkeyUnavailableSingleReplica` | W | Some replicas lost Valkey | The path of those pods (node, policy, DNS), on `quader_valkey_available`; else delete the pod |
| `QuaderValkeySentinelsDegraded` | W | A replica reaches fewer than two Sentinels: no failover can be elected | The Sentinel pods, their path |
| `QuaderValkeyFailoverFlapping` | W | The primary changed over twice in an hour | Valkey's restarts, memory and node; `down-after-milliseconds` against the latency |
| `QuaderValkeyPrimaryDisagreement` | C | Replicas name different primaries | `GET /api/v1/system/replicas`; restart the replica on the old primary |

### Object store and storage

Blobs only a failing connection holds answer `503`, none marked missing. A full store alerts nobody: uploads answer `507`
(Settings › Storage, **Problems**), new remote files reach clients uncached, stored package lists stay; what only an unstored list names
answers `507`. Make room; indexes follow within about twelve minutes, at once with **Rebuild all indexes**; earlier restarted replicas stay unready.

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderObjectStoreUnreachable` | C | Every replica has every connection's circuit open: stored content answers `503 object_store_unavailable` | The endpoint, its certificate, the credential (the log names `the object store rejects the credential`) |
| `QuaderObjectStoreConnectionUnreachable` | W | One connection's circuit is open everywhere, another answers | As above |
| `QuaderObjectStoreUnreachableSingleReplica` | W | A connection's circuit is open on some replicas only | The path of those pods, on `quader_storage_s3_circuit_open`; else delete the pod |
| `QuaderStorageReplicationBacklog` | W | A copy has waited over an hour on a connection that is not filling | Its circuit, `quader_storage_reconcile_failures_total{reason}`, the task `storage-reconcile` |
| `QuaderStorageCopyDamaged` | W | A connection has held a missing or corrupt copy for an hour | [Storage](storage.md#availability); the reconciliation rewrites it from another connection |
| `QuaderStorageScrubBehind` | W | Copies were not read whole within the `scrub_period` and a day | The `scrub` jobs' results: raise `scrub_bytes_per_second` or the period, or fix the connection |
| `QuaderStorageConnectionDetached` | W | A connection holds copies and no replica configures it | Put it back, or [forget it](maintenance.md#object-store-connections) |
| `QuaderStorageUnknownKey` | C | An encrypted connection's objects name storage keys the database lacks (a restore to before them) | Import the export in a pod: `quader admin storage keys import /dev/stdin < quader-storage-keys.json`; then export again. No restart |
| `QuaderBlobMissing` | C | A blob is missing on every connection | The bucket, its lifecycle rules, and first anything in front of it that answers `404` ([lost objects](maintenance.md#when-a-dependency-is-unavailable)) |
| `QuaderBlobCorrupt` | C | No connection holds a blob whole | The logged digest; who else writes to the buckets |

### TLS certificates

Quader re-reads every file, keeps the old one when a new one does not load, and uses it past its date.
`quader_tls_reload_errors_total` counts, the log names the file.

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderTLSCertificateExpiring` | W | A certificate or CA file ends within 14 days | [Rotate a listener certificate](tls-and-certificates.md#rotate-a-listener-certificate) |
| `QuaderTLSCertificateExpired` | C | It has ended and is still served | Renew it; the issuer, the Secret, a `subPath` mount (never updated) |
| `QuaderTLSRevocationListStale` | W | A client CA's revocation list is past its next update | The job that writes its Secret |
| `QuaderClientCertificateExpiring` | W | An upstream's client certificate ends within 14 days or has | [Renew it](../administer/client-certificates.md#watch-the-expiry) under a new name, switch the remotes |
| `QuaderUpstreamKeysExpiring` | W | A remote's upstream keys end within 30 days or have | Add the archive's new key beside the old one; once all have ended, the last index is served until a valid key is saved |

### Backup and the revocation journal

The first eight need `backup.enabled: true`, those on base backups a declared `config.backup.recovery_window`.

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderBackupStale` | C | No backup succeeded within 1.5 expected intervals, or ever | The [Backups tab](backup-and-restore.md#the-backups-tab), the CronJob (suspended, late), its last log |
| `QuaderBackupFailed` | C | The newest run failed | Its error and the [exit code](backup-and-restore.md#restore-a-backup) |
| `QuaderBackupRunningLong` | W | A run lasts over half the interval | Its progress; a stalled run ends itself |
| `QuaderBackupGlobalHoldLong` | W | A backup holds garbage collection for 30 minutes | The active run |
| `QuaderBackupSourceDamage` | C | The newest backup found blobs damaged or missing | [Storage](storage.md#availability); `quader admin storage restore-versions` or a new upload, then back up |
| `QuaderBackupVerifyFindings` | C | The newest verification found missing, damaged or [unsigned](protect-backups.md) objects, or no complete backup | `GET /api/v1/system/backups/verifications`; take a backup; the target's lifecycle rules |
| `QuaderBackupTargetBehind` | C | The newest backup in the target was past its overdue bound when verified | The runs against `quader backup list`; the target's lifecycle rules, the backup's login ([verify](backup-and-restore.md#check-that-a-backup-restores)) |
| `QuaderBackupVerifyStale` | W | No recent verification | The CronJob `quader-backup-verify` and its last pod; exit `2` naming H-555: its login may not write the record |
| `QuaderBackupCheckFailed` | C | A declared platform protection does not hold; `check` names it | `quader admin backup check` ([point in time](backup-and-restore.md#restore-to-a-point-in-time)) |
| `QuaderDatabaseBaseBackupStale` | C | No base backup is younger than the recovery window | The backup tool's last runs; take one |
| `QuaderDatabaseRecoveryWindowShort` | W | The oldest recoverable point entered the window | [Retention](protect-backups.md#watch-postgresqls-base-backups) |
| `QuaderDatabaseBaseBackupUnwatched` | W | `value` names the expression without metric | [Scrape it](protect-backups.md#watch-postgresqls-base-backups) |
| `QuaderRevocationJournalBacklog` | W | Journal entries wait over 15 minutes | Workers on queue `journal`; the object store; write access to `_journal/` |
| `QuaderRevocationJournalQuarantined` | C | A change could not be journaled | The shipper's log; repair the change and back up again |

### Vulnerability scanning

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderVulnerabilityDataStale` | W | A source has not synced within `vulnerabilities.stale_after` | The last error on [Advisory sources](../security/vulnerability-sources.md#check-that-it-works); a worker claims the queue `vuln` and reaches port 443 |
| `QuaderVulnerabilitySyncFailing` | W | Three sync runs in a row failed | As above; `shrink_refused` or `archive_digest_mismatch`: check the source before `acceptShrink` |
| `QuaderVulnerabilitySyncWorkerLost` | W | A sync's worker died, none succeeded in six hours (`worker_lost`) | The workers' restarts (`OOMKilled`) and memory |
| `QuaderVulnerabilityEvaluationFailing` | W | An evaluation failed or lost its worker, none succeeded in six hours | The job's error, the worker log |
| `QuaderVulnerabilityRecordsRejected` | W | A record crossed a size bound this week | The worker log; raise `max_record_size` if legitimate |
| `QuaderVulnerabilityRecordsInvalid` | W | Over 1 % of records failed validation in a day | The worker log, `an advisory record was rejected` |
| `QuaderVulnerabilityMaliciousRecordRejected` | C | A malicious-package record was rejected, so it flags nothing | The worker log |
| `QuaderVulnerabilityClaimedNameMalicious` | C | A malicious advisory names a name you treat as internal | `GET /api/v1/vulnerabilities/claimed-name-matches`; treat it as dependency confusion |
| `QuaderVulnerabilityImageScansFailing` | W | Images are scanned and none finishes | The codes of `quader_vuln_image_scans_total` |
| `QuaderVulnerabilityImageScannerUnavailable` | W | Scans were put off for half an hour | [The image scanner](#an-image-scanner-that-does-not-answer) |

### Malware scanning

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderMalwareFound` | W | A stored file holds malware; its downloads are refused | **Security audit › Malware** ([the finds](../security/malware-scanning.md#the-finds)) |
| `QuaderMalwareBacklog` | W | A file waits over an hour for scanning | More `malware-scanner-clamav` replicas, or more `config.malware.scanner.slots` and memory |
| `QuaderMalwareScannerUnavailable` | C | No scanner was reachable for 15 minutes | The pods' `/readyz?verbose=1`; `disk`: full or failing |
| `QuaderMalwareChecksOverdue` | W | Checks have been overdue for six hours | The capacity on **Settings › Malware scanning** |
| `QuaderMalwareDatabaseStale` | W | The signatures are older than `malware.database.stale_after` | `malware-updater-freshclam` and its egress ([Signature updates](../security/malware-scanning.md#signature-updates)) |
| `QuaderMalwareDatabaseMissing` | W | No database stored, or no worker ran `malware-scan`, for two hours | As above, and the workers |

### Signatures and signing

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderSignatureInvalid` | W | A signature does not match its content | `GET /api/v1/signatures/findings`; block the signer if needed ([Trust anchors](../security/signatures.md#trust-anchors)) |
| `QuaderSignatureBacklog` | W | A due signature has waited over an hour | A worker claims the queue `signatures`; the `signature-verify` jobs |
| `QuaderSignatureTrustRootStale` | W | Public Sigstore root not confirmed for 14 days | **Checked** and **Last failure** on **Settings › Signatures**; the egress to `signatures.trust_root.url` |
| `QuaderSignatureGatePending` | W | A verified-only repository answered `503 signature_check_pending` | Workers on the queues `signatures` and `index`, the remote's upstream |
| `QuaderSigningIdentityExpiring` | W | The signing certificate ends within 14 days, no successor announced | cert-manager: `kubectl describe certificate <fullname>-signing`. Uploaded: **Replace**, have the CA certify, **Upload certificate** ([Signing identity](../security/signatures.md#signing-identity)) |
| `QuaderSigningIdentityExpired` | C | It has ended; Quader signs nothing | Install a new identity at once |
| `QuaderSigningIdentityNotLoaded` | W | No worker holds the current identity's key | `refused` of `GET /api/v1/signing/identity`, the mount `/var/run/secrets/quader/signing/` |
| `QuaderSigningBacklog` | W | A local npm version has waited five minutes for its signature | A worker claims the queue `signing` |

### Remotes

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderMirrorFailing` | W | Three passes failed in a row | **Last error** of [the mirror's status](../administer/remote-repositories.md#the-status-of-a-mirror) |
| `QuaderMirrorStale` | W | Over an hour behind | A worker claims the queue `mirror`; a rate limit, a reached bound, or **No bound** (needs a scope or limit) |
| `QuaderFetchQueueFull` | W | A remote's downloads waited in vain for a fetch slot (`503 fetch_queue_timeout`) | A slow upstream holds slots. Else raise what `bound` names: `repository`, `limits.maxConcurrentFetches`; `replica`, `config.proxy.max_concurrent_fetches` or `packages` replicas |

### Bastions

| Alert | Sev. | Means | Do |
|---|---|---|---|
| `QuaderBastionCallersPooled` | W | No address of the Bastion is listed: callers share one budget and block | [List the address](../bastion/set-up-a-bastion.md#the-addresses-a-bastion-connects-from) |
| `QuaderBastionCatalogueFailing` | W | Parts of its web pages stay old | [The Bastion's card](../bastion/run-a-bastion.md#its-state-on-the-card) |
| `QuaderBastionForbiddenBehaviour` | C | Its token did what no Bastion does; `reason` names it | [What to do](../bastion/run-a-bastion.md#when-a-bastion-does-what-no-bastion-does) |
| `QuaderBastionSuspicious` | W | A Bastion behaves unusually: `over_limits`, `checks_refused`, `address` | [What to do](../bastion/run-a-bastion.md#it-behaves-unusually) |
| `QuaderBastionAttackPassing` | W | Somebody attacks through it: `over_throughput`, `names_walked`, `credentials_tried` | [What to do](../bastion/run-a-bastion.md#an-attack-passes-through-it) |

[The alerts of `quader-bastion`](../bastion/run-a-bastion.md#alerts).

## An image scanner that does not answer

The worker calls a `vuln-scanner-<tool>` pod per image, which pulls the image and the advisory database from the scan listener of the
`packages` pods over mutual TLS. A postponed scan retries after a minute, spending no attempt.
`quader_vuln_image_scans_total` counts the codes:

| Code | Cause | Do |
|---|---|---|
| `scanner_unavailable` | No ready scanner pod, or the worker's certificate lacks `client auth` or its Service name | `kubectl describe pod`: Trivy's `Init:ImagePullBackOff` cannot pull `trivy.image`; the check `vulnScanner…` names the reason |
| `registry_unavailable` | The scanner cannot reach port 8082 of `packages`, or its certificate is refused there | NetworkPolicies, the `packages` pods, the scanner's certificate names |
| `pull_refused` | The scan token was refused | The key rings of worker and `packages`, the nodes' clocks |
| `database_loading` | No pod holds the database in use yet | Minutes after a new database; for long, `kubectl logs <pod> -c database` |
| `scanner_busy` | Every slot is taken | Raise `vulnScanner<Tool>.replicaCount` |
| `scanner_disk_failed` | A pod could not write its spool | The pod's `spool` volume and node |
| `scanner_versions_differ` | Two analyser versions answer during a rollout | Nothing; the scans repeat |

A certificate refused on a link must list `TLS Web Client Authentication` beside server authentication
([TLS](tls-and-certificates.md#the-links-of-the-image-scanning)).

## A signing key believed taken

1. Install a new identity with a new key first; with cert-manager, delete the Secret `<fullname>-signing`.
2. After the switch, **Retire** the old one under **Previous identities** of **Admin area › Settings › Signatures**: its key leaves
   npm's keys, none of its signatures is served, and Quader signs again what it signed.
3. Have the CA revoke the old certificate; find how the key left (the `signing.*` audit events, who reads the Secret).

## Without an alert

| You see | Cause | Do |
|---|---|---|
| A `503` without `X-Request-Id` | The ingress or a proxy: no ready endpoint | The pods, the Service |
| `kubectl drain` waits on a PodDisruptionBudget | A role's other replica is not ready | Find why; never delete the budget. Check **Not drain-safe** first |
| A pod `Terminating` past its grace period | The node or kubelet does not act | Only if the node is gone: `kubectl delete pod <pod> --grace-period=0 --force` |
| Connection errors on every drain | The drain delay is shorter than the ingress's endpoint removal | Raise `health.shutdown_drain_delay` and [the grace period](maintenance.md#shutdown-and-node-drains) |
| A replica **Lost without draining** | It crashed, was `OOMKilled`, lost its node, or cannot reach PostgreSQL | `kubectl get pod <name>`: gone, nothing; alive, its `/readyz?verbose=1` and log; `OOMKilled`, more memory |
| Uploads answer `503` about the spool, an index **Failed** without room, or a pod is `Evicted` | The spool volume is full | `quader_spool_used_bytes{kind}` says what holds it, the log who holds half. Raise `spool.sizeLimit` (or the role's), then **Rebuild all indexes**; for scanner pods `vulnScanner<Tool>.spool.sizeLimit`, `database.sizeLimit` |
| `502 upstream_item_too_large` naming the spool | The file exceeds `storage.spool.max_bytes`; the tab **Downloads** names the value | [Large files](storage.md#large-files) |
| A new certificate or revocation list in the Secret, the old one used | The kubelet has not synced, or the file does not load | Wait for the sync; the error log. Stored-secret key files need a restart |
| A revoked client certificate is admitted | Not its issuer's list, or an open connection | The log names the lists loaded |
| Encrypted reads fail with the reason `destroyed_key` | A replica still configures a connection whose keys were destroyed | Remove the element everywhere; other connections rewrite the copies |
| A `gc` job counts `refused`, or the log warns of a refused delete | Object Lock or a bucket policy denies it | Grant it or let it end; each run retries |
| A mirror shows **Waiting** or a pass hangs | A rate limit, or the queue `mirror` is not claimed | **Run a pass now**, **Pause**; cancel a hanging `mirror-pass` job on the Jobs tab |

Failed upgrades: [Upgrade](upgrades.md).
