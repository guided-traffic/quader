{{/* The text of NOTES.txt (R-EP-008, R-HA-016, R-HA-060), a template of its own so that a test can render it. Argument: the root context. */}}
{{- define "quader.notes" -}}
{{- $names := include "quader.endpointNames" . | fromYamlArray -}}
{{- $fullname := include "quader.fullname" . -}}
{{- $counts := include "quader.connectionCounts" . | fromYaml -}}
{{- $db := dig "database" (dict) .Values.config -}}
{{- $maxConns := int (dig "pool" "max_conns" 20 $db) -}}
{{- $lease := int (dig "lease_pool_size" 4 $db) -}}
{{- $reserved := int (dig "preflight" "reserved_connections" 10 $db) -}}
{{- $pooled := eq (dig "pooler" "mode" "" $db) "transaction" -}}
{{- $clients := mul (add $counts.serving $counts.worker) $maxConns -}}
{{- $session := mul $counts.worker $lease -}}
{{- $budget := add (ternary (int (dig "pooler" "server_connections" 0 $db)) $clients $pooled) $session 2 4 $reserved 3 -}}
Quader is installed as release {{ .Release.Name }} in namespace {{ .Release.Namespace }}.

{{- if .Values.postRestore.enabled }}

postRestore.enabled is true: the hook Job {{ $fullname }}-post-restore-* cleans up after the platform restore to {{ .Values.postRestore.restoredTo }} (R-HA-025). Leave every role at zero until it has succeeded, then run helm upgrade with postRestore.enabled: false (the default) and the normal replica counts. A further upgrade with postRestore.enabled left on repeats the same restore point, which the command answers without running its steps again; a different postRestore.restoredTo runs them.
{{- end }}

Roles
  api        Service {{ $fullname }}-api:{{ .Values.service.port }}        UI, management API, sign-in, CI exchange
  packages   Service {{ $fullname }}-packages:{{ .Values.service.port }}   package protocols and raw files
  worker     no client Service (operations port {{ .Values.service.opsPort }} only)
{{- range $role := list "api" "packages" }}
{{- range $p := (index $.Values $role).pools }}
  {{ $role }} pool {{ $p.name }}   Service {{ $fullname }}-{{ $role }}-{{ $p.name }}   paths: {{ join ", " $p.paths }}
{{- end }}
{{- end }}
{{- range $p := .Values.worker.pools }}
  worker pool {{ $p.name }}   Deployment {{ $fullname }}-worker-{{ $p.name }}   queues: {{ join ", " $p.queues }}
{{- end }}

Database connections: PostgreSQL needs max_connections of at least {{ $budget }} ({{ $counts.serving }} serving and {{ $counts.worker }} worker replicas at most, surge included; R-HA-016).
{{- if $pooled }}
The pooler must accept {{ $clients }} client connections on its request pool and {{ add $counts.serving $counts.worker }} on its control pool.
{{- end }}

Endpoints
{{- $dh := list (include "quader.baseHost" .) -}}
{{- range (dig "server" "additional_base_urls" (list) .Values.config) }}{{ $dh = append $dh ((urlParse .).hostname | lower) }}{{ end -}}
{{- range (dig "default" "hosts" (list) .Values.endpoints) }}{{ $dh = append $dh (lower .) }}{{ end }}
  default   Services {{ $fullname }}-api, {{ $fullname }}-packages:{{ .Values.service.port }}   hosts: {{ join ", " (uniq $dh) }}
{{- range $name := $names }}
{{- $e := include "quader.endpoint" (dict "root" $ "name" $name) | fromYaml }}
{{- $hosts := include "quader.endpointHosts" $e | fromYamlArray }}
{{- $roles := include "quader.surfaceRoles" (dict "root" $ "name" $name) | fromYamlArray }}
  {{ $name }}   Service {{ $fullname }}-ep-{{ $name }}{{ if eq (len $roles) 2 }}, {{ $fullname }}-api-ep-{{ $name }}{{ end }}:{{ $e.port }}   hosts: {{ join ", " $hosts }}{{ with $e.wildcardHost }}, {{ . }}{{ end }}   pods: {{ if $e.pool }}{{ range $i, $role := $roles }}{{ if $i }}, {{ end }}pool {{ $fullname }}-{{ $role }}-ep-{{ $name }}{{ end }}{{ else }}the main {{ join ", " $roles }} Deployment{{ if gt (len $roles) 1 }}s{{ end }}{{ end }}
{{- end }}
{{- range $name := $names }}
{{- $e := include "quader.endpoint" (dict "root" $ "name" $name) | fromYaml }}
{{- if and (eq $e.exposure "rules") (not $e.pool) }}

Warning: endpoint {{ $name }} has exposure: rules and shares the pods of the default endpoint. Give it a pool (endpoints.{{ $name }}.pool.enabled) so load and a defect on one cannot reach the other.
{{- end }}
{{- if and $e.ingressEnabled $e.tlsPassthrough (eq (include "quader.endpointBackendTLS" (dict "root" $ "name" $name) | fromYaml).controller "ingress-nginx") }}

Note: endpoint {{ $name }} passes TLS through ingress-nginx, which works only where the controller runs with --enable-ssl-passthrough.
{{- end }}
{{- if and (eq $e.exposure "rules") (not $e.networkPolicyFrom) $.Values.networkPolicy.enabled }}

Warning: endpoint {{ $name }} has exposure: rules and an empty networkPolicy.from, so its port {{ $e.port }} accepts connections from every pod. List the peers of its ingress controller in endpoints.{{ $name }}.networkPolicy.from.
{{- end }}
{{- end }}
{{- if and $names (not (hasKey (dig "default" (dict) .Values.endpoints) "hosts")) }}

The default endpoint answers 421 for a host it does not list. Clients that reach it by another name, such as the in-cluster Service name, need that name in endpoints.default.hosts.
{{- end }}
{{- if and (eq .Values.migrations.mode "hook") (not .Values.restore.enabled) }}

The migration hook's ConfigMap and ServiceAccount are not part of the release, so helm uninstall leaves them (the Job removes itself after migrations.ttlSecondsAfterFinished). Remove them with: kubectl -n {{ .Release.Namespace }} delete configmap,serviceaccount,job -l app.kubernetes.io/instance={{ .Release.Name }},app.kubernetes.io/component=migrate
Uninstall touches neither the database, nor the buckets, nor Valkey, nor the Secrets; removing that data is separate, manual and irreversible (R-HA-048).
{{- end }}
{{- /* The workers whose memory check is off and whose limit is below what their slots need at the peak (Q-HA-584). */ -}}
{{- $ratio := dig "runtime" "memory_limit_ratio" 0.85 .Values.config | float64 -}}
{{- $short := list -}}
{{- range $u := include "quader.units" . | fromYamlArray -}}
{{- if and (eq $u.role "worker") (not (dig "slotsMemoryCheck" true $u.r)) -}}
{{- $m := include "quader.workerMemory" (dict "root" $ "unit" $u "ratio" $ratio) | fromYaml -}}
{{- if $m.short -}}
{{- $by := "worker.slotsMemoryCheck" -}}
{{- range $p := $.Values.worker.pools -}}
{{- if and (eq $p.name $u.pool) (hasKey $p "slotsMemoryCheck") -}}
{{- $by = printf "%s.slotsMemoryCheck" $u.key -}}
{{- end -}}
{{- end -}}
{{- $short = append $short (printf "%s-%s   needs %d MiB, its limit %v holds %d MiB; %dMi would fit   (%s: false)" $fullname $u.name (int64 $m.need) $u.r.resources.limits.memory (int64 $m.have) (int64 $m.least) $by) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- if $short }}

Warning: the memory check of these workers is off, and their limit is below what their long jobs need when all of them peak at once. Kubernetes then kills the worker with every job it runs (Q-HA-584).
{{- range $short }}
  {{ . }}
{{- end }}
{{- end }}
{{- if not .Values.backup.enabled }}

Quader's own backup is off (backup.enabled: false, the default), so no backup CronJob runs. Turn it on with backup.enabled: true and a bucket of its own in config.backup.target.bucket (R-HA-060).
{{- else if not .Values.backup.signing.existingSecret }}

Warning: the backups of this installation are not signed (backup.signing.existingSecret is empty), so whoever can write to the backup target can change what a restore loads (R-BAK-033, H-46).
{{- if dig "backup" "signing" "trusted_keys" (list) .Values.config }} The retention and the verification refuse them as well, because config.backup.signing.trusted_keys names a key.{{ end }} Make a key with quader backup keygen signing.key, put the file into a Secret (kubectl create secret generic quader-backup-signing --from-file=signing.key) and the line it prints into config.backup.signing.trusted_keys.
{{- end }}
{{- end -}}
