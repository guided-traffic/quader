{{/*
The alerts of the PrometheusRule (R-HA-045) as a YAML list, before disabledAlerts is applied. Names are
stable. Rendered: the alerts of the vulnerability scanning (R-VULN-024), the two of the mirror mode (R-OPS-046,
Q-OPS-160, Q-OPS-171), QuaderBlobMissing (R-HA-024, Q-STOR-152), QuaderBlobCorrupt and
the rows of R-HA-045's table: the general ones, the object-store alerts per connection (storage.md R-STOR-060, Q-HA-391, Q-HA-393),
QuaderStorageUnknownKey (storage.md R-STOR-088: records of storage keys the database lacks, never destroyed_key),
QuaderDeletionsPaused (a deletion pause older than a day, R-HA-025), QuaderBackupCheckFailed (the platform check task backup-check, R-HA-023), the three on
PostgreSQL's base backups (R-HA-023), QuaderRevocationJournalBacklog (R-HA-054, per
connection), QuaderAuditEventsDropped (R-OPS-015, by reason), QuaderLocalAdministratorSignedIn and QuaderSecurityKeyCounterStalled (R-AUTH-048) and the six QuaderBackup* alerts of the backup runs (R-BAK-014): every alert of the table. An alert whose metric a
package of the several connections has not registered yet stays silent, as every alert does on a series that is absent. The six of the malware scanning (R-MAL-026) render while config.malware.enabled, the three
of the signatures on artifacts (R-SIG-039) while config.signatures.enabled, the four of the signing identity (R-SIG-057) while config.signing.enabled.

The six alerts of the backup runs are rendered only while backup.enabled is true (Q-HA-17): without the CronJob no run
ever succeeds, and the clause of QuaderBackupStale for a backup that never succeeded would fire one interval after every
installation that leaves the backup off. QuaderBackupCheckFailed and the journal's alerts do not depend on it: the platform
check and the journal serve the platform restore too.

The backup alerts handle the gauges that have no series until the event happened (Q-OPS-180): QuaderBackupFailed reads
the last success as "or vector(0)", and QuaderBackupStale has a clause for a success that never was: no series for
longer than config.backup.expected_interval, which the chart reads for the window, because the alert has no series to
read the interval from before the first success.

The three alerts on PostgreSQL's base backups (R-HA-023, Q-HA-35010, Q-HA-51880) are rendered while config.backup.recovery_window is declared,
which is their bound, each with the value it reads while that is not empty: QuaderDatabaseBaseBackupStale with
metrics.prometheusRule.baseBackupTimestamp, QuaderDatabaseRecoveryWindowShort with metrics.prometheusRule.firstRecoverabilityPoint, and
QuaderDatabaseBaseBackupUnwatched once with each, told apart by the label value. Quader does not see base backups, so the expressions read
metrics of the backup tool; where one has no series, the third alert says so instead of staying silent.

QuaderDatabaseRecoveryWindowShort compares the oldest recoverable point of each pod with that pod's own history: a cluster of another name begins
one of its own. The zeros of a cluster without a base backup are left out inside the subquery, so that a first base backup is no
step forward and a 0 between two values hides none. The outer max makes one alert of all pods.

Every selector is scoped to the namespace of the release, because one Prometheus can scrape several
installations and a max() over all of them would blend their states. A scrape through the Prometheus
operator (the chart's ServiceMonitor, or a PodMonitor) always carries the namespace label.

The stale threshold is config.vulnerabilities.stale_after, the value the binary reads (default 24h), so that
the alert and the report banner agree (R-VULN-004). It is a duration parsed by quader.seconds.
*/}}
{{- define "quader.rules.all" -}}
{{- $ns := printf "namespace=%q" .Release.Namespace -}}
{{- $roles := printf "%s-(api|packages|worker|vuln-scanner-grype|vuln-scanner-trivy|malware-scanner-clamav)(-.*)?" (include "quader.fullname" .) -}}
{{- $stale := include "quader.seconds" (dict "key" "config.vulnerabilities.stale_after" "value" (dig "vulnerabilities" "stale_after" "24h" .Values.config)) -}}
{{- $interval := include "quader.seconds" (dict "key" "config.backup.expected_interval" "value" (dig "backup" "expected_interval" "24h" .Values.config)) -}}
{{- $verifyInterval := include "quader.seconds" (dict "key" "config.backup.verify_expected_interval" "value" (dig "backup" "verify_expected_interval" "24h" .Values.config)) -}}
{{- $window := toString (default "0s" (dig "backup" "recovery_window" "0s" .Values.config)) -}}
{{- $windowSeconds := div (include "quader.durationMs" (dict "key" "config.backup.recovery_window" "value" (ternary "0s" $window (eq $window "0"))) | int64) 1000 -}}
{{- $baseBackup := tpl (default "" .Values.metrics.prometheusRule.baseBackupTimestamp) . | trim -}}
{{- $firstPoint := tpl (default "" .Values.metrics.prometheusRule.firstRecoverabilityPoint) . | trim -}}
{{- $malwareStale := include "quader.seconds" (dict "key" "config.malware.database.stale_after" "value" (dig "malware" "database" "stale_after" "48h" .Values.config)) -}}
- alert: QuaderReplicasNotReady
  expr: min by (deployment) (kube_deployment_status_replicas_available{ {{ $ns }},deployment=~{{ $roles | quote }} }) < 2
  for: 5m
  labels:
    severity: critical
  annotations:
    summary: The Deployment {{ "{{ $labels.deployment }}" }} has fewer than two available replicas.
    description: A role or pool with fewer than two available replicas has no redundancy, and a node drain or a rollout takes it away (R-HA-001, R-HA-059). Look at the pods of the Deployment, their readiness (GET /readyz?verbose=1) and the events. Needs kube-state-metrics. A Deployment scaled to one replica by choice fires too.
- alert: QuaderDatabaseUnreachable
  expr: sum(rate(quader_db_retries_total{ {{ $ns }},kind="connection" }[1m])) > 0 and sum(rate(quader_http_requests_total{ {{ $ns }},code="503" }[1m])) > 0
  for: 2m
  labels:
    severity: critical
  annotations:
    summary: The replicas keep retrying their connection to PostgreSQL and answer 503.
    description: The primary is unreachable beyond the retry budget (database.retry, R-HA-009, R-HA-015), or the pooler in front of it is. Check the PostgreSQL primary, the Service that points to it and the pooler, and the database check of GET /readyz?verbose=1.
- alert: QuaderObjectStoreUnreachable
  expr: min(quader_storage_s3_circuit_open{ {{ $ns }} }) == 1
  for: 2m
  labels:
    severity: critical
  annotations:
    summary: Every replica has the circuit of every object-store connection open.
    description: Blob reads and writes fail on all replicas, because no connection answers (R-STOR-060, R-HA-010, Q-HA-391). Metadata and cached content that does not need the store still answer. Check each connection's endpoint, its certificate and the credentials in its Secret; quader_storage_s3_circuit_open names the connection.
- alert: QuaderObjectStoreConnectionUnreachable
  expr: min by (connection) (quader_storage_s3_circuit_open{ {{ $ns }} }) == 1 unless on () (min(quader_storage_s3_circuit_open{ {{ $ns }} }) == 1)
  for: 2m
  labels:
    severity: warning
  annotations:
    summary: Every replica has the circuit of the object-store connection {{ "{{ $labels.connection }}" }} open, while another connection answers.
    description: Uploads and reads go to the other connections; blobs that only this connection holds answer 503, and its gaps queue up for the reconciliation, which copies them once it answers (R-STOR-053, R-STOR-055, R-STOR-056, Q-HA-391). Check the connection's endpoint, its certificate, its credentials and its provider's status. With one connection this alert never fires; QuaderObjectStoreUnreachable does.
- alert: QuaderObjectStoreUnreachableSingleReplica
  expr: max by (connection) (quader_storage_s3_circuit_open{ {{ $ns }} }) == 1 and min by (connection) (quader_storage_s3_circuit_open{ {{ $ns }} }) == 0
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: The circuit of the object-store connection {{ "{{ $labels.connection }}" }} is open on some replicas and closed on others.
    description: The connection is reachable from part of the replicas, so the cause is on the path of the affected pods (a node, a network policy, DNS, an egress rule), not the store (R-STOR-060, R-HA-010). Compare the pods by the label pod on quader_storage_s3_circuit_open with this connection.
- alert: QuaderStorageReplicationBacklog
  expr: max by (connection) (quader_storage_reconcile_queue_oldest_seconds{ {{ $ns }} }) > 3600 unless on (connection) (max by (connection) (quader_storage_connection_filling{ {{ $ns }} }) == 1)
  for: 30m
  labels:
    severity: warning
  annotations:
    summary: A blob has waited more than an hour for its copy on the connection {{ "{{ $labels.connection }}" }}.
    description: The oldest gap the reconciliation has queued for this connection is older than an hour, and the connection is not filling (R-STOR-056, Q-HA-393). Until it is copied, such a blob lies on fewer connections than configured. Look at the circuit of the connection, the task storage-reconcile, quader_storage_reconcile_failures_total by reason and storage.reconcile.bytes_per_second.
- alert: QuaderStorageCopyDamaged
  expr: max by (connection) (quader_storage_copies{ {{ $ns }},state=~"missing|corrupt" }) > 0
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: The connection {{ "{{ $labels.connection }}" }} holds a missing or corrupt copy that has not been repaired for an hour.
    description: A read or the scrub found a copy gone or with other bytes, and the reconciliation has not rewritten it from another connection (R-STOR-055, R-STOR-027). The blob is still served from its other copies. The counts come from the hourly storage summary. Check the reconciliation's failures for this connection and whether another connection holds the blob; the tab Storage of System status in the admin area shows the connection's damaged copies, and GET /api/v1/storage/damaged-blobs?scope=copies lists each copy with its blob's items.
- alert: QuaderStorageScrubBehind
  expr: max by (connection) (quader_storage_scrub_overdue_copies{ {{ $ns }} }) > 0
  for: 6h
  labels:
    severity: warning
  annotations:
    summary: Copies on the connection {{ "{{ $labels.connection }}" }} have not been read whole within its scrub period.
    description: The scrub reads every copy once within the connection's scrub_period (R-STOR-027); copies past it may hold damage nobody has seen. Check the hourly scrub task, storage.scrub.run_duration and the connection's scrub_bytes_per_second against its size.
- alert: QuaderStorageConnectionDetached
  expr: max by (connection) (quader_storage_connection_detached{ {{ $ns }} }) == 1
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: The connection {{ "{{ $labels.connection }}" }} holds copies but no replica has it in its configuration.
    description: Its element was removed from config.storage.connections without a drain (R-STOR-051). Its copies count for no blob, and the blobs only it holds answer 503. Put the element back, drain it with drain true and remove it once it is drained, or forget it with quader admin storage forget-connection.
- alert: QuaderStorageUnknownKey
  expr: sum by (connection) (increase(quader_storage_encrypted_read_failures_total{ {{ $ns }},reason="unknown_key" }[5m])) > 0
  for: 10m
  labels:
    severity: critical
  annotations:
    summary: Reads of the encrypted connection {{ "{{ $labels.connection }}" }} meet records of storage keys the database does not hold.
    description: Storage keys are missing and the copies they wrapped are unreadable until the export of the storage keys is imported (storage.md R-STOR-082, R-STOR-088). The database was restored to a point before a connection or a generation existed, or its rows were lost. Import the latest export with quader admin storage keys import <file> in a pod of the release; the reads then open the copies again without a restart. Reads fall over to another connection's copy meanwhile. A destroyed key (reason destroyed_key) does not fire this alert.
- alert: QuaderDatabasePoolSaturated
  expr: histogram_quantile(0.95, rate(quader_db_pool_acquire_duration_seconds_bucket{ {{ $ns }},db_pool="request" }[5m])) > 0.1
  for: 10m
  labels:
    severity: warning
  annotations:
    summary: A replica waits more than 100 ms for a connection of its request pool (95th percentile).
    description: The request pool, or every server connection of the request pooler, is busy (R-HA-016). If the database CPU is idle while the wait grows, raise database.pool.max_conns within the connection budget; otherwise the database is the limit. quader_db_pool_canceled_acquires_total counts the waits that ended in 503 database_timeout.
- alert: QuaderControlConnectionWaits
  expr: histogram_quantile(0.95, rate(quader_db_pool_acquire_duration_seconds_bucket{ {{ $ns }},db_pool="control" }[5m])) > 1
  # Ten minutes on the five-minute window: the window keeps a burst for five minutes after it, so the waits went on for five
  # (R-OPS-046, Q-OPS-425); the PostgreSQL switchovers of a node rotation do not fire it.
  for: 10m
  labels:
    severity: warning
  annotations:
    summary: A replica waits more than a second for its control connection (95th percentile).
    description: The loops that readiness and job ownership depend on (change-log poll, database check, registry heartbeat, job heartbeats) wait for the one control connection (Q-HA-20). If this goes on, the invalidation and database checks fail on every replica (R-OPS-046). Check the pooler endpoint of the control connection and the database latency.
- alert: QuaderJobsStuck
  expr: max(quader_jobs_oldest_queued_age_seconds{ {{ $ns }} }) > 900
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: A queued job has been waiting for more than 15 minutes.
    description: The queue is not being claimed or the workers are behind (R-ARCH-016). Check that worker pods are ready and claim the queue named by the label kind of the series, and the jobs list on System status. The series is read from PostgreSQL by every replica, so it keeps reporting while no worker runs.
- alert: QuaderLeaseLost
  expr: increase(quader_lease_lost_total{ {{ $ns }} }[15m]) > 3
  labels:
    severity: warning
  annotations:
    summary: The singleton task {{ "{{ $labels.task }}" }} lost its lease more than three times in 15 minutes.
    description: The worker that holds the lease loses its session connection to PostgreSQL repeatedly (R-HA-006, R-ARCH-017), so the task moves between replicas or stops. Look for a pooler in transaction mode on the session endpoint, idle-session timeouts and connection resets between the worker and the database.
- alert: QuaderMixedVersions
  expr: count(count by (version) (quader_build_info{ {{ $ns }} })) > 1
  for: 2h
  labels:
    severity: warning
  annotations:
    summary: Replicas of more than one Quader version have been running for two hours.
    description: A rolling upgrade is stuck, or a Deployment was left on an old image. Compare the label version of quader_build_info by pod and the image of each Deployment.
- alert: QuaderSpoolNearlyFull
  expr: max by (role) (sum without (kind) (quader_spool_used_bytes{ {{ $ns }} }) / (sum without (kind) (quader_spool_used_bytes{ {{ $ns }} }) + quader_spool_free_bytes{ {{ $ns }} })) > 0.9
  for: 10m
  labels:
    severity: warning
  annotations:
    summary: The spool of a replica is more than 90 percent used.
    description: What the spool holds is more than nine times what its volume has left; the label role names the unit (R-STOR-004, Q-OPS-237). The label kind of quader_spool_used_bytes says what holds the spool, and the warning in the log of the replica names a caller that holds half of it or more. On api, packages and worker the spool holds running uploads and fetched files, and new ones are refused with 503 once the budget or the minimum free space is exceeded; on vuln-scanner-grype and vuln-scanner-trivy it holds the images being scanned, and a scan that does not fit is put off (scanner_busy, spool_too_small). Raise spool.sizeLimit of the role or of vulnScannerGrype or vulnScannerTrivy, or lower config.storage.spool.max_bytes; look for uploads or scans that do not end.
- alert: QuaderTLSCertificateExpiring
  expr: min by (kind, listener, name) (quader_tls_certificate_expiry_timestamp_seconds{ {{ $ns }} }) - time() < 14 * 86400 > 0
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: A TLS certificate {{ "{{ $labels.name }}" }} ({{ "{{ $labels.kind }}" }}) ends within 14 days.
    description: Its renewal has not reached the file; Quader loads a renewed certificate without a restart (R-ARCH-035), and serves this one past its end, which verifying clients refuse (H-66). Check that cert-manager renews the Certificate (kubectl describe certificate) and that the Secret is mounted; quader_tls_reload_errors_total counts a renewal that did not load.
- alert: QuaderTLSCertificateExpired
  expr: min by (kind, listener, name) (quader_tls_certificate_expiry_timestamp_seconds{ {{ $ns }} }) - time() < 0
  labels:
    severity: critical
  annotations:
    summary: A TLS certificate {{ "{{ $labels.name }}" }} ({{ "{{ $labels.kind }}" }}) has ended and is still served.
    description: Clients that verify the certificate refuse every connection it serves (H-66). Renew it at once (kubectl describe certificate, the issuer's state); Quader loads the new one without a restart (R-ARCH-035).
- alert: QuaderTLSRevocationListStale
  expr: min by (kind, listener, name) (quader_tls_revocation_list_next_update_timestamp_seconds{ {{ $ns }} }) - time() < 0
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: A revocation list in {{ "{{ $labels.name }}" }} (listener {{ "{{ $labels.listener }}" }}) is past its next update.
    description: The list stays in use, so a certificate its CA revoked since is still admitted (R-ARCH-035, H-67). Look at what writes the Secret with the revocation list, and whether the CA has issued a newer one; quader_tls_reload_errors_total counts a newer file that did not load.
- alert: QuaderClientCertificateExpiring
  expr: min by (name) (quader_client_certificate_expiry_timestamp_seconds{ {{ $ns }} }) - time() < 14 * 86400
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: The client certificate {{ "{{ $labels.name }}" }} for upstreams ends within 14 days or has ended.
    description: The remote repositories that name it present it to their upstreams, which refuse it once it has ended (502 upstream_tls_failed, R-REPO-034, Q-OPS-485). A certificate is never changed; store the renewed one under a new name in Admin area › Settings › Client certificates, choose it in each remote repository the old one's page lists, then delete the old one.
- alert: QuaderUpstreamKeysExpiring
  expr: min by (format, repo) (quader_upstream_keys_expiry_timestamp_seconds{ {{ $ns }} }) - time() < 30 * 86400
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: The upstream keys of {{ "{{ $labels.repo }}" }} ({{ "{{ $labels.format }}" }}) end within 30 days or have ended.
    description: The remote repository verifies what its upstream signs with these keys (R-DEB-020, R-RPM-017). Put the archive's new key into the repository's settings beside the old one, compared with what the archive publishes; once the last key has ended, the remote serves its last index and takes no newer one.
- alert: QuaderVulnerabilityDataStale
  expr: time() - max by (source, ecosystem) (quader_vuln_source_last_success_timestamp_seconds{ {{ $ns }} }) > {{ $stale }}
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: The advisory data of {{ "{{ $labels.source }}" }} {{ "{{ $labels.ecosystem }}" }} is older than vulnerabilities.stale_after.
    description: No sync run of this source and ecosystem ended successfully within vulnerabilities.stale_after. Enforcement and evaluation continue on the stored data (R-VULN-024). A source that never synced has the value 0 and fires too. Check the worker pods, the task vuln-sync-osv, vuln-sync-kev, vuln-sync-eol or vuln-sync-epss, and the egress to the source.
- alert: QuaderVulnerabilitySyncFailing
  expr: max by (source, ecosystem) (quader_vuln_source_consecutive_failures{ {{ $ns }} }) >= 3
  labels:
    severity: warning
  annotations:
    summary: Three consecutive sync runs of {{ "{{ $labels.source }}" }} {{ "{{ $labels.ecosystem }}" }} failed.
    description: The last error is in GET /api/v1/vulnerabilities/sources and in the audit event vulnerability.source.failed (R-VULN-024). The data is not refreshed until a run succeeds.
- alert: QuaderVulnerabilityRecordsRejected
  expr: sum by (source, ecosystem) (increase(quader_vuln_sync_records_total{ {{ $ns }},result="rejected" }[7d])) > 0
  labels:
    severity: warning
  annotations:
    summary: Advisory records of {{ "{{ $labels.source }}" }} {{ "{{ $labels.ecosystem }}" }} were rejected by a size bound within the last seven days.
    description: A record above a bound of one entry is not applied, and a record that was stored before keeps its older copy; the package it names may be missing from the data. A record that lists more versions than the size holds is applied without the rest (R-VULN-004, Q-VULN-16500). Records that fail validation are the result "invalid" and do not fire this alert. The worker logs each one at WARN with its entry, size and limit. If a legitimate record is too large, raise vulnerabilities.sources.osv.max_record_size.
- alert: QuaderVulnerabilityRecordsInvalid
  expr: |-
    sum by (source, ecosystem) (increase(quader_vuln_sync_records_total{ {{ $ns }},result="invalid" }[24h])) >= 10
    and
    sum by (source, ecosystem) (increase(quader_vuln_sync_records_total{ {{ $ns }},result="invalid" }[24h]))
    / sum by (source, ecosystem) (increase(quader_vuln_sync_records_total{ {{ $ns }},result=~"written|skipped|rejected|invalid" }[24h])) > 0.01
  labels:
    severity: warning
  annotations:
    summary: More than 1 percent of the advisory records of {{ "{{ $labels.source }}" }} {{ "{{ $labels.ecosystem }}" }} failed validation within a day.
    description: At least ten records, and more than one percent of those the sync processed in 24 hours, failed the rules of R-VULN-006 and were not applied; a record that was stored before keeps its older copy. A single record that fails is only counted and logged. Look at the worker log (message "an advisory record was rejected", attribute reason) for the first (R-VULN-004, Q-VULN-122).
- alert: QuaderVulnerabilityMaliciousRecordRejected
  expr: sum by (source, ecosystem) (increase(quader_vuln_sync_records_total{ {{ $ns }},result="rejected_malicious" }[7d])) > 0
  labels:
    severity: critical
  annotations:
    summary: A malicious-package advisory record of {{ "{{ $labels.source }}" }} {{ "{{ $labels.ecosystem }}" }} was rejected, by a bound or by validation, within the last seven days.
    description: The record named MAL-... is not applied, so the package it names is not flagged or blocked by it (R-VULN-004, Q-VULN-122). Find the entry in the worker log (message "an advisory record was rejected"); the cause is the bound of one entry (its size) or a rule of R-VULN-006 (it failed validation).
- alert: QuaderVulnerabilityClaimedNameMalicious
  expr: max(quader_vuln_claimed_name_matches{ {{ $ns }},kind="malicious" }) > 0
  labels:
    severity: critical
  annotations:
    summary: A malicious-package advisory names a package name that this installation treats as internal.
    description: Look at GET /api/v1/vulnerabilities/claimed-name-matches. A public package of that name exists, which is how a dependency-confusion attempt looks (R-VULN-010, R-VULN-024).
- alert: QuaderVulnerabilityImageScansFailing
  expr: sum(increase(quader_vuln_image_scans_total{ {{ $ns }},result!~"scanned|no_database" }[1h])) > 0 and (sum(increase(quader_vuln_image_scans_total{ {{ $ns }},result="scanned" }[1h])) or vector(0)) == 0
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: Container images are being scanned without one scan finishing.
    description: Images whose scan does not finish show the evaluation scan_failed and are not reported as clean (R-VULN-034). The codes are the results of quader_vuln_image_scans_total; a repository page names the code per image in GET /api/v1/packages/{packageId}/versions/{version}/vulnerabilities.
- alert: QuaderVulnerabilityImageScannerUnavailable
  expr: sum(increase(quader_vuln_image_scans_total{ {{ $ns }},result=~"scanner_unavailable|registry_unavailable|pull_refused" }[30m])) > 0 and (sum(increase(quader_vuln_image_scans_total{ {{ $ns }},result="scanned" }[30m])) or vector(0)) == 0
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: Image scans are put off because the scanner or its pull cannot work, and none finishes.
    description: For half an hour scans were put off for a reason of the installation, not of an image, and no scan finished (R-VULN-041, Q-VULN-162). A put-off scan spends no attempt, so it never shows as scan_failed. scanner_unavailable is no ready scanner pod or a refused handshake (the worker's certificate must allow client authentication); registry_unavailable is a scanner that cannot reach the scan listener of packages on 8082; pull_refused is a scan token the scan listener refused (a key ring that differs between the worker and packages, or a clock more than a minute off).
- alert: QuaderVulnerabilityEvaluationFailing
  expr: sum(increase(quader_jobs_completed_total{ {{ $ns }},kind="vuln-evaluate",outcome=~"failed|reaped" }[6h])) > 0 and (sum(increase(quader_jobs_completed_total{ {{ $ns }},kind="vuln-evaluate",outcome="succeeded" }[6h])) or vector(0)) == 0
  labels:
    severity: warning
  annotations:
    summary: An evaluation of the stored packages against the advisory data failed, and none succeeded within six hours.
    description: The job vuln-evaluate spent its attempts or lost its worker (R-VULN-011, R-VULN-024). Findings stay on the advisory data of the last evaluation that finished, and the packages it was to evaluate stay pending. The job list on System status names the job's error; the worker log names what it failed on.
- alert: QuaderVulnerabilitySyncWorkerLost
  expr: sum by (kind) (increase(quader_jobs_completed_total{ {{ $ns }},kind=~"vuln-sync-osv|vuln-sync-osv-full|vuln-sync-kev|vuln-sync-eol|vuln-sync-epss|vuln-sync-trivy-db|vuln-sync-grype-db",outcome="reaped" }[6h])) > 0 unless on (kind) (sum by (kind) (increase(quader_jobs_completed_total{ {{ $ns }},kind=~"vuln-sync-osv|vuln-sync-osv-full|vuln-sync-kev|vuln-sync-eol|vuln-sync-epss|vuln-sync-trivy-db|vuln-sync-grype-db",outcome="succeeded" }[6h])) > 0)
  labels:
    severity: warning
  annotations:
    summary: A run of the advisory sync {{ "{{ $labels.kind }}" }} lost its worker, and no run of it succeeded within six hours.
    description: The worker died during the run (killed for its memory, lost with its node) and the reaper ended the attempt once its lease ran out (R-ARCH-016, R-VULN-024). The source carries the failure worker_lost (Q-VULN-16510). Look at the worker pods' restarts and their last state (OOMKilled), and at their memory against the full import of the largest ecosystem.
{{- if include "quader.malwareOn" . }}
- alert: QuaderMalwareFound
  expr: sum(increase(quader_malware_scans_total{ {{ $ns }},result=~"infected|malicious" }[1h])) > 0
  labels:
    severity: warning
  annotations:
    summary: A stored file was found to hold malware within the last hour.
    description: The security dashboard lists the file with the signature ClamAV or Quader's model check named, and its downloads are refused (R-MAL-002, R-MAL-024, R-MAL-044). An auditor looks at it there and releases a false find; the audit event malware.found names the blob and its repository.
- alert: QuaderMalwareDatabaseStale
  expr: max(quader_malware_database_age_seconds{ {{ $ns }} }) > {{ $malwareStale }}
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: The malware scan's signature database is older than malware.database.stale_after.
    description: Scanning goes on with the database in use, and malware published since it was built is not found (R-MAL-010, R-MAL-026). The settings page of the malware scanning names the last failure of the task malware-sync-db; check the Deployment malware-updater-freshclam, its row on the System page and its egress to database.clamav.net, or, without internet, deploy the files of cvdupdate to the repository malware.database.repository names (R-MAL-012). Before the first version is stored QuaderMalwareDatabaseMissing speaks instead.
- alert: QuaderMalwareDatabaseMissing
  expr: max(quader_malware_database_age_seconds{ {{ $ns }} }) == 0
  for: 2h
  labels:
    severity: warning
  annotations:
    summary: No malware signature database has been stored for two hours, so nothing is scanned.
    description: The task malware-sync-db has never stored a version (R-MAL-010, R-MAL-026); no scan runs, new content stays pending, and where only checked artifacts can be downloaded it is refused. Check the Deployment malware-updater-freshclam, its row on the System page, its metric quader_malware_updater_database_age_seconds and its egress to database.clamav.net, or, without internet, deploy the files of cvdupdate to the repository malware.database.repository names (R-MAL-012). Fires too when no worker has run the job malware-scan for two hours.
- alert: QuaderMalwareScannerUnavailable
  expr: max(quader_malware_controller_capacity{ {{ $ns }} }) == 0 and on() sum(quader_malware_backlog{ {{ $ns }} }) > 0
  for: 15m
  labels:
    severity: critical
  annotations:
    summary: The scan controller reaches no malware scanner replica that can take a call, while scans wait.
    description: For a quarter of an hour the scan controller of the job malware-scan saw no replica it could call (R-MAL-038, R-MAL-026) and holds back; new content stays pending, and where only checked artifacts can be downloaded it is refused after the wait. The malware scanners' headless Service lists no ready pod, or every replica rests after failing (no connection, a refused handshake, no clamd, busy). A malware scanner is not ready until it loaded a signature database (GET /readyz?verbose=1 of the pod says database); quader_malware_controller_replicas shows the replicas by state, the worker's log line "a malware scanner replica rests" the code.
- alert: QuaderMalwareChecksOverdue
  expr: max(quader_malware_checks{ {{ $ns }},age="overdue" }) > 0
  for: 6h
  labels:
    severity: warning
  annotations:
    summary: Malware checks have been due longer than the rescan settings allow; the scanning falls behind.
    description: Verdicts whose scan pressure reached the cycle stay unscanned past overdue_after for six hours (R-MAL-037, R-MAL-038). The scanners do not keep up with what presses; compare the scan controller's capacity and the seconds its slots were held within the hour on Admin area, Settings, Malware scanning, then raise malwareScannerClamav's replicas, or config.malware.scanner.slots with malwareScannerClamav.resources.limits.memory, which has to hold them, or stretch the rescan settings.
- alert: QuaderMalwareBacklog
  expr: max(quader_malware_oldest_pending_seconds{ {{ $ns }} }) > 3600
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: A stored file has waited more than an hour for its malware scan.
    description: The malware scanners do not keep up with what is stored, or calls are put off (R-MAL-004, R-MAL-026). quader_malware_backlog shows the due rows by lane; raise malwareScannerClamav.replicaCount, or config.malware.scanner.slots with malwareScannerClamav.resources.limits.memory, which has to hold them, or look at the codes of quader_malware_scans_total.
{{- end }}
{{- if include "quader.signaturesOn" . }}
- alert: QuaderSignatureInvalid
  expr: sum(increase(quader_signatures_checks_total{ {{ $ns }},result="invalid" }[1h])) > 0
  labels:
    severity: warning
  annotations:
    summary: A signature on a stored artifact was found invalid within the last hour.
    description: The signature does not match the content it signs, or its chain or key does not verify it, so the artifact's badge says Invalid signature (R-SIG-003, R-SIG-039). The content was changed after signing, or the signature was made for other content or forged. The audit event signature.invalid names the signature, its subject and the repositories that hold it; quader_signatures_invalid counts the invalid signatures still attached to something.
- alert: QuaderSignatureBacklog
  expr: max(quader_signatures_oldest_pending_seconds{ {{ $ns }} }) > 3600
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: A signature has waited more than an hour for its check.
    description: The job signature-verify does not keep up with what is stored, or does not run (R-SIG-011, R-SIG-039). quader_signatures_backlog shows the due signatures by priority. Check that a worker claims the queue signatures (jobs.workers.signatures), the object store, and quader_signatures_checks_total by result; raise config.signatures.concurrency if checks finish but too slowly.
- alert: QuaderSignatureTrustRootStale
  expr: max(quader_signatures_trust_root_age_seconds{ {{ $ns }} }) > 1209600
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: Quader could not confirm for 14 days that the public Sigstore trusted root and npm's registry keys in use are current.
    description: With config.signatures.trust_root.refresh true, no refresh of the task signature-trust-root has succeeded for 14 days (a refresh that finds no newer root succeeds too), so certificate authorities, logs and keys that Sigstore and npm added since may be unknown, and their signatures read Signed · signer not trusted (R-SIG-017, R-SIG-039). The admin page of the signatures and the audit event signature.trust_root.failed name why; check the worker's egress to config.signatures.trust_root.url. With refresh false, the release's snapshot is older than 14 days (H-1170); upgrade, point trust_root.url at a TUF mirror of your own, or disable the alert.
- alert: QuaderSignatureGatePending
  expr: sum(increase(quader_signatures_download_wait_seconds_count{ {{ $ns }},outcome="pending" }[15m])) > 0
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: Clients of a repository that serves only verified artifacts get 503 because the signature checks do not keep up.
    description: Downloads from repositories that serve only artifacts with a verified signature waited for the checks of their signatures and got 503 signature_check_pending, because the checks or the background fetch of a remote's signatures did not decide within config.signatures.gate.download_wait (R-SIG-067, R-SIG-075). Check that a worker claims the queues signatures and index (jobs.workers), the alert QuaderSignatureBacklog, quader_signatures_backlog and the upstream of the remote; Docker and ansible-galaxy do not retry the 503 themselves (H-1200).
{{- end }}
{{- if include "quader.signingOn" . }}
- alert: QuaderSigningIdentityExpiring
  expr: min(quader_signing_identity_not_after_seconds{ {{ $ns }},state="current" }) - time() < 14 * 86400 unless on() count(quader_signing_identity_not_after_seconds{ {{ $ns }},state="announced" }) > 0
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: The certificate of Quader's signing identity ends within 14 days and no successor is announced.
    description: When it ends, Quader signs nothing and its attestations stop verifying (R-SIG-045, R-SIG-057). With the Helm values, check that cert-manager renews the Certificate <fullname>-signing (kubectl describe certificate) and that its issuer still issues code signing; a renewal is announced within config.signing.identity.reload_interval. With an uploaded identity, an administrator creates a new key in Admin area › Settings › Signatures and uploads the certificate the CA issues for it (docs/manual/operate/runbook.md).
- alert: QuaderSigningIdentityExpired
  expr: min(quader_signing_identity_not_after_seconds{ {{ $ns }},state="current" }) - time() < 0
  labels:
    severity: critical
  annotations:
    summary: The certificate of Quader's signing identity has ended; Quader signs nothing.
    description: Local npm versions published from now on carry no registry signature and npm audit signatures reports them missing; no attestation is made, and those made with this certificate stop verifying (R-SIG-045, R-SIG-057). Install a new identity at once (the Helm values or Admin area › Settings › Signatures); the job signs what waited (docs/manual/operate/runbook.md).
- alert: QuaderSigningIdentityNotLoaded
  expr: max(quader_signing_identity_loaded{ {{ $ns }} }) == 0 and on() count(quader_signing_identity_not_after_seconds{ {{ $ns }},state="current" }) > 0
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: No worker holds the key of the current signing identity.
    description: An identity is current, but no worker could load its key, so the job signing leaves its work due (R-SIG-049, R-SIG-057). For the Helm values, the worker pods mount the Secret at /var/run/secrets/quader/signing/ and the admin page shows a refused pair of the files with its reason; for an uploaded identity, the key ring of the workers must open signing_identities.sealed_key (quader admin secrets status). A worker started during an announce period holds only the new key until the switch.
- alert: QuaderSigningBacklog
  expr: max(quader_signing_oldest_due_seconds{ {{ $ns }},kind="npm" }) > 300
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: A local npm version has waited more than five minutes for Quader's registry signature.
    description: The job signing does not keep up or does not run (R-SIG-049, R-SIG-057); until a version is signed, npm audit signatures reports it missing. Check that a worker claims the queue signing (jobs.workers.signing), quader_signing_identity_loaded and quader_signing_operations_total by result; raise config.signing.concurrency if operations finish but too slowly.
{{- end }}
- alert: QuaderMirrorFailing
  expr: max by (repo) (quader_mirror_consecutive_failures{ {{ $ns }} }) >= 3
  labels:
    severity: warning
  annotations:
    summary: The mirror {{ "{{ $labels.repo }}" }} has failed three pass attempts in a row.
    description: The last error is in GET /api/v1/projects/{projectKey}/repositories/{repoKey}/mirror and in the audit event mirror.pass_failed (R-REPO-053, R-REPO-057). The pass in progress stays, and the dispatch continues it after the back-off; a complete pass resets the count. A paused mirror is not reported.
- alert: QuaderMirrorStale
  expr: time() - max by (repo) (quader_mirror_next_pass_timestamp_seconds{ {{ $ns }} }) > 3600
  for: 30m
  labels:
    severity: warning
  annotations:
    summary: The mirror {{ "{{ $labels.repo }}" }} is more than an hour behind its schedule.
    description: Its next pass was due an hour ago and nothing started it, or the pass in progress has not written for an hour. No process claims the queue mirror, the passes are held back by a rate limit that lasts hours, the job is lost (R-REPO-053, R-REPO-054), or the mirror reads a well-known upstream without a bound and does not run (state unbounded, R-REPO-052). Check the pods that claim the queue, the status of the repository and quader_mirror_pending_packages. A paused mirror is not reported.
- alert: QuaderFetchQueueFull
  expr: sum by (repo, bound) (increase(quader_remote_fetch_slot_refusals_total{ {{ $ns }},bound=~"replica|repository" }[15m])) > 10
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: Downloads through the remote {{ "{{ $labels.repo }}" }} wait in vain for a free fetch slot.
    description: "Fetches through {{ "{{ $labels.repo }}" }} waited their whole time for a slot and were answered 503 fetch_queue_timeout. bound replica: the replica's slots (config.proxy.max_concurrent_fetches, of which one repository gets at most a quarter); repository: the remote's limits.maxConcurrentFetches, divided among the replicas that fetch for clients (R-REPO-040). Look at the pace of the upstream first; then raise the limit that is named, or add replicas of packages. Refusals of a single caller at its own part of the slots are not counted here."
- alert: QuaderBlobMissing
  expr: sum(increase(quader_storage_blobs_damaged_total{ {{ $ns }},status="missing" }[1h])) > 0
  labels:
    severity: critical
  annotations:
    summary: The object store has lost the object of at least one blob within the last hour.
    description: A read found no object behind a blob row and marked the blob missing (R-HA-024, R-STOR-027). The replicas log every such blob with its digest ("the object of a blob is missing from the object store") and every cached item of a remote repository with its repository and path. A remote repository fills its items again from the upstream; a file of a local repository answers 503 content_unavailable until its object is restored or the same content is uploaded again. Check the bucket, its lifecycle rules and who else writes to it.
- alert: QuaderBlobCorrupt
  expr: sum(increase(quader_storage_blobs_damaged_total{ {{ $ns }},status="corrupt" }[1h])) > 0
  labels:
    severity: critical
  annotations:
    summary: No connection holds at least one blob whole any more, found within the last hour.
    description: Every copy of the blob that a read or the scrub reached had other bytes or another size, so the blob is corrupt (R-STOR-052, R-STOR-027). Downloads of it answer 503 content_unavailable. The replicas log the digest. A remote repository fetches it again from the upstream; a file of a local repository needs its object restored (restore-versions, a backup) or the same content uploaded again. Check who writes to the buckets.
- alert: QuaderGCStale
  expr: time() - max(quader_gc_last_success_timestamp_seconds{ {{ $ns }} }) > 172800
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: No garbage-collection run has ended successfully for more than two days.
    description: The tasks gc and gc-full do not finish (R-STOR-025). Blobs that nothing references stay in the object store until a run succeeds. The series exists after the first successful run of a worker process, so a worker that never completed a run reports nothing. Check the jobs of the task and the object store.
- alert: QuaderDeletionsPaused
  expr: time() - max(quader_deletions_paused_since_timestamp_seconds{ {{ $ns }} }) > 86400
  labels:
    severity: warning
  annotations:
    summary: Deletions have been paused for more than a day.
    description: The deletion pause (R-HA-025) stops garbage collection, the orphan sweep, the cleanup rules, the untagged image retention, the remote cache cleanup and a drain from deleting anything, so storage only grows. A post-restore, a restore onto existing blob stores (R-BAK-025) or quader admin maintenance pause-deletions set it. Settings › Storage says since when and why; once the restored installation is verified and the installation that wrote the blob stores before is stopped for good, an instance administrator ends it there with Resume deletions, or with quader admin maintenance resume-deletions.
- alert: QuaderBackupCheckFailed
  expr: min(quader_backup_check_ok{ {{ $ns }} }) == 0
  for: 1h
  labels:
    severity: critical
  annotations:
    summary: A platform protection that the installation declares does not hold.
    description: The task backup-check (R-HA-023) found that the point-in-time recovery of PostgreSQL or the versioning of the blob bucket that backup.recovery_window and backup.object_versioning declare is missing, or that the grace period of the garbage collection does not cover the window. The label check names it (archive_mode, archive_outcome, object_versioning, noncurrent_expiry, grace_period); quader admin backup check prints the reason. A check the credential may not read, or that is not declared, has no series and does not fire.
{{- if and (gt $windowSeconds 0) $baseBackup }}
- alert: QuaderDatabaseBaseBackupStale
  expr: {{ printf "time() - (%s) > %d" $baseBackup $windowSeconds | quote }}
  for: 1h
  labels:
    severity: critical
  annotations:
    summary: The newest base backup of PostgreSQL is older than the declared recovery window, or there is none.
    description: 'The backup tool''s metric gives the newest base backup a time further back than config.backup.recovery_window, or 0 because none was taken yet (R-HA-023). A restore to a point in time starts from a base backup and replays every WAL segment after it, so it takes ever longer, and without a base backup it is not possible. Look at the backup tool''s schedule and its last runs (CloudNativePG: the ScheduledBackup and Backup objects of the cluster) and take a base backup now. metrics.prometheusRule.baseBackupTimestamp holds the expression this alert reads.'
{{- end }}
{{- if and (gt $windowSeconds 0) $firstPoint }}
- alert: QuaderDatabaseRecoveryWindowShort
  expr: {{ printf "max((time() - (%[1]s)) < %[2]d and (%[1]s) > min_over_time(((%[1]s) > 0)[8d:1h]))" $firstPoint $windowSeconds | quote }}
  for: 1h
  labels:
    severity: warning
  annotations:
    summary: The oldest point PostgreSQL can be recovered to has moved inside the declared recovery window.
    description: 'The backup tool''s metric gives an oldest recoverable point younger than config.backup.recovery_window, and that point moved forward within the last eight days (R-HA-023). A restore to a time before it is not possible. Known causes: the backup tool''s retention is shorter than the window, base backups were deleted, or PostgreSQL was recovered into a cluster of the same name, whose archive begins anew; after such a recovery the alert ends by itself, at the latest after eight days. Look at the backup tool''s retention and its list of base backups. metrics.prometheusRule.firstRecoverabilityPoint holds the expression this alert reads.'
{{- end }}
{{- if and (gt $windowSeconds 0) $baseBackup }}
- alert: QuaderDatabaseBaseBackupUnwatched
  expr: {{ printf "absent(%s)" $baseBackup | quote }}
  for: 1h
  labels:
    severity: warning
    value: baseBackupTimestamp
  annotations:
    summary: No metric tells how old the newest base backup of PostgreSQL is.
    description: The installation declares config.backup.recovery_window, and for an hour this Prometheus has held no series for metrics.prometheusRule.baseBackupTimestamp, so no alert would tell that base backups stopped (R-HA-023). The default reads the metric of the Barman Cloud plugin of CloudNativePG in the namespace of the release. Have this Prometheus scrape the PostgreSQL pods, and name their namespace in the expression if it is another one; or set the expression to the metric of your backup tool; or set it to an empty string if base backups are watched elsewhere.
{{- end }}
{{- if and (gt $windowSeconds 0) $firstPoint }}
- alert: QuaderDatabaseBaseBackupUnwatched
  expr: {{ printf "absent(%s)" $firstPoint | quote }}
  for: 1h
  labels:
    severity: warning
    value: firstRecoverabilityPoint
  annotations:
    summary: No metric tells how far back PostgreSQL can be recovered.
    description: The installation declares config.backup.recovery_window, and for an hour this Prometheus has held no series for metrics.prometheusRule.firstRecoverabilityPoint, so no alert would tell that the recovery window became shorter (R-HA-023). The default reads the metric of the Barman Cloud plugin of CloudNativePG in the namespace of the release. Have this Prometheus scrape the PostgreSQL pods, and name their namespace in the expression if it is another one; or set the expression to the metric of your backup tool; or set it to an empty string if the window is watched elsewhere.
{{- end }}
- alert: QuaderRevocationJournalBacklog
  expr: max by (connection) (quader_revocation_journal_pending{ {{ $ns }} }) > 0
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: Entries of the revocation journal have waited for shipping to an object-store connection for 15 minutes.
    description: The outbox grows while a connection is out and ships afterwards, so a backlog of 15 minutes means the shipper does not write the _journal/ prefix of the connection in the label connection, or writes slower than entries arrive (R-HA-054, storage.md R-STOR-059). A restore taken now would replay a journal that lacks those entries, and a revocation among them would not be applied again. Check that worker pods are ready, the object store alerts, the shipper's log records and the write access of the connection's credential to the prefix.
- alert: QuaderRevocationJournalQuarantined
  expr: sum(increase(quader_revocation_journal_quarantined_total{ {{ $ns }} }[1h])) > 0
  labels:
    severity: critical
  annotations:
    summary: A change could not be written to the revocation journal and was set aside.
    description: An outbox row that cannot be encoded is moved to system_state.journal_quarantined so that it does not block the shipping of the rows behind it (R-HA-054). Any increase means that a change, possibly a revocation, is missing from the journal, and a restore from a backup or a platform restore would not apply it again. quader admin post-restore prints the quarantined rows; read the shipper's log records for the row and its error, repair or re-create the change, and take a new backup.
- alert: QuaderAuditEventsDropped
  expr: sum by (reason) (increase(quader_audit_events_dropped_total{ {{ $ns }} }[1h])) > 0
  labels:
    severity: critical
  annotations:
    summary: Access events did not reach the audit table within the last hour ({{ "{{ $labels.reason }}" }}).
    description: 'The events are in the log stream only (records with log audit), so the audit trail in the database lacks them (R-OPS-015). buffer_full: PostgreSQL did not take the batches for longer than audit.async_buffer holds; check QuaderDatabaseUnreachable and the database latency, and raise audit.async_buffer for longer outages. refused: the table refused the row, and the app log''s error "audit: an event the table refuses was dropped" names the event and the error; a replica creates a missing month''s partition itself, so what is left is a replica clock months off or an event the table''s checks refuse. shutdown: a drain ended before PostgreSQL took the buffer; the replica exits before most scrapes see this, so its app log''s warning "audit events are not reaching the table" holds the count.'
- alert: QuaderLocalAdministratorSignedIn
  expr: sum(increase(quader_auth_attempts_total{ {{ $ns }},method="breakglass",outcome="success" }[1h])) > 0
  labels:
    severity: warning
  annotations:
    summary: The local administrator signed in within the last hour.
    description: The local administrator, the one account outside OIDC, meant for recovery, opened a session (R-AUTH-014, R-AUTH-048). Expected while you run a recovery; otherwise treat it as an incident. The audit log's auth.breakglass.login events (outcome warning) name the source address, the session and, with security keys declared, the key that signed in (details.securityKey). End the sessions with quader admin break-glass end-sessions, rotate the password Secret, take a declared key that may be lost out of auth.break_glass.security_keys, and keep the account disabled once an OIDC administrator exists.
- alert: QuaderSecurityKeyCounterStalled
  expr: sum(increase(quader_auth_security_key_counter_stalled_total{ {{ $ns }} }[1h])) > 0
  labels:
    severity: critical
  annotations:
    summary: A security key of the local administrator signed in with a signature counter that did not grow, within the last hour.
    description: The signature counter of a declared security key of the local administrator did not grow over the highest one Quader has stored (R-AUTH-048). A key counts every signature, so two devices that hold the same key show themselves this way; a key that was reset or a counter the vendor keeps badly do too. The sign-in was not refused. The audit log's auth.breakglass.login events with details.signatureCounter not_grown name the key (details.securityKey) and the source address. If the sign-in was not yours, take the key out of auth.break_glass.security_keys, which ends its sessions, and rotate the password Secret. Passkeys that keep no counter never fire this.
- alert: QuaderValkeyUnavailable
  expr: max(quader_valkey_available{ {{ $ns }} }) == 0
  for: 2m
  labels:
    severity: critical
  annotations:
    summary: Every replica runs without Valkey.
    description: Every replica reports its valkey check degraded (R-HA-057, INV-12). Rate limits fall back to per-replica shares, flights run without the cross-replica lock and cache invalidation relies on the change-log poll. A failover of the primary lasts well below two minutes; check the Sentinels, the primary and the credentials.
- alert: QuaderValkeyUnavailableSingleReplica
  expr: min(quader_valkey_available{ {{ $ns }} }) == 0 and max(quader_valkey_available{ {{ $ns }} }) == 1
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: Some replicas have lost Valkey while others have it.
    description: The cause is on the path of the affected pods, not Valkey (a node, a network policy, DNS) (R-HA-057). Compare the pods by the label pod on quader_valkey_available and read the reason of the valkey check in GET /api/v1/system/replicas.
- alert: QuaderValkeySentinelsDegraded
  expr: min(quader_valkey_sentinels_reachable{ {{ $ns }} }) < 2
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: A replica reaches fewer than two Sentinels.
    description: Without a majority of three Sentinels no failover can be elected (R-HA-056). The gauge counts the answers to a probe of every configured Sentinel (R-HA-057). Check the Sentinel pods and the path from the replica to each of them.
- alert: QuaderValkeyFailoverFlapping
  expr: max(max_over_time(quader_valkey_primary_changes_total{ {{ $ns }} }[1h]) - min_over_time(quader_valkey_primary_changes_total{ {{ $ns }} }[1h])) > 2
  labels:
    severity: warning
  annotations:
    summary: The Valkey primary changed more than twice within an hour.
    description: Failovers repeat (Q-OPS-15). Look at the Valkey pods (restarts, memory, the node), the Sentinels' down-after-milliseconds against the network latency, and the log records "valkey primary changed".
- alert: QuaderValkeyPrimaryDisagreement
  expr: max(quader_valkey_primary_views{ {{ $ns }} }) > 1
  for: 5m
  labels:
    severity: critical
  annotations:
    summary: Replicas name different Valkey primaries.
    description: At least one replica is bound to a demoted primary (Q-OPS-15, R-ARCH-031), so locks, rate limits and cache signals are split between two servers. The registry in GET /api/v1/system/replicas shows each replica's primary; a restart of the replica that names the old one rebinds it.
- alert: QuaderBastionCallersPooled
  expr: sum by (bastion) (increase(quader_bastion_forwarded_requests_total{ {{ $ns }},egress="none" }[15m])) > 0
  for: 15m
  labels:
    severity: warning
  annotations:
    summary: The callers of the Bastion {{ "{{ $labels.bastion }}" }} count as one address.
    description: "The registration lists no address its Bastion connects from (R-BAS-017, H-2291), so the main installation does not believe the client address it forwards: all its callers share one anonymous budget, one failed-credential throttle and one block, and the audit log names the Bastion's address. Open the Bastion's card under Admin area, Bastions; it shows the address of each replica's last contact and adds it with one click. A Bastion at an address missing from a list raises QuaderBastionSuspicious instead."
- alert: QuaderBastionCatalogueFailing
  expr: sum by (bastion) (increase(quader_bastion_catalogue_failed_units_total{ {{ $ns }} }[2h])) > 0
  for: 3h
  labels:
    severity: warning
  annotations:
    summary: Parts of the public web interface of the Bastion {{ "{{ $labels.bastion }}" }} are not brought up to date.
    description: For three hours runs of the job bastion-catalogue have not rendered some packages or repositories of the Bastion's public catalogue whole (R-BAS-105). The Bastion shows each one without the part that failed, for at most an hour as it was, or not at all; its downloads are decided by the main installation as ever. See the Bastion's card under Admin area, Bastions, which names each one, what failed and when Quader tries again. The worker's log has each error, "a unit of a Bastion's public catalogue was not rendered".
- alert: QuaderBastionForbiddenBehaviour
  expr: max by (bastion, reason) (quader_bastion_sign_open{ {{ $ns }},kind="certain" }) == 1
  labels:
    severity: critical
  annotations:
    summary: "The Bastion {{ "{{ $labels.bastion }}" }} did something no Bastion does ({{ "{{ $labels.reason }}" }})."
    description: "The main installation refuses such a call or works on as before; nothing is disabled by itself (R-BAS-9350). Open its card under Admin area, Bastions; it names what was seen and what was expected. If nobody was testing, disable the Bastion there, give it a new token, invalidate the old one and rebuild its pods. The alert ends when an administrator acknowledges the sign."
- alert: QuaderBastionSuspicious
  expr: max by (bastion, reason) (quader_bastion_sign_open{ {{ $ns }},kind="likely" }) == 1
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: "The Bastion {{ "{{ $labels.bastion }}" }} behaves unusually ({{ "{{ $labels.reason }}" }})."
    description: "It may have a harmless cause. Open its card under Admin area, Bastions; it names what was seen and what was expected. The alert ends when an administrator acknowledges the sign, or 24 hours after it was last seen."
- alert: QuaderBastionAttackPassing
  expr: max by (bastion, reason) (quader_bastion_sign_open{ {{ $ns }},kind="through" }) == 1
  for: 5m
  labels:
    severity: warning
  annotations:
    summary: "An attack passes through the Bastion {{ "{{ $labels.bastion }}" }} ({{ "{{ $labels.reason }}" }})."
    description: "It can come from a client outside; the Bastion itself need not be the cause. Open its card under Admin area, Bastions; it names what was seen and what was expected. Look at the addresses it blocks and at its flood limits before you disable it. The alert ends when an administrator acknowledges the sign, or 24 hours after it was last seen."
{{- if .Values.backup.enabled }}
- alert: QuaderBackupStale
  expr: time() - max(quader_backup_last_success_timestamp_seconds{ {{ $ns }} }) > 1.5 * max(quader_backup_expected_interval_seconds{ {{ $ns }} }) or (max(absent(quader_backup_last_success_timestamp_seconds{ {{ $ns }} })) and on() max(quader_backup_expected_interval_seconds{ {{ $ns }} } offset {{ $interval }}s))
  labels:
    severity: critical
  annotations:
    summary: The last successful backup is older than one and a half times backup.expected_interval, or none has succeeded in a whole interval.
    description: No create run has ended successfully within 1.5 times config.backup.expected_interval, the condition of the overdue mark in the API and the UI (R-BAK-014). On an installation whose first backup never succeeded the alert fires one expected interval after the replicas first reported. Look at GET /api/v1/system/backups, the CronJob (suspended? missed its starting deadline?) and its Jobs, and the log of the last pod.
- alert: QuaderBackupFailed
  expr: max(quader_backup_last_failure_timestamp_seconds{ {{ $ns }} }) > (max(quader_backup_last_success_timestamp_seconds{ {{ $ns }} }) or vector(0))
  labels:
    severity: critical
  annotations:
    summary: The newest backup run failed and no backup has succeeded since.
    description: A create run ended failed or abandoned, or its lease expired in an active state, after the last success (R-BAK-014). A run interrupted by a drain does not count. The alert resolves with the next success. The cause is in GET /api/v1/system/backups (error code) and the log of the Job's pod; the exit codes are in R-BAK-013.
- alert: QuaderBackupRunningLong
  expr: max(quader_backup_running_seconds{ {{ $ns }} }) > 0.5 * max(quader_backup_expected_interval_seconds{ {{ $ns }} })
  labels:
    severity: warning
  annotations:
    summary: A backup or delete run has been active for more than half of backup.expected_interval.
    description: The run holds the slot of the target and pins blobs against garbage collection while it lasts (R-BAK-007, R-BAK-010). A first backup of a large installation takes long; a run that makes no progress ends itself after config.backup.stall_timeout. Look at the progress in GET /api/v1/system/backups and the log of the pod.
- alert: QuaderBackupGlobalHoldLong
  expr: max(quader_backup_gc_hold{ {{ $ns }},mode="all" }) == 1
  for: 30m
  labels:
    severity: warning
  annotations:
    summary: A backup has held garbage collection for all blobs for 30 minutes.
    description: The hold mode all stops the collection of every blob while a backup run opens its snapshot or writes its pins (R-BAK-007). It is meant to last minutes. Look at the active run in GET /api/v1/system/backups; a run that is stuck ends itself after config.backup.stall_timeout.
- alert: QuaderBackupSourceDamage
  expr: max(quader_backup_source_blobs_damaged{ {{ $ns }} }) > 0
  labels:
    severity: critical
  annotations:
    summary: The newest successful backup found blobs of the installation damaged or missing.
    description: The backup could not copy the objects of these blobs correctly (R-BAK-009, R-BAK-014), so a restore of it lacks them. The list is in the result of the run (GET /api/v1/system/backups) and the log. Restore the objects from the bucket's versions or upload the content again, then take a new backup.
- alert: QuaderBackupVerifyFindings
  expr: max(quader_backup_last_verify_findings{ {{ $ns }} }) > 0
  labels:
    severity: critical
  annotations:
    summary: The newest verification of the backup target found missing, damaged or mismatching objects, or no complete backup.
    description: quader backup verify exited 5 (R-BAK-019, R-BAK-014). The findings are in GET /api/v1/system/backups/verifications and the log of the verify pod; a target without a complete backup is one finding. A backup with findings may not restore; take a new one and look at the target (lifecycle rules, deletions, a credential that can delete).
{{- if not .Values.backup.verify.suspend }}
- alert: QuaderBackupVerifyStale
  expr: time() - (max(quader_backup_last_verify_timestamp_seconds{ {{ $ns }} }) > 0) > 1.5 * max(quader_backup_verify_expected_interval_seconds{ {{ $ns }} }) or (max(quader_backup_last_verify_timestamp_seconds{ {{ $ns }} }) == 0 and on() max(quader_backup_verify_expected_interval_seconds{ {{ $ns }} } offset {{ $verifyInterval }}s))
  labels:
    severity: warning
  annotations:
    summary: The newest verification of the backup target is older than one and a half times backup.verify_expected_interval, or none was recorded in a whole interval.
    description: No verification of the target ended completed or failed within 1.5 times config.backup.verify_expected_interval (Q-BAK-85), so nothing has checked lately that the target holds the backups the run table records. A verification killed before its end records nothing. Look at the CronJob <fullname>-backup-verify (suspended? missed its starting deadline?), its Jobs and the log of the last pod; a pod that exits 2 naming H-555 holds a database login that may not write backup_verification.
- alert: QuaderBackupTargetBehind
  expr: max(quader_backup_last_verify_timestamp_seconds{ {{ $ns }} }) - max(quader_backup_verified_snapshot_timestamp_seconds{ {{ $ns }} }) > 1.5 * max(quader_backup_expected_interval_seconds{ {{ $ns }} })
  labels:
    severity: critical
  annotations:
    summary: The newest backup in the target was older than one and a half times backup.expected_interval when it was last verified.
    description: The verification lists the target itself and does not trust the run table (Q-BAK-85, H-555), so its newest complete backup is the newest backup a restore can use. Successes that the run table records but the target does not hold point at a target that was emptied or replaced, a lifecycle rule, or a backup login that records what it did not write. Compare GET /api/v1/system/backups/verifications with the stored backups of the summary and quader backup list.
{{- end }}
{{- end }}
{{- end -}}

{{/* The names of every alert the chart can render, for the check of disabledAlerts. */}}
{{- define "quader.rules.names" -}}
{{- toJson (list "QuaderReplicasNotReady" "QuaderDatabaseUnreachable" "QuaderObjectStoreUnreachable" "QuaderObjectStoreConnectionUnreachable" "QuaderObjectStoreUnreachableSingleReplica" "QuaderStorageReplicationBacklog" "QuaderStorageCopyDamaged" "QuaderStorageScrubBehind" "QuaderStorageConnectionDetached" "QuaderStorageUnknownKey" "QuaderDatabasePoolSaturated" "QuaderControlConnectionWaits" "QuaderJobsStuck" "QuaderLeaseLost" "QuaderMixedVersions" "QuaderSpoolNearlyFull" "QuaderTLSCertificateExpiring" "QuaderTLSCertificateExpired" "QuaderTLSRevocationListStale" "QuaderClientCertificateExpiring" "QuaderUpstreamKeysExpiring" "QuaderVulnerabilityDataStale" "QuaderVulnerabilitySyncFailing" "QuaderVulnerabilityRecordsRejected" "QuaderVulnerabilityRecordsInvalid" "QuaderVulnerabilityMaliciousRecordRejected" "QuaderVulnerabilityClaimedNameMalicious" "QuaderVulnerabilityImageScansFailing" "QuaderVulnerabilityImageScannerUnavailable" "QuaderVulnerabilityEvaluationFailing" "QuaderVulnerabilitySyncWorkerLost" "QuaderMalwareFound" "QuaderMalwareDatabaseStale" "QuaderMalwareDatabaseMissing" "QuaderMalwareScannerUnavailable" "QuaderMalwareChecksOverdue" "QuaderMalwareBacklog" "QuaderSignatureInvalid" "QuaderSignatureBacklog" "QuaderSignatureTrustRootStale" "QuaderSignatureGatePending" "QuaderSigningIdentityExpiring" "QuaderSigningIdentityExpired" "QuaderSigningIdentityNotLoaded" "QuaderSigningBacklog" "QuaderMirrorFailing" "QuaderMirrorStale" "QuaderFetchQueueFull" "QuaderBlobMissing" "QuaderBlobCorrupt" "QuaderGCStale" "QuaderDeletionsPaused" "QuaderBackupCheckFailed" "QuaderDatabaseBaseBackupStale" "QuaderDatabaseRecoveryWindowShort" "QuaderDatabaseBaseBackupUnwatched" "QuaderRevocationJournalBacklog" "QuaderRevocationJournalQuarantined" "QuaderAuditEventsDropped" "QuaderLocalAdministratorSignedIn" "QuaderSecurityKeyCounterStalled" "QuaderValkeyUnavailable" "QuaderValkeyUnavailableSingleReplica" "QuaderValkeySentinelsDegraded" "QuaderValkeyFailoverFlapping" "QuaderValkeyPrimaryDisagreement" "QuaderBastionCallersPooled" "QuaderBastionCatalogueFailing" "QuaderBastionForbiddenBehaviour" "QuaderBastionSuspicious" "QuaderBastionAttackPassing" "QuaderBackupStale" "QuaderBackupFailed" "QuaderBackupRunningLong" "QuaderBackupGlobalHoldLong" "QuaderBackupSourceDamage" "QuaderBackupVerifyFindings" "QuaderBackupVerifyStale" "QuaderBackupTargetBehind") -}}
{{- end -}}
