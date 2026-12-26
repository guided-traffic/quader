{{/*
Fail-fast validation (R-BAS-045). Every failure names the offending value. The keys of config that the
binary's role schema does not know are refused by values.schema.json, whose config property is the
generated schema of the role bastion (docs/developer/helm-chart.md, Bastion chart).
*/}}
{{- define "quader-bastion.validate" -}}
{{- $v := .Values -}}
{{- $cfg := $v.config -}}
{{- $fullname := include "quader-bastion.fullname" . -}}
{{- $backend := dig "bastion" "cache" "backend" "volume" $cfg -}}
{{- $valkey := dig "valkey" "mode" "none" $cfg -}}

{{- /* The URLs (R-BAS-044): both https. */ -}}
{{- $base := dig "server" "base_url" "" $cfg -}}
{{- if not $base -}}
{{- fail "quader-bastion: config.server.base_url is required (example: https://packages.example.com)" -}}
{{- end -}}
{{- if not (regexMatch "^https://[^/?#]+/?$" $base) -}}
{{- fail (printf "quader-bastion: config.server.base_url %q must be an https origin: https, a host and an optional port, nothing else" $base) -}}
{{- end -}}
{{- $main := dig "bastion" "main" "url" "" $cfg -}}
{{- if not $main -}}
{{- fail "quader-bastion: config.bastion.main.url is required (example: https://quader.example.com, the main endpoint of the main installation)" -}}
{{- end -}}
{{- if not (hasPrefix "https://" $main) -}}
{{- fail (printf "quader-bastion: config.bastion.main.url %q must be an https URL; the Bastion refuses to start with http (R-BAS-044)" $main) -}}
{{- end -}}
{{- if not $v.secrets.mainToken.existingSecret -}}
{{- fail "quader-bastion: secrets.mainToken.existingSecret is required; the chart never creates a Secret (example: quader-bastion-token, the qdr_bst_ token of the registration, R-BAS-006)" -}}
{{- end -}}
{{- /* The signing key (R-BAS-032): required for every backend, never generated (Q-BAS-98). */ -}}
{{- if not $v.secrets.signingKey.existingSecret -}}
{{- fail (printf "quader-bastion: secrets.signingKey.existingSecret is required: every Bastion signs the records it serves from (R-BAS-032). The chart never creates a Secret (a key made at a render would be another at the next). Create it before the first install:\n\n  kubectl -n %s create secret generic quader-bastion-signing \\\n    --from-file=key=<(head -c 32 /dev/urandom)\n\nthen set secrets.signingKey.existingSecret=quader-bastion-signing." .Release.Namespace) -}}
{{- end -}}
{{- /* The scrape's bearer token (R-BAS-040). */ -}}
{{- $metricsAuth := dig "metrics" "auth" "none" $cfg -}}
{{- if and (eq $metricsAuth "static") (not $v.secrets.metricsToken.existingSecret) -}}
{{- fail "quader-bastion: config.metrics.auth: static needs secrets.metricsToken.existingSecret (example: quader-bastion-metrics, the bearer token of the scrape); the chart never creates a Secret" -}}
{{- end -}}

{{- /* Cache backend (R-BAS-030). */ -}}
{{- if not (has $backend (list "volume" "bucket")) -}}
{{- fail (printf "quader-bastion: config.bastion.cache.backend %q is not supported; use volume or bucket" $backend) -}}
{{- end -}}
{{- if eq $backend "bucket" -}}
{{- if not (dig "bastion" "cache" "bucket" "bucket" "" $cfg) -}}
{{- fail "quader-bastion: config.bastion.cache.bucket.bucket is required with config.bastion.cache.backend: bucket (example: quader-bastion-partners)" -}}
{{- end -}}
{{- $src := dig "bastion" "cache" "bucket" "credentials" "source" "static" $cfg -}}
{{- if not (has $src (list "static" "webIdentity" "default")) -}}
{{- fail (printf "quader-bastion: config.bastion.cache.bucket.credentials.source %q is not supported; use static, webIdentity or default" $src) -}}
{{- end -}}
{{- if and (eq $src "static") (not $v.secrets.cacheBucket.existingSecret) -}}
{{- fail "quader-bastion: config.bastion.cache.bucket.credentials.source: static needs secrets.cacheBucket.existingSecret (example: quader-bastion-s3)" -}}
{{- end -}}
{{- end -}}
{{- if not (has $v.cacheVolume.type (list "ephemeral" "persistent" "emptyDir")) -}}
{{- fail (printf "quader-bastion: cacheVolume.type %q is not supported; use ephemeral, persistent or emptyDir" $v.cacheVolume.type) -}}
{{- end -}}
{{- if and (eq $backend "bucket") (eq $v.cacheVolume.type "persistent") -}}
{{- fail "quader-bastion: cacheVolume.type: persistent needs config.bastion.cache.backend: volume; the bucket backend keeps nothing on a volume" -}}
{{- end -}}

{{- /* The spool of fills and the volumes it lives in (Q-BAS-131): a fill is written to temporary storage while it streams, and an emptyDir over its sizeLimit evicts the pod. */ -}}
{{- $spool := include "quader-bastion.spoolBytes" . | int64 -}}
{{- $maxObject := include "quader-bastion.bytes" (dig "bastion" "cache" "max_object_bytes" "2GiB" $cfg) | int64 -}}
{{- if lt $spool $maxObject -}}
{{- fail (printf "quader-bastion: config.bastion.cache.spool_max_bytes (%v bytes) must be at least config.bastion.cache.max_object_bytes (%v bytes): an object up to that size is spooled whole before it is kept; lower max_object_bytes or raise spool_max_bytes" $spool $maxObject) -}}
{{- end -}}
{{- $cacheBytes := include "quader-bastion.bytes" (dig "bastion" "cache" "max_bytes" "20GiB" $cfg) | int64 -}}
{{- $documents := include "quader-bastion.bytes" (dig "bastion" "cache" "documents_max_bytes" "2GiB" $cfg) | int64 -}}
{{- $catalogue := include "quader-bastion.bytes" (dig "bastion" "gui" "max_bytes" "4GiB" $cfg) | int64 -}}
{{- if lt (sub (sub $cacheBytes $documents) $catalogue) $maxObject -}}
{{- fail (printf "quader-bastion: config.bastion.cache.max_bytes (%v bytes) less config.bastion.cache.documents_max_bytes (%v bytes) and config.bastion.gui.max_bytes (%v bytes, the public catalogue's share) leaves the artifacts less than one object of config.bastion.cache.max_object_bytes (%v bytes): the cache would keep no artifact. Raise max_bytes, or lower documents_max_bytes, gui.max_bytes or max_object_bytes" $cacheBytes $documents $catalogue $maxObject) -}}
{{- end -}}
{{- if include "quader-bastion.spoolInTmp" . -}}
{{- $tmp := include "quader-bastion.tmpSizeLimit" . | include "quader-bastion.bytes" | int64 -}}
{{- $need := add $spool (include "quader-bastion.tmpHeadroomBytes" . | int64) -}}
{{- if lt $tmp $need -}}
{{- fail (printf "quader-bastion: tmp.sizeLimit (%v bytes) must hold config.bastion.cache.spool_max_bytes (%v bytes) plus 256Mi for the rest of /tmp: the bucket backend, and the volume backend with secrets.cacheKey, spool their fills there, and a pod whose emptyDir passes its sizeLimit is evicted. Raise tmp.sizeLimit to at least %vMi (or leave it empty), or lower config.bastion.cache.spool_max_bytes" $tmp $spool (div (add $need 1048575) 1048576)) -}}
{{- end -}}
{{- end -}}
{{- if and (eq $backend "volume") (has $v.cacheVolume.type (list "ephemeral" "persistent" "emptyDir")) -}}
{{- $vol := include "quader-bastion.bytes" $v.cacheVolume.size | int64 -}}
{{- $cacheMax := include "quader-bastion.bytes" (dig "bastion" "cache" "max_bytes" "20GiB" $cfg) | int64 -}}
{{- if lt $vol (add $cacheMax $spool) -}}
{{- fail (printf "quader-bastion: cacheVolume.size (%v bytes) must hold config.bastion.cache.max_bytes (%v bytes) plus the spool config.bastion.cache.spool_max_bytes (%v bytes): with the volume backend the fills in progress (with secrets.cacheKey their sealed copies) are written next to the cache, and a full emptyDir evicts the pod. Raise cacheVolume.size or lower either value" $vol $cacheMax $spool) -}}
{{- end -}}
{{- end -}}

{{- /* Valkey (R-BAS-034). */ -}}
{{- if not (has $valkey (list "none" "sentinel" "endpoint" "standalone")) -}}
{{- fail (printf "quader-bastion: config.valkey.mode %q is not supported; use none, sentinel, endpoint (a primary endpoint that follows a failover) or standalone (development only)" $valkey) -}}
{{- end -}}
{{- if eq $valkey "sentinel" -}}
{{- $addrs := dig "valkey" "sentinel" "addresses" (list) $cfg -}}
{{- if not $addrs -}}
{{- fail "quader-bastion: config.valkey.sentinel.addresses is required with config.valkey.mode: sentinel" -}}
{{- end -}}
{{- if not (dig "valkey" "sentinel" "primary_name" "" $cfg) -}}
{{- fail "quader-bastion: config.valkey.sentinel.primary_name is required with config.valkey.mode: sentinel (example: quader-bastion)" -}}
{{- end -}}
{{- if and $v.highAvailability.enforce (lt (len $addrs) 3) -}}
{{- fail "quader-bastion: highAvailability.enforce needs at least 3 entries in config.valkey.sentinel.addresses" -}}
{{- end -}}
{{- else if or (eq $valkey "endpoint") (eq $valkey "standalone") -}}
{{- if and $v.highAvailability.enforce (eq $valkey "standalone") -}}
{{- fail "quader-bastion: highAvailability.enforce refuses config.valkey.mode: standalone; use config.valkey.mode: sentinel, or endpoint for a managed Valkey whose primary endpoint follows a failover" -}}
{{- end -}}
{{- if not (dig "valkey" "address" "" $cfg) -}}
{{- fail (printf "quader-bastion: config.valkey.address is required with config.valkey.mode: %s" $valkey) -}}
{{- end -}}
{{- end -}}
{{- /* A Valkey needs its password (Q-BAS-538): the block list and the timeouts in it are not signed. */ -}}
{{- if and (ne $valkey "none") (not $v.secrets.valkey.existingSecret) -}}
{{- fail "quader-bastion: secrets.valkey.existingSecret is required with a Valkey (config.valkey.mode other than none): the block list and the timeouts in it are not signed, so whoever reaches a Valkey without a password blocks any address or lifts a block on every replica (R-BAS-034). Example: quader-bastion-valkey-password, the auth Secret of the guided-traffic valkey-operator, with secrets.valkey.usernameKey set empty" -}}
{{- end -}}

{{- /* The trust bundle (R-BAS-044): one file, because bastion.main.ca_file is one file. */ -}}
{{- if and $v.trustedCA.existingSecret $v.trustedCA.existingConfigMap -}}
{{- fail "quader-bastion: trustedCA.existingSecret and trustedCA.existingConfigMap are mutually exclusive; set one" -}}
{{- end -}}
{{- if and (or $v.trustedCA.existingSecret $v.trustedCA.existingConfigMap) (ne (len $v.trustedCA.keys) 1) -}}
{{- fail "quader-bastion: trustedCA.keys must name exactly one key: the bundle is one file (config.bastion.main.ca_file); put every CA into one bundle" -}}
{{- end -}}

{{- /* TLS of the listener (R-BAS-044). */ -}}
{{- if $v.tls.enabled -}}
{{- if and (not $v.tls.existingSecret) (not $v.tls.certManager.enabled) -}}
{{- fail "quader-bastion: tls.enabled is true (default) and no certificate source is set: set tls.existingSecret (a kubernetes.io/tls Secret) or tls.certManager.enabled: true, or opt out of TLS on the listeners with tls.enabled: false (plain HTTP inside the cluster)" -}}
{{- end -}}
{{- if and (not $v.tls.existingSecret) $v.tls.certManager.enabled (not $v.tls.certManager.issuerRef.name) -}}
{{- fail "quader-bastion: tls.certManager.issuerRef.name is required with tls.certManager.enabled while tls.existingSecret is empty (example: internal-ca), or name the listener's Secret with tls.existingSecret" -}}
{{- end -}}
{{- end -}}
{{- /* The Prometheus operator reads the Secrets a ServiceMonitor names, the CA and the bearer token, from the ServiceMonitor's own namespace. */ -}}
{{- $sm := $v.metrics.serviceMonitor -}}
{{- if and $sm.enabled $sm.namespace (ne $sm.namespace .Release.Namespace) (or $v.tls.enabled (eq $metricsAuth "static")) -}}
{{- fail (printf "quader-bastion: metrics.serviceMonitor.namespace %q differs from the release namespace %q while %s; the ServiceMonitor reads %s from a Secret in its own namespace. Leave it empty, or set %s" $sm.namespace .Release.Namespace (ternary "tls.enabled is true" "config.metrics.auth is static" $v.tls.enabled) (ternary "the CA" "the bearer token" $v.tls.enabled) (ternary "tls.enabled: false" "config.metrics.auth: none" $v.tls.enabled)) -}}
{{- end -}}

{{- /* The client address (R-BAS-019, Q-BAS-130): behind the Ingress every request arrives from the controller's pods. */ -}}
{{- if and $v.ingress.enabled (not (dig "server" "trusted_proxies" (list) $cfg)) -}}
{{- fail "quader-bastion: config.server.trusted_proxies is required while ingress.enabled is true: list the CIDRs of the ingress controller's pods (example: [10.244.0.0/16]). Without it every caller's address is the controller pod's, so one client's bad tokens put every unverified credential into the timeout, a flood blocks the Bastion for everyone, and the anonymous limits apply to the whole internet together. With ingress.enabled: false (a load balancer or mesh in front) set it to what that front's addresses are, or leave it empty only if nothing sits in front" -}}
{{- end -}}

{{- /* Ingress annotations (R-BAS-033, R-BAS-038): the chart's own keys cannot be overridden. */ -}}
{{- if $v.ingress.enabled -}}
{{- $reserved := list -}}
{{- if $v.edgeLimit.enabled -}}
{{- $reserved = concat $reserved (list "limit-rps" "limit-connections" "limit-whitelist") -}}
{{- end -}}
{{- if $v.cacheVolume.routeByPath -}}
{{- $reserved = concat $reserved (list "balance-algorithm" "assign-backend-server-id" "config-backend") -}}
{{- end -}}
{{- if $v.tls.enabled -}}
{{- $reserved = concat $reserved (list "secure-backends" "secure-sni" "secure-verify-ca-secret") -}}
{{- end -}}
{{- range $k := $reserved -}}
{{- if hasKey $v.ingress.annotations (printf "haproxy-ingress.github.io/%s" $k) -}}
{{- fail (printf "quader-bastion: ingress.annotations sets haproxy-ingress.github.io/%s, which the chart renders itself (edgeLimit, cacheVolume.routeByPath, ingress.backendTLS, tls.enabled); change those values instead" $k) -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- /* Routing by path (R-BAS-033). */ -}}
{{- if $v.cacheVolume.routeByPath -}}
{{- if ne $backend "volume" -}}
{{- fail "quader-bastion: cacheVolume.routeByPath needs config.bastion.cache.backend: volume; with the bucket backend every replica reads the same objects" -}}
{{- end -}}
{{- if not $v.ingress.enabled -}}
{{- fail "quader-bastion: cacheVolume.routeByPath needs ingress.enabled: true; the annotations that pin a path to a replica are rendered on the Ingress" -}}
{{- end -}}
{{- end -}}

{{- /* The edge limit (R-BAS-038). Its figure is reported to the main installation, whose card warns where a flood figure of the
registration lies above it (R-BAS-093); the chart no longer knows those figures. */ -}}
{{- if $v.edgeLimit.enabled -}}
{{- if lt (int $v.edgeLimit.connections) 1 -}}
{{- fail "quader-bastion: edgeLimit.connections must be at least 1" -}}
{{- end -}}
{{- end -}}

{{- /* Replicas, disruption budget and spreading (R-BAS-043). */ -}}
{{- if lt (int $v.replicaCount) 1 -}}
{{- fail "quader-bastion: replicaCount must be at least 1" -}}
{{- end -}}
{{- if and $v.podDisruptionBudget.minAvailable $v.podDisruptionBudget.maxUnavailable -}}
{{- fail "quader-bastion: podDisruptionBudget.minAvailable and podDisruptionBudget.maxUnavailable are mutually exclusive; set one and null the other" -}}
{{- end -}}
{{- if $v.autoscaling.enabled -}}
{{- if lt (int $v.autoscaling.maxReplicas) (int $v.autoscaling.minReplicas) -}}
{{- fail "quader-bastion: autoscaling.maxReplicas must not be below autoscaling.minReplicas" -}}
{{- end -}}
{{- if and (not $v.autoscaling.targetCPUUtilizationPercentage) (not $v.autoscaling.targetMemoryUtilizationPercentage) (not $v.autoscaling.metrics) -}}
{{- fail "quader-bastion: autoscaling.enabled needs a metric: autoscaling.targetCPUUtilizationPercentage, autoscaling.targetMemoryUtilizationPercentage or autoscaling.metrics" -}}
{{- end -}}
{{- end -}}
{{- if $v.highAvailability.enforce -}}
{{- $min := ternary $v.autoscaling.minReplicas $v.replicaCount $v.autoscaling.enabled -}}
{{- if lt (int $min) 2 -}}
{{- fail (printf "quader-bastion: highAvailability.enforce needs %s of at least 2 (workload %s)" (ternary "autoscaling.minReplicas" "replicaCount" $v.autoscaling.enabled) $fullname) -}}
{{- end -}}
{{- if not $v.podDisruptionBudget.enabled -}}
{{- fail (printf "quader-bastion: highAvailability.enforce needs podDisruptionBudget.enabled: true (workload %s)" $fullname) -}}
{{- end -}}
{{- $hostOk := false -}}
{{- if $v.topologySpreadConstraints -}}
{{- range $v.topologySpreadConstraints -}}
{{- if and (eq .topologyKey "kubernetes.io/hostname") (eq .whenUnsatisfiable "DoNotSchedule") (eq (.nodeTaintsPolicy | default "") "Honor") -}}
{{- $hostOk = true -}}
{{- end -}}
{{- end -}}
{{- else if and $v.topologySpread.enabled (eq $v.topologySpread.host.whenUnsatisfiable "DoNotSchedule") (eq $v.topologySpread.nodeTaintsPolicy "Honor") -}}
{{- $hostOk = true -}}
{{- end -}}
{{- if not $hostOk -}}
{{- fail (printf "quader-bastion: highAvailability.enforce needs a host spread constraint with whenUnsatisfiable DoNotSchedule and nodeTaintsPolicy Honor (topologySpread.host.whenUnsatisfiable, topologySpread.nodeTaintsPolicy) for workload %s" $fullname) -}}
{{- end -}}
{{- end -}}

{{- /* Network policy (R-BAS-047): an empty "from" would mean from anywhere. */ -}}
{{- if $v.networkPolicy.enabled -}}
{{- if not $v.networkPolicy.ingress.https.from -}}
{{- fail "quader-bastion: networkPolicy.ingress.https.from must not be empty: the Bastion is reached through its Ingress, never directly; name the ingress controller's namespace (an ipBlock of 0.0.0.0/0 is the explicit way to admit everyone)" -}}
{{- end -}}
{{- end -}}

{{- /* The PrometheusRule (R-BAS-041): a name in disabledAlerts that is no alert is a typo. */ -}}
{{- $names := include "quader-bastion.rules.names" . | fromJsonArray -}}
{{- range $v.metrics.prometheusRule.disabledAlerts -}}
{{- if not (has . $names) -}}
{{- fail (printf "quader-bastion: metrics.prometheusRule.disabledAlerts names %q, which is no alert of the chart (%s)" . (join ", " $names)) -}}
{{- end -}}
{{- end -}}

{{- /* Keys the chart manages (R-BAS-002, R-BAS-046): setting one inside config is refused. The list is chart-managed-keys.yaml, generated from the x-quader-chart-managed keys of the role schema (go generate ./internal/config). */ -}}
{{- $managedPaths := .Files.Get "chart-managed-keys.yaml" | fromYamlArray -}}
{{- if not $managedPaths -}}
{{- fail "quader-bastion: chart-managed-keys.yaml is missing or empty in the chart; regenerate it with make generate" -}}
{{- end -}}
{{- range $path := $managedPaths -}}
{{- if or $v.tls.enabled (not (hasPrefix "server." $path)) -}}
{{- $cur := $cfg -}}
{{- $found := true -}}
{{- range splitList "." $path -}}
{{- if and $found (kindIs "map" $cur) (hasKey $cur .) -}}
{{- $cur = index $cur . -}}
{{- else -}}
{{- $found = false -}}
{{- end -}}
{{- end -}}
{{- if $found -}}
{{- /* A managed subtree (server.tls) is refused at its first key, so the message names the key that was set. */ -}}
{{- $named := $path -}}
{{- range until 8 -}}
{{- if and (kindIs "map" $cur) $cur -}}
{{- $first := $cur | keys | sortAlpha | first -}}
{{- $named = printf "%s.%s" $named $first -}}
{{- $cur = index $cur $first -}}
{{- end -}}
{{- end -}}
{{- fail (printf "quader-bastion: config.%s is managed by the chart and must not be set (secret file paths come from the secrets values, TLS from the tls values, the replica count from replicaCount or autoscaling.maxReplicas, the edge figure from edgeLimit, the cache directory is fixed)" $named) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
