{{/*
Fail-fast validation of the roles and the pools (R-HA-002, R-HA-029, R-HA-032, R-HA-035, R-HA-036,
R-HA-062). Every failure names the offending value. Argument: the
root context.
*/}}
{{- define "quader.validateRoles" -}}
{{- $v := .Values -}}
{{- $cfg := $v.config -}}
{{- $fullname := include "quader.fullname" . -}}
{{- include "quader.validatePools" . -}}

{{- $drain := include "quader.seconds" (dict "key" "config.health.shutdown_drain_delay" "value" (dig "health" "shutdown_drain_delay" "5s" $cfg)) | int64 -}}
{{- $preStop := include "quader.preStopSleep" . | int64 -}}
{{- $handlerTimeout := dig "api" "handler_timeout" "25s" $cfg -}}
{{- $handlerMs := include "quader.durationMs" (dict "key" "config.api.handler_timeout" "value" $handlerTimeout) | int64 -}}
{{- $shutdownTimeout := dig "server" "shutdown_timeout" "0s" $cfg -}}
{{- $shutdownMs := include "quader.durationMs" (dict "key" "config.server.shutdown_timeout" "value" $shutdownTimeout) | int64 -}}
{{- $upload := include "quader.bytes" (dig "storage" "upload" "max_size" "10GiB" $cfg) | int64 -}}
{{- /* The UI's content route admits up to ui.deploy.max_upload_bytes, or storage.upload.max_size when that is 0 (Q-UI-106). */ -}}
{{- $uiBound := dig "ui" "deploy" "max_upload_bytes" 104857600 $cfg -}}
{{- $uiUpload := ternary $upload (include "quader.bytes" $uiBound | int64) (eq (include "quader.bytes" $uiBound) "0") -}}
{{- $vuln := dig "vulnerabilities" (dict) $cfg -}}
{{- $osv := dig "sources" "osv" (dict) $vuln -}}
{{- $osvOn := and (dig "enabled" true $vuln) (ne (dig "mode" "online" $osv) "off") -}}
{{- $ratio := dig "runtime" "memory_limit_ratio" 0.85 $cfg | float64 -}}
{{- /* The caches without a setting (Q-ARCH-243): the sum of the bounds of internal/app's TestR_HA_036_EveryCacheBoundedInBytesIsInTheBudget, which fails when it differs from this. */ -}}
{{- $fixedCaches := 301989888 -}}
{{- $reserved := add $fixedCaches (include "quader.bytes" (dig "cache" "rendition_bytes" "256MiB" $cfg) | int64) (include "quader.bytes" (dig "cache" "reading_bytes" "128MiB" $cfg) | int64) (include "quader.bytes" (dig "proxy" "metadata_cache_bytes" "128MiB" $cfg) | int64) (include "quader.bytes" (dig "proxy" "merged_metadata_cache_bytes" "256MiB" $cfg) | int64) (include "quader.bytes" (dig "proxy" "query_cache_bytes" "8MiB" $cfg) | int64) -}}
{{- $perRequest := include "quader.requestBytes" . | int64 -}}
{{- $kernelPerRequest := include "quader.kernelRequestBytes" . | int64 -}}

{{- range $u := include "quader.units" . | fromYamlArray -}}
{{- $r := $u.r -}}
{{- $dep := printf "%s-%s" $fullname $u.name -}}
{{- $min := include "quader.unitMinReplicas" $r | int -}}
{{- $minKey := ternary (printf "%s.autoscaling.minReplicas" $u.key) (printf "%s.replicaCount" $u.key) (dig "autoscaling" "enabled" false $r) -}}
{{- /* While restore.enabled, postRestore.enabled or postRestore.hold is set every replica count must be 0 (quader.validateBackup), so the minimums below do not apply (R-HA-029, R-HA-060). */ -}}
{{- if and (eq $u.kind "main") (lt $min 1) (not (or $v.restore.enabled $v.postRestore.enabled $v.postRestore.hold)) -}}
{{- if eq $u.role "worker" -}}
{{- fail (printf "quader: %s must be at least 1; without a worker no scheduled work runs (R-HA-002)" $minKey) -}}
{{- end -}}
{{- fail (printf "quader: %s must be at least 1; without a replica the edge has no backend for the families of the role %s (R-HA-002)" $minKey $u.role) -}}
{{- end -}}
{{- if and (eq $u.kind "pool") (eq $u.role "worker") (lt $min 1) (not (or $v.restore.enabled $v.postRestore.enabled $v.postRestore.hold)) -}}
{{- fail (printf "quader: %s must be at least 1; with no replica the queues %s of the pool are claimed by nobody, because the main worker does not claim them (R-HA-062)" $minKey (join ", " $u.queues)) -}}
{{- end -}}
{{- if and $r.podDisruptionBudget.minAvailable $r.podDisruptionBudget.maxUnavailable -}}
{{- fail (printf "quader: %s.podDisruptionBudget.minAvailable and %s.podDisruptionBudget.maxUnavailable are mutually exclusive; set one and null the other" $u.key $u.key) -}}
{{- end -}}
{{- if gt $preStop 0 -}}
{{- if lt (int64 $r.terminationGracePeriodSeconds) (add $drain 15 $preStop) -}}
{{- fail (printf "quader: %s.terminationGracePeriodSeconds (%v) must be at least config.health.shutdown_drain_delay + 15 s + the preStop sleep of lifecycle (%d s): the sleep runs inside the grace period, before the process gets its SIGTERM (R-HA-046)" $u.key $r.terminationGracePeriodSeconds (add $drain 15 $preStop)) -}}
{{- end -}}
{{- else if lt (int64 $r.terminationGracePeriodSeconds) (add $drain 15) -}}
{{- fail (printf "quader: %s.terminationGracePeriodSeconds (%v) must be at least config.health.shutdown_drain_delay + 15 s (%d s)" $u.key $r.terminationGracePeriodSeconds (add $drain 15)) -}}
{{- end -}}
{{- /* The check of quader serve on a role that serves /api/v1/ (R-API-017, Q-API-581), at render time: the handler timeout fits in the
shutdown timeout, set or derived from the grace period less the preStop sleep, the drain delay and the 5 s margin (R-HA-011). */ -}}
{{- if eq $u.role "api" -}}
{{- $derivedMs := mul (sub (sub (sub (int64 $r.terminationGracePeriodSeconds) $preStop) $drain) 5) 1000 -}}
{{- if and (gt $shutdownMs 0) (gt $handlerMs $shutdownMs) -}}
{{- fail (printf "quader: config.api.handler_timeout (%s) exceeds config.server.shutdown_timeout (%s): a drain would cut a management request that its own bound still lets run, and the pods of %s would refuse to start; lower config.api.handler_timeout or raise config.server.shutdown_timeout (R-API-017)" $handlerTimeout $shutdownTimeout $u.key) -}}
{{- else if and (eq $shutdownMs 0) (gt $handlerMs $derivedMs) -}}
{{- fail (printf "quader: config.api.handler_timeout (%s) exceeds the shutdown timeout of %s (%d s: terminationGracePeriodSeconds %v less the preStop sleep of lifecycle %d s, config.health.shutdown_drain_delay %d s and the 5 s margin): a drain would cut a management request that its own bound still lets run, and its pods would refuse to start; lower config.api.handler_timeout or raise %s.terminationGracePeriodSeconds (R-API-017)" $handlerTimeout $u.key (div $derivedMs 1000) $r.terminationGracePeriodSeconds $preStop $drain $u.key) -}}
{{- end -}}
{{- end -}}
{{- with $r.autoscaling -}}
{{- if .enabled -}}
{{- if lt (int .maxReplicas) (int .minReplicas) -}}
{{- fail (printf "quader: %s.autoscaling.maxReplicas (%v) must not be below %s.autoscaling.minReplicas (%v)" $u.key .maxReplicas $u.key .minReplicas) -}}
{{- end -}}
{{- if not (or .targetCPUUtilizationPercentage .targetMemoryUtilizationPercentage .metrics) -}}
{{- fail (printf "quader: %s.autoscaling is enabled without a metric: set targetCPUUtilizationPercentage, targetMemoryUtilizationPercentage or metrics" $u.key) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- if $v.highAvailability.enforce -}}
{{- if and (lt $min 2) (not (or $v.restore.enabled $v.postRestore.enabled $v.postRestore.hold)) -}}
{{- fail (printf "quader: highAvailability.enforce needs %s of at least 2 (Deployment %s)" $minKey $dep) -}}
{{- end -}}
{{- if not $r.podDisruptionBudget.enabled -}}
{{- fail (printf "quader: highAvailability.enforce needs %s.podDisruptionBudget.enabled: true (Deployment %s)" $u.key $dep) -}}
{{- end -}}
{{- $hostOk := false -}}
{{- if $r.topologySpreadConstraints -}}
{{- range $r.topologySpreadConstraints -}}
{{- if and (eq .topologyKey "kubernetes.io/hostname") (eq .whenUnsatisfiable "DoNotSchedule") (eq (.nodeTaintsPolicy | default "") "Honor") -}}
{{- $hostOk = true -}}
{{- end -}}
{{- end -}}
{{- else if and $r.topologySpread.enabled (eq $r.topologySpread.host.whenUnsatisfiable "DoNotSchedule") (eq $r.topologySpread.nodeTaintsPolicy "Honor") -}}
{{- $hostOk = true -}}
{{- end -}}
{{- if not $hostOk -}}
{{- fail (printf "quader: highAvailability.enforce needs a host spread constraint with whenUnsatisfiable DoNotSchedule and nodeTaintsPolicy Honor for Deployment %s (%s.topologySpread.host.whenUnsatisfiable, %s.topologySpread.nodeTaintsPolicy)" $dep $u.key $u.key) -}}
{{- end -}}
{{- end -}}

{{- /* Spool budgets (R-HA-035): a packages pod spools the largest upload, an api pod the UI's, and a worker that claims the queue vuln one advisory archive. */ -}}
{{- $budget := include "quader.spoolBudget" (dict "root" $ "role" $u.role "r" $r "key" $u.key) | int64 -}}
{{- if and (eq $u.role "packages") (gt $upload $budget) -}}
{{- fail (printf "quader: config.storage.upload.max_size (%v) is larger than the spool budget of %d bytes of Deployment %s (spool size minus spool.headroom); raise spool.sizeLimit or %s.spool.sizeLimit, or lower config.storage.upload.max_size" (dig "storage" "upload" "max_size" "10GiB" $cfg) $budget $dep $u.key) -}}
{{- end -}}
{{- if and (eq $u.role "api") (gt $uiUpload $budget) -}}
{{- fail (printf "quader: the upload limit of the UI's content route (config.ui.deploy.max_upload_bytes, or config.storage.upload.max_size when it is 0: %d bytes) is larger than the spool budget of %d bytes of Deployment %s (spool size minus spool.headroom); raise spool.sizeLimit or %s.spool.sizeLimit, or lower config.ui.deploy.max_upload_bytes" $uiUpload $budget $dep $u.key) -}}
{{- end -}}
{{- if eq $u.role "worker" -}}
{{- $claimsVuln := false -}}
{{- if $u.queues -}}
{{- $claimsVuln = has "vuln" $u.queues -}}
{{- else -}}
{{- $claimsVuln = not (has "vuln" ($u.excludeQueues | default list)) -}}
{{- end -}}
{{- /* The image scanning writes nothing to a worker's spool (ADR-229): the analysis and the detection run in vuln-scanner-<tool>, whose spool and database volume carry their checks (templates/_vuln.tpl, Q-HA-318, Q-HA-380). */ -}}
{{- if and $claimsVuln $osvOn -}}
{{- $archive := include "quader.bytes" (dig "max_archive_size" "1GiB" $osv) | int64 -}}
{{- if gt $archive $budget -}}
{{- fail (printf "quader: config.vulnerabilities.sources.osv.max_archive_size (%v) is larger than the spool budget of %d bytes of Deployment %s, which claims the queue vuln (spool size minus spool.headroom); raise worker.spool.sizeLimit or spool.sizeLimit, lower the archive limit, or set config.vulnerabilities.sources.osv.mode: off (R-VULN-025)" (dig "max_archive_size" "1GiB" $osv) $budget $dep) -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- /*
Memory (R-HA-036, Q-HA-70, Q-ARCH-243): a serving pod sizes what it admits from its memory limit, (0.8 ×
runtime.memory_limit_ratio × limits.memory − the caches' byte budgets) / the bytes of one request
(R-ARCH-005 step 4). A pod without a limit would size it from the node's memory; one that holds fewer
than 64 requests cannot serve a handful of clients at once.
*/ -}}
{{- if ne $u.role "worker" -}}
{{- $mem := dig "limits" "memory" "" ($r.resources | default dict) -}}
{{- if not $mem -}}
{{- fail (printf "quader: %s.resources.limits.memory is required: a serving replica sizes what it admits from its memory limit, and without one Deployment %s would read the node's memory (R-HA-036)" $u.key $dep) -}}
{{- end -}}
{{- $slots := floor (divf (subf (mulf 0.8 $ratio (include "quader.quantityBytes" $mem | float64)) $reserved) $perRequest) | int64 | max 0 -}}
{{- if lt $slots 64 -}}
{{- fail (printf "quader: %s.resources.limits.memory (%v) admits %d concurrent requests, fewer than 64: (0.8 × config.runtime.memory_limit_ratio (%v) × the limit − %d bytes of cache budgets) / %d bytes per request (config.cache.rendition_bytes and reading_bytes, config.proxy.metadata_cache_bytes, merged_metadata_cache_bytes and query_cache_bytes, and %d MiB of caches without a setting; config.storage.download.buffer_size and hold_back, config.storage.object_store.http.receive_window; R-ARCH-005); raise the limit or lower those values" $u.key $mem $slots $ratio $reserved $perRequest (div $fixedCaches 1048576)) -}}
{{- end -}}
{{- /* The kernel's share (Q-ARCH-500): what the Go limit leaves of the container holds the send buffers of the requests. */ -}}
{{- $kernelSlots := floor (divf (mulf 0.8 (subf 1.0 $ratio) (include "quader.quantityBytes" $mem | float64)) $kernelPerRequest) | int64 -}}
{{- if lt $kernelSlots 64 -}}
{{- fail (printf "quader: %s.resources.limits.memory (%v) writes %d responses at once, fewer than 64: 0.8 × (1 − config.runtime.memory_limit_ratio (%v)) × the limit, the kernel's share, / %d bytes of send buffer per response (twice config.server.send_buffer, or 4 MiB with autotuning; Q-ARCH-500); raise the limit, lower the ratio or lower config.server.send_buffer" $u.key $mem $kernelSlots $ratio $kernelPerRequest) -}}
{{- end -}}
{{- /* Retained memory below the low-water mark (Q-HA-508): full caches and the replica's own memory must lie below 0.7 of the Go limit, or the heap gate, once closed, never opens again; the binary's checkCacheBudgets logs the same threshold. The replica's own 64 MiB are what it holds idle (Q-ARCH-1073), replicaOwnBytes of internal/app/memory.go. A limit that passes leaves them in the 0.2 of the Go limit beside the slots as well (Q-ARCH-1074). */ -}}
{{- $own := 67108864 -}}
{{- $lowWater := mulf 0.7 $ratio (include "quader.quantityBytes" $mem | float64) | int64 -}}
{{- if ge (add $reserved $own) $lowWater -}}
{{- fail (printf "quader: %s.resources.limits.memory (%v) puts the heap gate's low-water mark at %d bytes, 0.7 × config.runtime.memory_limit_ratio (%v) × the limit, and the full caches (%d bytes of cache budgets, and %d MiB of caches without a setting among them) plus the replica's own %d bytes reach it: once the gate closes it never opens again and the replica answers every request 503 until it is restarted (R-ARCH-005); raise the limit to at least %d bytes or lower config.cache.rendition_bytes, config.cache.reading_bytes, config.proxy.metadata_cache_bytes, merged_metadata_cache_bytes and query_cache_bytes" $u.key $mem $lowWater $ratio $reserved (div $fixedCaches 1048576) $own (add1 (ceil (divf (add $reserved $own) (mulf 0.7 $ratio)) | int64))) -}}
{{- end -}}
{{- else -}}
{{- include "quader.validateWorkerMemory" (dict "root" $ "unit" $u "ratio" $ratio) -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{/*
The memory of the long queues (Q-HA-584): what a worker holds when every slot of the long queues it claims is at its measured peak,
against the Go limit, config.runtime.memory_limit_ratio × limits.memory. A slot count a pool sets in extraEnv is the one counted. The MiB
per slot are measured (values.yaml, worker.slots; docs/developer/test-cost.md); 64 MiB is what a replica holds idle (Q-ARCH-1073). The
queue malware has no slots of its own: one worker checks model files for the whole fleet of malware scanners (Q-HA-3800), two of them at a
time at what a check may hold at most, the others at what one holds without a place among those (Q-HA-8270); a test of
internal/malware/modelcheck holds the figures of the two to its bounds. The queue default counts for the one of its jobs that may hold
much, the builder of the Bastions' public catalogues: what each of its workers holds at most, a figure a test of internal/app holds to the
builder's bounds (Q-BAS-166520).
Argument: dict "root" "unit" (an entry of quader.units) "ratio". Returns YAML: need and have in MiB, least (the smallest limit that fits,
in MiB), parts (the slots in words), checks (the model checks at once) and short, true where the limit is below the need; {} for a worker
without a memory limit or without such a queue.
*/}}
{{- define "quader.workerMemory" -}}
{{- $u := .unit -}}
{{- $r := $u.r -}}
{{- $limit := dig "limits" "memory" "" ($r.resources | default dict) -}}
{{- $need := 64 -}}
{{- $parts := list -}}
{{- $perSlot := dict "downloads" 46 "mirror" 32 "index" 46 "contents" 70 -}}
{{- range $q := list "downloads" "mirror" "index" "contents" -}}
{{- $claimed := ternary (has $q ($u.queues | default list)) (not (has $q ($u.excludeQueues | default list))) (not (empty $u.queues)) -}}
{{- if $claimed -}}
{{- $n := index $r.slots $q | int -}}
{{- range $e := $r.extraEnv -}}
{{- if and (eq $e.name (printf "QUADER_JOBS_WORKERS_%s" (upper $q))) $e.value -}}
{{- $n = int $e.value -}}
{{- end -}}
{{- end -}}
{{- $need = add $need (mul $n (index $perSlot $q)) -}}
{{- $parts = append $parts (printf "%s %d × %d" $q $n (index $perSlot $q | int)) -}}
{{- end -}}
{{- end -}}
{{- if ternary (has "default" ($u.queues | default list)) (not (has "default" ($u.excludeQueues | default list))) (not (empty $u.queues)) -}}
{{- $need = add $need (mul 4 32) -}}
{{- $parts = append $parts "default 4 × 32" -}}
{{- end -}}
{{- $checks := 0 -}}
{{- if ternary (has "malware" ($u.queues | default list)) (not (has "malware" ($u.excludeQueues | default list))) (not (empty $u.queues)) -}}
{{- $checks = include "quader.modelChecks" .root | int -}}
{{- end -}}
{{- if gt $checks 0 -}}
{{- $heavy := min 2 $checks -}}
{{- $need = add $need (mul (sub $checks $heavy) 30) (mul $heavy 160) -}}
{{- $parts = append $parts (printf "malware %d × 30 + %d × 160" (sub $checks $heavy) $heavy) -}}
{{- end -}}
{{- if and $limit $parts -}}
{{- $have := divf (mulf .ratio (include "quader.quantityBytes" $limit | float64)) 1048576 | int64 -}}
{{- dict "need" $need "have" $have "least" (ceil (divf $need .ratio) | int64) "parts" (join ", " $parts) "checks" $checks "short" (gt (int64 $need) $have) | toYaml -}}
{{- else -}}
{}
{{- end -}}
{{- end -}}

{{/*
The model checks one worker runs at once (R-MAL-038, Q-MAL-163): one beside each call the scan controller has open, which are the slots of
every malware scanner, the one a rollout runs beside them included (quader.unitMaxReplicas), at most config.malware.controller.max_in_flight, and as many again that outlast their call. 0 while the malware
scanning is off. Argument: the root context.
*/}}
{{- define "quader.modelChecks" -}}
{{- $m := .Values.malwareScannerClamav -}}
{{- $checks := 0 -}}
{{- if include "quader.malwareOn" . -}}
{{- $calls := mul (include "quader.unitMaxReplicas" $m | int) (dig "malware" "scanner" "slots" 2 .Values.config | int) -}}
{{- $checks = mul 2 (min $calls (dig "malware" "controller" "max_in_flight" 256 .Values.config | int)) -}}
{{- end -}}
{{- $checks -}}
{{- end -}}

{{/*
A worker that needs more memory than its limit is killed with every run it holds, so the chart refuses it and does not leave it to a
warning in the log. slotsMemoryCheck: false, of the worker or of a pool, switches this refusal off, and nothing else; the notes then
name the worker (quader.notes). Argument: as quader.workerMemory.
*/}}
{{- define "quader.validateWorkerMemory" -}}
{{- $u := .unit -}}
{{- if dig "slotsMemoryCheck" true $u.r -}}
{{- $m := include "quader.workerMemory" . | fromYaml -}}
{{- if $m.short -}}
{{- fail (printf "quader: %s.resources.limits.memory (%v) holds %d MiB of heap (config.runtime.memory_limit_ratio %v), and the jobs of its queues need up to %d MiB: 64 for the replica and %s MiB (Q-HA-584); raise the limit to at least %dMi, lower worker.slots%s, or switch this check off with %s.slotsMemoryCheck: false" $u.key $u.r.resources.limits.memory (int64 $m.have) .ratio (int64 $m.need) $m.parts (int64 $m.least) (ternary " or the malware scanner's replicas" "" (gt (int $m.checks) 0)) $u.key) -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{/*
The pools of api, packages and worker (R-HA-062): names, path prefixes inside the families of the
role, queues. Runs before the Deployments are listed. Argument: the root context.
*/}}
{{- define "quader.validatePools" -}}
{{- $v := .Values -}}
{{- $fullname := include "quader.fullname" . -}}
{{- /* The queues of internal/config/jobs.go (JobsWorkers.Queues), in its order; a chart test holds the two lists equal. */ -}}
{{- $queues := list "default" "maintenance" "index" "delivery" "mirror" "vuln" "malware" "signatures" "signing" "downloads" "contents" "dispatch" "journal" -}}
{{- $seenPath := dict -}}
{{- $seenQueue := dict -}}
{{- range $role := list "api" "packages" "worker" -}}
{{- $seenName := dict -}}
{{- range $p := (index $v $role).pools -}}
{{- $key := printf "%s.pools[%s]" $role $p.name -}}
{{- if hasPrefix "ep-" $p.name -}}
{{- fail (printf "quader: %s.name must not start with ep-, which names the pool of an endpoint (R-HA-062)" $key) -}}
{{- end -}}
{{- if hasKey $seenName $p.name -}}
{{- fail (printf "quader: %s.pools has two pools named %s (R-HA-062)" $role $p.name) -}}
{{- end -}}
{{- $_ := set $seenName $p.name true -}}
{{- if gt (len (printf "%s-%s-%s" $fullname $role $p.name)) 63 -}}
{{- fail (printf "quader: %s.name: the Deployment name %s-%s-%s has more than 63 characters; shorten the pool name or set fullnameOverride" $key $fullname $role $p.name) -}}
{{- end -}}
{{- if eq $role "worker" -}}
{{- range $q := $p.queues -}}
{{- if not (has $q $queues) -}}
{{- fail (printf "quader: %s.queues names %q, which is no queue (%s; architecture.md R-ARCH-016)" $key $q (join ", " $queues)) -}}
{{- end -}}
{{- if hasKey $seenQueue $q -}}
{{- fail (printf "quader: %s.queues: the queue %s is already claimed by the pool %s; a queue belongs to one pool (R-HA-062)" $key $q (get $seenQueue $q)) -}}
{{- end -}}
{{- $_ := set $seenQueue $q $p.name -}}
{{- end -}}
{{- else -}}
{{- range $path := $p.paths -}}
{{- $inside := false -}}
{{- if eq $role "api" -}}
{{- $inside = or (hasPrefix "/ui/" $path) (hasPrefix "/auth/" $path) (and (hasPrefix "/api/v1/" $path) (gt (len $path) 8)) (eq $path "/ui") (eq $path "/auth") -}}
{{- else -}}
{{- $inside = or (and (hasPrefix "/api/" $path) (ne $path "/api/v1") (not (hasPrefix "/api/v1/" $path))) (hasPrefix "/files/" $path) (hasPrefix "/v2/" $path) (hasPrefix "/.well-known/" $path) -}}
{{- end -}}
{{- if or (not $inside) (hasSuffix "/" $path) (has $path (list "/" "/api/v1" "/api" "/files" "/v2" "/.well-known")) -}}
{{- fail (printf "quader: %s.paths: %q is not a path prefix inside the families of the role %s that differs from the role's own prefixes (R-HA-037, R-HA-062): api pools take /ui, /auth or a prefix below /api/v1; packages pools a prefix below /api (not /api/v1), /files, /v2 or /.well-known" $key $path $role) -}}
{{- end -}}
{{- if hasKey $seenPath $path -}}
{{- fail (printf "quader: %s.paths: the prefix %s is already routed to the pool %s (R-HA-062)" $key $path (get $seenPath $path)) -}}
{{- end -}}
{{- $_ := set $seenPath $path (printf "%s.pools[%s]" $role $p.name) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- /* The main worker excludes the queues of the pools and must keep one (internal/config/jobs.go refuses to start otherwise). */ -}}
{{- if and $seenQueue (eq (len $seenQueue) (len $queues)) -}}
{{- fail (printf "quader: worker.pools claim every queue (%s), so the main worker's exclude list leaves it none and quader refuses to start; leave at least one queue to the main worker (R-HA-062)" (join ", " $queues)) -}}
{{- end -}}
{{- /* A role whose Deployments serve no endpoint: the default endpoint's surface holds no family of it and no further endpoint is served by it (R-EP-008, Q-EP-70). */ -}}
{{- $dsurface := dig "default" "surface" (list) $v.endpoints -}}
{{- if $dsurface -}}
{{- $served := dict -}}
{{- range $name := include "quader.endpointNames" . | fromYamlArray -}}
{{- range $sr := include "quader.surfaceRoles" (dict "root" $ "name" $name) | fromYamlArray -}}
{{- $_ := set $served $sr true -}}
{{- end -}}
{{- end -}}
{{- $families := dict "api" (list "api" "ci_exchange" "scim" "ui") "packages" (list "packages" "files") -}}
{{- range $role := list "api" "packages" -}}
{{- $has := false -}}
{{- range $f := get $families $role -}}
{{- if has $f $dsurface -}}{{- $has = true -}}{{- end -}}
{{- end -}}
{{- if and (not $has) (not (hasKey $served $role)) -}}
{{- fail (printf "quader: endpoints.default.surface (%s) holds no family of the role %s and no further endpoint is served by it, so the %s Deployments would serve nothing; add a family of the role (%s) to endpoints.default.surface or serve a further endpoint from it" (join ", " $dsurface) $role $role (join ", " (get $families $role))) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
