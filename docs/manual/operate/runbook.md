# Runbook

This page is for the operator who has an alert or an unhappy user in front of them. Each entry starts from what you see, says what it means and what to do, and says when to hand over. It points to the page that explains a mechanism in full rather than repeating it.

## Start here

| Look at | How | What it answers |
|---|---|---|
| The pods | `kubectl -n quader get pods,pdb` | Is a role down, restarting or stuck in `Terminating`; would a drain be blocked |
| One replica's own view | `/readyz?verbose=1` on the ops port (below) | Which check fails, with a fixed reason code and its latency; it works while PostgreSQL is down |
| **System status** | **Admin area › System › System status** ([System status](operations.md#system-status)) | Every replica, its state, failing and degraded checks, Valkey, scheduled tasks, recent jobs. It needs PostgreSQL |
| The request | `X-Request-Id` of the answer, the log record with that `trace_id` | What failed for this request ([Follow one request](operations.md#follow-one-request)) |
| A problem code | `GET /api/v1/problems/<code>`, no sign-in | The description of any code |

```shell
kubectl -n quader port-forward pod/quader-api-6f7c9d-x2k8p 8081:8081 &   # example: any pod of a role
curl -sk "https://localhost:8081/readyz?verbose=1" | jq .                # -k: the ops certificate names the Service, not localhost
```

Every answer of Quader on a client listener carries `X-Request-Id`. A `503` without it came from the ingress controller or another proxy in front of Quader, most often because the Service has no ready endpoints.

## PostgreSQL unavailable or failing over

**What you see.** `QuaderDatabaseUnreachable`. Clients get `503 database_unavailable` (or `database_timeout`, `authz_stale`) with `Retry-After`, after waiting for up to the retry budget. `/readyz?verbose=1` shows `database`, `schema` or `invalidation` failing or degraded. **System status** and sign-in need PostgreSQL and answer `503` themselves while it is gone, so use the ops port.

**What it means.** Quader holds everything durable in PostgreSQL and cannot serve without it. A switchover shorter than `health.database_outage_grace` (20 s) only shows as degraded; requests stall and are retried for up to `database.retry.max_elapsed` (30 s), and those that exceed it get `503`. A longer outage makes every replica unready, and the edge answers `503` itself. Liveness stays `200`, so nothing restarts, and readiness returns when PostgreSQL does. A write whose connection dropped after `COMMIT` is reported as `503` with its outcome unknown; repeating it is safe, because a repeat of the same content is a no-op.

**What to do.**

1. Do not restart Quader. A restart repairs nothing and discards the replicas' caches.
2. Check the primary, the Service that points to it and the pooler in front of it. On CloudNativePG, `kubectl cnpg status <cluster>`. Every replica unready for about 30 s after a switchover that itself took a few seconds, with `server login has been failing` in the replicas' logs, is a pooler at PgBouncer's default `server_login_retry`: set it to `1`. A pooler that logs `connect failed (age=15s)` during the switchover is at the default `server_connect_timeout`: set it to `5` ([Behind a transaction-mode pooler](configuration.md#behind-a-transaction-mode-pooler)).
3. Read `quader_db_retries_total` by `kind`: `connection` and `shutdown` are the outage itself, `read_only` is a demoted primary the pool reached, `too_many_connections` is the connection budget ([Scaling](operations.md#scaling-api-packages-and-worker)).
4. A pod that stays unready after PostgreSQL is back: read its `/readyz?verbose=1` and log for a wrong credential or CA in `secrets.database`, `secrets.databaseCA`.
5. With asynchronous replication a failover can lose the newest commits; Quader flushes the caches of what went backwards on its own, and there is no step for it. If the data is lost for good, see [Backup and restore](backup-and-restore.md).

**When to escalate.** To the team that runs PostgreSQL when the primary is not back within the retry budget. To the maintainers when PostgreSQL answers, the credentials are right, and the replicas stay unready: attach `/readyz?verbose=1` and the log.

## Valkey unavailable or failing over

**What you see.** `QuaderValkeyUnavailable`, `QuaderValkeyUnavailableSingleReplica`, `QuaderValkeySentinelsDegraded`, `QuaderValkeyFailoverFlapping` or `QuaderValkeyPrimaryDisagreement`. **System status** shows **Degraded** and the **Valkey** card. `/readyz` lists `valkey` as degraded, with a reason such as `connecting`, `no_sentinel`, `timeout`, `auth_failed` or `circuit_open`.

**What it means.** No client request fails: Valkey holds nothing that is the only copy. Until it returns, remote fetches are collapsed per replica only, rate limits fall back to a per-replica share, and changes reach other replicas through the change-log poll instead of an early message ([When a dependency is unavailable](operations.md#when-a-dependency-is-unavailable)). A Sentinel failover is automatic within Sentinel's `down-after-milliseconds` plus the failover; when the election of the remaining Sentinels is split, Sentinel starts the next failover only after twice its `failover-timeout`, and Quader runs degraded until then.

**What to do.**

1. Check the Sentinels and the primary, and that at least two Sentinels are reachable: below that no failover can be elected.
2. `QuaderValkeyUnavailableSingleReplica`: the cause is on the path of that pod (a node, a network policy, DNS). Compare the pods on `quader_valkey_available`, and delete the pod if the path does not heal.
3. `auth_failed` or `config_error`: a rotated credential or certificate does not match, or the ACL user lacks a command Quader needs (the log line `valkey configuration error` names `WRONGPASS`, `NOPERM` and the command, or the certificate). Running replicas keep working in degraded mode; new pods stay unready until `secrets.valkey`, `secrets.valkeyCA` or the ACL user is right, so a rollout stalls. A new pod waits up to `valkey.startup_answer_timeout` (30 s) for Valkey's answer; a pod that got none in that time becomes ready degraded and logs `valkey gave no answer within valkey.startup_answer_timeout`, and shows a wrong credential only when Valkey answers.
4. `QuaderValkeyPrimaryDisagreement`: a replica is bound to a demoted primary. `GET /api/v1/system/replicas` shows each replica's primary; restart the one that names the old one.
5. There is nothing to repair in Valkey afterwards.

**When to escalate.** To the team that runs Valkey when the failover above has had its time and Valkey is still gone, or when failovers repeat (`QuaderValkeyFailoverFlapping`): upstream load rises while the degraded mode lasts.

## The object store unavailable

**What you see.** `QuaderObjectStoreUnreachable` (every connection of `storage.connections`, on every replica), `QuaderObjectStoreConnectionUnreachable` (one connection on every replica, while another answers) or `QuaderObjectStoreUnreachableSingleReplica` (one connection on some replicas); the label `connection` names it. While another connection answers, uploads go to it and downloads read their copy there; only a blob that the failing connection alone holds answers `503 object_store_unavailable`, and uploads do so when fewer connections than `storage.replication.min_copies` answer. With every connection down, clients get `503 object_store_unavailable` on new uploads and on downloads of stored content, with `Retry-After`. Metadata, listings, the UI, sign-in, deletes and deduplicated uploads keep working, and replicas stay ready unless `health.require_object_store` is `true`.

**What it means.** Each replica has a circuit breaker per connection: after `storage.object_store.circuit_breaker.failure_threshold` (5) failures, that connection's requests fail fast and Quader takes the next one; when none is left, blob requests fail with `503` and a `Retry-After` of the breaker that probes first, at least 5 seconds. Expired or revoked credentials count as failures. The circuit closes by itself when the store answers. While every connection's circuit is open (with one connection: during its outage), garbage collection stops its object-store phase; while another connection answers, it deletes there and leaves the copy on the failing connection to that connection's orphan sweep (`quader_gc_copies_released_total`), which skips a connection whose circuit is open. An outage never turns into lost blobs, and no blob or copy is marked missing because of errors. A pod that starts during the outage stays not ready until the start check has passed on one connection without `drain: true` and every such connection has been tried once.

**What to do.**

1. [Storage](storage.md#connections) shows the connection as **Unreachable** on how many replicas. Check the endpoint, its certificate and the credential in the Secret of the connection the alert names. A warning line `the object store rejects the credential` names the credential source and the store's code.
2. For the single-replica alert, the cause is on the path of those pods: compare them on `quader_storage_s3_circuit_open` with that connection. Delete the pod if the path does not heal.
3. When the store is back, check that `quader_storage_s3_circuit_open` is `0`; uploads and downloads resume within the open duration plus a few seconds.
4. Objects that are really gone are a different entry: `QuaderBlobMissing` and [When the object store loses objects](operations.md#when-a-dependency-is-unavailable).

**When to escalate.** To the team that runs the store. To the maintainers when the store answers and the circuit does not close. `QuaderRevocationJournalBacklog` during the outage is expected and clears afterwards; if it does not, see the [Alerts](#alerts) below.

## Storage keys are missing

**What you see.** `QuaderStorageUnknownKey`; the label `connection` names an encrypted connection. Downloads of a blob that another connection also holds keep working; a blob that only this connection holds answers `503`. Nothing is marked damaged.

**What it means.** The objects of that connection carry records of storage keys the database does not hold: it was restored to a point before the connection or a generation of its key existed, or its rows of `storage_keys` were lost. The objects are sound; the keys are what is missing, and the export of the storage keys brings them back.

**What to do.**

1. Compare what the database holds with your latest export: `kubectl -n quader exec deploy/quader-api -- /usr/local/bin/quader admin storage keys export --connection <id>` prints the identifiers it has (or exits `2` when it has none); the export you kept beside the key ring lists the ones it had.
2. Import the export in a pod of the release, which holds the key ring: `kubectl -n quader exec -i deploy/quader-api -- /usr/local/bin/quader admin storage keys import /dev/stdin < quader-storage-keys.json` (an export of another installation needs `--other-installation`). It opens every key before it writes, adds what is missing, keeps what is equal and exits `2`, writing nothing, when the ring lacks a key the export was sealed with or the export does not fit the database.
3. The replicas learn the keys through the change log and read the copies again at once; no restart. `quader_storage_encrypted_read_failures_total{reason="unknown_key"}` stops growing, and the alert resolves within ten minutes.
4. Export again: `quader admin storage keys export > quader-storage-keys.json`, and keep the new file beside the key ring.

**When to escalate.** When no export holds the keys, the objects they wrapped on that connection cannot be read by Quader or by `quader admin storage offline`; what another connection holds is still served and the reconciliation copies it back to a new connection. To the maintainers when the import succeeds and the counter keeps growing.

## A read that meets a destroyed storage key

**What you see.** `quader_storage_encrypted_read_failures_total{reason="destroyed_key"}` grows for a connection, and the log has `a copy of a blob is damaged` with `status=corrupt` for that connection. Downloads keep working where another connection holds the blob. `QuaderStorageUnknownKey` does not fire: it counts only keys the database lacks.

**What it means.** An object of an encrypted connection carries a record whose storage key was destroyed with `quader admin storage keys destroy` ([Backup and restore](backup-and-restore.md), "Keep the keys"). Nothing brings that key back, so the read fell over to the next copy, the copy is marked `corrupt` and the reconciliation writes it anew from another connection. It happens only where a replica still has the destroyed connection in its configuration (one that started before the destruction and missed it; the command refuses while a live replica has the connection), or where someone put an object of the retired connection into a live connection's bucket.

**What to do.**

1. Find who destroyed which keys: the audit event `system.storage.keys_destroyed` names the connection and the key identifiers; `quader admin storage keys export --connection <id>` lists them with `"state": "destroyed"`.
2. Remove that connection's element from every replica's `storage.connections` and roll out. A replica that starts with the element stops with "the storage keys of connection … were destroyed on …; the id is retired for good; choose another id".
3. Watch the reconciliation repair the marked copies ([Storage](storage.md#availability)). A blob that no other connection holds is lost on Quader's side: restore it from a backup that holds it, or upload it again.
4. Do not import an older export to get the key back: the import skips every key of a connection whose keys were destroyed.

**When to escalate.** To the maintainers when `destroyed_key` appears for a connection for which no `system.storage.keys_destroyed` was written and no restore replayed one: a destroyed row without that event means the database was changed by hand.

## A node drain, and a replica that does not stop in time

**What you see.** `kubectl drain` waits with a message about a PodDisruptionBudget, or a pod stays in `Terminating`. A replica shows **draining** on **System status**, and the summary says **Replicas are being replaced**, which is no fault; **Not drain-safe** appears when a role has fewer than two ready replicas or all of them on one node. Clients see connection errors during drains, and long transfers are cut (`quader_http_transfers_cut_total`).

**What it means.** On `SIGTERM` a replica shuts down in a fixed order within its grace period ([Shutdown and node drains](operations.md#shutdown-and-node-drains)): `api.terminationGracePeriodSeconds` and `packages.terminationGracePeriodSeconds` 120, `worker.terminationGracePeriodSeconds` 300. Past the grace period the kubelet sends `SIGKILL`: open requests end, and a job's row is released when its lease of `jobs.lease_duration` (60 s) runs out, so another worker starts it again from its last checkpoint. Audit events still in the replica's buffer are lost ([Known limitations](limitations.md#audit-trail)). The PodDisruptionBudgets allow one disruption per role and evict unready pods without waiting. Backup and restore pods hold up no drain.

**What to do.**

1. Before you drain, check **Not drain-safe**. Scale the role, or wait until a second replica is ready on another node.
2. A drain that waits: `kubectl -n quader get pdb` shows which role has no disruption left. Find out why its other replica is not ready rather than deleting the budget.
3. A pod that exceeds its grace period: nothing to do but wait; the kubelet kills it. A second signal also ends a replica at once.
4. A pod that stays `Terminating` past its grace period means the node or the kubelet does not act. Force-delete it only when the node is really gone: `kubectl -n quader delete pod <pod> --grace-period=0 --force`.
5. Clients that see connection errors on every drain: raise `health.shutdown_drain_delay` above your ingress controller's endpoint removal time. The chart refuses a grace period shorter than the drain delay plus 15 s, so raise the grace period with it; `server.shutdown_timeout` follows.

**When to escalate.** To the platform team when a drain or a kill leaves a pod `Terminating` on a healthy node. To the maintainers when every drain exceeds the grace period with no long transfer running: attach the replica's log.

## Replicas shown as lost

**What you see.** On **System status** a replica is **lost** (in `GET /api/v1/system/replicas`, `"lost": true`), its leases are no longer listed, and the summary warns **Lost without draining** with its name and last heartbeat. The screen has no separate "stale" state: **lost** is what a stale heartbeat is called. The summary is red only when a role has no ready replica left.

**What it means.** The replica's row was last refreshed longer ago than `system.heartbeat_stale_after` (30 s), judged by PostgreSQL's clock, and the replica had not begun to drain. A clean shutdown deletes the row, and a replica stopped on purpose whose row was left behind (killed during its drain, or the deletion did not fit its grace period) has signed off: its row is in the state draining, is not shown once it is stale, and is removed by the next run of `replica-registry-prune`. A stopping replica retries both writes while PostgreSQL switches over, the mark until the end of its drain step and then with its heartbeat, the deletion for up to 15 s of its close phase. So a lost replica either died without a drain (a crash, an `OOMKilled`, a lost node), or is alive and cannot write its heartbeat, because it is cut off from PostgreSQL or its node is paused, or was stopped while PostgreSQL did not answer at any point of its shutdown. Its log says which: a stopping replica that could neither mark nor delete its row logs **replica row neither marked draining nor deleted** at error level before it stops, and a running one that cannot write its heartbeat logs **replica heartbeat not written for longer than system.heartbeat_stale_after** once the others list it as lost. A lost replica holds nothing: its locks ended with its session and its job leases expire. The task `replica-registry-prune`, which runs every ten minutes, removes a lost replica's row 24 hours after its last heartbeat.

**What to do.**

1. Match the name with `kubectl -n quader get pod <name>`. Is the pod gone: nothing to do, the row goes away by itself. A leftover row does not affect any request.
2. Is the pod still there: read `/readyz?verbose=1` and the log. A `database` check that fails means the pod is cut off from PostgreSQL ([PostgreSQL unavailable](#postgresql-unavailable-or-failing-over)).
3. Is the pod being killed for memory (`kubectl describe pod`: `OOMKilled`): raise `resources.limits.memory` of the role ([Known limitations](limitations.md#upgrades-and-high-availability) names the case known so far).
4. Several replicas lost at once, or **no live worker** on the screen: treat it as a PostgreSQL or a node problem, not as a Quader replica problem. Jobs queue but nothing runs them until a worker returns.

**When to escalate.** To the platform team when several nodes are involved. To the maintainers when a replica is lost repeatedly with neither memory nor node trouble to explain it: attach its log and `/readyz?verbose=1`.

## Requests answered 503

**What you see.** A `503` with a `Retry-After` and, in a problem or npm body, a `code`. **What it means** and **what to do** depend on the code. Most are temporary and repeat on another replica; escalate per the entry the row points to. A NuGet client prints only the status, so ask for the body with `curl`. An OCI client gets the registry error `UNAVAILABLE`, or `TOOMANYREQUESTS` for an upstream rate limit, with Quader's sentence as the message. An APT client prints the status line only.

| Code | Meaning | What to do |
|---|---|---|
| `database_unavailable` | PostgreSQL could not be reached within the retry budget | [PostgreSQL](#postgresql-unavailable-or-failing-over) |
| `database_timeout` | A statement exceeded its time: 5 s for a statement of a request (`database.request_statement_timeout`), `database.session.statement_timeout` (30 s) for a job's, or its `lock_timeout` | Transient: read `quader_db_slow_queries_total` and the database's locks if it persists |
| `authz_stale` | The replica could not confirm that its permission index is current within `authz.cache.max_staleness` (10 s) | [PostgreSQL](#postgresql-unavailable-or-failing-over), or `QuaderControlConnectionWaits`; another replica may answer |
| `object_store_unavailable` | The object store cannot be reached | [The object store](#the-object-store-unavailable) |
| `content_unavailable` | The stored object of this file is missing; a remote repository fetches it again and answers this only while it cannot | [When the object store loses objects](operations.md#when-a-dependency-is-unavailable) |
| `server_busy` | The replica is at `server.max_in_flight`, or at its memory slots, its heap limit or the kernel's share of its memory, the send buffers of clients that read slowly (`quader_http_requests_shed_total` by `reason`), or too many local logins are being verified | [Scaling](operations.md#scaling-api-packages-and-worker); it can succeed on another replica |
| `shutting_down` | The replica is draining | Retry; expected during drains and rollouts |
| `unavailable` | The catch-all: the sentence in the body says which | See below |
| `upstream_assumed_offline` | The circuit of a remote repository's upstream is open and the path is not cached | Retry after `Retry-After`; check the upstream and its repository |
| `upstream_rate_limited` | The upstream answered `429`; `Retry-After` is the upstream's | Wait; a stored copy, if any, is served instead |
| `fetch_queue_timeout` | Every upstream fetch slot of the repository stayed busy for `proxy.queue_timeout_seconds` (`Retry-After: 5`) | Raise `limits.maxConcurrentFetches` of the repository if the upstream takes it, or retry |
| `shadow_check_unavailable` | Whether a remote repository serves a name could not be determined; nothing was stored | Fix the upstream, or publish with the manage permission; see [Errors and troubleshooting](troubleshooting.md) |
| `vulnerability_data_unavailable` | The advisory data of this ecosystem is not imported yet, so an audit has nothing to answer from | Wait for the first import; [A stuck advisory sync](#an-advisory-sync-that-is-stuck) |
| `provider_unavailable` | The identity provider's discovery document has not loaded | Browser sign-in only; tokens keep working. Check the provider |
| `too_many_pending_logins` | More login flows are pending than `auth.rate_limit.max_pending_flows` allows | Retry; look for a client that starts flows without finishing them |
| `break_glass_rotating` | The break-glass password was rotated a moment ago | Retry after `Retry-After` |
| `unavailable`, `busy` | A Bastion cannot reach the main installation, or its budget of requests to it is used up | [The Quader Bastion](../bastion/bastion.md) |
| `temporarily_unavailable` | The CI token exchange could not finish | The body's `reason` names the cause: `signing_keys_unavailable`, `database_unavailable` or `configuration_changed` ([Troubleshoot refused exchanges](../administer/gitlab-ci.md#troubleshoot-refused-exchanges)) |

`unavailable` by its sentence:

| The sentence says | Meaning | What to do |
|---|---|---|
| Your maintenance message, or the default refusal text | Read-only maintenance mode refuses every write | Switch it off under **General settings** when the work is done ([Banner and maintenance mode](operations.md#banner-and-maintenance-mode)) |
| `this replica has no spool budget left for the upload`, `the spool volume of this replica is nearly full` | The spool cannot take the upload | [Disk or spool full](#disk-or-spool-full) |
| `The path is being changed by concurrent requests`, `The upload is being completed by another request` | A collision between writes to the same path | Retry; nothing is lost |
| `the content is being removed by garbage collection` | The upload's content matched a blob that is being deleted | Retry |
| `… is not available on this replica` | This replica has no such service; a pod of another role would have it | Check that the path reaches the right role (the ingress or a custom route) |

## Disk or spool full

**What you see.** `QuaderSpoolNearlyFull` (more than 90 % used for 10 minutes; its label `role` names the unit: `api`, `packages`, `worker` or `vuln-scanner-trivy`). Uploads answer `503 unavailable` with a sentence about the spool, and clients retry. `quader_spool_used_bytes` and `quader_spool_free_bytes` per replica. A pod that is `Evicted`: `kubectl describe pod` names the emptyDir that passed its limit. A mirror pass waits 5 seconds and repeats the item; an advisory sync that needs the space fails; an image scan waits and is then put off (below).

**What it means.** Every pod has one spool volume (`spool.sizeLimit` 20 GiB by default; `worker.spool.sizeLimit` 5 GiB; `vulnScannerTrivy.spool.sizeLimit` 6 GiB). The usable budget is the size minus `spool.headroom` (2 GiB), and is held per replica. The worker's budget is shared by the cache fills of jobs, the artifacts of a mirror pass and one advisory archive while a sync runs; the image scanning writes nothing to it.

The image scanning works in the scanner pods. Their spool holds the analyses and the detections: per analysis the size of its image plus 64 MiB, per detection 64 MiB; a call that does not fit is answered busy, and one that cannot fit even an empty spool `spool_too_small` (tried again after an hour; its reason names the sizes). The advisory database lies in a volume of its own in each scanner pod, `trivy-db` (`vulnScannerTrivy.database.sizeLimit`, 5 GiB), which holds the newest database and the one before it (about 1.7 GiB each on 2026-11-21); a database that does not fit beside the newest replaces it, and one larger than the whole volume is not loaded: detections then answer `database_loading` and the container `database` logs why. The chart refuses a scanner budget below `slots` × (`max_image_size` + 64 MiB) and a database volume below 4 GiB.

**What to do.**

1. Find the replica on `quader_spool_used_bytes` (the alert's `role` says which unit). For a scanner pod go to step 3. Look for uploads that do not end (the request log, `quader_http_requests_in_flight`).
2. Raise the size of the role: `api.spool.sizeLimit`, `packages.spool.sizeLimit`, `worker.spool.sizeLimit`, or `spool.sizeLimit` for all of them, by `helm upgrade`. The chart refuses a size whose budget is below `storage.upload.max_size` and, for a pod that claims the queue `vuln`, below the advisory archive limit.
3. If images are put off for lack of room, raise `vulnScannerTrivy.spool.sizeLimit` (the analyses and the detections), or lower `vulnerabilities.images.max_image_size` (a larger image then shows `scan_failed`); if the database no longer fits its volume, raise `vulnScannerTrivy.database.sizeLimit`. The chart refuses a size that cannot hold the scanning:

   ```yaml
   vulnScannerTrivy:
     spool:
       sizeLimit: 8Gi                 # example: at least slots × (max_image_size + 64 MiB) plus spool.headroom
     database:
       sizeLimit: 6Gi                 # example: at least 4Gi, the newest database and the one before it
   ```

4. A node under disk pressure evicts pods whatever the limit says: that is the platform's.

**When to escalate.** To the platform team for a node that runs out of disk. To the maintainers when a replica's spool fills with no upload in flight: attach the replica's log and the two gauges.

## An image scanner that does not answer

**What you see.** `QuaderVulnerabilityImageScannerUnavailable`; images stay `pending_scan`, or keep their findings of an older database; `quader_vuln_image_scans_total` counts `scanner_unavailable`, `registry_unavailable`, `pull_refused`, `database_loading` or `scanner_versions_differ` and no `scanned`; the scanner pods are not ready, or `quader_scanner_analyses_total` and `quader_scanner_detections_total` stand still.

**What it means.** The worker calls a scanner pod (`<fullname>-vuln-scanner-trivy`, port 8080) for every image, to analyse it and to detect its stored analysis against the advisory database, and the scanner pulls the image from the scan listener of the main `packages` pods (`<fullname>-packages-scan`, port 8082). The pod's second container, `database`, reads the database in use from the same scan listener with the pod's certificate into the volume `trivy-db`; until it holds the database in use, detections on that pod answer `database_loading` and the worker's run waits 30 seconds. Both links are mutual TLS: the worker and the scanner present their own kind's certificate, and each side checks the other's name against the `ca.crt` of its own Secret. A scan put off for one of these codes spends no attempt and is tried again after one minute (`pull_refused`: five).

| Code | Usual cause |
|---|---|
| `scanner_unavailable` | No ready scanner pod: one that stays `Init:ErrImagePull` or `Init:ImagePullBackOff` cannot pull the analyser's image `trivy.image` (from Docker Hub by default; `kubectl describe pod` names the registry's answer; a mirror or images loaded on the nodes avoid it, [Container images](../security/vulnerability-sources.md#container-images)); or the worker's certificate lacks the usage `client auth` (the worker logs "does not allow client authentication") or does not list `<fullname>-worker.<namespace>.svc`, so the scanner refuses the handshake and logs the names it found |
| `registry_unavailable` | The scanner cannot reach port 8082 of the `packages` pods: a NetworkPolicy of the cluster that drops it, the `packages` pods not ready, or the scanner's certificate refused there because it does not list `<fullname>-vuln-scanner-trivy.<namespace>.svc` |
| `pull_refused` | The scan listener refused the scan token: the worker and `packages` read different key rings, or their clocks differ by more than a minute |
| `scanner_disk_failed` | A scanner pod could not write to its spool: its volume is full or failing. The scan is tried on another scanner and runs again after a minute; the pod's log names the directory (`the scanner could not write to its spool`). Look at the pod's `spool` volume and its node's disk |
| `repository_disabled` | The repository was enabled a moment ago and the scan listener's pod had not followed yet; the scan runs a minute later by itself. Seen for longer, the pods of `packages` do not follow the changes of the database (`quader_cluster_poll_errors_total`) |
| `scanner_busy` | Every slot is taken; not an error, but a backlog: raise `vulnScannerTrivy.replicaCount` |
| `database_loading` | No scanner pod holds the database in use yet: right after a new database (seconds to a minute), or for good when the container `database` cannot read it: `kubectl logs <pod> -c database` names why (the scan listener not reachable, its certificate refused, the volume too small) |
| `scanner_versions_differ` | Scanner pods of two Trivy versions answer, during a rollout of a new analyser; the images are analysed again by the new version once the rollout ends |

**What to do.**

1. `kubectl get pods -l app.kubernetes.io/component=vuln-scanner-trivy` and `/readyz?verbose=1` on a scanner pod's port 8081: the check `vulnScannerTrivy` names the reason: `certificate` (the pair or the internal CA did not load, or the pair does not allow client authentication), `analyser` (the binary at `/opt/trivy/trivy`, which the init container `trivy` copied from `trivy.image`, does not answer its version), `spool` (the working directory is not writable) or `draining`. **System** lists each scanner pod with the database it holds; a pod that names "an older database" for long has a loader that cannot read the new one: `kubectl logs <pod> -c database`.
2. For a certificate refused on a link, check its usages: `openssl x509 -in tls.crt -noout -ext extendedKeyUsage` must list `TLS Web Client Authentication` beside `TLS Web Server Authentication`, or name no usage at all. With cert-manager add `client auth` to `usages` ([TLS and certificates](tls-and-certificates.md#the-links-of-the-image-scanning)).
3. For `pull_refused`, compare the key ring Secret of the worker and `packages` Deployments and the nodes' clocks.

**When to escalate.** To the maintainers when the scanner pods are ready and the codes persist: attach a scanner's and a worker's log lines of one scan ID (`scan_id`), never a token.

## A certificate that does not rotate

**What you see.** A new certificate is in the Secret but clients still get the old one; `quader_tls_reload_errors_total` rises; `QuaderTLSCertificateExpiring` or `QuaderTLSCertificateExpired` fires; or a client refuses an expired certificate.

**What it means.** Quader re-reads every certificate and CA file and keeps the old material in service when a new file does not load, so a broken renewal shows as an old certificate, not as an outage. The kubelet updates a mounted Secret only after its sync period, and a mount with `subPath` is never updated. A certificate keeps being served after it expires; the two alerts warn 14 days ahead and when it has ended.

**What to do.**

1. Follow [Rotate a listener certificate](tls-and-certificates.md#rotate-a-listener-certificate), and check `quader_tls_reloads_total` and `quader_tls_certificate_expiry_timestamp_seconds`.
2. `quader_tls_reload_errors_total` rising: the error log record names the file. Compare the key and the certificate, and check that a Secret was not written half way. The old material stays in service meanwhile.
3. A pod whose `/readyz?verbose=1` shows `tls` failing, or that serves a temporary certificate (`quader_tls_temporary_certificate`): the listener's Secret is missing or wrong at start ([Common failures](tls-and-certificates.md#common-failures)).
4. The stored-secret key files are read only at start: those need a restart.
5. A connection already open keeps the certificate it negotiated until it closes.

**When to escalate.** To whoever runs the certificate issuer when the Secret does not change at all. To the maintainers when the new file loads (`quader_tls_reloads_total` rises) and clients still get the old one after a reconnect.

## A mirror that is stuck

**What you see.** `QuaderMirrorFailing` or `QuaderMirrorStale`. The section **Mirror** of the repository's settings ([The status of a mirror](../administer/remote-repositories.md#the-status-of-a-mirror)) shows **Failing**, **Waiting** or a **Next pass** long in the past, or the Jobs screen shows `mirror-pass` jobs of one repository queued and not running.

**What it means.** Passes run in the queue `mirror`, on a worker that claims it (two at a time per replica by default, `config.jobs.workers.mirror`). A pass keeps its place; after a failure the dispatch, which runs every minute, continues it after a back-off. **Waiting** is a rate-limit wait, a failure or a release; **Bound reached** is a storage bound; **No bound** is a mirror of a well-known registry that has neither a scope nor a storage limit, and it does not run. A pass that the spool refuses waits 5 seconds and repeats the item.

**What to do.**

1. Read **Last error** (the reason, and under **Technical details** the message with its code, which names hosts but never credentials), **Rate-limit waits** and **Bound** on the status.
2. No progress and no error: check that a worker claims the queue `mirror` (`worker.pools` take queues away from the main worker) and that the worker pods are ready; `QuaderJobsStuck` fires on an unclaimed queue.
3. `QuaderMirrorStale` with a rate limit: the upstream holds it back, and the passes continue by themselves when its limit allows. A pass that hit a bound: raise `remote.mirror.maxBytes` or the repository's quota. **No bound**: give the mirror **Mirror only these packages** (`remote.mirror.include`, patterns that each start with a literal part, such as `@types/*`) or a **Storage limit in bytes**; the next dispatch runs it.
4. **Run a pass now** queues one, and **Run a full pass** discovers every name again instead of reading the feed from its cursor. **Pause** and **Resume** stop and start passes. A `mirror-pass` job that hangs can be cancelled from the **Jobs** screen.

**When to escalate.** To the owner of the upstream for rate limits and authentication errors. To the maintainers for an error code that does not change with the upstream: attach **Last error** and the job's result.

## An advisory sync that is stuck

**What you see.** `QuaderVulnerabilityDataStale` or `QuaderVulnerabilitySyncFailing`. The **Advisory sources** screen shows the last error and how old the data is; the report shows a banner.

**What it means.** The sync runs on a worker claiming the queue `vuln` (one job at a time per replica by default, `config.jobs.workers.vuln`). A failed run keeps the previous data and is tried at the next slot, every 15 minutes for `vuln-sync-osv`; the job is not retried within its slot. Enforcement and evaluation continue on the stored data, and no replica becomes unready for this. A run that a drain interrupts continues on another worker, and a worker that is killed records nothing: the staleness alert is then the only signal.

**What to do.**

1. Read the last error on the screen. The codes are in [Error codes](../reference/error-codes.md#502-bad-gateway) and [Refused archives](../security/vulnerability-sources.md#refused-archives).
2. Check that a worker claims the queue `vuln`, and that the worker pods can reach the sources on port 443 ([the sources' keys](../reference/configuration.md#vulnerabilities)).
3. A failure about the archive's size or the spool: [Disk or spool full](#disk-or-spool-full).
4. Start a run by hand with `POST /api/v1/system/tasks/vuln-sync-osv/run`; a `409` names the run already going. Cancel a running `vuln-sync-osv` job from the **Jobs** screen when it has to give way: a cancel does not count as a failure.
5. `shrink_refused` and `too_many_invalid_records` say the source looks truncated or tampered with: check the source before you use `{"acceptShrink": true}`.

**When to escalate.** To the owner of the source for an outage of its own. To your security contact for repeated `archive_digest_mismatch` or a `shrink_refused` that the source does not explain: the data may be tampered with.

## A signing identity that expires

**What you see.** `QuaderSigningIdentityExpiring` (14 days left, nothing announced) or `QuaderSigningIdentityExpired` (Quader signs nothing);
`GET /api/v1/signing/identity` shows the current identity's `notAfter`.

**What it means.** The certificate of Quader's signing identity ends. An identity is never renewed in place: a renewal is a new identity,
announced for `signing.identity.announce_period` and then switched; the old one stays listed as previous with the moment it stopped signing.

**What to do.**

1. Helm values with cert-manager: `kubectl -n quader describe certificate <fullname>-signing` and the issuer's events. cert-manager renews
   `renewBefore` (30 days) before the end; a renewal that fails is the issuer's (it must issue the usage `code signing` for an ECDSA P-256 key).
   Once the Secret holds the new pair, a worker registers it within `signing.identity.reload_interval` and the identity's answer shows it
   announced. A pair that fails the checks shows as `refused` with its reason, and `signing.identity.refused` is in the audit log.
2. Helm values with an existing Secret: put the new `tls.crt`, `tls.key` and `ca.crt` into the Secret; nothing restarts.
3. An uploaded identity: **Replace** in **Admin area › Settings › Signatures** (or `POST /api/v1/signing/identity/key`), have the company's
   CA issue a code-signing certificate for the request, and **Upload certificate** with its chain (`PUT /api/v1/signing/identity/certificate`).
   The current identity signs until the new one switches.
4. Wait for the switch: `signing.identity.switched` in the audit log, the new identity `current` in the answer.

**When to escalate.** To whoever runs the company's CA when it does not issue the certificate. To the maintainers when a passing pair is
neither announced nor refused within a few reload intervals, or the switch does not come after the announce period (the job `signing` on the
Jobs screen and its errors).

## A signing key believed taken

**What you see.** A reason to believe the private key of Quader's signing identity left your control: a Secret readable by someone who should
not, a worker compromised, a backup with an uploaded key in the wrong hands.

**What it means.** Whoever holds the key can sign npm packages as served by your local repositories and attestations of anything as received
here, until the identity is retired and, for attestations, until its certificate expires (the security architecture's gap H-1187).

**What to do.**

1. Install a new identity with a new key first (a new Secret with a new key, or a key request and an upload), so that Quader keeps signing.
   With cert-manager, delete the Secret `<fullname>-signing`: cert-manager issues a new key at once (`rotationPolicy: Always`).
2. After the switch, retire the old identity: **Retire** under **Previous identities** of **Admin area › Settings › Signatures**, or
   `POST /api/v1/signing/identities/<id>/retire`. Its key leaves npm's keys at once, none of its
   signatures is served, its sealed key is dropped, and Quader signs again what it signed. A retirement is refused while the current identity
   has the same key (`409 signing_key_in_use`): replace the key first.
3. Have the company's CA revoke the old certificate; Quader's verifiers do not ask for revocation, so the retirement and the certificate's
   expiry are what end the old attestations.
4. Look for the way the key left: the audit log's `signing.*` events, who reads the Secret, the worker's logs.

**When to escalate.** To your security team at once. To the maintainers when the retirement is refused for another reason than the one above.

## Alerts

The chart's PrometheusRule holds the alerts below when `metrics.prometheusRule.enabled` is set ([Alerts](operations.md#alerts) for the settings, and for leaving one out by name). `QuaderReplicasNotReady` needs kube-state-metrics. The alerts of the backup runs exist only while `backup.enabled` is true.

| Alert | Severity | What it means | What to look at first |
|---|---|---|---|
| `QuaderReplicasNotReady` | critical | A role or pool has fewer than two available replicas | `kubectl get pods`, then the pod's `/readyz?verbose=1` and its events |
| `QuaderDatabaseUnreachable` | critical | Replicas retry PostgreSQL and answer `503` | [PostgreSQL](#postgresql-unavailable-or-failing-over) |
| `QuaderDatabasePoolSaturated` | warning | A replica waits over 100 ms for a request connection | Database CPU; raise `database.pool.max_conns` within the connection budget |
| `QuaderControlConnectionWaits` | warning | A replica waits over a second for its control connection | The pooler endpoint of that connection and the database latency |
| `QuaderObjectStoreUnreachable` | critical | Every replica has the circuit of every object-store connection open | [The object store](#the-object-store-unavailable) |
| `QuaderObjectStoreConnectionUnreachable` | warning | Every replica has the circuit of one connection open, another connection answers | [The object store](#the-object-store-unavailable), for the connection in the label |
| `QuaderObjectStoreUnreachableSingleReplica` | warning | Some replicas have the circuit of a connection open | The path of those pods, on `quader_storage_s3_circuit_open` |
| `QuaderStorageReplicationBacklog` | warning | The oldest copy the reconciliation has to make for a connection that is not filling waits for more than an hour | The connection's circuit (`quader_storage_s3_circuit_open`), `quader_storage_reconcile_failures_total{reason}` and the last runs of the task `storage-reconcile` |
| `QuaderStorageConnectionDetached` | warning | A connection holds copies and no running replica has it in its configuration | Put its element back into `storage.connections`, or drain it first; `quader admin storage forget-connection` gives up one that is gone for good |
| `QuaderStorageUnknownKey` | critical | Reads of an encrypted connection meet records of storage keys the database does not hold | [Storage keys are missing](#storage-keys-are-missing) |
| `QuaderStorageCopyDamaged` | warning | A connection has held a missing or corrupt copy for an hour, counted by the hourly storage summary | [Storage](storage.md#connections) (the connection's damaged copies and the blobs no connection holds whole), `GET /api/v1/storage/damaged-blobs?scope=copies&connection=<id>`, and `quader_storage_reconcile_failures_total{reason}` of the connection: the reconciliation rewrites a damaged copy from another connection that holds the blob |
| `QuaderStorageScrubBehind` | warning | The scrub has not read some present copies of a connection whole within its `scrub_period` and a day | The results of the last `scrub` jobs (`GET /api/v1/system/jobs?kind=scrub`): a connection that ends at `duration` every run needs a higher `scrub_bytes_per_second` or a longer `scrub_period`; one that ends at `circuit_open` or counts errors is unreachable |
| `QuaderBlobMissing` | critical | A read found a blob's object missing on every connection that held it within the last hour | The log line with the digest; the bucket, its lifecycle rules and anything in front of it ([Loses objects](operations.md#when-a-dependency-is-unavailable)) |
| `QuaderBlobCorrupt` | critical | A read found no connection that holds a blob whole within the last hour | The log line with the digest; who else writes to the buckets |
| `QuaderJobsStuck` | warning | A queued job has waited over 15 minutes | Worker pods; the queue named by the label `kind`; the Jobs screen |
| `QuaderLeaseLost` | warning | A singleton task lost its lease more than three times in 15 minutes | A transaction-mode pooler on the session endpoint, idle timeouts, resets between the worker and the database |
| `QuaderMixedVersions` | warning | Two Quader versions have run side by side for two hours | The image of each Deployment; a stuck rollout |
| `QuaderSpoolNearlyFull` | warning | A replica's spool is over 90 % used | [Disk or spool full](#disk-or-spool-full) |
| `QuaderTLSCertificateExpiring` | warning | A certificate file ends within 14 days | [A certificate that does not rotate](#a-certificate-that-does-not-rotate) |
| `QuaderTLSCertificateExpired` | critical | A certificate file has ended and is still served | [A certificate that does not rotate](#a-certificate-that-does-not-rotate) |
| `QuaderGCStale` | warning | No garbage-collection run has succeeded for two days | The `gc` jobs and the object store |
| `QuaderValkeyUnavailable` | critical | Every replica runs without Valkey | [Valkey](#valkey-unavailable-or-failing-over) |
| `QuaderValkeyUnavailableSingleReplica` | warning | Some replicas lost Valkey | The path of those pods, on `quader_valkey_available` |
| `QuaderValkeySentinelsDegraded` | warning | A replica reaches fewer than two Sentinels | The Sentinel pods and the path to them |
| `QuaderValkeyFailoverFlapping` | warning | The primary changed more than twice within an hour | Valkey pods (restarts, memory, node); `down-after-milliseconds` against the network latency |
| `QuaderValkeyPrimaryDisagreement` | critical | Replicas name different primaries | `GET /api/v1/system/replicas`; restart the one on the old primary |
| `QuaderBastionCallersPooled` | warning | A Bastion's callers count as one address | The Bastion's card: add the address of its last contact ([The addresses a Bastion connects from](../bastion/bastion.md#the-addresses-a-bastion-connects-from)) |
| `QuaderBackupCheckFailed` | critical | A platform protection you declared does not hold | `quader admin backup check`; the label `check` names it ([Prepare the platform](backup-and-restore.md#prepare-the-platform)) |
| `QuaderRevocationJournalBacklog` | warning | Journal entries have waited 15 minutes to ship | Worker pods, the object-store alerts, write access of the credential to `_journal/`; a restore now would miss those entries |
| `QuaderRevocationJournalQuarantined` | critical | A change could not be written to the journal and was set aside | The shipper's log; repair the change and take a new backup |
| `QuaderBackupStale` | critical | No backup succeeded in 1.5 times the expected interval, or none ever | The Backups screen, the CronJob (suspended, missed its deadline) and the last Job's log |
| `QuaderBackupFailed` | critical | The newest backup run failed and none has succeeded since | The run's error on the Backups screen and the Job's log; the [exit codes](backup-and-restore.md#reference) |
| `QuaderBackupRunningLong` | warning | A backup or delete run has lasted over half the expected interval | The progress on the Backups screen; a stuck run ends itself after `config.backup.stall_timeout` |
| `QuaderBackupGlobalHoldLong` | warning | A backup has held all garbage collection for 30 minutes | The active run; it should last minutes |
| `QuaderBackupSourceDamage` | critical | The newest backup found blobs damaged or missing | The run's result; [Storage](storage.md#availability) lists the blobs no connection holds whole; restore the objects from the versions of a connection's bucket (`quader admin storage restore-versions`) or upload them, then back up again |
| `QuaderBackupVerifyFindings` | critical | The newest `verify` found missing or damaged objects | Its output; take a new backup and look at the target's lifecycle and deletions |
| `QuaderVulnerabilityDataStale` | warning | No sync run of a source and ecosystem succeeded within `vulnerabilities.stale_after` | [Advisory sync](#an-advisory-sync-that-is-stuck) |
| `QuaderVulnerabilitySyncFailing` | warning | Three sync runs in a row failed | The sources screen, the job's error |
| `QuaderVulnerabilityRecordsRejected` | warning | A record above a size bound was rejected in the last seven days | The worker log; raise `max_record_size` if it is legitimate |
| `QuaderVulnerabilityRecordsInvalid` | warning | Over 1 % of records failed validation in a day | The worker log, message `an advisory record was rejected` |
| `QuaderVulnerabilityMaliciousRecordRejected` | critical | A malicious-package record was rejected, so that package is not flagged | The worker log; the entry, by size or by validation |
| `QuaderVulnerabilityClaimedNameMalicious` | critical | A malicious advisory names a package name you treat as internal | `GET /api/v1/vulnerabilities/claimed-name-matches`; treat it as a dependency-confusion attempt |
| `QuaderVulnerabilityEvaluationFailing` | warning | An evaluation failed or lost its worker and none succeeded in six hours | The job's error on System status; the worker log |
| `QuaderVulnerabilitySyncWorkerLost` | warning | A sync run's worker died and no run of that kind succeeded in six hours | The worker pods' restarts and last state (`OOMKilled`); their memory against the full import |
| `QuaderVulnerabilityImageScansFailing` | warning | Images are being scanned and none has finished | The result codes of `quader_vuln_image_scans_total`; the image's `scan_failed` |
| `QuaderVulnerabilityImageScannerUnavailable` | warning | For half an hour scans were put off because the scanner or its pull could not work, and none finished | [The image scanner](#an-image-scanner-that-does-not-answer) |
| `QuaderMalwareFound` | warning | A stored file was found to hold malware in the last hour; its downloads are refused | **Security audit › Malware**; release a false find there ([Malware scanning](../security/malware-scanning.md#the-finds)) |
| `QuaderMalwareBacklog` | warning | A stored file has waited over an hour for its scan | `quader_malware_backlog` by lane; raise the replicas of `malware-scanner-clamav` or `config.malware.scanner.slots` |
| `QuaderMalwareScannerUnavailable` | critical | For 15 minutes the scan controller reached no scanner while scans wait | The scanners' pods and their `/readyz?verbose=1` (a scanner is ready once it loaded signatures) |
| `QuaderMalwareChecksOverdue` | warning | Checks have been overdue for six hours | The controller's capacity on **Settings › Malware scanning**; more replicas or slots, or longer rescan settings |
| `QuaderMalwareDatabaseStale` | warning | The signature database is older than `malware.database.stale_after`; scanning goes on with it | The failure on **Settings › Malware scanning**, `malware-updater-freshclam` and its egress ([Signature updates](../security/malware-scanning.md#signature-updates)) |
| `QuaderMalwareDatabaseMissing` | warning | No signature database stored for two hours, or no worker ran `malware-scan` for two hours; nothing is scanned | As above, and the worker pods |
| `QuaderMirrorFailing` | warning | A mirror failed three pass attempts in a row | [Mirror](#a-mirror-that-is-stuck) |
| `QuaderMirrorStale` | warning | A mirror is over an hour behind its schedule | [Mirror](#a-mirror-that-is-stuck); the queue `mirror` is claimed |
| `QuaderSignatureInvalid` | warning | A check found a signature that does not match its content in the last hour | The findings of `GET /api/v1/signatures/findings`; block the signer if it is one to stop trusting ([Signatures](../security/signatures.md#trust-anchors)) |
| `QuaderSignatureBacklog` | warning | The oldest due signature has waited over an hour | The queue `signatures` is claimed; the `signature-verify` jobs and their errors |
| `QuaderSignatureTrustRootStale` | warning | The public Sigstore root in use is older than 14 days | `trustRoot.lastError` of `GET /api/v1/signatures/settings`; the egress to the TUF repository, or a mirror in `signatures.trust_root.url` |
| `QuaderSignatureGatePending` | warning | Clients of a repository that serves only verified artifacts got `503 signature_check_pending` within 15 minutes | A worker that claims the queues `signatures` and `index`, `QuaderSignatureBacklog`, the upstream of the remote whose signatures are fetched; raise `signatures.gate.download_wait` (at most 60 s) only when the checks are merely slow |
| `QuaderSigningIdentityExpiring` | warning | The signing identity's certificate ends within 14 days and no successor is announced | [A signing identity that expires](#a-signing-identity-that-expires) |
| `QuaderSigningIdentityExpired` | critical | The signing identity's certificate has ended; Quader signs nothing | [A signing identity that expires](#a-signing-identity-that-expires) |
| `QuaderSigningIdentityNotLoaded` | warning | An identity is current and no worker holds its key | `refused` of `GET /api/v1/signing/identity`, the worker pods' mount `/var/run/secrets/quader/signing/`, `quader admin secrets status` |
| `QuaderSigningBacklog` | warning | A local npm version waits more than five minutes for its registry signature | A worker claims the queue `signing`; the job `signing` and its errors |

## What this page does not cover

A failed upgrade is in [Upgrades](upgrades.md), and a Bastion's own trouble in [The Quader Bastion](../bastion/bastion.md). Quader holds no Kubernetes permissions, so every step above that changes the platform is yours to run; nothing here restarts a dependency for you.
